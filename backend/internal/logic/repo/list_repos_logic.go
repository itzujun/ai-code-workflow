package repo

import (
	"context"

	"github.com/itzujun/ai-code-workflow/backend/internal/svc"
	"github.com/itzujun/ai-code-workflow/backend/internal/types"

	"github.com/zeromicro/go-zero/core/logx"
)

type ListReposLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

func NewListReposLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ListReposLogic {
	return &ListReposLogic{
		Logger: logx.WithContext(ctx),
		ctx:    ctx,
		svcCtx: svcCtx,
	}
}

func (l *ListReposLogic) ListRepos() (*types.ListReposResp, error) {
	repos, err := l.svcCtx.Store.ListRepos(l.ctx)
	if err != nil {
		return nil, mapStoreError(err)
	}
	resp := &types.ListReposResp{Items: make([]types.Repo, 0, len(repos))}
	for i := range repos {
		r, err := toRepo(&repos[i])
		if err != nil {
			return nil, err
		}
		resp.Items = append(resp.Items, *r)
	}
	return resp, nil
}
