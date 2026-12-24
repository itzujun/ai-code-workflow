package handler_test

import (
	"context"
	"errors"
	"os/exec"
	"strings"
	"sync"
	"testing"

	"github.com/itzujun/ai-code-workflow/backend/internal/agent"
	"github.com/itzujun/ai-code-workflow/backend/internal/forge"
	"github.com/itzujun/ai-code-workflow/backend/internal/store"
	"github.com/itzujun/ai-code-workflow/backend/internal/types"
)

// fakeForge 模拟 GitHub，PR 的最新提交读取自本地的“远程”仓库 src。
type fakeForge struct {
	src       string
	mu        sync.Mutex
	pr        *forge.PR
	branch    string
	body      string
	created   int
	createErr error
	checks    [][]forge.Check // 每次查询依次返回，最后一个保持不变
	mergedSha string
}

func (f *fakeForge) snapshot() *forge.PR {
	if f.pr == nil {
		return nil
	}
	pr := *f.pr
	if pr.State == "OPEN" {
		out, _ := exec.Command("git", "-C", f.src, "rev-parse", "refs/heads/"+f.branch).Output()
		pr.HeadSha = strings.TrimSpace(string(out))
	}
	return &pr
}

func (f *fakeForge) FindPR(context.Context, string, string, string) (*forge.PR, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.snapshot(), nil
}

func (f *fakeForge) CreatePR(_ context.Context, repo, head, base, _, body string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.createErr; err != nil {
		f.createErr = nil
		return err
	}
	f.created++
	f.branch, f.body = head, body
	f.pr = &forge.PR{Number: 7, URL: "https://" + repo + "/pull/7", State: "OPEN", Base: base, Mergeable: "MERGEABLE"}
	return nil
}

func (f *fakeForge) UpdatePR(_ context.Context, _ string, _ int64, base, body string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.pr.Base, f.body = base, body
	return nil
}

func (f *fakeForge) GetPR(context.Context, string, int64) (*forge.PR, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	pr := f.snapshot()
	if len(f.checks) > 0 {
		pr.Checks = f.checks[0]
		if len(f.checks) > 1 {
			f.checks = f.checks[1:]
		}
	}
	return pr, nil
}

func (f *fakeForge) Merge(_ context.Context, _ string, _ int64, sha, _ string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.pr.State, f.pr.MergeSha, f.mergedSha = "MERGED", "merge-commit", sha
	return nil
}

func (f *fakeForge) set(fn func()) { f.mu.Lock(); defer f.mu.Unlock(); fn() }

func reviewed(t *testing.T, repo store.RepoSettings) (*client, *fakeRunner, types.RequirementDetail) {
	t.Helper()
	repo.TestCmd = "true"
	api, f, _ := startCoding(t, repo, edit("feature.txt", "good"))
	d := api.waitJob("succeeded")
	if d.Requirement.Status != "reviewing" || d.Review == nil || d.Review.CommitSha != d.Requirement.HeadSha {
		t.Fatalf("not reviewed: %+v %+v", d.Requirement, d.Review)
	}
	return api, f, d
}

func commitBody(sha string, accept bool) string {
	return body(map[string]any{"commit_sha": sha, "accept_risk": accept, "target_branch": "main"})
}

const approveURL, mergeURL = "/api/requirements/1/review-approval", "/api/requirements/1/merge"

func TestReviewToMerge(t *testing.T) {
	api, f, d := reviewed(t, store.RepoSettings{})
	sha := d.Requirement.HeadSha
	if out, err := exec.Command("git", "-C", f.forge.src, "branch", "release", "main").CombinedOutput(); err != nil {
		t.Fatal(string(out))
	}
	api.want(409, "POST", mergeURL, commitBody(sha, false))
	api.want(409, "POST", approveURL, commitBody(sha, false)) // 手工用例还没有验证
	api.want(200, "POST", "/api/requirements/1/test-cases/TC-2/runs", `{"result":"passed"}`)
	api.want(409, "POST", approveURL, commitBody("other", false))

	// 创建 PR 失败后重试，不会重复推送或创建
	f.forge.set(func() { f.forge.createErr = errors.New("network down") })
	api.want(200, "POST", approveURL, commitBody(sha, false))
	if d = api.waitJob("failed"); d.Requirement.Status != "reviewing" || !strings.Contains(d.Job.Error, "network down") {
		t.Fatalf("%s %q", d.Requirement.Status, d.Job.Error)
	}
	api.want(200, "POST", "/api/requirements/1/retry", "")
	d = api.waitJob("succeeded")
	if d.Requirement.Status != "merging" || d.Requirement.PrUrl != "https://github.com/a/b/pull/7" || d.Requirement.PrNumber != 7 {
		t.Fatalf("no PR %+v", d.Requirement)
	}
	f.forge.set(func() {
		for _, want := range []string{"待办支持截止日期", "| 测试 | 通过 |", "| TC-2 | 用例 | 手工 | 通过 |", "没有问题"} {
			if !strings.Contains(f.forge.body, want) {
				t.Errorf("PR body misses %q:\n%s", want, f.forge.body)
			}
		}
	})

	// PR 创建后仍可要求修改，重新审核后更新同一个 PR
	f.push(edit("feature.txt", "good v2"))
	api.want(200, "POST", "/api/requirements/1/messages", `{"content":"换个写法"}`)
	d = api.waitJob("succeeded")
	if d.Requirement.Status != "reviewing" || d.Requirement.HeadSha == sha || d.Review.CommitSha != d.Requirement.HeadSha {
		t.Fatalf("change was not reviewed again %+v", d.Requirement)
	}
	f.mu.Lock()
	first, second := f.reviewPrompts[0], f.reviewPrompts[1]
	f.mu.Unlock()
	if !strings.Contains(first, "+good") || !strings.Contains(second, "只复审之后的新改动") || !strings.Contains(second, "-good") {
		t.Fatalf("second review was not incremental:\n%s", second)
	}
	sha = d.Requirement.HeadSha
	api.want(200, "POST", "/api/requirements/1/test-cases/TC-2/runs", `{"result":"skipped","note":"无需验证"}`)
	api.want(200, "POST", approveURL, commitBody(sha, false))
	if d = api.waitJob("succeeded"); d.Requirement.Status != "merging" || f.forge.created != 1 {
		t.Fatalf("PR was not reused: %s, created %d", d.Requirement.Status, f.forge.created)
	}

	// 可以更换目标分支，更新同一个 PR；必须是远程已有的其他分支
	for target, code := range map[string]int{"nope": 400, d.Requirement.WorkBranch: 400, "release": 200} {
		api.want(code, "PUT", "/api/requirements/1/target", body(map[string]any{"target_branch": target}))
	}
	d = api.waitJob("succeeded")
	if d.Requirement.TargetBranch != "release" || d.Requirement.BaseBranch != "main" || f.forge.pr.Base != "release" || f.forge.created != 1 {
		t.Fatalf("target was not changed %+v %+v", d.Requirement, f.forge.pr)
	}
	api.want(409, "POST", mergeURL, commitBody(sha, false)) // 用户看到的仍是 main
	mergeBody := strings.Replace(commitBody(sha, false), `"main"`, `"release"`, 1)

	// CI 失败时不合并；重试时等待 CI 完成后合并
	f.forge.set(func() { f.forge.checks = [][]forge.Check{{{Name: "ci", State: "failed"}}} })
	api.want(200, "POST", mergeURL, mergeBody)
	if d = api.waitJob("failed"); !strings.Contains(d.Job.Error, "CI 没有通过") || f.forge.mergedSha != "" {
		t.Fatalf("%q", d.Job.Error)
	}
	f.forge.set(func() {
		f.forge.checks = [][]forge.Check{{{Name: "ci", State: "pending"}}, {{Name: "ci", State: "passed"}}}
	})
	api.want(200, "POST", "/api/requirements/1/retry", "")
	d = api.waitJob("succeeded")
	if d.Requirement.Status != "done" || d.Requirement.MergeSha != "merge-commit" || f.forge.mergedSha != sha {
		t.Fatalf("not merged %+v", d.Requirement)
	}
	api.want(409, "POST", "/api/requirements/1/messages", `{"content":"x"}`)
	api.want(409, "POST", "/api/requirements/1/cancel", "")
}

func TestRiskMustBeAccepted(t *testing.T) {
	api, f, _ := startCodingReviewed(t, `{"summary":"有问题","findings":[{"severity":"blocker","file":"../../etc/hosts","line":3,"title":"会丢数据","detail":"x"},{"severity":"suggestion","file":"feature.txt","line":1,"title":"y","detail":""}]}`)
	d := api.waitJob("succeeded")
	// 交给 AI 处理后没有改动代码，不再循环，由人决定
	if msg := d.Messages[len(d.Messages)-2]; f.count() != 4 || d.Review.AutoFixes != 1 || msg.Author != "AI 复审" ||
		!strings.Contains(msg.Content, "1. 会丢数据\nx") || strings.Contains(msg.Content, "2. ") {
		t.Fatalf("AI calls %d, auto fixes %d, message %+v", f.count(), d.Review.AutoFixes, msg)
	}
	if fs := d.Review.Findings; len(fs) != 2 || fs[0].File != "" || fs[0].Line != 0 || fs[1].File != "feature.txt" {
		t.Fatalf("findings %+v", fs)
	}
	api.want(200, "POST", "/api/requirements/1/test-cases/TC-2/runs", `{"result":"passed"}`)
	api.want(409, "POST", approveURL, commitBody(d.Requirement.HeadSha, false))
	api.want(200, "POST", approveURL, commitBody(d.Requirement.HeadSha, true))
	if d = api.waitJob("succeeded"); d.Requirement.Status != "merging" || !strings.Contains(f.forge.body, "**严重**：会丢数据") {
		t.Fatalf("%s %s", d.Requirement.Status, f.forge.body)
	}
}

// startCodingReviewed 预设复审结果。
func startCodingReviewed(t *testing.T, review string) (*client, *fakeRunner, *store.Store) {
	t.Helper()
	return startCoding(t, store.RepoSettings{TestCmd: "true"}, edit("feature.txt", "good"), edit("feature.txt", "good"), reviewResult(review))
}

func TestReviewBlockersAreFixedAutomatically(t *testing.T) {
	const blocker = reviewResult(`{"summary":"有问题","findings":[{"severity":"blocker","file":"feature.txt","line":1,"title":"会丢数据","detail":"x"}]}`)
	// 修改后问题解决，等待人工评审
	api, f, _ := startCoding(t, store.RepoSettings{TestCmd: "true"}, edit("feature.txt", "v1"), edit("feature.txt", "v2"), blocker)
	d := api.waitJob("succeeded")
	if d.Requirement.Status != "reviewing" || d.Review.AutoFixes != 1 || len(d.Review.Findings) != 0 ||
		d.Review.CommitSha != d.Requirement.HeadSha || !strings.Contains(f.last().Prompt, "会丢数据（feature.txt:1）") {
		t.Fatalf("blocker was not fixed: %+v %+v", d.Requirement, d.Review)
	}

	// 人工提出意见后重新计算轮数，达到上限后停止
	f.push(edit("feature.txt", "v3"), edit("feature.txt", "v4"), edit("feature.txt", "v5"), blocker, blocker, blocker)
	calls := f.count()
	api.want(200, "POST", "/api/requirements/1/messages", `{"content":"换个写法"}`)
	d = api.waitJob("succeeded")
	if d.Requirement.Status != "reviewing" || d.Review.AutoFixes != store.MaxReviewFixes || len(d.Review.Findings) != 1 || f.count() != calls+3 {
		t.Fatalf("limit was not applied: %+v, AI calls %d", d.Review, f.count()-calls)
	}
}

func TestForeignRemoteBranchIsNotOverwritten(t *testing.T) {
	api, f, d := reviewed(t, store.RepoSettings{})
	if out, err := exec.Command("git", "-C", f.forge.src, "branch", d.Requirement.WorkBranch).CombinedOutput(); err != nil {
		t.Fatal(string(out))
	}
	api.want(200, "POST", "/api/requirements/1/test-cases/TC-2/runs", `{"result":"passed"}`)
	api.want(200, "POST", approveURL, commitBody(d.Requirement.HeadSha, false))
	if d = api.waitJob("failed"); !strings.Contains(d.Job.Error, "上有其他提交") || f.forge.created != 0 {
		t.Fatalf("%q", d.Job.Error)
	}
}

func TestPushCodeForLocalReview(t *testing.T) {
	const pushURL = "/api/requirements/1/push"
	remote := func(f *fakeRunner, branch, file string) string {
		out, _ := exec.Command("git", "-C", f.forge.src, "show", branch+":"+file).Output()
		return string(out)
	}
	// 编码中断：提交并推送未完成的改动，继续时接着写，而不是只检查
	api, f, _ := startCoding(t, store.RepoSettings{TestCmd: "true"}, func(ctx context.Context, req agent.Request) string {
		edit("feature.txt", "half")(req.Dir)
		req.OnUsage(agent.Usage{Model: "fake", CacheRead: 6_000_000})
		<-ctx.Done()
		return ""
	}, edit("feature.txt", "good"))
	d := api.waitJob("failed")
	if d.Uncommitted != 2 || d.HasCode {
		t.Fatalf("uncommitted %d, has code %v", d.Uncommitted, d.HasCode)
	}
	api.want(200, "POST", pushURL, "")
	branch := d.Requirement.WorkBranch
	d = api.detail()
	if d.Uncommitted != 0 || !d.HasCode || d.Requirement.PushedSha != d.Requirement.HeadSha || remote(f, branch, "feature.txt") != "half" {
		t.Fatalf("not pushed: %+v", d.Requirement)
	}
	api.want(200, "POST", "/api/requirements/1/retry", "")
	d = api.waitJob("succeeded")
	if !strings.Contains(f.last().Prompt, "不要重写已完成的代码") || d.Requirement.Status != "reviewing" || d.Requirement.PushedSha == d.Requirement.HeadSha {
		t.Fatalf("coding was not continued: %+v", d.Requirement)
	}
	api.want(200, "POST", pushURL, "")
	api.want(200, "POST", pushURL, "") // 重复推送没有影响
	if remote(f, branch, "feature.txt") != "good" {
		t.Fatal("new version was not pushed")
	}

	// 远程有其他人的提交时不覆盖
	f.push(edit("feature.txt", "good v2"))
	api.want(200, "POST", "/api/requirements/1/messages", `{"content":"换个写法"}`)
	api.waitJob("succeeded")
	if out, err := exec.Command("git", "-C", f.forge.src, "branch", "-f", branch, "main").CombinedOutput(); err != nil {
		t.Fatal(string(out))
	}
	api.want(409, "POST", pushURL, "")
	if remote(f, branch, "feature.txt") != "" {
		t.Fatal("remote branch was overwritten")
	}
}

func TestPushWithoutCode(t *testing.T) {
	api, _, _ := startCoding(t, store.RepoSettings{TestCmd: "echo broken; exit 1"})
	api.waitJob("failed")
	api.want(409, "POST", "/api/requirements/1/push", "")
}
