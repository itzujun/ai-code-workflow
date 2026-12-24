package auth

import (
	"context"
	"time"

	"github.com/itzujun/ai-code-workflow/backend/internal/apperr"
	"github.com/itzujun/ai-code-workflow/backend/internal/auth"
	userlogic "github.com/itzujun/ai-code-workflow/backend/internal/logic/user"
	"github.com/itzujun/ai-code-workflow/backend/internal/store"
	"github.com/itzujun/ai-code-workflow/backend/internal/svc"
	"github.com/itzujun/ai-code-workflow/backend/internal/types"
)

func startSession(ctx context.Context, svcCtx *svc.ServiceContext, u *store.User) (*types.User, string, error) {
	token, hash := auth.NewToken()
	if err := svcCtx.Store.CreateSession(ctx, hash, u.Id, time.Now().Add(auth.SessionTTL)); err != nil {
		return nil, "", apperr.Internal(err)
	}
	return userlogic.ToUser(u), token, nil
}
