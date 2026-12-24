// Code scaffolded by goctl. Safe to edit.
// goctl 1.10.2

package repo

import (
	"net/http"

	"github.com/itzujun/ai-code-workflow/backend/internal/logic/repo"
	"github.com/itzujun/ai-code-workflow/backend/internal/svc"
	"github.com/itzujun/ai-code-workflow/backend/internal/types"
	"github.com/zeromicro/go-zero/rest/httpx"
)

func SwitchBranchHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.SwitchBranchReq
		if err := httpx.Parse(r, &req); err != nil {
			httpx.ErrorCtx(r.Context(), w, err)
			return
		}

		l := repo.NewSwitchBranchLogic(r.Context(), svcCtx)
		resp, err := l.SwitchBranch(&req)
		if err != nil {
			httpx.ErrorCtx(r.Context(), w, err)
		} else {
			httpx.OkJsonCtx(r.Context(), w, resp)
		}
	}
}
