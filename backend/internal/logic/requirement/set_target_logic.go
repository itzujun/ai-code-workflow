package requirement

import (
	"context"

	"github.com/itzujun/ai-code-workflow/backend/internal/svc"
	"github.com/itzujun/ai-code-workflow/backend/internal/types"

	"github.com/zeromicro/go-zero/core/logx"
)

type SetTargetLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

func NewSetTargetLogic(ctx context.Context, svcCtx *svc.ServiceContext) *SetTargetLogic {
	return &SetTargetLogic{
		Logger: logx.WithContext(ctx),
		ctx:    ctx,
		svcCtx: svcCtx,
	}
}

func (l *SetTargetLogic) SetTarget(req *types.SetTargetReq) error {
	if err := checkTarget(l.ctx, l.svcCtx.Store, req.Id, req.TargetBranch); err != nil {
		return err
	}
	if err := l.svcCtx.Store.SetTarget(l.ctx, req.Id, req.TargetBranch); err != nil {
		return mapError(err)
	}
	l.svcCtx.Worker.Notify()
	return nil
}
