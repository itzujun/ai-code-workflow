package middleware

import (
	"net"
	"net/http"
	"slices"

	"github.com/itzujun/ai-code-workflow/backend/internal/apperr"
	"github.com/zeromicro/go-zero/rest/httpx"
)

// LocalOnly 校验 Host 和 Origin，防止其他网页（包括 DNS 重绑定）调用本机接口。
func LocalOnly(allowedOrigins []string) func(http.HandlerFunc) http.HandlerFunc {
	return func(next http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			host := r.Host
			if h, _, err := net.SplitHostPort(host); err == nil {
				host = h
			}
			origin := r.Header.Get("Origin")
			if (host != "127.0.0.1" && host != "localhost") ||
				(origin != "" && !slices.Contains(allowedOrigins, origin)) {
				httpx.WriteJsonCtx(r.Context(), w, http.StatusForbidden,
					apperr.Body{Code: "forbidden_origin", Message: "只允许从本机页面访问"})
				return
			}
			next(w, r)
		}
	}
}
