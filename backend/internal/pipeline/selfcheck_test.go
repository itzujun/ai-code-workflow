package pipeline

import (
	"strings"
	"testing"

	"github.com/itzujun/ai-code-workflow/backend/internal/checks"
)

func TestConfigProblem(t *testing.T) {
	for name, tc := range map[string]struct{ command, output, want string }{
		"gofmt without names": {"make lint", "cd backend && test -z \"$(gofmt -l .)\" && go vet ./...\nmake: *** [lint] Error 1\n\nexit status 2", "gofmt -w"},
		"silent":              {"test -f x", "exit status 1", "没有说明原因"},
		"syntax":              {"a) && b", "sh: -c: line 0: syntax error near unexpected token `)'\nsh: -c: line 0: `a) && b'\n\nexit status 2", "语法错误"},
		"compile error":       {"make lint", "cd backend && go vet ./...\nstore.go:3:1: undefined: x\nmake: *** [lint] Error 1", ""},
		"code syntax error":   {"go build", "a.go:1:1: syntax error: unexpected x\nexit status 1", ""},
		"make no rule":        {"make build", "make: *** No rule to make target `build'.  Stop.\n\nexit status 2", "Makefile"},
		"make no makefile":    {"make build", "make: *** No targets specified and no makefile found.  Stop.\n\nexit status 2", "Makefile"},
		"make status only":    {"make build", "cd frontend && pnpm build\nmake: *** [build] Error 2\n\nexit status 2", "没有说明原因"},
	} {
		err := configProblem("lint", tc.command, checks.Result{Output: tc.output})
		if (err == nil) != (tc.want == "") || err != nil && !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: got %v", name, err)
		}
	}
}

func TestTrimOutput(t *testing.T) {
	got := trimOutput("开头" + strings.Repeat("x", 50000) + "结尾")
	if len([]rune(got)) > 2100 || !strings.HasPrefix(got, "开头") || !strings.HasSuffix(got, "结尾") {
		t.Fatalf("length %d", len([]rune(got)))
	}
}

func TestSummarizeOutput(t *testing.T) {
	body := strings.Builder{}
	for range 100 {
		body.WriteString("all tests passed line\n")
	}
	body.WriteString("--- FAIL: TestFeature (0.00s)\n    main_test.go:12: want good\n")
	got := summarizeOutput(body.String())
	if !strings.Contains(got, "TestFeature") || !strings.Contains(got, "main_test.go:12") || strings.Contains(got, "all tests passed line") {
		t.Fatalf("unexpected summary: %s", got)
	}
	if !strings.Contains(got, "已省略") {
		t.Fatalf("missing omitted note: %s", got)
	}
	if got := summarizeOutput("something went wrong\nno marker here"); !strings.Contains(got, "something went wrong") {
		t.Fatalf("fallback lost output: %s", got)
	}
}
