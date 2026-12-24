package auth

import (
	"net/http"

	"github.com/itzujun/ai-code-workflow/backend/internal/auth"
	authlogic "github.com/itzujun/ai-code-workflow/backend/internal/logic/auth"
	"github.com/itzujun/ai-code-workflow/backend/internal/svc"
	"github.com/zeromicro/go-zero/rest/httpx"
)

func AuthStatusHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		l := authlogic.NewAuthStatusLogic(r.Context(), svcCtx)
		resp, err := l.AuthStatus(auth.SessionHash(r))
		if err != nil {
			httpx.ErrorCtx(r.Context(), w, err)
		} else {
			httpx.OkJsonCtx(r.Context(), w, resp)
		}
	}
}
