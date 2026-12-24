package pipeline

import (
	"strings"
	"testing"

	"github.com/itzujun/ai-code-workflow/backend/internal/gitops"
	"github.com/itzujun/ai-code-workflow/backend/internal/store"
)

func TestFailedCases(t *testing.T) {
	ref := func(code, name string) store.TestCase {
		return store.TestCase{Code: code, Kind: "auto", TestRef: "a::" + name}
	}
	cases := []store.TestCase{ref("TC-1", "TestTC1"), ref("TC-2", "TestTC10"), ref("TC-3", "TC-3 筛选"), ref("TC-4", "TestOK"), ref("TC-5", "")}
	out := "--- FAIL: TestTC10 (0.03s)\n    a_test.go:5: TestTC1 bad\n FAIL  src/App.test.tsx > TC-3 筛选\n--- PASS: TestOK (0.01s)"
	if got := strings.Join(failedCases(cases, out), " "); got != "TC-2 TC-3" {
		t.Fatal(got)
	}
}

func TestReviewFixPromptIsBrief(t *testing.T) {
	c := &coding{req: &store.Requirement{Id: 1, CodeDone: true}, repo: &store.Repo{CommitDocs: true},
		prd: &store.Document{Content: "PRD全文"}, td: &store.Document{Content: "TD全文"}, cases: []store.TestCase{{Code: "TC-9", Title: "用例全文"}}}
	msgs := []store.Message{{Stage: "code", Role: "user", Content: "旧对话"}, {Stage: "code", Role: "user", Content: "会丢数据", Auto: true}}
	files := []gitops.FileStat{{Path: "a.go"}}
	got := buildCodePrompt(c, files, nil, msgs, "", "")
	if !strings.Contains(got, "会丢数据") || !strings.Contains(got, "docs/requirements/req-1") {
		t.Fatal(got)
	}
	for _, bad := range []string{"PRD全文", "TD全文", "用例全文", "旧对话"} {
		if strings.Contains(got, bad) {
			t.Errorf("unexpected %q", bad)
		}
	}
	msgs[1].Auto = false // 用户的意见需要完整内容
	if got = buildCodePrompt(c, files, nil, msgs, "", ""); !strings.Contains(got, "PRD全文") || !strings.Contains(got, "旧对话") {
		t.Fatal(got)
	}
}

func TestTrimPatch(t *testing.T) {
	file := func(name, body string) string {
		return "diff --git a/" + name + " b/" + name + "\n--- a/" + name + "\n+++ b/" + name + "\n@@ -1 +1 @@\n" + body + "\n"
	}
	got := trimPatch(file("docs/requirements/req-1/PRD.md", "+doc") + file("go.sum", "+sum") + file("web/pnpm-lock.yaml", "+lock") +
		file("block.go", "+code") + file("a_test.go", "-func TestOld() {}\n+func TestNew() {}") + file("src/App.test.tsx", "+it('x')"))
	for _, want := range []string{"+code", "a_test.go（新增 1 行）", "-func TestOld() {}", "src/App.test.tsx（新增 1 行）"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q", want)
		}
	}
	for _, bad := range []string{"+doc", "+sum", "+lock", "TestNew", "it('x')", "--- a/a_test.go"} {
		if strings.Contains(got, bad) {
			t.Errorf("unexpected %q", bad)
		}
	}
}
