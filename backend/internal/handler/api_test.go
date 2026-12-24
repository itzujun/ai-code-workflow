package handler_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/itzujun/ai-code-workflow/backend/internal/agent"
	"github.com/itzujun/ai-code-workflow/backend/internal/apperr"
	"github.com/itzujun/ai-code-workflow/backend/internal/config"
	"github.com/itzujun/ai-code-workflow/backend/internal/forge"
	"github.com/itzujun/ai-code-workflow/backend/internal/gitops"
	"github.com/itzujun/ai-code-workflow/backend/internal/handler"
	"github.com/itzujun/ai-code-workflow/backend/internal/proc"
	"github.com/itzujun/ai-code-workflow/backend/internal/store"
	"github.com/itzujun/ai-code-workflow/backend/internal/svc"
	"github.com/itzujun/ai-code-workflow/backend/internal/testdb"
	"github.com/itzujun/ai-code-workflow/backend/internal/types"
	"github.com/zeromicro/go-zero/core/conf"
	"github.com/zeromicro/go-zero/rest"
	"github.com/zeromicro/go-zero/rest/httpx"
)

type client struct {
	t       *testing.T
	h       *rest.Serverless
	cookies []*http.Cookie
}

// newAPI 不启动 worker，因此测试不会访问网络。
func newAPI(t *testing.T) (*client, *store.Store) {
	t.Helper()
	c, svcCtx := newAPIWith(t, nil)
	return c, svcCtx.Store
}

func newAPIWith(t *testing.T, runner agent.Runner) (*client, *svc.ServiceContext) {
	t.Helper()
	s := store.New(testdb.New(t))
	var c config.Config
	if err := conf.LoadFromYamlBytes([]byte("Name: test\nHost: 127.0.0.1\nPort: 1\nDataSource: x\nAllowedOrigins: []\nWorker:\n  PollInterval: 10ms\nAI: {}\nLog:\n  Level: severe\n"), &c); err != nil {
		t.Fatal(err)
	}
	server := rest.MustNewServer(c.RestConf)
	httpx.SetErrorHandlerCtx(apperr.Handle)
	var f forge.Forge
	if r, ok := runner.(*fakeRunner); ok {
		f = &r.forge
	}
	svcCtx := svc.New(c, s, runner, f, proc.Tracker{}, t.TempDir())
	handler.RegisterHandlers(server, svcCtx)
	h, err := rest.NewServerless(server)
	if err != nil {
		t.Fatal(err)
	}
	return &client{t: t, h: h}, svcCtx
}

func (c *client) call(method, path, body string, out any) int {
	c.t.Helper()
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	for _, ck := range c.cookies {
		r.AddCookie(ck)
	}
	w := httptest.NewRecorder()
	c.h.Serve(w, r)
	if got := w.Result().Cookies(); len(got) > 0 {
		c.cookies = got
	}
	if out != nil {
		if err := json.Unmarshal(w.Body.Bytes(), out); err != nil {
			c.t.Fatalf("%s %s: %v: %s", method, path, err, w.Body)
		}
	}
	return w.Code
}

// other 返回同一服务上尚未登录的另一个浏览器。
func (c *client) other() *client { return &client{t: c.t, h: c.h} }

func (c *client) want(status int, method, path, body string) {
	c.t.Helper()
	if code := c.call(method, path, body, nil); code != status {
		c.t.Fatalf("%s %s: got %d, want %d", method, path, code, status)
	}
}

const setupBody = `{"username":"Admin","display_name":"管理员","password":"password-1"}`

func TestRepoAPI(t *testing.T) {
	api, _ := newAPI(t)
	api.want(200, "POST", "/api/auth/setup", setupBody)
	call := api.call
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

func TestSetupLoginAndPassword(t *testing.T) {
	a, _ := newAPI(t)
	a.want(401, "GET", "/api/repos", "")
	var st types.AuthStatusResp
	if a.call("GET", "/api/auth/status", "", &st); st.Initialized || st.User != nil {
		t.Fatalf("status before setup %+v", st)
	}
	a.want(400, "POST", "/api/auth/setup", `{"username":"admin","display_name":"x","password":"short"}`)
	a.want(200, "POST", "/api/auth/setup", setupBody)
	if ck := a.cookies[0]; !ck.HttpOnly || ck.SameSite != http.SameSiteStrictMode {
		t.Fatalf("unsafe cookie %+v", ck)
	}
	a.want(409, "POST", "/api/auth/setup", setupBody)
	if a.call("GET", "/api/auth/status", "", &st); !st.Initialized || st.User == nil || st.User.Role != "admin" {
		t.Fatalf("status after setup %+v", st)
	}

	b := a.other()
	b.want(400, "POST", "/api/auth/login", `{"username":"admin","password":"wrong-password"}`)
	b.want(400, "POST", "/api/auth/login", `{"username":"nobody","password":"password-1"}`)
	b.want(200, "POST", "/api/auth/login", `{"username":" ADMIN ","password":"password-1"}`)
	a.want(400, "PUT", "/api/auth/password", `{"old_password":"wrong-password","new_password":"password-2"}`)
	a.want(200, "PUT", "/api/auth/password", `{"old_password":"password-1","new_password":"password-2"}`)
	a.want(200, "GET", "/api/repos", "")
	b.want(401, "GET", "/api/repos", "") // 其他会话已失效
	old := a.other()
	old.cookies = a.cookies
	a.want(200, "POST", "/api/auth/logout", "")
	old.want(401, "GET", "/api/repos", "") // 退出后旧 Cookie 不能再用
}

func TestUserManagementAndPermissions(t *testing.T) {
	admin, _ := newAPI(t)
	admin.want(200, "POST", "/api/auth/setup", setupBody)
	create := `{"username":"dev","display_name":"开发","password":"password-1","role":"member"}`
	admin.want(200, "POST", "/api/users", create)
	admin.want(409, "POST", "/api/users", create)

	dev := admin.other()
	login := `{"username":"dev","password":"password-1"}`
	dev.want(200, "POST", "/api/auth/login", login)
	dev.want(200, "GET", "/api/repos", "")
	for _, r := range [][2]string{{"GET", "/api/users"}, {"POST", "/api/users"}, {"PUT", "/api/users/1"},
		{"POST", "/api/users/1/password"}, {"POST", "/api/repos"}, {"PUT", "/api/repos/1"},
		{"POST", "/api/repos/1/clone"}, {"PUT", "/api/repos/1/branch"}} {
		dev.want(403, r[0], r[1], "{}")
	}

	admin.want(409, "PUT", "/api/users/1", `{"display_name":"管理员","role":"member","disabled":false}`)
	admin.want(409, "PUT", "/api/users/1", `{"display_name":"管理员","role":"admin","disabled":true}`)
	admin.want(200, "GET", "/api/users", "") // 失败的修改没有生效
	admin.want(200, "PUT", "/api/users/2", `{"display_name":"开发","role":"member","disabled":true}`)
	dev.want(401, "GET", "/api/repos", "")
	dev.want(403, "POST", "/api/auth/login", login)
	admin.want(200, "PUT", "/api/users/2", `{"display_name":"开发","role":"member","disabled":false}`)
	admin.want(200, "POST", "/api/users/2/password", `{"password":"password-2"}`)
	dev.want(400, "POST", "/api/auth/login", login)
	admin.want(404, "POST", "/api/users/99/password", `{"password":"password-2"}`)
}

func TestSwitchBranch(t *testing.T) {
	api, s := newAPI(t)
	api.want(200, "POST", "/api/auth/setup", setupBody)
	src, dest := t.TempDir(), filepath.Join(t.TempDir(), "repo")
	git := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-c", "user.name=t", "-c", "user.email=t@example.com", "-c", "commit.gpgsign=false"}, args...)...)
		cmd.Dir = src
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %s", args, out)
		}
	}
	git("init", "-q", "-b", "main")
	git("commit", "-q", "--allow-empty", "-m", "init")
	git("branch", "feat/v1.0")

	ctx := t.Context()
	if _, err := s.CreateRepo(ctx, store.NewRepo{GitUrl: src, CanonicalUrl: "x", Kind: "backend", LocalPath: dest}); err != nil {
		t.Fatal(err)
	}
	api.want(409, "GET", "/api/repos/1/branches", "") // 尚未克隆
	job, err := s.ClaimJob(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := gitops.Clone(ctx, src, dest); err != nil {
		t.Fatal(err)
	}
	if err := s.FinishClone(ctx, job, store.CloneReady, "main", ""); err != nil {
		t.Fatal(err)
	}

	var br types.BranchesResp
	if api.call("GET", "/api/repos/1/branches", "", &br); br.Current != "main" || !slices.Equal(br.Items, []string{"feat/v1.0", "main"}) {
		t.Fatalf("branches %+v", br)
	}
	api.want(400, "PUT", "/api/repos/1/branch", `{"branch":"--orphan"}`)
	// 切换时应取得远程的最新提交
	git("switch", "-q", "feat/v1.0")
	if err := os.WriteFile(filepath.Join(src, "go.mod"), []byte("module x\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	git("add", ".")
	git("commit", "-q", "-m", "add module")
	var repo types.Repo
	for _, b := range []string{"feat/v1.0", "main", "feat/v1.0"} {
		if code := api.call("PUT", "/api/repos/1/branch", `{"branch":"`+b+`"}`, &repo); code != 200 || repo.CurrentBranch != b || repo.DefaultBranch != "main" {
			t.Fatalf("switch to %s: %d %+v", b, code, repo)
		}
	}
	if repo.Suggested.TestCmd != "go test ./..." {
		t.Fatalf("suggestion does not follow the branch: %+v", repo.Suggested)
	}

	// 从指定分支新建：远程出现新分支，内容来自来源分支
	for body, want := range map[string]int{
		`{"branch":"main","from":"feat/v1.0"}`: 409,
		`{"branch":"new","from":"missing"}`:    400,
		`{"branch":"bad..name","from":"main"}`: 400,
		`{"branch":"-x","from":"main"}`:        400,
	} {
		api.want(want, "PUT", "/api/repos/1/branch", body)
	}
	if code := api.call("PUT", "/api/repos/1/branch", `{"branch":"feat/new","from":"main"}`, &repo); code != 200 || repo.CurrentBranch != "feat/new" {
		t.Fatalf("create branch: %d %+v", code, repo)
	}
	if repo.Suggested.TestCmd != "" {
		t.Fatal("new branch was not created from main")
	}
	git("show-ref", "--verify", "refs/heads/feat/new")
}
