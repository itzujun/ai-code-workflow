package auth

import (
	"context"
	"errors"

	"github.com/itzujun/ai-code-workflow/backend/internal/apperr"
	userlogic "github.com/itzujun/ai-code-workflow/backend/internal/logic/user"
	"github.com/itzujun/ai-code-workflow/backend/internal/store"
	"github.com/itzujun/ai-code-workflow/backend/internal/svc"
	"github.com/itzujun/ai-code-workflow/backend/internal/types"

	"github.com/zeromicro/go-zero/core/logx"
)

type AuthStatusLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

func NewAuthStatusLogic(ctx context.Context, svcCtx *svc.ServiceContext) *AuthStatusLogic {
	return &AuthStatusLogic{
		Logger: logx.WithContext(ctx),
		ctx:    ctx,
		svcCtx: svcCtx,
	}
}

func (l *AuthStatusLogic) AuthStatus(sessionHash string) (*types.AuthStatusResp, error) {
	initialized, err := l.svcCtx.Store.HasUsers(l.ctx)
	if err != nil {
		return nil, apperr.Internal(err)
	}
	resp := &types.AuthStatusResp{Initialized: initialized}
	user, err := l.svcCtx.Store.SessionUser(l.ctx, sessionHash)
	if errors.Is(err, store.ErrNotFound) {
		return resp, nil
	}
	if err != nil {
		return nil, apperr.Internal(err)
	}
	resp.User = userlogic.ToUser(user)
	return resp, nil
}
