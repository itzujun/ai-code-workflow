package user

import (
	"context"

	"github.com/itzujun/ai-code-workflow/backend/internal/svc"
	"github.com/itzujun/ai-code-workflow/backend/internal/types"

	"github.com/zeromicro/go-zero/core/logx"
)

type UpdateUserLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

func NewUpdateUserLogic(ctx context.Context, svcCtx *svc.ServiceContext) *UpdateUserLogic {
	return &UpdateUserLogic{
		Logger: logx.WithContext(ctx),
		ctx:    ctx,
		svcCtx: svcCtx,
	}
}

func (l *UpdateUserLogic) UpdateUser(req *types.UpdateUserReq) (*types.User, error) {
	name, err := cleanDisplayName(req.DisplayName)
	if err != nil {
		return nil, err
	}
	u, err := l.svcCtx.Store.UpdateUser(l.ctx, req.Id, name, req.Role, req.Disabled)
	if err != nil {
		return nil, MapError(err)
	}
	return ToUser(u), nil
}
