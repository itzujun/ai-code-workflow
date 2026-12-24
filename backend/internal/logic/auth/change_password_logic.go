package auth

import (
	"context"

	"github.com/itzujun/ai-code-workflow/backend/internal/apperr"
	"github.com/itzujun/ai-code-workflow/backend/internal/auth"
	userlogic "github.com/itzujun/ai-code-workflow/backend/internal/logic/user"
	"github.com/itzujun/ai-code-workflow/backend/internal/svc"
	"github.com/itzujun/ai-code-workflow/backend/internal/types"

	"github.com/zeromicro/go-zero/core/logx"
)

type ChangePasswordLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

func NewChangePasswordLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ChangePasswordLogic {
	return &ChangePasswordLogic{
		Logger: logx.WithContext(ctx),
		ctx:    ctx,
		svcCtx: svcCtx,
	}
}

func (l *ChangePasswordLogic) ChangePassword(req *types.ChangePasswordReq, sessionHash string) error {
	user := auth.User(l.ctx)
	if !auth.CheckPassword(user.PasswordHash, req.OldPassword) {
		return apperr.BadRequest("invalid_credentials", "原密码错误")
	}
	return userlogic.SetPassword(l.ctx, l.svcCtx.Store, user.Id, req.NewPassword, sessionHash)
}
