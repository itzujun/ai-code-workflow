package auth

import (
	"net/http"

	"github.com/itzujun/ai-code-workflow/backend/internal/auth"
	authlogic "github.com/itzujun/ai-code-workflow/backend/internal/logic/auth"
	"github.com/itzujun/ai-code-workflow/backend/internal/svc"
	"github.com/itzujun/ai-code-workflow/backend/internal/types"
	"github.com/zeromicro/go-zero/rest/httpx"
)

func ChangePasswordHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.ChangePasswordReq
		if err := httpx.Parse(r, &req); err != nil {
			httpx.ErrorCtx(r.Context(), w, err)
			return
		}

		l := authlogic.NewChangePasswordLogic(r.Context(), svcCtx)
		err := l.ChangePassword(&req, auth.SessionHash(r))
		if err != nil {
			httpx.ErrorCtx(r.Context(), w, err)
		} else {
			httpx.Ok(w)
		}
	}
}
