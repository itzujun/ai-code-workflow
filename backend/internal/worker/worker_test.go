package worker

import (
	"context"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/itzujun/ai-code-workflow/backend/internal/store"
	"github.com/itzujun/ai-code-workflow/backend/internal/testdb"
)

func gitInit(t *testing.T, withCommit bool) string {
	t.Helper()
	dir := t.TempDir()
	cmds := [][]string{{"init", "-q", "-b", "main"}}
	if withCommit {
		cmds = append(cmds, []string{"-c", "user.name=t", "-c", "user.email=t@example.com",
			"-c", "commit.gpgsign=false", "commit", "-q", "--allow-empty", "-m", "init"})
	}
	for _, args := range cmds {
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%v: %s", err, out)
		}
	}
	return dir
}

func TestCloneOutcomes(t *testing.T) {
	ctx := context.Background()
	s := store.New(testdb.New(t))
	urls := map[string]string{
		store.CloneReady:  gitInit(t, true),
		store.CloneEmpty:  gitInit(t, false),
		store.CloneFailed: filepath.Join(t.TempDir(), "missing"),
	}
	w := New(s, nil, Options{Concurrency: 2, CloneTimeout: time.Minute})
	w.Start()
	defer w.Stop()

	for want, url := range urls {
		repo, err := s.CreateRepo(ctx, store.NewRepo{GitUrl: url, CanonicalUrl: want, Kind: "backend",
			LocalPath: filepath.Join(t.TempDir(), "repo")})
		if err != nil {
			t.Fatal(err)
		}
		w.Notify()
		got := waitDone(t, s, repo.Id)
		if got.CloneStatus != want {
			t.Errorf("got %s (%s), want %s", got.CloneStatus, got.CloneError, want)
		}
		if (want == store.CloneReady) != (got.CloneError == "" && got.DefaultBranch == "main") {
			t.Errorf("%s: unexpected result %+v", want, got)
		}
	}
}

func waitDone(t *testing.T, s *store.Store, id int64) *store.Repo {
	t.Helper()
	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		r, err := s.GetRepo(context.Background(), id)
		if err != nil {
			t.Fatal(err)
		}
		if r.CloneStatus != store.ClonePending && r.CloneStatus != store.CloneCloning {
			return r
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("job did not finish")
	return nil
}
