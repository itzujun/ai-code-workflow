// Package checks 执行仓库配置的检查命令。
package checks

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"

	"github.com/itzujun/ai-code-workflow/backend/internal/gitops"
	"github.com/itzujun/ai-code-workflow/backend/internal/proc"
)

// 只保留输出末尾：错误原因通常在最后，也避免占用过多内存。
const maxOutput = 32 << 10

type Result struct {
	Passed   bool
	NotFound bool // 命令不存在，通常是拼写错误或没有安装
	Output   string
	Duration time.Duration
}

// Run 在 dir 中通过 shell 执行 command。只有 ctx 被取消时返回错误，命令失败或超时体现在 Result 中。
func Run(ctx context.Context, tracker proc.Tracker, dir, command string, timeout time.Duration) (Result, error) {
	runCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	cmd := exec.CommandContext(runCtx, "sh", "-c", command)
	cmd.Dir = dir
	cmd.Env = env()
	proc.KillGroupOnCancel(cmd)
	out := &tail{}
	cmd.Stdout, cmd.Stderr = out, out
	start := time.Now()
	err := cmd.Start()
	if err == nil {
		untrack := tracker.Add(cmd)
		err = cmd.Wait()
		untrack()
	}
	if ctx.Err() != nil {
		return Result{}, ctx.Err()
	}
	text := gitops.Redact(out.String())
	switch {
	case runCtx.Err() != nil:
		text += fmt.Sprintf("\n命令执行超过 %s，已终止", timeout)
		err = runCtx.Err()
	case errors.Is(err, exec.ErrWaitDelay):
		err = nil // 命令本身已成功，只是遗留的后台进程占用了输出
	case err != nil:
		text += "\n" + err.Error()
	}
	var exit *exec.ExitError
	notFound := errors.As(err, &exit) && exit.ExitCode() == 127
	return Result{Passed: err == nil, NotFound: notFound, Output: strings.TrimSpace(text), Duration: time.Since(start)}, nil
}

// env 只传递构建需要的变量，不传递 API Key 和数据库连接等信息。
func env() []string {
	var out []string
	for _, kv := range os.Environ() {
		k, _, _ := strings.Cut(kv, "=")
		switch k {
		case "HOME", "PATH", "TMPDIR", "USER", "LOGNAME", "SHELL", "LANG", "LC_ALL",
			"HTTP_PROXY", "HTTPS_PROXY", "NO_PROXY", "http_proxy", "https_proxy", "no_proxy",
			"GOPATH", "GOPROXY", "GOPRIVATE", "GONOSUMDB", "GOFLAGS", "GOMODCACHE", "GOCACHE", "GOTOOLCHAIN",
			"NVM_DIR", "PNPM_HOME", "JAVA_HOME":
			out = append(out, kv)
		}
	}
	return append(out, "CI=true", "NO_COLOR=1")
}

type tail struct {
	mu        sync.Mutex
	buf       []byte
	truncated bool
}

func (t *tail) Write(p []byte) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.buf = append(t.buf, p...)
	if len(t.buf) > 2*maxOutput {
		t.buf = append([]byte(nil), t.buf[len(t.buf)-maxOutput:]...)
		t.truncated = true
	}
	return len(p), nil
}

func (t *tail) String() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	b, cut := t.buf, t.truncated
	if len(b) > maxOutput {
		b, cut = b[len(b)-maxOutput:], true
	}
	s := strings.ReplaceAll(strings.ToValidUTF8(string(b), ""), "\x00", "")
	if cut {
		s = "（前面的输出已省略）\n" + s
	}
	return s
}
