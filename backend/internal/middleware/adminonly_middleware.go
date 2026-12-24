package middleware

import (
	"net/http"

	"github.com/itzujun/ai-code-workflow/backend/internal/apperr"
	"github.com/itzujun/ai-code-workflow/backend/internal/auth"
	"github.com/itzujun/ai-code-workflow/backend/internal/store"
	"github.com/zeromicro/go-zero/rest/httpx"
)

// AdminOnlyMiddleware 要求当前用户是管理员，必须放在 AuthMiddleware 之后。
type AdminOnlyMiddleware struct{}

func NewAdminOnlyMiddleware() *AdminOnlyMiddleware { return &AdminOnlyMiddleware{} }

func (m *AdminOnlyMiddleware) Handle(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if u := auth.User(r.Context()); u == nil || u.Role != store.RoleAdmin {
			httpx.ErrorCtx(r.Context(), w, apperr.Forbidden("admin_required", "只有管理员可以执行此操作"))
			return
		}
		next(w, r)
	}
}
