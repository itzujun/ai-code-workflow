// Package worker 从 jobs 表领取并执行后台任务。
package worker

import (
	"context"
	"errors"
	"fmt"
	"runtime/debug"
	"sync"
	"time"

	"github.com/itzujun/ai-code-workflow/backend/internal/gitops"
	"github.com/itzujun/ai-code-workflow/backend/internal/pipeline"
	"github.com/itzujun/ai-code-workflow/backend/internal/store"
	"github.com/zeromicro/go-zero/core/logx"
)

const (
	pollInterval = 2 * time.Second
	stoppedMsg   = "服务停止，任务已中断，请重试"
)

type Worker struct {
	store    *store.Store
	pipeline *pipeline.Pipeline
	opts     Options
	wake     chan struct{}
	ctx      context.Context
	cancel   context.CancelFunc
	wg       sync.WaitGroup

	mu      sync.Mutex
	running map[int64]context.CancelCauseFunc // 需求 ID 对应的执行中任务
}

type Options struct {
	Concurrency             int
	CloneTimeout, AITimeout time.Duration
}

var errCancelled = errors.New("需求已取消")

func New(s *store.Store, p *pipeline.Pipeline, opts Options) *Worker {
	ctx, cancel := context.WithCancel(context.Background())
	return &Worker{
		store: s, pipeline: p, opts: opts, wake: make(chan struct{}, 1), ctx: ctx, cancel: cancel,
		running: map[int64]context.CancelCauseFunc{},
	}
}

// CancelRequirement 终止该需求正在执行的任务。
func (w *Worker) CancelRequirement(id int64) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if cancel := w.running[id]; cancel != nil {
		cancel(errCancelled)
	}
}

// Notify 提醒有新任务，不阻塞。即使提醒丢失，轮询也会领取到任务。
func (w *Worker) Notify() {
	select {
	case w.wake <- struct{}{}:
	default:
	}
}

func (w *Worker) Start() {
	for range w.opts.Concurrency {
		w.wg.Go(w.loop)
	}
}

// Stop 终止正在执行的任务，并等待结果写入数据库。
func (w *Worker) Stop() {
	w.cancel()
	w.wg.Wait()
}

func (w *Worker) loop() {
	ticker := time.NewTicker(pollInterval)
	defer ticker.Stop()
	for w.ctx.Err() == nil {
		job, err := w.store.ClaimJob(w.ctx)
		if err != nil && w.ctx.Err() == nil {
			logx.Errorf("claim job: %v", err)
		}
		if job != nil {
			w.run(job)
			continue
		}
		select {
		case <-w.ctx.Done():
		case <-w.wake:
		case <-ticker.C:
		}
	}
}

func (w *Worker) run(job *store.Job) {
	if job.Type == store.JobCloneRepo {
		w.runClone(job)
	} else {
		w.runRequirement(job)
	}
}

func (w *Worker) runRequirement(job *store.Job) {
	parent, cancel := context.WithCancelCause(w.ctx)
	defer cancel(nil)
	ctx, stop := context.WithTimeout(parent, w.opts.AITimeout)
	defer stop()
	w.mu.Lock()
	w.running[job.RequirementId] = cancel
	w.mu.Unlock()
	defer func() {
		w.mu.Lock()
		delete(w.running, job.RequirementId)
		w.mu.Unlock()
	}()

	progress := func(text string) {
		if err := w.store.SetProgress(ctx, job.Id, text); err != nil && ctx.Err() == nil {
			logx.Errorf("set progress: %v", err)
		}
	}
	err := guard(job, func() error { return w.pipeline.Generate(ctx, job, progress) })
	if err == nil || errors.Is(context.Cause(parent), errCancelled) {
		return // 成功，或取消时已由 CancelRequirement 更新状态
	}
	msg := err.Error()
	switch {
	case errors.Is(err, context.DeadlineExceeded):
		msg = fmt.Sprintf("AI 执行超过 %s，已终止", w.opts.AITimeout)
	case errors.Is(err, context.Canceled):
		msg = stoppedMsg
	}
	w.finish(job, func(ctx context.Context) error { return w.store.FailJob(ctx, job.Id, msg) })
}

func (w *Worker) runClone(job *store.Job) {
	var branch string
	err := guard(job, func() (err error) {
		branch, err = w.clone(job)
		return err
	})
	status, msg := store.CloneReady, ""
	switch {
	case errors.Is(err, gitops.ErrEmptyRepo):
		status, msg = store.CloneEmpty, err.Error()
	case errors.Is(err, context.DeadlineExceeded):
		status, msg = store.CloneFailed, fmt.Sprintf("克隆超过 %s，已终止", w.opts.CloneTimeout)
	case errors.Is(err, context.Canceled):
		status, msg = store.CloneFailed, stoppedMsg
	case err != nil:
		status, msg = store.CloneFailed, err.Error()
	}
	w.finish(job, func(ctx context.Context) error { return w.store.FinishClone(ctx, job, status, branch, msg) })
}

func (w *Worker) clone(job *store.Job) (string, error) {
	ctx, cancel := context.WithTimeout(w.ctx, w.opts.CloneTimeout)
	defer cancel()
	repo, err := w.store.GetRepo(ctx, job.RepoId)
	if err != nil {
		return "", err
	}
	branch, err := gitops.DefaultBranch(ctx, repo.GitUrl)
	if err != nil {
		return "", err
	}
	defer gitops.Lock(repo.LocalPath)()
	return branch, gitops.Clone(ctx, repo.GitUrl, repo.LocalPath)
}

// finish 写入任务结果。服务停止时也要写入，因此不使用 w.ctx。
func (w *Worker) finish(job *store.Job, fn func(context.Context) error) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err := fn(ctx); err != nil {
		logx.Errorf("finish job %d: %v", job.Id, err)
	}
}

// guard 防止单个任务的 panic 影响整个服务。
func guard(job *store.Job, fn func() error) (err error) {
	defer func() {
		if r := recover(); r != nil {
			logx.Errorf("job %d panic: %v\n%s", job.Id, r, debug.Stack())
			err = errors.New("任务执行异常，请查看后端日志")
		}
	}()
	return fn()
}
