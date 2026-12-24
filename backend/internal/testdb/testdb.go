// Package testdb 为每个测试提供独立的 PostgreSQL schema。
package testdb

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"testing"
	"time"

	"github.com/itzujun/ai-code-workflow/backend/migrations"
	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/stores/postgres"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

const defaultDSN = "postgres://127.0.0.1:5432/ai_code_workflow_test?sslmode=disable"

func New(t *testing.T) sqlx.SqlConn {
	t.Helper()
	logx.Disable()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		dsn = defaultDSN
	}
	schema := fmt.Sprintf("t_%d_%d", os.Getpid(), time.Now().UnixNano())
	admin := postgres.New(dsn)
	if _, err := admin.Exec("CREATE SCHEMA " + schema); err != nil {
		t.Fatalf("connect test database: %v", err)
	}

	u, err := url.Parse(dsn)
	if err != nil {
		t.Fatal(err)
	}
	q := u.Query()
	q.Set("search_path", schema)
	u.RawQuery = q.Encode()
	conn := postgres.New(u.String())
	db, err := conn.RawDB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = db.Close()
		if _, err := admin.Exec("DROP SCHEMA " + schema + " CASCADE"); err != nil {
			t.Errorf("drop schema: %v", err)
		}
	})
	if err := migrations.Up(context.Background(), db); err != nil {
		t.Fatal(err)
	}
	return conn
}
