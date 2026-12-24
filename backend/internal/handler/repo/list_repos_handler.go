// Code scaffolded by goctl. Safe to edit.
// goctl 1.10.2

package repo

import (
	"net/http"

	"github.com/itzujun/ai-code-workflow/backend/internal/logic/repo"
	"github.com/itzujun/ai-code-workflow/backend/internal/svc"
	"github.com/zeromicro/go-zero/rest/httpx"
)

func ListReposHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		l := repo.NewListReposLogic(r.Context(), svcCtx)
		resp, err := l.ListRepos()
		if err != nil {
			httpx.ErrorCtx(r.Context(), w, err)
		} else {
			httpx.OkJsonCtx(r.Context(), w, resp)
		}
	}
}
