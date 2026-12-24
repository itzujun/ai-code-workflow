package auth

import (
	"net/http"

	"github.com/itzujun/ai-code-workflow/backend/internal/auth"
	authlogic "github.com/itzujun/ai-code-workflow/backend/internal/logic/auth"
	"github.com/itzujun/ai-code-workflow/backend/internal/svc"
	"github.com/itzujun/ai-code-workflow/backend/internal/types"
	"github.com/zeromicro/go-zero/rest/httpx"
)

func LoginHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.LoginReq
		if err := httpx.Parse(r, &req); err != nil {
			httpx.ErrorCtx(r.Context(), w, err)
			return
		}

		l := authlogic.NewLoginLogic(r.Context(), svcCtx)
		resp, token, err := l.Login(&req)
		if err != nil {
			httpx.ErrorCtx(r.Context(), w, err)
		} else {
			auth.SetCookie(w, token)
			httpx.OkJsonCtx(r.Context(), w, resp)
		}
	}
}
