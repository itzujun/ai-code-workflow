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
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/itzujun/ai-code-workflow/backend/internal/proc"
)

var (
	ErrEmptyRepo = errors.New("仓库是空的，请先创建初始提交")
	ErrNoHead    = errors.New("远程仓库没有可用的默认分支")

	credentialRe = regexp.MustCompile(`://[^/@\s]+@`)
	tokenRe      = regexp.MustCompile(`\b(?:gh[pousr]_[A-Za-z0-9]{20,}|github_pat_[A-Za-z0-9_]{20,}|sk-[A-Za-z0-9_-]{16,})`)
)

const maxErrorLen = 2000

var locks sync.Map

// Lock 避免同一仓库目录同时执行多个 git 操作，返回解锁函数。
func Lock(dir string) func() {
	v, _ := locks.LoadOrStore(dir, &sync.Mutex{})
	mu := v.(*sync.Mutex)
	mu.Lock()
	return mu.Unlock
}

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

// Branches 更新远程信息并返回所有远程分支，按名称排序。
func Branches(ctx context.Context, dir string) ([]string, error) {
	if _, err := run(ctx, dir, "fetch", "--prune", "origin"); err != nil {
		return nil, err
	}
	out, err := run(ctx, dir, "for-each-ref", "--format=%(refname)", "refs/remotes/origin")
	if err != nil {
		return nil, err
	}
	branches := []string{}
	for line := range strings.Lines(out) {
		name := strings.TrimPrefix(strings.TrimSpace(line), "refs/remotes/origin/")
		if name != "" && name != "HEAD" {
			branches = append(branches, name)
		}
	}
	return branches, nil
}

// EnsureWorktree 让 dest 成为 repoDir 的 worktree，并停在远程 base 分支的最新提交。
// 用于只读分析：不创建分支，有本地改动时报错。
func EnsureWorktree(ctx context.Context, repoDir, dest, base string) error {
	if _, err := run(ctx, repoDir, "fetch", "--prune", "origin"); err != nil {
		return err
	}
	ref := "refs/remotes/origin/" + base
	if _, err := os.Stat(dest); err == nil {
		_, err = run(ctx, dest, "switch", "--detach", ref)
		return err
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if _, err := run(ctx, repoDir, "worktree", "prune"); err != nil {
		return err
	}
	_, err := run(ctx, repoDir, "worktree", "add", "--detach", dest, ref)
	return err
}

// StartBranch 让 worktree 停在工作分支上，不存在时从远程 base 创建。返回分叉点的提交。
// 已经在工作分支上时不移动，保留之前的提交和未提交的改动。
func StartBranch(ctx context.Context, repoDir, dest, base, branch string) (string, error) {
	current := ""
	if _, err := os.Stat(dest); err == nil {
		out, err := run(ctx, dest, "branch", "--show-current")
		if err != nil {
			return "", err
		}
		current = strings.TrimSpace(out)
	}
	if current != branch {
		if err := EnsureWorktree(ctx, repoDir, dest, base); err != nil {
			return "", err
		}
		args := []string{"switch", "-c", branch}
		if _, err := run(ctx, dest, "show-ref", "--verify", "--quiet", "refs/heads/"+branch); err == nil {
			args = []string{"switch", branch}
		} else if _, err := run(ctx, dest, "show-ref", "--verify", "--quiet", "refs/remotes/origin/"+branch); err == nil {
			return "", fmt.Errorf("远程已经存在分支 %s，为避免覆盖他人的代码，已停止", branch)
		}
		if _, err := run(ctx, dest, args...); err != nil {
			return "", err
		}
	}
	out, err := run(ctx, dest, "merge-base", "HEAD", "refs/remotes/origin/"+base)
	return strings.TrimSpace(out), err
}

func Head(ctx context.Context, dir string) (string, error) {
	out, err := run(ctx, dir, "rev-parse", "HEAD")
	return strings.TrimSpace(out), err
}

// RemoteHead 返回本地记录的远程分支提交，不访问网络。
func RemoteHead(ctx context.Context, repoDir, branch string) (string, error) {
	out, err := run(ctx, repoDir, "rev-parse", "--verify", "refs/remotes/origin/"+branch)
	return strings.TrimSpace(out), err
}

// Dirty 表示有未提交的改动，包括新文件。
func Dirty(ctx context.Context, dir string) (bool, error) {
	out, err := run(ctx, dir, "status", "--porcelain")
	return strings.TrimSpace(out) != "", err
}

// StashChanges 把未提交的改动（包括新文件）存入 stash，返回是否有改动。
func StashChanges(ctx context.Context, dir, message string) (bool, error) {
	if dirty, err := Dirty(ctx, dir); err != nil || !dirty {
		return false, err
	}
	_, err := run(ctx, dir, "stash", "push", "--include-untracked", "-m", message)
	return err == nil, err
}

// PushBranch 把提交 sha 推送到远程分支，不使用强制推送。
// known 是平台上次推送的提交；远程分支是其他内容时报错，不覆盖他人的代码。
func PushBranch(ctx context.Context, repoDir, branch, sha, known string) error {
	var err error
	for range pushAttempts {
		attempt, cancel := context.WithTimeout(ctx, pushTimeout)
		err = pushOnce(attempt, repoDir, branch, sha, known)
		timedOut := attempt.Err() != nil
		cancel()
		if err == nil || ctx.Err() != nil || !timedOut && !networkError.MatchString(err.Error()) {
			return err
		}
		// 网络问题可以安全重试：每次都会先查询远程分支，已经推送成功时直接返回
	}
	return fmt.Errorf("连接 GitHub 超时或中断，已重试 %d 次，请检查网络后再试：%w", pushAttempts-1, err)
}

const pushAttempts = 3

var (
	pushTimeout  = 80 * time.Second // 单次尝试；卡住的连接会更早被 git 断开，见 run
	networkError = regexp.MustCompile(`(?i)timed? ?out|unable to access|could not resolve|connection (reset|refused|closed)|early EOF|hung up|RPC failed|too slow|SSL_ERROR|LibreSSL`)
)

func pushOnce(ctx context.Context, repoDir, branch, sha, known string) error {
	ref := "refs/heads/" + branch
	out, err := run(ctx, repoDir, "ls-remote", "origin", ref)
	if err != nil {
		return err
	}
	current, _, _ := strings.Cut(strings.TrimSpace(out), "\t")
	args := []string{"push", "origin", sha + ":" + ref}
	switch current {
	case sha:
		return nil
	case "":
		// 期望值为空，表示远程必须仍不存在该分支
		args = []string{"push", "--force-with-lease=" + ref + ":", "origin", sha + ":" + ref}
	case known:
	default:
		return fmt.Errorf("远程分支 %s 上有其他提交，为避免覆盖他人的代码，已停止", branch)
	}
	_, err = run(ctx, repoDir, args...)
	return err
}

// CommitAll 提交所有改动；没有改动时不产生提交。
func CommitAll(ctx context.Context, dir, message string) error {
	if _, err := run(ctx, dir, "add", "-A"); err != nil {
		return err
	}
	if dirty, err := Dirty(ctx, dir); err != nil || !dirty {
		return err
	}
	_, err := run(ctx, dir, "commit", "-m", message)
	return err
}

// StageAll 暂存全部改动，之后可以用 RestoreStaged 还原到此时的内容。
func StageAll(ctx context.Context, dir string) error {
	_, err := run(ctx, dir, "add", "-A")
	return err
}

// RestoreStaged 把代码还原为暂存的内容，清除之后产生的改动和文件。
func RestoreStaged(ctx context.Context, dir string) error {
	if _, err := run(ctx, dir, "checkout-index", "--all", "--force"); err != nil {
		return err
	}
	_, err := run(ctx, dir, "clean", "-fd")
	return err
}

// ChangedFiles 返回未提交的文件，包括新文件。
func ChangedFiles(ctx context.Context, dir string) ([]string, error) {
	out, err := run(ctx, dir, "status", "--porcelain", "-z", "--untracked-files=all", "--no-renames")
	var files []string
	for _, line := range strings.Split(out, "\x00") {
		if len(line) > 3 {
			files = append(files, line[3:])
		}
	}
	return files, err
}

// DiscardChanges 清除检查命令产生的改动和文件，保留被 .gitignore 忽略的依赖目录。
// 只能在改动已全部提交后调用。
func DiscardChanges(ctx context.Context, dir string) error {
	if _, err := run(ctx, dir, "reset", "--hard", "HEAD"); err != nil {
		return err
	}
	_, err := run(ctx, dir, "clean", "-fd")
	return err
}

type FileStat struct {
	Path                 string
	Additions, Deletions int64
}

// DiffStat 返回 from 到 to 之间改动的文件；二进制文件的行数为 0。
func DiffStat(ctx context.Context, dir, from, to string) ([]FileStat, error) {
	out, err := run(ctx, dir, "diff", "--no-ext-diff", "--no-renames", "--numstat", "-z", from, to)
	if err != nil {
		return nil, err
	}
	files := []FileStat{}
	for _, line := range strings.Split(out, "\x00") {
		f := strings.SplitN(line, "\t", 3)
		if len(f) != 3 {
			continue
		}
		add, _ := strconv.ParseInt(f[0], 10, 64)
		del, _ := strconv.ParseInt(f[1], 10, 64)
		files = append(files, FileStat{Path: f[2], Additions: add, Deletions: del})
	}
	return files, nil
}

// IsAncestor 判断提交 old 是否存在，并且是 head 的祖先。
func IsAncestor(ctx context.Context, dir, old, head string) bool {
	_, err := run(ctx, dir, "merge-base", "--is-ancestor", old, head)
	return err == nil
}

func Diff(ctx context.Context, dir, from, to string) (string, error) {
	return run(ctx, dir, "diff", "--no-ext-diff", "--no-textconv", "--no-color", "--no-renames", from, to)
}

// ValidBranchName 按 git 的规则检查新分支名。
func ValidBranchName(ctx context.Context, name string) bool {
	if name == "" || name == "HEAD" || len(name) > 200 || strings.HasPrefix(name, "-") {
		return false
	}
	_, err := run(ctx, "", "check-ref-format", "refs/heads/"+name)
	return err == nil
}

// CreateRemoteBranch 从远程分支 from 创建远程分支 name，并更新本地的远程信息。
// lease 的期望值为空，表示 name 在远程必须不存在，因此不会覆盖他人的分支。
func CreateRemoteBranch(ctx context.Context, dir, from, name string) error {
	_, err := run(ctx, dir, "push", "--force-with-lease=refs/heads/"+name+":", "origin",
		"refs/remotes/origin/"+from+":refs/heads/"+name)
	if err != nil {
		return err
	}
	_, err = run(ctx, dir, "fetch", "origin")
	return err
}

// Switch 切换到远程已有的分支，并更新到最新提交。branch 必须来自 Branches。
// 有本地改动或无法快进时报错，不会丢弃任何内容。
func Switch(ctx context.Context, dir, branch string) error {
	if _, err := run(ctx, dir, "show-ref", "--verify", "--quiet", "refs/heads/"+branch); err == nil {
		if _, err := run(ctx, dir, "switch", branch); err != nil {
			return err
		}
	} else if _, err := run(ctx, dir, "switch", "--track", "-c", branch, "refs/remotes/origin/"+branch); err != nil {
		return err
	}
	_, err := run(ctx, dir, "merge", "--ff-only", "refs/remotes/origin/"+branch)
	return err
}

func run(ctx context.Context, dir string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(),
		"GIT_TERMINAL_PROMPT=0",
		"GCM_INTERACTIVE=never",
		"GIT_SSH_COMMAND=ssh -o BatchMode=yes",
		"LC_ALL=C",
		// 30 秒没有传输数据时断开，避免一直卡住
		"GIT_HTTP_LOW_SPEED_LIMIT=1", "GIT_HTTP_LOW_SPEED_TIME=30",
	)
	// git 会启动子进程，取消时要终止整个进程组。
	proc.KillGroupOnCancel(cmd)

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
