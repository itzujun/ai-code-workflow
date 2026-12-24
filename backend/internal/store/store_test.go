package store_test

import (
	"context"
	"errors"
	"sync"
	"testing"

	"github.com/itzujun/ai-code-workflow/backend/internal/store"
	"github.com/itzujun/ai-code-workflow/backend/internal/testdb"
)

var sample = store.NewRepo{GitUrl: "u", CanonicalUrl: "github.com/a/b", Kind: "backend", LocalPath: "/x", RiskRules: []string{"auth"}}

func TestCreateRejectsDuplicate(t *testing.T) {
	ctx, s := context.Background(), store.New(testdb.New(t))
	r, err := s.CreateRepo(ctx, sample)
	if err != nil {
		t.Fatal(err)
	}
	if r.CloneStatus != store.ClonePending || r.RiskRules != `["auth"]` || !r.CommitDocs {
		t.Fatalf("unexpected repo %+v", r)
	}
	if _, err := s.CreateRepo(ctx, sample); !errors.Is(err, store.ErrExists) {
		t.Fatalf("got %v", err)
	}
}

func TestJobClaimedOnce(t *testing.T) {
	ctx, s := context.Background(), store.New(testdb.New(t))
	if _, err := s.CreateRepo(ctx, sample); err != nil {
		t.Fatal(err)
	}
	var (
		wg      sync.WaitGroup
		mu      sync.Mutex
		claimed int
	)
	for range 8 {
		wg.Go(func() {
			job, err := s.ClaimJob(ctx)
			mu.Lock()
			defer mu.Unlock()
			if err != nil {
				t.Error(err)
			}
			if job != nil {
				claimed++
			}
		})
	}
	wg.Wait()
	if claimed != 1 {
		t.Fatalf("claimed %d times", claimed)
	}
}

func TestInterruptedThenRetry(t *testing.T) {
	ctx, s := context.Background(), store.New(testdb.New(t))
	r, err := s.CreateRepo(ctx, sample)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.RetryClone(ctx, r.Id); !errors.Is(err, store.ErrState) {
		t.Fatalf("retry while pending: %v", err)
	}
	if _, err := s.ClaimJob(ctx); err != nil {
		t.Fatal(err)
	}
	if err := s.FailInterrupted(ctx); err != nil {
		t.Fatal(err)
	}
	if r, _ = s.GetRepo(ctx, r.Id); r.CloneStatus != store.CloneFailed || r.CloneError == "" {
		t.Fatalf("unexpected repo %+v", r)
	}
	if r, err = s.RetryClone(ctx, r.Id); err != nil || r.CloneStatus != store.ClonePending || r.CloneError != "" {
		t.Fatalf("retry: %+v, %v", r, err)
	}
	if job, err := s.ClaimJob(ctx); err != nil || job == nil {
		t.Fatalf("retry was not queued: %v", err)
	}
	if _, err := s.RetryClone(ctx, 999); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("missing repo: %v", err)
	}
}
