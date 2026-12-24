package repo

import (
	"context"

	"github.com/itzujun/ai-code-workflow/backend/internal/store"
	"github.com/itzujun/ai-code-workflow/backend/internal/svc"
	"github.com/itzujun/ai-code-workflow/backend/internal/types"

	"github.com/zeromicro/go-zero/core/logx"
)

type UpdateRepoLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

func NewUpdateRepoLogic(ctx context.Context, svcCtx *svc.ServiceContext) *UpdateRepoLogic {
	return &UpdateRepoLogic{
		Logger: logx.WithContext(ctx),
		ctx:    ctx,
		svcCtx: svcCtx,
	}
}

func (l *UpdateRepoLogic) UpdateRepo(req *types.UpdateRepoReq) (*types.Repo, error) {
	if err := cleanCommands(&req.FormatCmd, &req.BuildCmd, &req.LintCmd, &req.TestCmd, &req.ScanCmd); err != nil {
		return nil, err
	}
	rules, err := cleanRules(req.RiskRules)
	if err != nil {
		return nil, err
	}
	r, err := l.svcCtx.Store.UpdateRepo(l.ctx, req.Id, store.RepoSettings{
		Kind: req.Kind, FormatCmd: req.FormatCmd, BuildCmd: req.BuildCmd, LintCmd: req.LintCmd, TestCmd: req.TestCmd,
		ScanCmd: req.ScanCmd, RiskRules: rules, CommitDocs: req.CommitDocs,
	})
	if err != nil {
		return nil, mapStoreError(err)
	}
	return toRepo(r)
}
