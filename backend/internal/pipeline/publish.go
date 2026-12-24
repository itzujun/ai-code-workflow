package pipeline

import (
	"context"
	"errors"
	"fmt"
	"os"

	"github.com/itzujun/ai-code-workflow/backend/internal/gitops"
	"github.com/itzujun/ai-code-workflow/backend/internal/store"
)

// ErrNoCode 表示工作分支上还没有可以推送的改动。
var ErrNoCode = errors.New("还没有代码改动，不需要推送")

// Uncommitted 返回需求代码目录中尚未提交的文件，只有编码中断或没有完成时才会有。
func (p *Pipeline) Uncommitted(ctx context.Context, r *store.Requirement) ([]string, error) {
	if r.Status != store.StatusCoding && r.Status != store.StatusChecking {
		return nil, nil
	}
	dir := p.opts.worktree(r.Id)
	if _, err := os.Stat(dir); err != nil || r.BaseSha == "" {
		return nil, nil
	}
	return gitops.ChangedFiles(ctx, dir)
}

// Publish 提交尚未提交的改动，并把工作分支推送到远程，供用户在本地查看。只能在没有任务执行时调用。
// 评审阶段只推送通过检查的版本。
func (p *Pipeline) Publish(ctx context.Context, r *store.Requirement) error {
	ctx, cancel := context.WithTimeout(ctx, gitTimeout)
	defer cancel()
	files, err := p.Uncommitted(ctx, r)
	if err != nil {
		return err
	}
	head := r.HeadSha
	if len(files) > 0 {
		dir := p.opts.worktree(r.Id)
		msg := fmt.Sprintf("wip: %s\n\n由 AI 开发工作流生成，需求 #%d，尚未通过检查", oneLine(r.Title), r.Id)
		if err := gitops.CommitAll(ctx, dir, msg); err != nil {
			return err
		}
		if head, err = gitops.Head(ctx, dir); err != nil {
			return err
		}
		if err := p.store.SetCommits(ctx, r.Id, r.BaseSha, head); err != nil {
			return err
		}
	}
	if head == "" || head == r.BaseSha {
		return ErrNoCode
	}
	defer gitops.Lock(r.RepoPath)()
	if err := gitops.PushBranch(ctx, r.RepoPath, r.WorkBranch, head, r.PushedSha); err != nil {
		return err
	}
	return p.store.SetPushed(ctx, r.Id, head)
}
