package requirement

import (
	"context"
	"slices"

	"github.com/itzujun/ai-code-workflow/backend/internal/apperr"
	"github.com/itzujun/ai-code-workflow/backend/internal/gitops"
	"github.com/itzujun/ai-code-workflow/backend/internal/store"
)

// checkTarget 确认目标分支在远程存在，并且不是工作分支本身。
func checkTarget(ctx context.Context, s *store.Store, reqID int64, target string) error {
	r, err := s.GetRequirement(ctx, reqID)
	if err != nil {
		return mapError(err)
	}
	if target == r.WorkBranch {
		return apperr.BadRequest("invalid_branch", "目标分支不能与工作分支相同")
	}
	unlock := gitops.Lock(r.RepoPath)
	branches, err := gitops.Branches(ctx, r.RepoPath)
	unlock()
	if err != nil {
		return apperr.Conflict("git_failed", err.Error())
	}
	if !slices.Contains(branches, target) {
		return apperr.BadRequest("branch_not_found", "目标分支在远程不存在，请重新选择")
	}
	return nil
}
