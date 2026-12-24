package auth

import (
	"context"
	"errors"

	"github.com/itzujun/ai-code-workflow/backend/internal/apperr"
	"github.com/itzujun/ai-code-workflow/backend/internal/auth"
	userlogic "github.com/itzujun/ai-code-workflow/backend/internal/logic/user"
	"github.com/itzujun/ai-code-workflow/backend/internal/store"
	"github.com/itzujun/ai-code-workflow/backend/internal/svc"
	"github.com/itzujun/ai-code-workflow/backend/internal/types"

	"github.com/zeromicro/go-zero/core/logx"
)

type LoginLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

func NewLoginLogic(ctx context.Context, svcCtx *svc.ServiceContext) *LoginLogic {
	return &LoginLogic{
		Logger: logx.WithContext(ctx),
		ctx:    ctx,
		svcCtx: svcCtx,
	}
}

func (l *LoginLogic) Login(req *types.LoginReq) (*types.User, string, error) {
	user, err := l.svcCtx.Store.UserByName(l.ctx, userlogic.NormalizeUsername(req.Username))
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		return nil, "", apperr.Internal(err)
	}
	hash := ""
	if user != nil {
		hash = user.PasswordHash
	}
	if !auth.CheckPassword(hash, req.Password) {
		return nil, "", apperr.BadRequest("invalid_credentials", "用户名或密码错误")
	}
	if user.Disabled {
		return nil, "", apperr.Forbidden("user_disabled", "账号已停用，请联系管理员")
	}
	return startSession(l.ctx, l.svcCtx, user)
}
