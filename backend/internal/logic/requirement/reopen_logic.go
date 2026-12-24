package requirement

import (
	"context"

	"github.com/itzujun/ai-code-workflow/backend/internal/auth"
	"github.com/itzujun/ai-code-workflow/backend/internal/svc"
	"github.com/itzujun/ai-code-workflow/backend/internal/types"

	"github.com/zeromicro/go-zero/core/logx"
)

type ReopenLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

func NewReopenLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ReopenLogic {
	return &ReopenLogic{
		Logger: logx.WithContext(ctx),
		ctx:    ctx,
		svcCtx: svcCtx,
	}
}

func (l *ReopenLogic) Reopen(req *types.RequirementIdReq) error {
	if err := l.svcCtx.Store.Reopen(l.ctx, req.Id, auth.User(l.ctx).Id); err != nil {
		return mapError(err)
	}
	return nil
}
