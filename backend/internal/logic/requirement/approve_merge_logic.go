package requirement

import (
	"context"

	"github.com/itzujun/ai-code-workflow/backend/internal/auth"
	"github.com/itzujun/ai-code-workflow/backend/internal/svc"
	"github.com/itzujun/ai-code-workflow/backend/internal/types"

	"github.com/zeromicro/go-zero/core/logx"
)

type ApproveMergeLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

func NewApproveMergeLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ApproveMergeLogic {
	return &ApproveMergeLogic{
		Logger: logx.WithContext(ctx),
		ctx:    ctx,
		svcCtx: svcCtx,
	}
}

func (l *ApproveMergeLogic) ApproveMerge(req *types.ApproveMergeReq) error {
	if err := l.svcCtx.Store.ApproveMerge(l.ctx, req.Id, auth.User(l.ctx).Id, req.CommitSha, req.TargetBranch); err != nil {
		return mapError(err)
	}
	l.svcCtx.Worker.Notify()
	return nil
}
