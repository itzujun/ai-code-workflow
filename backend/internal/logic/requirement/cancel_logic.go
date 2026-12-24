package requirement

import (
	"context"

	"github.com/itzujun/ai-code-workflow/backend/internal/svc"
	"github.com/itzujun/ai-code-workflow/backend/internal/types"

	"github.com/zeromicro/go-zero/core/logx"
)

type CancelLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

func NewCancelLogic(ctx context.Context, svcCtx *svc.ServiceContext) *CancelLogic {
	return &CancelLogic{
		Logger: logx.WithContext(ctx),
		ctx:    ctx,
		svcCtx: svcCtx,
	}
}

func (l *CancelLogic) Cancel(req *types.RequirementIdReq) error {
	if err := l.svcCtx.Store.CancelRequirement(l.ctx, req.Id); err != nil {
		return mapError(err)
	}
	l.svcCtx.Worker.CancelRequirement(req.Id)
	return nil
}
