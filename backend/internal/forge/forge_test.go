package forge

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func fake(t *testing.T, script string) GitHub {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "gh")
	if err := os.WriteFile(bin, []byte("#!/bin/sh\n"+script), 0o700); err != nil {
		t.Fatal(err)
	}
	return GitHub{Bin: bin}
}

func TestGetPRNormalizesChecks(t *testing.T) {
	g := fake(t, `echo '{"number":3,"url":"u","state":"MERGED","headRefOid":"h","mergeable":"UNKNOWN","mergeCommit":{"oid":"m"},"statusCheckRollup":[
{"name":"a","status":"COMPLETED","conclusion":"SKIPPED"},{"name":"b","status":"IN_PROGRESS"},{"name":"c","status":"COMPLETED","conclusion":"FAILURE"},
{"context":"d","state":"PENDING"},{"context":"e","state":"SUCCESS"},{"context":"f","state":"ERROR"}]}'`)
	p, err := g.GetPR(t.Context(), "github.com/a/b", 3)
	if err != nil {
		t.Fatal(err)
	}
	var states []string
	for _, c := range p.Checks {
		states = append(states, c.Name+"="+c.State)
	}
	if got := strings.Join(states, " "); p.MergeSha != "m" || got != "a=passed b=pending c=failed d=pending e=passed f=failed" {
		t.Fatalf("%+v %s", p, got)
	}
}

func TestFindAndErrors(t *testing.T) {
	if p, err := fake(t, `echo '[]'`).FindPR(t.Context(), "github.com/a/b", "h", "b"); p != nil || err != nil {
		t.Fatalf("%v %v", p, err)
	}
	err := fake(t, `echo "bad ghp_abcdefghijklmnopqrstuvwxyz" >&2; exit 1`).Merge(t.Context(), "r", 1, "s", "t")
	if err == nil || strings.Contains(err.Error(), "ghp_") {
		t.Fatalf("got %v", err)
	}
	if err := (GitHub{Bin: "no-such-gh"}).Merge(t.Context(), "r", 1, "s", "t"); err == nil || !strings.Contains(err.Error(), "gh auth login") {
		t.Fatalf("got %v", err)
	}
}
