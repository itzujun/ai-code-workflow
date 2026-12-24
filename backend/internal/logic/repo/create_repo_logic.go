package repo

import (
	"context"
	"path/filepath"

	"github.com/itzujun/ai-code-workflow/backend/internal/apperr"
	"github.com/itzujun/ai-code-workflow/backend/internal/giturl"
	"github.com/itzujun/ai-code-workflow/backend/internal/store"
	"github.com/itzujun/ai-code-workflow/backend/internal/svc"
	"github.com/itzujun/ai-code-workflow/backend/internal/types"

	"github.com/zeromicro/go-zero/core/logx"
)

type CreateRepoLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

func NewCreateRepoLogic(ctx context.Context, svcCtx *svc.ServiceContext) *CreateRepoLogic {
	return &CreateRepoLogic{
		Logger: logx.WithContext(ctx),
		ctx:    ctx,
		svcCtx: svcCtx,
	}
}

func (l *CreateRepoLogic) CreateRepo(req *types.CreateRepoReq) (*types.Repo, error) {
	u, err := giturl.Parse(req.GitUrl)
	if err != nil {
		return nil, apperr.BadRequest("invalid_git_url", err.Error())
	}
	r, err := l.svcCtx.Store.CreateRepo(l.ctx, store.NewRepo{
		GitUrl:       u.URL,
		CanonicalUrl: u.Canonical,
		Kind:         req.Kind,
		LocalPath:    filepath.Join(l.svcCtx.ReposDir, filepath.FromSlash(u.Canonical)),
		RiskRules:    defaultRiskRules,
	})
	if err != nil {
		return nil, mapStoreError(err)
	}
	l.svcCtx.Worker.Notify()
	return toRepo(r)
}
