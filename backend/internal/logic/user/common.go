package user

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/itzujun/ai-code-workflow/backend/internal/apperr"
	"github.com/itzujun/ai-code-workflow/backend/internal/auth"
	"github.com/itzujun/ai-code-workflow/backend/internal/store"
	"github.com/itzujun/ai-code-workflow/backend/internal/types"
)

var usernameRe = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{1,31}$`)

func ToUser(u *store.User) *types.User {
	return &types.User{
		Id: u.Id, Username: u.Username, DisplayName: u.DisplayName, Role: u.Role,
		Disabled: u.Disabled, CreatedAt: u.CreatedAt.Format(time.RFC3339),
	}
}

func NormalizeUsername(s string) string { return strings.ToLower(strings.TrimSpace(s)) }

// NewUser 校验输入并计算密码哈希。
func NewUser(username, displayName, password, role string) (store.NewUser, error) {
	username = NormalizeUsername(username)
	if !usernameRe.MatchString(username) {
		return store.NewUser{}, apperr.BadRequest("invalid_username", "用户名须为 2 到 32 位的字母、数字、点、下划线或连字符，并以字母或数字开头")
	}
	displayName, err := cleanDisplayName(displayName)
	if err != nil {
		return store.NewUser{}, err
	}
	hash, err := hashPassword(password)
	if err != nil {
		return store.NewUser{}, err
	}
	return store.NewUser{Username: username, DisplayName: displayName, PasswordHash: hash, Role: role}, nil
}

func SetPassword(ctx context.Context, s *store.Store, id int64, password, keepSession string) error {
	hash, err := hashPassword(password)
	if err != nil {
		return err
	}
	if err := s.SetPassword(ctx, id, hash, keepSession); err != nil {
		return MapError(err)
	}
	return nil
}

func MapError(err error) error {
	switch {
	case errors.Is(err, store.ErrNotFound):
		return apperr.NotFound("user_not_found", "用户不存在")
	case errors.Is(err, store.ErrExists):
		return apperr.Conflict("username_exists", "用户名已被使用")
	case errors.Is(err, store.ErrInitialized):
		return apperr.Conflict("already_initialized", "管理员已经创建，请直接登录")
	case errors.Is(err, store.ErrLastAdmin):
		return apperr.Conflict("last_admin", "至少要保留一个可用的管理员")
	default:
		return apperr.Internal(err)
	}
}

func cleanDisplayName(s string) (string, error) {
	s = strings.TrimSpace(s)
	if n := utf8.RuneCountInString(s); n < 1 || n > 50 || strings.ContainsRune(s, 0) {
		return "", apperr.BadRequest("invalid_display_name", "姓名须为 1 到 50 个字")
	}
	return s, nil
}

func hashPassword(password string) (string, error) {
	if len(password) < auth.MinPasswordLen || len(password) > auth.MaxPasswordLen {
		return "", apperr.BadRequest("invalid_password", "密码长度须为 8 到 72 个字节")
	}
	hash, err := auth.HashPassword(password)
	if err != nil {
		return "", apperr.Internal(err)
	}
	return hash, nil
}
