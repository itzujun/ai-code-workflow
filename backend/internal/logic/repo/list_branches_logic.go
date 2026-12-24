package repo

import (
	"context"

	"github.com/itzujun/ai-code-workflow/backend/internal/gitops"
	"github.com/itzujun/ai-code-workflow/backend/internal/svc"
	"github.com/itzujun/ai-code-workflow/backend/internal/types"

	"github.com/zeromicro/go-zero/core/logx"
)

type ListBranchesLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

func NewListBranchesLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ListBranchesLogic {
	return &ListBranchesLogic{
		Logger: logx.WithContext(ctx),
		ctx:    ctx,
		svcCtx: svcCtx,
	}
}

func (l *ListBranchesLogic) ListBranches(req *types.RepoIdReq) (*types.BranchesResp, error) {
	r, err := ReadyRepo(l.ctx, l.svcCtx.Store, req.Id)
	if err != nil {
		return nil, err
	}
	defer gitops.Lock(r.LocalPath)()
	items, err := gitops.Branches(l.ctx, r.LocalPath)
	if err != nil {
		return nil, gitError(err)
	}
	return &types.BranchesResp{Current: r.CurrentBranch, Default: r.DefaultBranch, Items: items}, nil
}
