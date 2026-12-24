package auth

import (
	"context"

	userlogic "github.com/itzujun/ai-code-workflow/backend/internal/logic/user"
	"github.com/itzujun/ai-code-workflow/backend/internal/store"
	"github.com/itzujun/ai-code-workflow/backend/internal/svc"
	"github.com/itzujun/ai-code-workflow/backend/internal/types"

	"github.com/zeromicro/go-zero/core/logx"
)

type SetupLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

func NewSetupLogic(ctx context.Context, svcCtx *svc.ServiceContext) *SetupLogic {
	return &SetupLogic{
		Logger: logx.WithContext(ctx),
		ctx:    ctx,
		svcCtx: svcCtx,
	}
}

func (l *SetupLogic) Setup(req *types.SetupReq) (*types.User, string, error) {
	n, err := userlogic.NewUser(req.Username, req.DisplayName, req.Password, store.RoleAdmin)
	if err != nil {
		return nil, "", err
	}
	user, err := l.svcCtx.Store.CreateFirstAdmin(l.ctx, n)
	if err != nil {
		return nil, "", userlogic.MapError(err)
	}
	return startSession(l.ctx, l.svcCtx, user)
}
