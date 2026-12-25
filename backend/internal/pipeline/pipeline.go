// Package pipeline 实现需求各阶段的 AI 任务。
package pipeline

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/itzujun/ai-code-workflow/backend/internal/agent"
	"github.com/itzujun/ai-code-workflow/backend/internal/forge"
	"github.com/itzujun/ai-code-workflow/backend/internal/gitops"
	"github.com/itzujun/ai-code-workflow/backend/internal/proc"
	"github.com/itzujun/ai-code-workflow/backend/internal/store"

	"github.com/zeromicro/go-zero/core/logx"
)

// 结果不合格时，带着原因最多重试 2 次。
const maxAttempts = 3

// 任务的阶段，前端据此显示进度。
const (
	phasePrepare  = "prepare"  // 准备代码
	phasePrecheck = "precheck" // 修改前检查现有代码
	phaseWrite    = "write"    // AI 编写文档或代码
	phaseCommit   = "commit"   // 整理并提交
	phaseCheck    = "check"    // 编译、测试等检查
)

type Pipeline struct {
	store  *store.Store
	runner agent.Runner
	opts   Options
}

type Options struct {
	WorktreesDir            string
	AITimeout, CheckTimeout time.Duration // 单次 AI 执行、单条检查命令的超时时间
	MaxTokens               int64         // 每次执行最多使用的 token（不含缓存命中），0 表示不限制
	ContextLimit            int64         // 单个 AI 会话的上下文上限，达到后自动新开会话；0 表示不限制
	PollInterval            time.Duration // 等待 CI 时的查询间隔
	Forge                   forge.Forge
	Tracker                 proc.Tracker
}

func New(s *store.Store, r agent.Runner, opts Options) *Pipeline {
	return &Pipeline{store: s, runner: r, opts: opts}
}

type output struct {
	Reply     string           `json:"reply"`
	Document  string           `json:"document"`
	Questions []string         `json:"questions"`
	TestCases []store.TestCase `json:"test_cases"`
}

// Run 执行一个需求任务。
func (p *Pipeline) Run(ctx context.Context, job *store.Job, progress func(string)) error {
	if err := p.store.SetPhase(ctx, job.Id, phasePrepare, 0); err != nil {
		return err
	}
	switch job.Type {
	case store.JobGeneratePRD, store.JobGenerateTD:
		return p.generate(ctx, job, progress)
	case store.JobCode:
		return p.code(ctx, job, progress)
	case store.JobReview:
		return p.review(ctx, job, progress)
	case store.JobPR:
		return p.pullRequest(ctx, job, progress)
	case store.JobMerge:
		return p.merge(ctx, job, progress)
	}
	return fmt.Errorf("未知任务类型：%s", job.Type)
}

// worktree 返回需求的代码目录。
func (o Options) worktree(reqID int64) string {
	return filepath.Join(o.WorktreesDir, fmt.Sprintf("req-%d", reqID))
}

// callAI 执行一次 AI 任务并记录用量，把超时和用量超限转换为可读的错误。
func (p *Pipeline) callAI(ctx context.Context, job *store.Job, stage string, in agent.Request, progress func(string)) (json.RawMessage, agent.Usage, error) {
	used, err := p.store.JobTokens(ctx, job.Id)
	if err != nil {
		return nil, agent.Usage{}, err
	}
	limit := p.opts.MaxTokens
	if limit > 0 && used >= limit {
		return nil, agent.Usage{}, tokenLimitError(used, limit)
	}
	timeoutCtx, cancelTimeout := context.WithTimeout(ctx, p.opts.AITimeout)
	defer cancelTimeout()
	aiCtx, cancel := context.WithCancelCause(timeoutCtx)
	defer cancel(nil)
	record := p.usageRecorder(ctx, job, stage)
	in.OnUsage = func(u agent.Usage) {
		record(u)
		if total := used + u.Input + u.Output; limit > 0 && total >= limit {
			cancel(tokenLimitError(total, limit))
		}
	}
	raw, usage, err := p.runner.Run(aiCtx, in, progress)
	record(usage)
	if limitErr := (*limitError)(nil); err != nil && ctx.Err() == nil && errors.As(context.Cause(aiCtx), &limitErr) {
		return nil, usage, limitErr
	}
	if err != nil && ctx.Err() == nil && timeoutCtx.Err() != nil {
		return nil, usage, fmt.Errorf("AI 执行超过 %s，已终止", p.opts.AITimeout)
	}
	return raw, usage, err
}

type limitError struct{ msg string }

func (e *limitError) Error() string { return e.msg }

func tokenLimitError(used, limit int64) error {
	return &limitError{fmt.Sprintf("本次执行已使用 %d 万 token（不含缓存命中），达到上限 %d 万，已暂停，已写的改动会保留。请先查看执行日志：方向正确就点击继续，否则在对话中说明该怎么改。上限在后端配置文件的 AI.MaxTokens 中设置",
		used/10000, limit/10000)}
}

// usageRecorder 返回保存一次调用用量的函数，可以多次调用，后一次覆盖前一次。
// 失败和取消的调用同样消耗 token，因此不受 ctx 取消影响；保存失败不影响任务。
func (p *Pipeline) usageRecorder(ctx context.Context, job *store.Job, stage string) func(agent.Usage) {
	var id int64
	start := time.Now()
	return func(u agent.Usage) {
		if u.Total() == 0 {
			return
		}
		ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		saved, err := p.store.SaveUsage(ctx, id, job.Id, u.Model, store.Usage{Stage: stage, InputTokens: u.Input,
			CacheReadTokens: u.CacheRead, CacheWriteTokens: u.CacheWrite, OutputTokens: u.Output,
			DurationMs: time.Since(start).Milliseconds(), Partial: u.Partial})
		if err != nil {
			logx.WithContext(ctx).Errorf("保存任务 %d 的 token 用量失败：%v", job.Id, err)
			return
		}
		id = saved
	}
}

// ensureSession 返回需求使用的 AI 会话 ID，首次使用时创建并保存。
// 同一个需求始终复用同一个会话，已读的代码、文档和对话记录都在会话中，后续调用只发送变化的部分；会话记录丢失时由调用方回退为发送完整上下文。
func (p *Pipeline) ensureSession(ctx context.Context, req *store.Requirement) (id string, fresh bool, err error) {
	if req.SessionId != "" {
		return req.SessionId, false, nil
	}
	id = newSessionID()
	if err := p.store.SetSession(ctx, req.Id, id); err != nil {
		return "", false, err
	}
	req.SessionId, req.SessionTokens = id, 0
	return id, true, nil
}

func newSessionID() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	b[6], b[8] = b[6]&0x0f|0x40, b[8]&0x3f|0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[:4], b[4:6], b[6:8], b[8:10], b[10:])
}

// generate 生成或更新当前阶段的文档。同一个需求复用同一个 AI 会话，后续调用只发送任务要求和用户的新消息；
// 文档被人工编辑过时发送当前文档，会话记录不存在时回退为发送完整上下文。
func (p *Pipeline) generate(ctx context.Context, job *store.Job, progress func(string)) error {
	req, err := p.store.GetRequirement(ctx, job.RequirementId)
	if err != nil {
		return err
	}
	docType := req.Stage()
	if docType != store.DocPRD && docType != store.DocTD {
		return store.ErrState
	}
	progress("正在准备代码")
	dir := p.opts.worktree(req.Id)
	unlock := gitops.Lock(req.RepoPath)
	err = gitops.EnsureWorktree(ctx, req.RepoPath, dir, req.BaseBranch)
	unlock()
	if err != nil {
		return err
	}

	docs, err := p.store.Documents(ctx, req.Id)
	if err != nil {
		return err
	}
	msgs, err := p.store.Messages(ctx, req.Id)
	if err != nil {
		return err
	}
	prd, current := latest(docs, store.DocPRD), latest(docs, docType)
	schema := prdSchema
	g := store.Generated{}
	if docType == store.DocTD {
		if prd == nil {
			return store.ErrState
		}
		schema, g.BasedOnId = tdSchema, prd.Id
		if current != nil && current.BasedOnId != prd.Id {
			current = nil // PRD 已更新，旧方案不再作为基础
		}
	}
	var cases []store.TestCase
	if docType == store.DocTD && current != nil {
		if cases, err = p.store.TestCases(ctx, current.Id); err != nil {
			return err
		}
	}
	kb, err := p.store.Knowledge(ctx, req.RepoId)
	if err != nil {
		return err
	}
	prompt := buildPrompt(req, docType, prd, current, cases, msgs, kb)
	resume := buildResumePrompt(req, docType, prd, current, msgs)

	if err := p.store.SetPhase(ctx, job.Id, phaseWrite, 0); err != nil {
		return err
	}
	var invalid error
	for range maxAttempts {
		full, resumePrompt := prompt, resume
		if invalid != nil {
			suffix := "\n\n上一次的结果没有通过检查，请修正后重新返回完整结果：" + invalid.Error()
			full = prompt + suffix
			resumePrompt = "上一次的结果没有通过检查，请修正后重新返回完整结果：" + invalid.Error()
			progress("结果不完整，正在重新生成")
		} else {
			progress("AI 正在思考")
		}
		raw, err := p.callSession(ctx, job, docType, req, full, resumePrompt, func() agent.Request {
			return agent.Request{Dir: dir, System: systemPrompt, Schema: schema}
		}, progress)
		if err != nil {
			return err
		}
		var out output
		if invalid = decode(raw, &out, docType, prd, current, cases); invalid != nil {
			continue
		}
		g.Reply, g.Content, g.Questions, g.TestCases = out.Reply, out.Document, out.Questions, out.TestCases
		if err := p.rememberSummary(ctx, req, out.Reply); err != nil {
			return err
		}
		return p.store.SaveGenerated(ctx, job, g)
	}
	return fmt.Errorf("AI 多次返回不合格的结果：%w", invalid)
}

func decode(raw json.RawMessage, out *output, docType string, prd, current *store.Document, cases []store.TestCase) error {
	if strings.Contains(string(raw), `\u0000`) {
		return errors.New("结果包含无效字符")
	}
	if err := json.Unmarshal(raw, out); err != nil {
		return fmt.Errorf("JSON 格式错误：%w", err)
	}
	if strings.TrimSpace(out.Reply) == "" {
		return errors.New("reply 不能为空")
	}
	if strings.TrimSpace(out.Document) == "" {
		if current == nil {
			return errors.New("document 不能为空")
		}
		out.Document = current.Content // 没有修改文档时保留当前版本
	}
	if err := ValidateDocument(docType, out.Document); err != nil {
		return err
	}
	if docType != store.DocTD {
		out.TestCases = nil
		return nil
	}
	if len(out.TestCases) == 0 && current != nil {
		out.TestCases = cases // 没有修改用例时保留当前用例
	}
	return validateTestCases(prd.Content, out.TestCases)
}

func latest(docs []store.Document, docType string) *store.Document {
	for i := range docs { // 新版本在前
		if docs[i].Type == docType {
			return &docs[i]
		}
	}
	return nil
}
