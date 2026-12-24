package auth

import (
	"net/http"

	"github.com/itzujun/ai-code-workflow/backend/internal/auth"
	authlogic "github.com/itzujun/ai-code-workflow/backend/internal/logic/auth"
	"github.com/itzujun/ai-code-workflow/backend/internal/svc"
	"github.com/zeromicro/go-zero/rest/httpx"
)

func LogoutHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		l := authlogic.NewLogoutLogic(r.Context(), svcCtx)
		err := l.Logout(auth.SessionHash(r))
		if err != nil {
			httpx.ErrorCtx(r.Context(), w, err)
		} else {
			auth.SetCookie(w, "")
			httpx.Ok(w)
		}
	}
}
