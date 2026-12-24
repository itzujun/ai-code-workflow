package handler_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/itzujun/ai-code-workflow/backend/internal/apperr"
	"github.com/itzujun/ai-code-workflow/backend/internal/config"
	"github.com/itzujun/ai-code-workflow/backend/internal/handler"
	"github.com/itzujun/ai-code-workflow/backend/internal/store"
	"github.com/itzujun/ai-code-workflow/backend/internal/svc"
	"github.com/itzujun/ai-code-workflow/backend/internal/testdb"
	"github.com/itzujun/ai-code-workflow/backend/internal/types"
	"github.com/itzujun/ai-code-workflow/backend/internal/worker"
	"github.com/zeromicro/go-zero/core/conf"
	"github.com/zeromicro/go-zero/rest"
	"github.com/zeromicro/go-zero/rest/httpx"
)

// newAPI 不启动 worker，因此测试不会访问网络。
func newAPI(t *testing.T) func(method, path, body string, out any) int {
	t.Helper()
	s := store.New(testdb.New(t))
	var c config.Config
	if err := conf.LoadFromYamlBytes([]byte("Name: test\nHost: 127.0.0.1\nPort: 1\nDataSource: x\nAllowedOrigins: []\nWorker: {}\n"), &c); err != nil {
		t.Fatal(err)
	}
	server := rest.MustNewServer(c.RestConf)
	httpx.SetErrorHandlerCtx(apperr.Handle)
	handler.RegisterHandlers(server, &svc.ServiceContext{
		Config: c, Store: s, Worker: worker.New(s, 1, time.Minute), ReposDir: t.TempDir(),
	})
	h, err := rest.NewServerless(server)
	if err != nil {
		t.Fatal(err)
	}
	return func(method, path, body string, out any) int {
		t.Helper()
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		h.Serve(w, r)
		if out != nil {
			if err := json.Unmarshal(w.Body.Bytes(), out); err != nil {
				t.Fatalf("%s %s: %v: %s", method, path, err, w.Body)
			}
		}
		return w.Code
	}
}

func TestRepoAPI(t *testing.T) {
	call := newAPI(t)
	var repo types.Repo
	if code := call("POST", "/api/repos", `{"git_url":"https://github.com/Acme/Web","kind":"frontend"}`, &repo); code != http.StatusOK {
		t.Fatalf("create: %d", code)
	}
	if repo.CanonicalUrl != "github.com/acme/web" || repo.CloneStatus != "pending" || len(repo.RiskRules) == 0 {
		t.Fatalf("unexpected repo %+v", repo)
	}

	var e apperr.Body
	if code := call("POST", "/api/repos", `{"git_url":"git@github.com:acme/web.git","kind":"backend"}`, &e); code != 409 || e.Code != "repo_exists" {
		t.Fatalf("duplicate: %d %+v", code, e)
	}
	if code := call("POST", "/api/repos", `{"git_url":"https://t@github.com/a/b","kind":"backend"}`, &e); code != 400 || e.Code != "invalid_git_url" {
		t.Fatalf("credentials: %d %+v", code, e)
	}
	if code := call("POST", "/api/repos", `{"git_url":"https://github.com/a/b","kind":"other"}`, &e); code != 400 || e.Code != "invalid_request" {
		t.Fatalf("kind: %d %+v", code, e)
	}

	update := `{"kind":"fullstack","build_cmd":"","lint_cmd":"","test_cmd":" go test ./... ","scan_cmd":"","risk_rules":["auth"," auth ",""],"commit_docs":false}`
	if code := call("PUT", "/api/repos/1", update, &repo); code != 200 {
		t.Fatalf("update: %d", code)
	}
	if repo.Kind != "fullstack" || repo.TestCmd != "go test ./..." || len(repo.RiskRules) != 1 || repo.CommitDocs {
		t.Fatalf("unexpected update %+v", repo)
	}
	if code := call("PUT", "/api/repos/99", update, &e); code != 404 {
		t.Fatalf("update missing: %d", code)
	}
	if code := call("POST", "/api/repos/1/clone", "", &e); code != 409 || e.Code != "clone_not_retryable" {
		t.Fatalf("retry pending: %d %+v", code, e)
	}

	var list types.ListReposResp
	if code := call("GET", "/api/repos", "", &list); code != 200 || len(list.Items) != 1 {
		t.Fatalf("list: %d %+v", code, list)
	}
}
