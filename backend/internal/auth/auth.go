// Package auth 处理密码、会话 Cookie 和当前用户。
package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"time"

	"github.com/itzujun/ai-code-workflow/backend/internal/store"
	"golang.org/x/crypto/bcrypt"
)

const (
	cookieName = "acw_session"
	SessionTTL = 7 * 24 * time.Hour
	// bcrypt 最多处理 72 字节。
	MinPasswordLen, MaxPasswordLen = 8, 72
)

// dummyHash 用于用户不存在时仍执行一次比较，避免通过响应时间判断用户名是否存在。
var dummyHash, _ = bcrypt.GenerateFromPassword([]byte("dummy password"), bcrypt.DefaultCost)

func HashPassword(password string) (string, error) {
	b, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	return string(b), err
}

// CheckPassword 中 hash 为空表示用户不存在，始终返回 false。
func CheckPassword(hash, password string) bool {
	if hash == "" {
		_ = bcrypt.CompareHashAndPassword(dummyHash, []byte(password))
		return false
	}
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)) == nil
}

// NewToken 返回发给浏览器的 token，以及保存到数据库的哈希。
func NewToken() (token, hash string) {
	token = rand.Text()
	return token, hashToken(token)
}

func hashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

// SessionHash 返回请求中会话 token 的哈希，没有 Cookie 时返回空字符串。
func SessionHash(r *http.Request) string {
	c, err := r.Cookie(cookieName)
	if err != nil || c.Value == "" {
		return ""
	}
	return hashToken(c.Value)
}

// SetCookie 写入会话 Cookie；token 为空时清除。服务只通过本机 HTTP 访问，因此不设置 Secure。
func SetCookie(w http.ResponseWriter, token string) {
	maxAge := int(SessionTTL.Seconds())
	if token == "" {
		maxAge = -1
	}
	http.SetCookie(w, &http.Cookie{
		Name: cookieName, Value: token, Path: "/", MaxAge: maxAge,
		HttpOnly: true, SameSite: http.SameSiteStrictMode,
	})
}

type userKey struct{}

func WithUser(ctx context.Context, u *store.User) context.Context {
	return context.WithValue(ctx, userKey{}, u)
}

// User 返回当前登录用户，未登录时返回 nil。
func User(ctx context.Context) *store.User {
	u, _ := ctx.Value(userKey{}).(*store.User)
	return u
}
