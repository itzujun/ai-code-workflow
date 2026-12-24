package repo

import (
	"context"

	"github.com/itzujun/ai-code-workflow/backend/internal/svc"
	"github.com/itzujun/ai-code-workflow/backend/internal/types"

	"github.com/zeromicro/go-zero/core/logx"
)

type CloneRepoLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

func NewCloneRepoLogic(ctx context.Context, svcCtx *svc.ServiceContext) *CloneRepoLogic {
	return &CloneRepoLogic{
		Logger: logx.WithContext(ctx),
		ctx:    ctx,
		svcCtx: svcCtx,
	}
}

func (l *CloneRepoLogic) CloneRepo(req *types.RepoIdReq) (*types.Repo, error) {
	r, err := l.svcCtx.Store.RetryClone(l.ctx, req.Id)
	if err != nil {
		return nil, mapStoreError(err)
	}
	l.svcCtx.Worker.Notify()
	return toRepo(r)
}
