// Package worker 从 jobs 表领取并执行后台任务。
package worker

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/itzujun/ai-code-workflow/backend/internal/gitops"
	"github.com/itzujun/ai-code-workflow/backend/internal/store"
	"github.com/zeromicro/go-zero/core/logx"
)

const pollInterval = 2 * time.Second

type Worker struct {
	store        *store.Store
	concurrency  int
	cloneTimeout time.Duration
	wake         chan struct{}
	ctx          context.Context
	cancel       context.CancelFunc
	wg           sync.WaitGroup
}

func New(s *store.Store, concurrency int, cloneTimeout time.Duration) *Worker {
	ctx, cancel := context.WithCancel(context.Background())
	return &Worker{
		store: s, concurrency: concurrency, cloneTimeout: cloneTimeout,
		wake: make(chan struct{}, 1), ctx: ctx, cancel: cancel,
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
	for range w.concurrency {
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
	status, branch, msg := store.CloneReady, "", ""
	branch, err := w.execute(job)
	switch {
	case errors.Is(err, gitops.ErrEmptyRepo):
		status, msg = store.CloneEmpty, err.Error()
	case errors.Is(err, context.DeadlineExceeded):
		status, msg = store.CloneFailed, fmt.Sprintf("克隆超过 %s，已终止", w.cloneTimeout)
	case errors.Is(err, context.Canceled):
		status, msg = store.CloneFailed, "服务停止，任务已中断，请重试"
	case err != nil:
		status, msg = store.CloneFailed, err.Error()
	}

	// 服务停止时也要写入结果，因此不使用 w.ctx。
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err := w.store.FinishClone(ctx, job, status, branch, msg); err != nil {
		logx.Errorf("finish job %d: %v", job.Id, err)
	}
}

func (w *Worker) execute(job *store.Job) (branch string, err error) {
	defer func() {
		if r := recover(); r != nil {
			logx.Errorf("job %d panic: %v", job.Id, r)
			err = errors.New("任务执行异常，请查看后端日志")
		}
	}()
	if job.Type != store.JobCloneRepo {
		return "", fmt.Errorf("未知任务类型：%s", job.Type)
	}
	ctx, cancel := context.WithTimeout(w.ctx, w.cloneTimeout)
	defer cancel()
	repo, err := w.store.GetRepo(ctx, job.RepoId)
	if err != nil {
		return "", err
	}
	if branch, err = gitops.DefaultBranch(ctx, repo.GitUrl); err != nil {
		return "", err
	}
	return branch, gitops.Clone(ctx, repo.GitUrl, repo.LocalPath)
}
