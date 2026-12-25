package pipeline

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/itzujun/ai-code-workflow/backend/internal/agent"
	"github.com/itzujun/ai-code-workflow/backend/internal/store"
)

var (
	// 明确说明上下文超长的错误。
	contextLimitErr = regexp.MustCompile(`(?i)context[ _-]?(length|window|limit)|maximum context|prompt is too long|too many (input )?tokens|input is too long|上下文.{0,6}(超|过长)|输入.{0,6}(过长|太长)`)
	// 有些网关（如 DeepSeek 的 Anthropic 兼容接口）遇到超长请求时不会返回错误说明，而是直接断开连接或返回 550。
	connectionDropErr = regexp.MustCompile(`(?i)ECONNRESET|Connection dropped|Connection error|socket hang up|other side closed|550 status code|ECONNABORTED|EPIPE`)
)

// callSession 在需求复用的 AI 会话中执行一次调用，并记录会话的上下文大小。
// 会话上下文达到上限时先自动新开会话并发送完整提示；已有会话因上下文超限失败时（例如网关直接断开连接），
// 也会自动新开会话重试一次。新会话只在第一次调用时发送 full，之后发送 resume。
func (p *Pipeline) callSession(ctx context.Context, job *store.Job, stage string, req *store.Requirement,
	full, resume string, base func() agent.Request, progress func(string)) (json.RawMessage, error) {
	session, fresh, err := p.ensureSession(ctx, req)
	if err != nil {
		return nil, err
	}
	if !fresh && p.contextFull(req.SessionTokens) {
		if err := p.rotateSession(ctx, req, progress, "会话上下文达到上限，已自动开始新会话"); err != nil {
			return nil, err
		}
		session, fresh = req.SessionId, true
	}
	run := func() (json.RawMessage, agent.Usage, error) {
		in := base()
		in.SessionID = session
		in.Prompt = full
		if note := req.SessionSummary; note != "" {
			// 只有新开会话（或会话记录丢失回退到完整提示）时才会用到 Prompt；
			// 放在完整提示末尾，不影响继续已有会话时的稳定前缀和缓存命中。
			in.Prompt += "\n\n=== 之前会话的进展摘要，请在此基础上继续，不要重复已完成的工作 ===\n" + note
		}
		if fresh {
			in.ResumePrompt = ""
		} else {
			in.ResumePrompt = resume
		}
		return p.callAI(ctx, job, stage, in, progress)
	}
	raw, usage, err := run()
	retried := false
	if err != nil && !fresh && ctx.Err() == nil && (contextLimitErr.MatchString(err.Error()) || connectionDropErr.MatchString(err.Error())) {
		if rotateErr := p.rotateSession(ctx, req, progress, "会话上下文超出模型上限，已自动开始新会话重试"); rotateErr != nil {
			return nil, errors.Join(err, rotateErr)
		}
		session, fresh, retried = req.SessionId, true, true
		raw, usage, err = run()
	}
	if usage.Context > 0 {
		if saveErr := p.store.SetSessionTokens(ctx, req.Id, usage.Context); saveErr == nil {
			req.SessionTokens = usage.Context
		} else if err == nil {
			return nil, saveErr
		}
	}
	if err != nil && fresh && contextLimitErr.MatchString(err.Error()) {
		if retried {
			return nil, fmt.Errorf("上下文超过模型上限，自动新开会话后仍然失败：%w", err)
		}
		return nil, fmt.Errorf("提示内容超过模型上下文上限：%w", err)
	}
	return raw, err
}

// contextFull 判断会话最近一次请求的上下文是否达到上限。0 表示不限制。
func (p *Pipeline) contextFull(tokens int64) bool {
	return p.opts.ContextLimit > 0 && tokens >= p.opts.ContextLimit
}

// rotateSession 为需求换一个新的 AI 会话，后续调用发送完整提示。
func (p *Pipeline) rotateSession(ctx context.Context, req *store.Requirement, progress func(string), note string) error {
	id := newSessionID()
	if err := p.store.SetSession(ctx, req.Id, id); err != nil {
		return err
	}
	req.SessionId, req.SessionTokens = id, 0
	if progress != nil {
		progress(note)
	}
	return nil
}

const maxSessionSummary = 4000

// rememberSummary 保存这次调用的简短结论，新开会话时作为进展摘要带入提示词。
func (p *Pipeline) rememberSummary(ctx context.Context, req *store.Requirement, text string) error {
	summary := summarizeText(text, maxSessionSummary)
	if summary == "" || summary == req.SessionSummary {
		return nil
	}
	if err := p.store.SetSessionSummary(ctx, req.Id, summary); err != nil {
		return err
	}
	req.SessionSummary = summary
	return nil
}

// summarizeText 清理文本并按字符数截断，超长时标注已省略。
func summarizeText(s string, max int) string {
	s = strings.TrimSpace(clean(s))
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	return strings.TrimSpace(string(r[:max])) + "……（内容较长，后面已省略）"
}
