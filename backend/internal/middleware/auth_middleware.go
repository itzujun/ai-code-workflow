package middleware

import (
	"errors"
	"net/http"

	"github.com/itzujun/ai-code-workflow/backend/internal/apperr"
	"github.com/itzujun/ai-code-workflow/backend/internal/auth"
	"github.com/itzujun/ai-code-workflow/backend/internal/store"
	"github.com/zeromicro/go-zero/rest/httpx"
)

// AuthMiddleware 要求请求已登录，并把当前用户放入上下文。
type AuthMiddleware struct{ store *store.Store }

func NewAuthMiddleware(s *store.Store) *AuthMiddleware { return &AuthMiddleware{store: s} }

func (m *AuthMiddleware) Handle(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		user, err := m.store.SessionUser(r.Context(), auth.SessionHash(r))
		if errors.Is(err, store.ErrNotFound) {
			err = apperr.Unauthorized("unauthenticated", "请先登录")
		} else if err != nil {
			err = apperr.Internal(err)
		}
		if err != nil {
			httpx.ErrorCtx(r.Context(), w, err)
			return
		}
		next(w, r.WithContext(auth.WithUser(r.Context(), user)))
	}
}
