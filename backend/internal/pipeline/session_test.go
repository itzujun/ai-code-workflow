package pipeline

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/itzujun/ai-code-workflow/backend/internal/agent"
	"github.com/itzujun/ai-code-workflow/backend/internal/store"
	"github.com/itzujun/ai-code-workflow/backend/internal/testdb"
)

type fakeRunner struct {
	calls []agent.Request
	run   func(agent.Request) (json.RawMessage, agent.Usage, error)
}

func (f *fakeRunner) Run(_ context.Context, req agent.Request, _ func(string)) (json.RawMessage, agent.Usage, error) {
	f.calls = append(f.calls, req)
	if f.run != nil {
		return f.run(req)
	}
	return json.RawMessage(`{"ok":true}`), agent.Usage{Model: "m", Context: 1234}, nil
}

func newSessionTest(t *testing.T) (context.Context, *store.Store, *store.Requirement, *store.Job) {
	t.Helper()
	ctx := context.Background()
	s := store.New(testdb.New(t))
	user, err := s.CreateUser(ctx, store.NewUser{Username: "u", DisplayName: "U", PasswordHash: "x", Role: store.RoleMember})
	if err != nil {
		t.Fatal(err)
	}
	repo, err := s.CreateRepo(ctx, store.NewRepo{GitUrl: "u", CanonicalUrl: "github.com/a/s", Kind: "backend", LocalPath: "/x"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.ClaimJob(ctx); err != nil { // 清除克隆任务
		t.Fatal(err)
	}
	req, err := s.CreateRequirement(ctx, store.NewRequirement{Title: "t", Description: "d", TaskType: "feature",
		RiskLevel: "L2", RepoId: repo.Id, BaseBranch: "main", UserId: user.Id})
	if err != nil {
		t.Fatal(err)
	}
	job, err := s.ClaimJob(ctx)
	if err != nil || job == nil {
		t.Fatalf("claim job: %v", err)
	}
	return ctx, s, req, job
}

func prepareSession(t *testing.T, s *store.Store, req *store.Requirement, id string, tokens int64) *store.Requirement {
	t.Helper()
	ctx := context.Background()
	if err := s.SetSession(ctx, req.Id, id); err != nil {
		t.Fatal(err)
	}
	if tokens > 0 {
		if err := s.SetSessionTokens(ctx, req.Id, tokens); err != nil {
			t.Fatal(err)
		}
	}
	req, err := s.GetRequirement(ctx, req.Id)
	if err != nil {
		t.Fatal(err)
	}
	return req
}

func TestCallSessionRotatesWhenContextFull(t *testing.T) {
	ctx, s, req, job := newSessionTest(t)
	req = prepareSession(t, s, req, "old-session", 200000)
	if err := s.SetSessionSummary(ctx, req.Id, "已完成 X"); err != nil {
		t.Fatal(err)
	}
	req, _ = s.GetRequirement(ctx, req.Id)
	runner := &fakeRunner{}
	p := New(s, runner, Options{ContextLimit: 200000, AITimeout: time.Minute})
	var progress []string
	_, err := p.callSession(ctx, job, "code", req, "FULL", "RESUME", func() agent.Request {
		return agent.Request{}
	}, func(s string) { progress = append(progress, s) })
	if err != nil {
		t.Fatal(err)
	}
	if len(runner.calls) != 1 {
		t.Fatalf("calls %d", len(runner.calls))
	}
	call := runner.calls[0]
	if call.SessionID == "old-session" || call.ResumePrompt != "" ||
		!strings.HasPrefix(call.Prompt, "FULL") || !strings.Contains(call.Prompt, "进展摘要") || !strings.Contains(call.Prompt, "已完成 X") {
		t.Fatalf("did not start a new session with full prompt and summary: %+v", call)
	}
	if !strings.Contains(strings.Join(progress, "\n"), "已自动开始新会话") {
		t.Fatalf("progress %v", progress)
	}
	saved, err := s.GetRequirement(ctx, req.Id)
	if err != nil {
		t.Fatal(err)
	}
	if saved.SessionId != call.SessionID || saved.SessionTokens != 1234 {
		t.Fatalf("session not saved: %+v", saved)
	}
}

func TestCallSessionRetriesAfterContextError(t *testing.T) {
	ctx, s, req, job := newSessionTest(t)
	req = prepareSession(t, s, req, "old-session", 1000)
	runner := &fakeRunner{}
	runner.run = func(req agent.Request) (json.RawMessage, agent.Usage, error) {
		if len(runner.calls) == 1 {
			return nil, agent.Usage{Model: "m", Partial: true}, errors.New("AI 执行失败：API Error: Connection dropped (ECONNRESET). Check the gateway set in ANTHROPIC_BASE_URL, then try again.")
		}
		return json.RawMessage(`{"ok":true}`), agent.Usage{Model: "m", Context: 500}, nil
	}
	p := New(s, runner, Options{ContextLimit: 200000, AITimeout: time.Minute})
	var progress []string
	raw, err := p.callSession(ctx, job, "code", req, "FULL", "RESUME", func() agent.Request {
		return agent.Request{}
	}, func(s string) { progress = append(progress, s) })
	if err != nil || string(raw) != `{"ok":true}` {
		t.Fatalf("%s, %v", raw, err)
	}
	if len(runner.calls) != 2 {
		t.Fatalf("calls %d", len(runner.calls))
	}
	first, second := runner.calls[0], runner.calls[1]
	if first.SessionID != "old-session" || first.ResumePrompt != "RESUME" {
		t.Fatalf("first call %+v", first)
	}
	if second.SessionID == "old-session" || second.Prompt != "FULL" || second.ResumePrompt != "" {
		t.Fatalf("did not retry in a new session: %+v", second)
	}
	if !strings.Contains(strings.Join(progress, "\n"), "已自动开始新会话重试") {
		t.Fatalf("progress %v", progress)
	}
	saved, err := s.GetRequirement(ctx, req.Id)
	if err != nil {
		t.Fatal(err)
	}
	if saved.SessionId != second.SessionID || saved.SessionTokens != 500 {
		t.Fatalf("session not saved: %+v", saved)
	}
}

func TestCallSessionDoesNotRotateOnOtherError(t *testing.T) {
	ctx, s, req, job := newSessionTest(t)
	req = prepareSession(t, s, req, "old-session", 1000)
	runner := &fakeRunner{run: func(agent.Request) (json.RawMessage, agent.Usage, error) {
		return nil, agent.Usage{Model: "m"}, errors.New("AI 执行失败：500 internal error")
	}}
	p := New(s, runner, Options{ContextLimit: 200000, AITimeout: time.Minute})
	if _, err := p.callSession(ctx, job, "code", req, "FULL", "RESUME", func() agent.Request {
		return agent.Request{}
	}, func(string) {}); err == nil {
		t.Fatal("expected error")
	}
	if len(runner.calls) != 1 || runner.calls[0].SessionID != "old-session" || runner.calls[0].ResumePrompt != "RESUME" {
		t.Fatalf("calls %+v", runner.calls)
	}
	saved, err := s.GetRequirement(ctx, req.Id)
	if err != nil {
		t.Fatal(err)
	}
	if saved.SessionId != "old-session" {
		t.Fatalf("session changed: %+v", saved)
	}
}

func TestCallSessionReportsFreshContextLimit(t *testing.T) {
	ctx, s, req, job := newSessionTest(t)
	runner := &fakeRunner{run: func(agent.Request) (json.RawMessage, agent.Usage, error) {
		return nil, agent.Usage{Model: "m"}, errors.New("AI 执行失败：prompt is too long: 300000 tokens > 262144 maximum")
	}}
	p := New(s, runner, Options{ContextLimit: 200000, AITimeout: time.Minute})
	_, err := p.callSession(ctx, job, "code", req, "FULL", "RESUME", func() agent.Request {
		return agent.Request{}
	}, func(string) {})
	if err == nil || !strings.Contains(err.Error(), "超过模型上下文上限") {
		t.Fatalf("got %v", err)
	}
	if len(runner.calls) != 1 {
		t.Fatalf("calls %d", len(runner.calls))
	}
}

func TestPromptLimits(t *testing.T) {
	msgs := make([]store.Message, 30)
	for i := range msgs {
		msgs[i] = store.Message{Stage: store.StageCode, Role: "user", Content: fmt.Sprintf("消息 %02d", i)}
	}
	kept, omitted := recentMessages(msgs, store.StageCode, maxHistoryMessages, maxHistoryChars)
	if len(kept) != maxHistoryMessages || omitted != 10 || kept[0].Content != "消息 10" || kept[len(kept)-1].Content != "消息 29" {
		t.Fatalf("kept %d, omitted %d, first %q", len(kept), omitted, kept[0].Content)
	}
	c := &coding{req: &store.Requirement{Id: 1, Title: "t"}, repo: &store.Repo{CommitDocs: true},
		prd: &store.Document{Content: strings.Repeat("PRD内容", 10000)}, td: &store.Document{Content: "TD"},
		cases: []store.TestCase{{Code: "TC-1", Title: "用例"}}}
	got := buildCodePrompt(c, nil, nil, msgs, "", "")
	if !strings.Contains(got, "更早的 10 条消息已省略") || strings.Contains(got, "消息 00") {
		t.Fatal("history was not trimmed")
	}
	if !strings.Contains(got, "内容较长，后面已省略") || len([]rune(got)) > maxPromptDocChars+maxHistoryChars+2000 {
		t.Fatalf("long document was not trimmed, length %d", len([]rune(got)))
	}
}

func TestKnowledgeBlockIsTrimmed(t *testing.T) {
	docs := make([]store.KnowledgeDoc, len(Topics))
	for i, topic := range Topics {
		docs[i] = store.KnowledgeDoc{Topic: topic.Key, Content: strings.Repeat("知识内容", 2000)}
	}
	var b strings.Builder
	knowledgeBlock(&b, docs)
	got := b.String()
	if !strings.Contains(got, "没有放入提示词") {
		t.Fatalf("expected omitted note, length %d", len([]rune(got)))
	}
	if n := len([]rune(got)); n > maxKnowledgePrompt+500 {
		t.Fatalf("knowledge block too long: %d", n)
	}
}
