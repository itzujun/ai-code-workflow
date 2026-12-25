package handler_test

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/itzujun/ai-code-workflow/backend/internal/agent"
	"github.com/itzujun/ai-code-workflow/backend/internal/store"
	"github.com/itzujun/ai-code-workflow/backend/internal/types"
)

// startCoding 把需求推进到确认 TD。检查命令：feature.txt 的内容为 good 时测试通过。
func startCoding(t *testing.T, repo store.RepoSettings, coder ...any) (*client, *fakeRunner, *store.Store) {
	t.Helper()
	repo.Kind = "backend"
	return startCodingWith(t, repo, []string{"AC-1", "AC-2"}, coder...)
}

// startCodingWith 为每个 acs 生成一个用例，最后一个是手工用例。
func startCodingWith(t *testing.T, repo store.RepoSettings, acs []string, coder ...any) (*client, *fakeRunner, *store.Store) {
	t.Helper()
	api, f, s := setupRequirement(t)
	if _, err := s.UpdateRepo(t.Context(), 1, repo); err != nil {
		t.Fatal(err)
	}
	f.push(result(prdDoc, nil))
	api.want(200, "POST", "/api/requirements", newReq)
	d := api.waitJob("succeeded")
	td := result(tdDoc, nil, acs...)
	i := strings.LastIndex(td, `"kind":"auto"`) // TC-2 改为手工用例
	f.push(td[:i] + `"kind":"manual"` + td[i+len(`"kind":"auto"`):])
	api.want(200, "POST", "/api/requirements/1/approvals", body(map[string]any{"document_id": d.Documents[0].Id}))
	d = api.waitJob("succeeded")
	f.push(coder...)
	api.want(200, "POST", "/api/requirements/1/approvals", body(map[string]any{"document_id": d.Documents[0].Id}))
	return api, f, s
}

const testCmd = `[ ! -f feature.txt ] || grep -q good feature.txt || { echo "want good"; exit 1; }; echo junk > junk.txt`

func edit(path, content string) func(string) string {
	return func(dir string) string {
		full := filepath.Join(dir, path)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			panic(err)
		}
		for p, c := range map[string]string{full: content, filepath.Join(dir, "main_test.go"): "func TestFeature() {}\n"} {
			if err := os.WriteFile(p, []byte(c), 0o600); err != nil {
				panic(err)
			}
		}
		return `{"summary":"改好了","tests":[{"code":"TC-1","file":"main_test.go","name":"TestFeature"}]}`
	}
}

func TestCodingFixesFailureThenManualCase(t *testing.T) {
	api, f, _ := startCoding(t, store.RepoSettings{TestCmd: testCmd, FormatCmd: "echo tidy >> formatted.txt", CommitDocs: true},
		edit("feature.txt", "bad"), edit("feature.txt", "good"))
	d := api.waitJob("succeeded")
	if d.Requirement.Status != "reviewing" || d.Requirement.HeadSha == "" {
		t.Fatalf("unexpected requirement %+v", d.Requirement)
	}
	if !strings.Contains(f.last().Prompt, "want good") || !f.last().Write {
		t.Fatal("AI did not receive the failure output")
	}
	if n := len(d.CheckRuns); n != 5 || !d.CheckRuns[n-1].IsBaseline || d.CheckRuns[2].Passed || !d.CheckRuns[0].Passed {
		t.Fatalf("unexpected check runs %+v", d.CheckRuns)
	}
	var steps []string
	for _, e := range d.Timeline {
		steps = append(steps, e.Status)
	}
	if got := strings.Join(steps, " "); got != "clarifying planning coding checking coding checking reviewing" {
		t.Fatalf("timeline %s", got)
	}
	if len(d.Events) == 0 || d.TestCases[0].Result != "passed" || d.TestCases[1].Result != "" {
		t.Fatalf("unexpected cases %+v", d.TestCases)
	}

	var stages []string
	for _, u := range d.Usage {
		if u.Calls != 1 || u.InputTokens != 100 || u.CacheReadTokens != 1000 || u.OutputTokens != 10 || u.Partial {
			t.Fatalf("usage %+v", u)
		}
		stages = append(stages, u.Stage)
	}
	if got := strings.Join(stages, " "); got != "prd td code fix review" {
		t.Fatalf("usage stages %s", got)
	}

	// 以前的执行日志仍然可以查看，但不能通过其他需求读取
	var runs types.JobRunsResp
	api.call("GET", "/api/requirements/1/jobs", "", &runs)
	if len(runs.Items) != 4 || runs.Items[3].Type != "generate_prd" || runs.Items[3].EventCount == 0 || runs.Items[3].FinishedAt == "" {
		t.Fatalf("job runs %+v", runs.Items)
	}
	var old, other types.JobEventsResp
	api.call("GET", fmt.Sprintf("/api/requirements/1/jobs/%d/events", runs.Items[3].Id), "", &old)
	api.call("GET", fmt.Sprintf("/api/requirements/2/jobs/%d/events", runs.Items[3].Id), "", &other)
	if int64(len(old.Items)) != runs.Items[3].EventCount || len(other.Items) != 0 {
		t.Fatalf("events %d, other %d", len(old.Items), len(other.Items))
	}

	var diff types.DiffResp
	api.call("GET", "/api/requirements/1/diff", "", &diff)
	var paths []string
	for _, x := range diff.Files {
		paths = append(paths, x.Path)
	}
	want := "docs/requirements/req-1/PRD.md docs/requirements/req-1/TD.md docs/requirements/req-1/TEST_CASES.md feature.txt formatted.txt main_test.go"
	if got := strings.Join(paths, " "); got != want { // 检查命令产生的 junk.txt 不应提交
		t.Fatalf("diff files %s", got)
	}
	if !strings.Contains(diff.Patch, "+good") {
		t.Fatalf("patch %s", diff.Patch)
	}

	api.want(404, "POST", "/api/requirements/1/test-cases/TC-1/runs", `{"result":"passed"}`) // 自动用例不能手工标记
	api.want(400, "POST", "/api/requirements/1/test-cases/TC-2/runs", `{"result":"failed"}`)
	api.want(200, "POST", "/api/requirements/1/test-cases/TC-2/runs", `{"result":"passed"}`)
	if d = api.detail(); d.TestCases[1].Result != "passed" {
		t.Fatalf("manual result not saved %+v", d.TestCases[1])
	}

	// 提出修改意见后，代码变化，手工结果过期
	f.push(edit("feature.txt", "good v2"))
	api.want(200, "POST", "/api/requirements/1/messages", `{"content":"换个写法"}`)
	d = api.waitJob("succeeded")
	if !strings.Contains(f.last().Prompt, "换个写法") || d.TestCases[0].Result != "passed" || d.TestCases[1].Result != "" {
		t.Fatalf("unexpected cases after change %+v", d.TestCases)
	}
}

func TestBaselineFailureStopsBeforeAI(t *testing.T) {
	api, f, _ := startCoding(t, store.RepoSettings{TestCmd: "echo broken; exit 1"})
	d := api.waitJob("failed")
	if !strings.Contains(d.Job.Error, "本身没有通过检查") || !strings.Contains(d.Job.Error, "broken") || f.count() != 2 {
		t.Fatalf("error %q, AI calls %d", d.Job.Error, f.count())
	}
}

func TestFixLimitAndRetryWithoutAI(t *testing.T) {
	flag := filepath.Join(t.TempDir(), "ok")
	bad := edit("feature.txt", "bad")
	api, f, _ := startCoding(t, store.RepoSettings{TestCmd: `[ ! -f feature.txt ] || [ -f ` + flag + ` ] || { echo missing; exit 1; }`}, bad, edit("feature.txt", "b1"), edit("feature.txt", "b2"), edit("feature.txt", "b3"))
	d := api.waitJob("failed")
	if !strings.Contains(d.Job.Error, "3 轮") || d.Requirement.Status != "coding" {
		t.Fatalf("%q %s", d.Job.Error, d.Requirement.Status)
	}
	if got := strings.Join(d.Job.Phases, " "); got != "prepare precheck write commit check write commit check write commit check write commit check" || d.Job.Round != 3 || d.Job.StartedAt == "" {
		t.Fatalf("job progress %+v", d.Job)
	}
	calls := f.count()
	// 环境问题解决后，重试只重新检查，不再调用 AI
	if err := os.WriteFile(flag, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	api.want(200, "POST", "/api/requirements/1/retry", "")
	if d = api.waitJob("succeeded"); d.Requirement.Status != "reviewing" || f.count() != calls {
		t.Fatalf("status %s, AI calls %d", d.Requirement.Status, f.count()-calls)
	}
}

func TestRiskPathStillAutoFixes(t *testing.T) {
	api, f, _ := startCoding(t, store.RepoSettings{TestCmd: testCmd, RiskRules: []string{"migration"}},
		func(dir string) string { edit("feature.txt", "bad")(dir); return edit("db/Migrations/1.sql", "x")(dir) },
		edit("feature.txt", "good"))
	d := api.waitJob("succeeded")
	if d.Requirement.RiskLevel != "L3" || !strings.Contains(d.Requirement.RiskReason, "db/Migrations/1.sql") {
		t.Fatalf("risk not raised %+v", d.Requirement)
	}
	if d.Requirement.Status != "reviewing" || f.count() != 4 {
		t.Fatalf("%s, AI calls %d", d.Requirement.Status, f.count())
	}
}

func TestMissingTestIsReported(t *testing.T) {
	noTest := func(dir string) string {
		edit("feature.txt", "good")(dir)
		return `{"summary":"x","tests":[{"code":"TC-1","file":"../../etc/hosts","name":"localhost"}]}`
	}
	api, f, _ := startCoding(t, store.RepoSettings{TestCmd: "true"}, noTest, edit("feature.txt", "good"))
	d := api.waitJob("succeeded")
	if !strings.Contains(f.last().Prompt, "TC-1") || !strings.Contains(f.last().Prompt, "对应的测试不存在") || d.TestCases[0].TestRef != "main_test.go::TestFeature" {
		t.Fatalf("missing test was accepted: %+v", d.TestCases[0])
	}
}

func TestMisspelledCommandIsExplained(t *testing.T) {
	api, f, _ := startCoding(t, store.RepoSettings{TestCmd: "mkae test"})
	if d := api.waitJob("failed"); !strings.Contains(d.Job.Error, "找不到其中的命令") || f.count() != 2 {
		t.Fatalf("error %q, AI calls %d", d.Job.Error, f.count())
	}
}

func TestRetryFormatsBeforeCallingAI(t *testing.T) {
	cfg := store.RepoSettings{Kind: "backend", TestCmd: `[ ! -f feature.txt ] || grep -q good feature.txt || { echo want good; exit 1; }`, RiskRules: []string{"feature"}}
	bad := edit("feature.txt", "bad")
	api, f, s := startCoding(t, cfg, bad, bad, bad, bad)
	if d := api.waitJob("failed"); d.Estimate != nil {
		t.Fatalf("estimate for a finished job %+v", d.Estimate)
	}
	calls := f.count()
	cfg.FormatCmd = "sed -i.bak s/bad/good/ feature.txt && rm feature.txt.bak"
	if _, err := s.UpdateRepo(t.Context(), 1, cfg); err != nil {
		t.Fatal(err)
	}
	// 上次中断时留下的改动也要提交
	if err := os.WriteFile(filepath.Join(f.last().Dir, "interrupted.txt"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	api.want(200, "POST", "/api/requirements/1/retry", "")
	if d := api.waitJob("succeeded"); d.Requirement.Status != "reviewing" || f.count() != calls {
		t.Fatalf("status %s, AI calls %d", d.Requirement.Status, f.count()-calls)
	}
	var diff types.DiffResp
	if api.call("GET", "/api/requirements/1/diff", "", &diff); !strings.Contains(diff.Patch, "interrupted.txt") {
		t.Fatal("interrupted changes were lost")
	}

	// 没有通过检查的执行计入参考，没有调用 AI 的重试不计入
	api.want(200, "POST", "/api/requirements/1/messages", `{"content":"换个写法"}`)
	if e := api.waitJob("running").Estimate; e == nil || e.Samples != 1 || e.MaxMs <= 0 || e.LimitMs <= 0 {
		t.Fatalf("estimate %+v", e)
	}
}

func TestAIRunsChecksBeforeFinishing(t *testing.T) {
	var results []string
	api, f, _ := startCoding(t, store.RepoSettings{TestCmd: testCmd, FormatCmd: "[ ! -f feature.txt ] || echo tidy > formatted.txt"},
		func(ctx context.Context, req agent.Request) string {
			edit("feature.txt", "bad")(req.Dir)
			results = append(results, req.Check(ctx))
			out := edit("feature.txt", "good")(req.Dir)
			results = append(results, req.Check(ctx))
			if _, err := os.Stat(filepath.Join(req.Dir, "junk.txt")); err == nil {
				results = append(results, "检查产生的文件没有清除")
			}
			return out
		})
	d := api.waitJob("succeeded")
	if len(results) != 2 || !strings.Contains(results[0], "want good") || results[1] != "全部检查通过。" {
		t.Fatalf("check results %q", results)
	}
	if f.count() != 3 || len(d.CheckRuns) != 3 { // 不需要再开始一轮修复；自检不计入检查记录
		t.Fatalf("AI calls %d, check runs %+v", f.count(), d.CheckRuns)
	}
	var diff types.DiffResp
	if api.call("GET", "/api/requirements/1/diff", "", &diff); !strings.Contains(diff.Patch, "+good") || strings.Contains(diff.Patch, "junk.txt") {
		t.Fatalf("patch %s", diff.Patch)
	}
}

func TestTokenLimitPausesAndKeepsChanges(t *testing.T) {
	api, f, _ := startCoding(t, store.RepoSettings{TestCmd: testCmd}, func(ctx context.Context, req agent.Request) string {
		edit("feature.txt", "half")(req.Dir)
		req.OnUsage(agent.Usage{Model: "fake", Input: 1_100_000, CacheRead: 6_000_000})
		<-ctx.Done()
		return ""
	}, edit("feature.txt", "good"))
	d := api.waitJob("failed")
	if !strings.Contains(d.Job.Error, "达到上限 100 万") || !strings.Contains(d.Job.Error, "不含缓存命中") {
		t.Fatalf("error %q", d.Job.Error)
	}
	api.want(200, "POST", "/api/requirements/1/retry", "")
	if d = api.waitJob("succeeded"); d.Requirement.Status != "reviewing" {
		t.Fatalf("status %s", d.Requirement.Status)
	}
	if p := f.last().Prompt; !strings.Contains(p, "不要重写已完成的代码") || !strings.Contains(p, "feature.txt") {
		t.Fatal("AI was not told about the interrupted changes")
	}
}

func TestUnexplainedFailureIsNotSentToAI(t *testing.T) {
	api, f, _ := startCoding(t, store.RepoSettings{TestCmd: "true", LintCmd: `test -z "$(ls feature.txt 2>/dev/null)"`}, edit("feature.txt", "x"))
	if d := api.waitJob("failed"); !strings.Contains(d.Job.Error, "没有说明原因") || f.count() != 3 {
		t.Fatalf("error %q, AI calls %d", d.Job.Error, f.count())
	}
}

func TestLargeRequirementIsWrittenInSteps(t *testing.T) {
	refs := func(from, to int) string {
		var tests []string
		for i := from; i <= to; i++ {
			tests = append(tests, fmt.Sprintf(`{"code":"TC-%d","file":"main_test.go","name":"TestFeature"}`, i))
		}
		return `{"summary":"完成","tests":[` + strings.Join(tests, ",") + `]}`
	}
	var prompts, sessions []string
	step := func(file, out string, block bool) func(context.Context, agent.Request) string {
		return func(ctx context.Context, req agent.Request) string {
			prompts, sessions = append(prompts, req.Prompt+req.ResumePrompt), append(sessions, req.SessionID)
			edit(file, "good")(req.Dir)
			if block {
				<-ctx.Done()
			}
			return out
		}
	}
	acs := []string{"AC-1", "AC-2", "AC-1", "AC-1", "AC-1", "AC-1", "AC-1", "AC-1", "AC-2"}
	api, f, _ := startCodingWith(t, store.RepoSettings{Kind: "fullstack", TestCmd: "true"}, acs,
		step("backend/a.go", refs(1, 5), false), step("frontend/a.ts", "", true))
	waitCalls := func(n int) {
		t.Helper()
		for i := 0; f.count() < n; i++ {
			if i > 500 {
				t.Fatalf("AI was called %d times", f.count())
			}
			time.Sleep(10 * time.Millisecond)
		}
	}
	waitCalls(4)
	// 第 2 步执行中暂停，已写的内容保留
	api.want(200, "POST", "/api/requirements/1/pause", "")
	d := api.waitJob("failed")
	if !d.Job.Paused || d.Requirement.Status != "coding" || !d.HasCode || d.Uncommitted == 0 {
		t.Fatalf("not paused: %+v, uncommitted %d", d.Job, d.Uncommitted)
	}
	api.want(409, "POST", "/api/requirements/1/pause", "")

	// 补充说明后，接着原来的会话完成第 2 步
	f.push(step("frontend/a.ts", refs(6, 8), false))
	api.want(200, "POST", "/api/requirements/1/messages", `{"content":"按钮放右边"}`)
	d = api.waitJob("succeeded")
	if d.Requirement.Status != "reviewing" || len(prompts) != 3 {
		t.Fatalf("status %s, prompts %d", d.Requirement.Status, len(prompts))
	}
	if !strings.Contains(prompts[0], "只实现后端") || !strings.Contains(prompts[1], "backend/a.go") || !strings.Contains(prompts[1], "本步实现前端") {
		t.Fatal("steps are not described")
	}
	// 第 2 步使用新的会话，并带上第 1 步的摘要；之后的继续和修改沿用第 2 步的会话
	if sessions[0] == "" || sessions[1] == "" || sessions[1] == sessions[0] || sessions[2] != sessions[1] {
		t.Fatalf("unexpected sessions: %v", sessions)
	}
	if !strings.Contains(prompts[1], "之前会话的进展摘要") || !strings.Contains(prompts[1], "完成") {
		t.Fatalf("previous summary was not passed to the new step: %s", prompts[1])
	}
	if !strings.Contains(prompts[2], "按钮放右边") || !strings.Contains(prompts[2], "请保留已完成的内容") || !strings.Contains(prompts[2], "尚未提交的文件") {
		t.Fatalf("interrupted step was not resumed: %s", prompts[2])
	}

	// 写完后的修改继续使用同一个会话，不再分步
	f.push(step("frontend/a.ts", refs(1, 0), false))
	api.want(200, "POST", "/api/requirements/1/messages", `{"content":"再改一下"}`)
	api.waitJob("succeeded")
	if len(prompts) != 4 || sessions[3] != sessions[2] || strings.Contains(prompts[3], "本步范围") {
		t.Fatalf("follow-up change did not reuse the session or described steps: %s", prompts[3])
	}
}

func TestRepoCasesShowEachRun(t *testing.T) {
	const cmd = `[ ! -f feature.txt ] || grep -q good feature.txt || { echo "--- FAIL: TestFeature (0.00s)"; exit 1; }`
	api, _, _ := startCoding(t, store.RepoSettings{TestCmd: cmd}, edit("feature.txt", "bad"), edit("feature.txt", "good"))
	api.waitJob("succeeded")
	api.want(200, "POST", "/api/requirements/1/test-cases/TC-2/runs", `{"result":"skipped","note":"无需验证"}`)
	var got, other types.RepoCasesResp
	api.call("GET", "/api/repos/1/test-cases", "", &got)
	api.call("GET", "/api/repos/2/test-cases", "", &other)
	if len(got.Items) != 2 || len(other.Items) != 0 {
		t.Fatalf("items %+v, other %+v", got.Items, other.Items)
	}
	auto, manual := got.Items[0], got.Items[1]
	if auto.RequirementId != 1 || auto.Case.Result != "passed" || len(auto.Runs) != 2 || auto.Runs[0].Result != "passed" ||
		auto.Runs[1].Result != "failed" || auto.Runs[1].CommitSha == auto.Runs[0].CommitSha || auto.Runs[0].Author != "" {
		t.Fatalf("auto case %+v", auto)
	}
	if manual.Case.Result != "skipped" || len(manual.Runs) != 1 || manual.Runs[0].Author == "" || manual.Runs[0].Note != "无需验证" {
		t.Fatalf("manual case %+v", manual)
	}
}
