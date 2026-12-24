package gitops

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func git(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-c", "user.name=t", "-c", "user.email=t@example.com", "-c", "commit.gpgsign=false"}, args...)...)
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

func remote(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	git(t, dir, "init", "-q", "-b", "trunk")
	git(t, dir, "commit", "-q", "--allow-empty", "-m", "init")
	return dir
}

func TestDefaultBranch(t *testing.T) {
	got, err := DefaultBranch(context.Background(), remote(t))
	if err != nil || got != "trunk" {
		t.Fatalf("got %q, %v", got, err)
	}
}

func TestDefaultBranchEmptyAndMissing(t *testing.T) {
	empty := t.TempDir()
	git(t, empty, "init", "-q")
	if _, err := DefaultBranch(context.Background(), empty); !errors.Is(err, ErrEmptyRepo) {
		t.Fatalf("empty repo: %v", err)
	}
	_, err := DefaultBranch(context.Background(), filepath.Join(t.TempDir(), "none"))
	if err == nil || errors.Is(err, ErrEmptyRepo) {
		t.Fatalf("missing repo: %v", err)
	}
}

func TestCloneThenReuse(t *testing.T) {
	src, dest := remote(t), filepath.Join(t.TempDir(), "a", "b")
	for range 2 {
		if err := Clone(context.Background(), src, dest); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := os.Stat(filepath.Join(dest, ".git")); err != nil {
		t.Fatal(err)
	}
	entries, _ := os.ReadDir(filepath.Dir(dest))
	if len(entries) != 1 {
		t.Fatalf("temporary directory left behind: %v", entries)
	}
}

func TestCloneKeepsUnknownDirectory(t *testing.T) {
	dest := t.TempDir()
	file := filepath.Join(dest, "keep.txt")
	if err := os.WriteFile(file, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := Clone(context.Background(), remote(t), dest); err == nil {
		t.Fatal("expected an error")
	}
	if _, err := os.Stat(file); err != nil {
		t.Fatal("existing file was removed")
	}
}

func TestCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := DefaultBranch(ctx, remote(t)); !errors.Is(err, context.Canceled) {
		t.Fatalf("got %v", err)
	}
}

func TestRedact(t *testing.T) {
	got := Redact("fatal https://user:secret@github.com/a/b ghp_" + strings.Repeat("a", 36))
	if strings.Contains(got, "secret") || strings.Contains(got, "ghp_") {
		t.Fatalf("not redacted: %s", got)
	}
}
