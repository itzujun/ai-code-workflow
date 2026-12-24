package pipeline

import (
	"strings"
	"testing"
)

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
