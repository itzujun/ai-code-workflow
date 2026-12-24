package checks

import (
	"context"
	"errors"
	"github.com/itzujun/ai-code-workflow/backend/internal/proc"
	"strings"
	"testing"
	"time"
)

func TestRun(t *testing.T) {
	t.Setenv("DEEPSEEK_API_KEY", "leak")
	ctx, dir := context.Background(), t.TempDir()
	run := func(cmd string, d time.Duration) Result {
		t.Helper()
		r, err := Run(ctx, proc.Tracker{}, dir, cmd, d)
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	if r := run(`echo "ok$DEEPSEEK_API_KEY"`, time.Minute); !r.Passed || r.Output != "ok" {
		t.Fatalf("%+v", r)
	}
	if r := run("echo out; echo err >&2; exit 3", time.Minute); r.Passed || !strings.Contains(r.Output, "err") || !strings.Contains(r.Output, "3") {
		t.Fatalf("%+v", r)
	}
	if r := run("yes line | head -c 200000; echo; echo end; exit 1", time.Minute); len(r.Output) > maxOutput+200 || !strings.Contains(r.Output, "end") {
		t.Fatalf("output length %d", len(r.Output))
	}
	if r := run("mkae test", time.Minute); r.Passed || !r.NotFound {
		t.Fatalf("%+v", r)
	}
	start := time.Now()
	if r := run("sleep 30 & sleep 30", 200*time.Millisecond); r.Passed || !strings.Contains(r.Output, "已终止") || time.Since(start) > 5*time.Second {
		t.Fatalf("%+v", r)
	}
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := Run(cancelled, proc.Tracker{}, dir, "true", time.Minute); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}
