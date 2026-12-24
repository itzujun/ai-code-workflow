package repo

import (
	"context"
	"slices"

	"github.com/itzujun/ai-code-workflow/backend/internal/apperr"
	"github.com/itzujun/ai-code-workflow/backend/internal/gitops"
	"github.com/itzujun/ai-code-workflow/backend/internal/svc"
	"github.com/itzujun/ai-code-workflow/backend/internal/types"

	"github.com/zeromicro/go-zero/core/logx"
)

type SwitchBranchLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

func NewSwitchBranchLogic(ctx context.Context, svcCtx *svc.ServiceContext) *SwitchBranchLogic {
	return &SwitchBranchLogic{
		Logger: logx.WithContext(ctx),
		ctx:    ctx,
		svcCtx: svcCtx,
	}
}

func (l *SwitchBranchLogic) SwitchBranch(req *types.SwitchBranchReq) (*types.Repo, error) {
	defer l.svcCtx.LockRepo(req.Id)()
	r, err := readyRepo(l.ctx, l.svcCtx.Store, req.Id)
	if err != nil {
		return nil, err
	}
	branches, err := gitops.Branches(l.ctx, r.LocalPath)
	if err != nil {
		return nil, gitError(err)
	}
	exists := slices.Contains(branches, req.Branch)
	if req.From == "" {
		if !exists {
			return nil, apperr.BadRequest("branch_not_found", "远程仓库没有这个分支，请刷新后重试")
		}
	} else {
		if !slices.Contains(branches, req.From) {
			return nil, apperr.BadRequest("branch_not_found", "来源分支不存在，请刷新后重试")
		}
		if exists {
			return nil, apperr.Conflict("branch_exists", "分支已经存在，请改用“切换到已有分支”")
		}
		if !gitops.ValidBranchName(l.ctx, req.Branch) {
			return nil, apperr.BadRequest("invalid_branch", "分支名不符合 git 的命名规则")
		}
		if err := gitops.CreateRemoteBranch(l.ctx, r.LocalPath, req.From, req.Branch); err != nil {
			return nil, gitError(err)
		}
	}
	if err := gitops.Switch(l.ctx, r.LocalPath, req.Branch); err != nil {
		return nil, gitError(err)
	}
	if r, err = l.svcCtx.Store.SetCurrentBranch(l.ctx, r.Id, req.Branch); err != nil {
		return nil, mapStoreError(err)
	}
	return toRepo(r)
}
