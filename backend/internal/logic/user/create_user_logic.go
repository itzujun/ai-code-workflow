package user

import (
	"context"

	"github.com/itzujun/ai-code-workflow/backend/internal/svc"
	"github.com/itzujun/ai-code-workflow/backend/internal/types"

	"github.com/zeromicro/go-zero/core/logx"
)

type CreateUserLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

func NewCreateUserLogic(ctx context.Context, svcCtx *svc.ServiceContext) *CreateUserLogic {
	return &CreateUserLogic{
		Logger: logx.WithContext(ctx),
		ctx:    ctx,
		svcCtx: svcCtx,
	}
}

func (l *CreateUserLogic) CreateUser(req *types.CreateUserReq) (*types.User, error) {
	n, err := NewUser(req.Username, req.DisplayName, req.Password, req.Role)
	if err != nil {
		return nil, err
	}
	u, err := l.svcCtx.Store.CreateUser(l.ctx, n)
	if err != nil {
		return nil, MapError(err)
	}
	return ToUser(u), nil
}
