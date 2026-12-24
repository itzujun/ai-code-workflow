package store

import (
	"context"
	"errors"
	"time"

	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

const (
	RoleAdmin  = "admin"
	RoleMember = "member"
)

var (
	ErrInitialized = errors.New("already initialized")
	ErrLastAdmin   = errors.New("at least one active admin is required")
)

type User struct {
	Id           int64     `db:"id"`
	Username     string    `db:"username"`
	DisplayName  string    `db:"display_name"`
	PasswordHash string    `db:"password_hash"`
	Role         string    `db:"role"`
	Disabled     bool      `db:"disabled"`
	CreatedAt    time.Time `db:"created_at"`
}

type NewUser struct{ Username, DisplayName, PasswordHash, Role string }

const userCols = `id, username, display_name, password_hash, role, disabled, created_at`

func (s *Store) HasUsers(ctx context.Context) (bool, error) {
	var ok bool
	err := s.conn.QueryRowCtx(ctx, &ok, `SELECT EXISTS (SELECT 1 FROM users)`)
	return ok, err
}

// CreateFirstAdmin 只在没有任何用户时成功，否则返回 ErrInitialized。
func (s *Store) CreateFirstAdmin(ctx context.Context, n NewUser) (*User, error) {
	n.Role = RoleAdmin
	var user *User
	err := s.withUserLock(ctx, func(ctx context.Context, tx sqlx.Session) error {
		var exists bool
		if err := tx.QueryRowCtx(ctx, &exists, `SELECT EXISTS (SELECT 1 FROM users)`); err != nil {
			return err
		}
		if exists {
			return ErrInitialized
		}
		var err error
		user, err = insertUser(ctx, tx, n)
		return err
	})
	return user, err
}

func (s *Store) CreateUser(ctx context.Context, n NewUser) (*User, error) {
	return insertUser(ctx, s.conn, n)
}

func (s *Store) ListUsers(ctx context.Context) ([]User, error) {
	var users []User
	err := s.conn.QueryRowsCtx(ctx, &users, `SELECT `+userCols+` FROM users ORDER BY id`)
	return users, err
}

func (s *Store) UserByName(ctx context.Context, username string) (*User, error) {
	return queryUser(ctx, s.conn, ErrNotFound, `SELECT `+userCols+` FROM users WHERE username = $1`, username)
}

// UpdateUser 保证至少保留一个可用的管理员；停用用户时同时使其会话失效。
func (s *Store) UpdateUser(ctx context.Context, id int64, displayName, role string, disabled bool) (*User, error) {
	var user *User
	err := s.withUserLock(ctx, func(ctx context.Context, tx sqlx.Session) error {
		var err error
		user, err = queryUser(ctx, tx, ErrNotFound, `UPDATE users SET display_name = $2, role = $3, disabled = $4,
			updated_at = now() WHERE id = $1 RETURNING `+userCols, id, displayName, role, disabled)
		if err != nil {
			return err
		}
		var hasAdmin bool
		if err := tx.QueryRowCtx(ctx, &hasAdmin,
			`SELECT EXISTS (SELECT 1 FROM users WHERE role = 'admin' AND NOT disabled)`); err != nil {
			return err
		}
		if !hasAdmin {
			return ErrLastAdmin
		}
		if disabled {
			_, err = tx.ExecCtx(ctx, `DELETE FROM sessions WHERE user_id = $1`, id)
		}
		return err
	})
	if err != nil {
		return nil, err
	}
	return user, nil
}

// SetPassword 修改密码，并使除 keepSession 以外的会话失效。
func (s *Store) SetPassword(ctx context.Context, id int64, hash, keepSession string) error {
	return s.conn.TransactCtx(ctx, func(ctx context.Context, tx sqlx.Session) error {
		if _, err := queryUser(ctx, tx, ErrNotFound, `UPDATE users SET password_hash = $2, updated_at = now()
			WHERE id = $1 RETURNING `+userCols, id, hash); err != nil {
			return err
		}
		_, err := tx.ExecCtx(ctx, `DELETE FROM sessions WHERE user_id = $1 AND token_hash <> $2`, id, keepSession)
		return err
	})
}

func (s *Store) CreateSession(ctx context.Context, tokenHash string, userID int64, expires time.Time) error {
	if _, err := s.conn.ExecCtx(ctx, `DELETE FROM sessions WHERE expires_at < now()`); err != nil {
		return err
	}
	_, err := s.conn.ExecCtx(ctx, `INSERT INTO sessions (token_hash, user_id, expires_at) VALUES ($1, $2, $3)`,
		tokenHash, userID, expires)
	return err
}

// SessionUser 返回有效会话对应的可用用户，否则返回 ErrNotFound。
func (s *Store) SessionUser(ctx context.Context, tokenHash string) (*User, error) {
	if tokenHash == "" {
		return nil, ErrNotFound
	}
	return queryUser(ctx, s.conn, ErrNotFound, `SELECT `+userCols+` FROM users WHERE NOT disabled AND id =
		(SELECT user_id FROM sessions WHERE token_hash = $1 AND expires_at > now())`, tokenHash)
}

func (s *Store) DeleteSession(ctx context.Context, tokenHash string) error {
	_, err := s.conn.ExecCtx(ctx, `DELETE FROM sessions WHERE token_hash = $1`, tokenHash)
	return err
}

// withUserLock 串行执行初始化和角色变更，避免并发操作绕过数量检查。
func (s *Store) withUserLock(ctx context.Context, fn func(context.Context, sqlx.Session) error) error {
	return s.conn.TransactCtx(ctx, func(ctx context.Context, tx sqlx.Session) error {
		if _, err := tx.ExecCtx(ctx, `LOCK TABLE users IN SHARE ROW EXCLUSIVE MODE`); err != nil {
			return err
		}
		return fn(ctx, tx)
	})
}

func insertUser(ctx context.Context, s sqlx.Session, n NewUser) (*User, error) {
	return queryUser(ctx, s, ErrExists, `INSERT INTO users (username, display_name, password_hash, role)
		VALUES ($1, $2, $3, $4) ON CONFLICT (username) DO NOTHING RETURNING `+userCols,
		n.Username, n.DisplayName, n.PasswordHash, n.Role)
}

func queryUser(ctx context.Context, s sqlx.Session, none error, query string, args ...any) (*User, error) {
	var u User
	err := s.QueryRowCtx(ctx, &u, query, args...)
	if errors.Is(err, sqlx.ErrNotFound) {
		return nil, none
	}
	if err != nil {
		return nil, err
	}
	return &u, nil
}
