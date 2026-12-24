// Package gitops 封装平台用到的 git 命令。
package gitops

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"time"
)

var (
	ErrEmptyRepo = errors.New("仓库是空的，请先创建初始提交")
	ErrNoHead    = errors.New("远程仓库没有可用的默认分支")

	credentialRe = regexp.MustCompile(`://[^/@\s]+@`)
	tokenRe      = regexp.MustCompile(`\b(?:gh[pousr]_[A-Za-z0-9]{20,}|github_pat_[A-Za-z0-9_]{20,}|sk-[A-Za-z0-9_-]{16,})`)
)

const maxErrorLen = 2000

// Redact 隐藏常见的凭据格式。
func Redact(s string) string {
	return tokenRe.ReplaceAllString(credentialRe.ReplaceAllString(s, "://***@"), "***")
}

// DefaultBranch 检查远程能否访问，并返回默认分支。
func DefaultBranch(ctx context.Context, url string) (string, error) {
	out, err := run(ctx, "", "ls-remote", "--symref", "--", url)
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(out) == "" {
		return "", ErrEmptyRepo
	}
	for line := range strings.Lines(out) {
		ref, name, ok := strings.Cut(strings.TrimSpace(line), "\t")
		if branch, isSym := strings.CutPrefix(ref, "ref: refs/heads/"); ok && isSym && name == "HEAD" {
			return branch, nil
		}
	}
	return "", ErrNoHead
}

// Clone 先克隆到临时目录再改名，因此 dest 存在即表示克隆完整。
// dest 已是同一仓库时改为 fetch；是其他内容时报错，不删除。
func Clone(ctx context.Context, url, dest string) error {
	if _, err := os.Lstat(dest); err == nil {
		origin, err := run(ctx, dest, "config", "--local", "--get", "remote.origin.url")
		if err != nil || strings.TrimSpace(origin) != url {
			return fmt.Errorf("目录已被其他内容占用，请检查后手动处理：%s", dest)
		}
		_, err = run(ctx, dest, "fetch", "--prune", "origin")
		return err
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}

	parent := filepath.Dir(dest)
	if err := os.MkdirAll(parent, 0o755); err != nil {
		return err
	}
	tmp, err := os.MkdirTemp(parent, ".clone-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)

	work := filepath.Join(tmp, "repo")
	if _, err := run(ctx, "", "clone", "--", url, work); err != nil {
		return err
	}
	return os.Rename(work, dest)
}

func run(ctx context.Context, dir string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(),
		"GIT_TERMINAL_PROMPT=0",
		"GCM_INTERACTIVE=never",
		"GIT_SSH_COMMAND=ssh -o BatchMode=yes",
		"LC_ALL=C",
	)
	// git 会启动子进程，取消时要终止整个进程组。
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	cmd.WaitDelay = 2 * time.Second

	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return "", fmt.Errorf("git %s 已中断：%w", args[0], ctx.Err())
		}
		msg := strings.TrimSpace(Redact(stderr.String()))
		if len(msg) > maxErrorLen {
			msg = strings.ToValidUTF8(msg[len(msg)-maxErrorLen:], "")
		}
		if msg == "" {
			msg = err.Error()
		}
		return "", fmt.Errorf("git %s 失败：%s", args[0], msg)
	}
	return stdout.String(), nil
}
