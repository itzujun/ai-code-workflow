package handler_test

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/itzujun/ai-code-workflow/backend/internal/agent"
	"github.com/itzujun/ai-code-workflow/backend/internal/gitops"
	"github.com/itzujun/ai-code-workflow/backend/internal/store"
	"github.com/itzujun/ai-code-workflow/backend/internal/types"
)

const (
	prdDoc = "## 背景与目标\nx\n## 用户与场景\nx\n## 功能需求\n- FR-1 增加截止日期\n## 交互与异常\nx\n## 非功能需求\nx\n## 不包含范围\nx\n## 验收标准\n- AC-1（FR-1）可以保存\n- AC-2（FR-1）拒绝无效日期\n"
	tdDoc  = "## 现状分析\nx\n## 总体方案\nx\n## 涉及仓库与模块\nx\n## 接口设计\nx\n## 数据模型与迁移\nx\n## 关键流程\nx\n## 异常处理与安全\nx\n## 测试方案\nx\n## 任务拆分\nx\n## 风险与回滚\nx\n"
)

func result(doc string, questions []string, acs ...string) string {
	cases := []store.TestCase{}
	for i, ac := range acs {
		cases = append(cases, store.TestCase{Code: "TC-" + string(rune('1'+i)), AcCodes: []string{ac}, Title: "用例",
			Priority: "P0", Kind: "auto", Steps: []string{"执行"}, Expected: "成功"})
	}
	if questions == nil {
		questions = []string{}
	}
	b, _ := json.Marshal(map[string]any{"reply": "已更新", "document": doc, "questions": questions, "test_cases": cases})
	return string(b)
}

// fakeRunner 依次返回预设结果；没有预设时一直等待，直到被取消。
type fakeRunner struct {
	mu            sync.Mutex
	results       []any // string、error，或修改代码后返回结果的函数
	reqs          []agent.Request
	stopped       chan struct{}
	reviews       []string // 复审结果，没有预设时为没有问题
	reviewPrompts []string
	forge         fakeForge
}

// reviewResult 是预设的复审结果。
type reviewResult string

func (f *fakeRunner) push(v ...any) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, x := range v {
		if r, ok := x.(reviewResult); ok {
			f.reviews = append(f.reviews, string(r))
		} else {
			f.results = append(f.results, x)
		}
	}
}

func (f *fakeRunner) Run(ctx context.Context, req agent.Request, _ func(string)) (json.RawMessage, agent.Usage, error) {
	usage := agent.Usage{Model: "fake", Input: 100, CacheRead: 1000, Output: 10}
	f.mu.Lock()
	if strings.Contains(req.System, "代码复审") {
		f.reviewPrompts = append(f.reviewPrompts, req.Prompt)
		defer f.mu.Unlock()
		out := `{"summary":"没有问题","findings":[]}`
		if len(f.reviews) > 0 {
			out, f.reviews = f.reviews[0], f.reviews[1:]
		}
		return json.RawMessage(out), usage, nil
	}
	f.reqs = append(f.reqs, req)
	var next any
	if len(f.results) > 0 {
		next, f.results = f.results[0], f.results[1:]
	}
	f.mu.Unlock()
	switch v := next.(type) {
	case string:
		return json.RawMessage(v), usage, nil
	case error:
		return nil, usage, v
	case func(string) string:
		return json.RawMessage(v(req.Dir)), usage, nil
	case func(context.Context, agent.Request) string:
		if out := v(ctx, req); ctx.Err() == nil {
			return json.RawMessage(out), usage, nil
		}
		return nil, usage, ctx.Err()
	}
	usage.Partial = true
	req.OnUsage(usage)
	<-ctx.Done()
	close(f.stopped)
	return nil, usage, ctx.Err()
}

func (f *fakeRunner) last() agent.Request {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.reqs[len(f.reqs)-1]
}

func (f *fakeRunner) at(i int) agent.Request {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.reqs[i]
}

func setupRequirement(t *testing.T) (*client, *fakeRunner, *store.Store) {
	t.Helper()
	f := &fakeRunner{stopped: make(chan struct{})}
	api, svcCtx := newAPIWith(t, f)
	api.want(200, "POST", "/api/auth/setup", setupBody)
	f.forge.src = t.TempDir()
	src, dest := f.forge.src, filepath.Join(t.TempDir(), "repo")
	if err := os.WriteFile(filepath.Join(src, "main.go"), []byte("package main\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"init", "-q", "-b", "main"}, {"add", "."}, {"-c", "user.name=t", "-c",
		"user.email=t@example.com", "-c", "commit.gpgsign=false", "commit", "-q", "-m", "init"}} {
		cmd := exec.Command("git", args...)
		cmd.Dir = src
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %s", args, out)
		}
	}
	ctx, s := t.Context(), svcCtx.Store
	if _, err := s.CreateRepo(ctx, store.NewRepo{GitUrl: src, CanonicalUrl: "github.com/a/b", Kind: "backend", LocalPath: dest}); err != nil {
		t.Fatal(err)
	}
	job, err := s.ClaimJob(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := errors.Join(gitops.Clone(ctx, src, dest), s.FinishClone(ctx, job, store.CloneReady, "main", "")); err != nil {
		t.Fatal(err)
	}
	svcCtx.Worker.Start()
	t.Cleanup(svcCtx.Worker.Stop)
	return api, f, s
}

const newReq = `{"title":"截止日期","description":"待办支持截止日期","task_type":"feature","risk_level":"L2","repo_id":1,"base_branch":"main"}`

func (c *client) detail() types.RequirementDetail {
	c.t.Helper()
	var d types.RequirementDetail
	if code := c.call("GET", "/api/requirements/1", "", &d); code != 200 {
		c.t.Fatalf("detail: %d", code)
	}
	return d
}

func (c *client) waitJob(status string) types.RequirementDetail {
	c.t.Helper()
	for deadline := time.Now().Add(15 * time.Second); time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
		if d := c.detail(); d.Job.Status == status {
			return d
		} else if status == "succeeded" && d.Job.Status == "failed" {
			c.t.Fatalf("job failed: %s", d.Job.Error)
		}
	}
	c.t.Fatalf("job did not become %s", status)
	return types.RequirementDetail{}
}

func body(v any) string { b, _ := json.Marshal(v); return string(b) }

func TestRequirementToConfirmedTD(t *testing.T) {
	api, f, s := setupRequirement(t)
	f.push(result(prdDoc, []string{"过期后是否提醒？"}))
	var r types.Requirement
	if code := api.call("POST", "/api/requirements", newReq, &r); code != 200 || r.WorkBranch != "ai/req-1" || r.Status != "clarifying" {
		t.Fatalf("create: %d %+v", code, r)
	}
	d := api.waitJob("succeeded")
	if len(d.Documents) != 1 || len(d.Documents[0].Questions) != 1 || d.Messages[0].Role != "assistant" {
		t.Fatalf("unexpected detail %+v", d)
	}
	if _, err := os.Stat(filepath.Join(f.last().Dir, "main.go")); err != nil {
		t.Fatal("AI cannot see the repository")
	}
	session := f.at(0).SessionID
	if session == "" || f.at(0).ResumePrompt != "" {
		t.Fatalf("first call did not start a session: %+v", f.at(0))
	}
	approve := func(d types.RequirementDetail) string { return body(map[string]any{"document_id": d.Documents[0].Id}) }
	api.want(409, "POST", "/api/requirements/1/approvals", approve(d)) // 有待确认问题

	f.push(result(prdDoc+"\n已补充", nil))
	api.want(200, "POST", "/api/requirements/1/messages", `{"content":"不需要提醒"}`)
	old := d
	d = api.waitJob("succeeded")
	if !strings.Contains(f.last().Prompt, "不需要提醒") || d.Documents[0].Version != 2 {
		t.Fatalf("message was not used: %+v", d.Documents[0])
	}
	if last := f.last(); last.SessionID != session || !strings.Contains(last.ResumePrompt, "不需要提醒") {
		t.Fatalf("follow-up did not reuse the session: %+v", last)
	}
	api.want(409, "POST", "/api/requirements/1/approvals", approve(old)) // 旧版本

	// 人工编辑
	edit := func(base int64, content string) string {
		return body(map[string]any{"base_id": base, "content": content})
	}
	api.want(400, "POST", "/api/requirements/1/documents", edit(d.Documents[0].Id, "## 背景与目标\n"))
	api.want(409, "POST", "/api/requirements/1/documents", edit(old.Documents[0].Id, prdDoc))
	api.want(200, "POST", "/api/requirements/1/documents", edit(d.Documents[0].Id, prdDoc+"\n人工补充"))
	d = api.detail()

	// 确认 PRD 后生成 TD；第一次缺少 AC-2 的用例，应自动重试
	f.push(result(tdDoc, nil, "AC-1"), result(tdDoc, nil, "AC-1", "AC-2"))
	api.want(200, "POST", "/api/requirements/1/approvals", approve(d))
	d = api.waitJob("succeeded")
	if d.Requirement.Status != "planning" || len(d.TestCases) != 2 || d.Documents[0].Type != "td" {
		t.Fatalf("unexpected td %+v", d)
	}
	if p := f.last().Prompt; !strings.Contains(p, "人工补充") || !strings.Contains(p, "AC-2") {
		t.Fatal("prompt misses the confirmed PRD or the validation error")
	}
	if firstTD := f.at(2); firstTD.SessionID != session || !strings.Contains(firstTD.ResumePrompt, "人工补充") {
		t.Fatalf("TD did not reuse the session or missed the edited PRD: %+v", firstTD)
	}
	if last := f.last(); last.SessionID != session || !strings.Contains(last.ResumePrompt, "上一次的结果没有通过检查") {
		t.Fatalf("TD retry did not reuse the session: %+v", last)
	}
	api.want(200, "POST", "/api/requirements/1/documents", edit(d.Documents[0].Id, tdDoc+"\n人工修改"))
	if d = api.detail(); len(d.TestCases) != 2 {
		t.Fatal("test cases were lost after editing")
	}
	api.want(409, "POST", "/api/requirements/1/approvals", approve(d)) // 没有测试命令
	if _, err := s.UpdateRepo(t.Context(), 1, store.RepoSettings{Kind: "backend", TestCmd: "make test"}); err != nil {
		t.Fatal(err)
	}
	api.want(200, "POST", "/api/requirements/1/approvals", approve(d))
	if d = api.waitJob("running"); d.Requirement.Status != "coding" || !d.Documents[0].Confirmed {
		t.Fatalf("not confirmed %+v", d.Requirement)
	}
	api.want(409, "POST", "/api/requirements/1/messages", `{"content":"x"}`)
}

func TestUnchangedDocumentKeepsContent(t *testing.T) {
	api, f, _ := setupRequirement(t)
	f.push(result(prdDoc, nil))
	api.want(200, "POST", "/api/requirements", newReq)
	d := api.waitJob("succeeded")
	// 用户只是确认、没有修改文档时，AI 返回空文档和空用例，平台保留当前内容
	unchanged := `{"reply":"已确认，没有修改","document":"","questions":[],"test_cases":[]}`
	f.push(unchanged)
	api.want(200, "POST", "/api/requirements/1/messages", `{"content":"确认"}`)
	d = api.waitJob("succeeded")
	if len(d.Documents) != 2 || d.Documents[0].Version != 2 || d.Documents[0].Content != prdDoc {
		t.Fatalf("document was not kept: %+v", d.Documents)
	}
	f.push(result(tdDoc, nil, "AC-1", "AC-2"))
	api.want(200, "POST", "/api/requirements/1/approvals", body(map[string]any{"document_id": d.Documents[0].Id}))
	d = api.waitJob("succeeded")
	f.push(unchanged)
	api.want(200, "POST", "/api/requirements/1/messages", `{"content":"确认"}`)
	d = api.waitJob("succeeded")
	if d.Documents[0].Type != "td" || d.Documents[0].Version != 2 || d.Documents[0].Content != tdDoc || len(d.TestCases) != 2 {
		t.Fatalf("td was not kept: %+v %+v", d.Documents, d.TestCases)
	}
}

func TestReopenInvalidatesTD(t *testing.T) {
	api, f, _ := setupRequirement(t)
	f.push(result(prdDoc, nil))
	api.want(200, "POST", "/api/requirements", newReq)
	d := api.waitJob("succeeded")
	f.push(result(tdDoc, nil, "AC-1", "AC-2"))
	api.want(200, "POST", "/api/requirements/1/approvals", body(map[string]any{"document_id": d.Documents[0].Id}))
	oldTD := api.waitJob("succeeded").Documents[0].Id
	api.want(200, "POST", "/api/requirements/1/reopen", "")
	f.push(result(prdDoc+"\n新范围", nil))
	api.want(200, "POST", "/api/requirements/1/messages", `{"content":"改范围"}`)
	d = api.waitJob("succeeded")
	f.push(errors.New("network down"))
	api.want(200, "POST", "/api/requirements/1/approvals", body(map[string]any{"document_id": d.Documents[0].Id}))
	if d = api.waitJob("failed"); d.Job.Error != "network down" {
		t.Fatalf("unexpected error %q", d.Job.Error)
	}
	// 新 TD 生成失败时，不能确认基于旧 PRD 的 TD
	api.want(409, "POST", "/api/requirements/1/approvals", body(map[string]any{"document_id": oldTD}))
	f.push(result(tdDoc, nil, "AC-1", "AC-2"))
	api.want(200, "POST", "/api/requirements/1/retry", "")
	api.waitJob("succeeded")
	api.want(409, "POST", "/api/requirements/1/retry", "")
}

func TestCancelStopsAI(t *testing.T) {
	api, f, _ := setupRequirement(t)
	api.want(200, "POST", "/api/requirements", newReq)
	api.waitJob("running")
	api.want(409, "POST", "/api/requirements/1/messages", `{"content":"x"}`)
	for f.count() == 0 {
		time.Sleep(10 * time.Millisecond)
	}
	api.want(200, "POST", "/api/requirements/1/cancel", "")
	select {
	case <-f.stopped:
	case <-time.After(5 * time.Second):
		t.Fatal("AI is still running")
	}
	if d := api.detail(); d.Requirement.Status != "cancelled" || d.Job.Error != "需求已取消" {
		t.Fatalf("unexpected state %+v %+v", d.Requirement, d.Job)
	}
	api.want(409, "POST", "/api/requirements/1/retry", "")
}

func (f *fakeRunner) count() int { f.mu.Lock(); defer f.mu.Unlock(); return len(f.reqs) }

func TestCreateRequirementRejectsBadInput(t *testing.T) {
	api, _, _ := setupRequirement(t)
	for change, want := range map[string]int{
		`"title":"截止日期"→"title":" "`:                                     400,
		`"base_branch":"main"→"base_branch":"nope"`:                      400,
		`"base_branch":"main"→"base_branch":"main","work_branch":"a..b"`: 400,
		`"base_branch":"main"→"base_branch":"main","work_branch":"main"`: 409,
		`"repo_id":1→"repo_id":9`:                                        404,
	} {
		from, to, _ := strings.Cut(change, "→")
		api.want(want, "POST", "/api/requirements", strings.Replace(newReq, from, to, 1))
	}
}
