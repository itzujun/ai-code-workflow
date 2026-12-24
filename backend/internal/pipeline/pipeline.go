// Package pipeline 实现需求各阶段的 AI 任务。
package pipeline

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/itzujun/ai-code-workflow/backend/internal/agent"
	"github.com/itzujun/ai-code-workflow/backend/internal/gitops"
	"github.com/itzujun/ai-code-workflow/backend/internal/store"
)

// 结果不合格时，带着原因最多重试 2 次。
const maxAttempts = 3

type Pipeline struct {
	store        *store.Store
	runner       agent.Runner
	worktreesDir string
}

func New(s *store.Store, r agent.Runner, worktreesDir string) *Pipeline {
	return &Pipeline{store: s, runner: r, worktreesDir: worktreesDir}
}

type output struct {
	Reply     string           `json:"reply"`
	Document  string           `json:"document"`
	Questions []string         `json:"questions"`
	TestCases []store.TestCase `json:"test_cases"`
}

// Generate 生成或更新当前阶段的文档。每次都传入完整上下文，因此可以安全重试，也能看到人工编辑。
func (p *Pipeline) Generate(ctx context.Context, job *store.Job, progress func(string)) error {
	req, err := p.store.GetRequirement(ctx, job.RequirementId)
	if err != nil {
		return err
	}
	docType := req.Stage()
	if docType == "" {
		return store.ErrState
	}
	progress("正在准备代码")
	dir := filepath.Join(p.worktreesDir, fmt.Sprintf("req-%d", req.Id))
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
	in := agent.Request{Dir: dir, System: systemPrompt, Schema: prdSchema}
	g := store.Generated{}
	if docType == store.DocTD {
		if prd == nil {
			return store.ErrState
		}
		in.Schema, g.BasedOnId = tdSchema, prd.Id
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
	prompt := buildPrompt(req, docType, prd, current, cases, msgs)

	var invalid error
	for range maxAttempts {
		in.Prompt = prompt
		if invalid != nil {
			in.Prompt += "\n\n上一次的结果没有通过检查，请修正后重新返回完整结果：" + invalid.Error()
			progress("结果不完整，正在重新生成")
		} else {
			progress("AI 正在思考")
		}
		raw, err := p.runner.Run(ctx, in, progress)
		if err != nil {
			return err
		}
		var out output
		if invalid = decode(raw, &out, docType, prd); invalid != nil {
			continue
		}
		g.Reply, g.Content, g.Questions, g.TestCases = out.Reply, out.Document, out.Questions, out.TestCases
		return p.store.SaveGenerated(ctx, job, g)
	}
	return fmt.Errorf("AI 多次返回不合格的结果：%w", invalid)
}

func decode(raw json.RawMessage, out *output, docType string, prd *store.Document) error {
	if strings.Contains(string(raw), `\u0000`) {
		return errors.New("结果包含无效字符")
	}
	if err := json.Unmarshal(raw, out); err != nil {
		return fmt.Errorf("JSON 格式错误：%w", err)
	}
	if strings.TrimSpace(out.Reply) == "" {
		return errors.New("reply 不能为空")
	}
	if err := ValidateDocument(docType, out.Document); err != nil {
		return err
	}
	if docType == store.DocTD {
		return validateTestCases(prd.Content, out.TestCases)
	}
	out.TestCases = nil
	return nil
}

func latest(docs []store.Document, docType string) *store.Document {
	for i := range docs { // 新版本在前
		if docs[i].Type == docType {
			return &docs[i]
		}
	}
	return nil
}
