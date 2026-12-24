// Code scaffolded by goctl. Safe to edit.
// goctl 1.10.2

package requirement

import (
	"net/http"

	"github.com/itzujun/ai-code-workflow/backend/internal/logic/requirement"
	"github.com/itzujun/ai-code-workflow/backend/internal/svc"
	"github.com/zeromicro/go-zero/rest/httpx"
)

func ListRequirementsHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		l := requirement.NewListRequirementsLogic(r.Context(), svcCtx)
		resp, err := l.ListRequirements()
		if err != nil {
			httpx.ErrorCtx(r.Context(), w, err)
		} else {
			httpx.OkJsonCtx(r.Context(), w, resp)
		}
	}
}
