package user

import (
	"context"

	"github.com/itzujun/ai-code-workflow/backend/internal/svc"
	"github.com/itzujun/ai-code-workflow/backend/internal/types"

	"github.com/zeromicro/go-zero/core/logx"
)

type ListUsersLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

func NewListUsersLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ListUsersLogic {
	return &ListUsersLogic{
		Logger: logx.WithContext(ctx),
		ctx:    ctx,
		svcCtx: svcCtx,
	}
}

func (l *ListUsersLogic) ListUsers() (*types.ListUsersResp, error) {
	users, err := l.svcCtx.Store.ListUsers(l.ctx)
	if err != nil {
		return nil, MapError(err)
	}
	resp := &types.ListUsersResp{Items: make([]types.User, 0, len(users))}
	for i := range users {
		resp.Items = append(resp.Items, *ToUser(&users[i]))
	}
	return resp, nil
}
