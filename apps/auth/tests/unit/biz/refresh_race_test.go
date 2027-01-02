package biz_test

// Refresh race / concurrency safety: parallel refreshes with the same token
// must rotate ONCE (single-flight) and latecomers inside the grace window
// must receive the replacement pair — otherwise Hydra sees reuse of the
// rotated token and revokes the whole token family. After the grace window
// the old token is presented again so genuine reuse stays detectable.

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/edulink/auth/internal/feature/auth/biz"
	"github.com/edulink/auth/internal/feature/auth/data"
	"github.com/edulink/auth/internal/shared/apperr"
)

func newRefreshRaceUsecase(h *fakeHydra, now *time.Time, grace time.Duration) *biz.Usecase {
	repo := data.NewMemoryUserRepository(data.DemoUsers())
	return biz.NewUsecase(repo, h, "http://localhost:4444/",
		biz.WithClock(func() time.Time { return *now }),
		biz.WithRefreshGraceWindow(grace),
	)
}

func TestRefreshParallelSingleFlight(t *testing.T) {
	h := &fakeHydra{refreshGate: make(chan struct{})}
	now := time.Now()
	uc := newRefreshRaceUsecase(h, &now, 10*time.Second)

	const callers = 8
	results := make([]biz.TokenSet, callers)
	errs := make([]error, callers)
	var wg sync.WaitGroup
	for i := range results {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			results[i], errs[i] = uc.Refresh(context.Background(), biz.RefreshInput{RefreshToken: "refresh-old"})
		}(i)
	}
	// Let every caller pile onto the single flight, then release Hydra.
	time.Sleep(150 * time.Millisecond)
	close(h.refreshGate)
	wg.Wait()

	if got := atomic.LoadInt32(&h.refreshCalls); got != 1 {
		t.Fatalf("Hydra refresh calls = %d, want exactly 1 (single-flight)", got)
	}
	for i := range results {
		if errs[i] != nil {
			t.Fatalf("caller %d: %v", i, errs[i])
		}
		if results[i].AccessToken != "access-2" || results[i].RefreshToken != "refresh-2" {
			t.Fatalf("caller %d: unexpected tokens %+v", i, results[i])
		}
	}
}

func TestRefreshGraceWindowThenReuseDetected(t *testing.T) {
	h := &fakeHydra{}
	now := time.Now()
	uc := newRefreshRaceUsecase(h, &now, 10*time.Second)

	first, err := uc.Refresh(context.Background(), biz.RefreshInput{RefreshToken: "refresh-old"})
	if err != nil {
		t.Fatalf("first refresh: %v", err)
	}

	// Sequential latecomer inside grace: same pair, no new Hydra call —
	// parallel clients must not trigger a mass revoke.
	now = now.Add(9 * time.Second)
	second, err := uc.Refresh(context.Background(), biz.RefreshInput{RefreshToken: "refresh-old"})
	if err != nil {
		t.Fatalf("grace refresh: %v", err)
	}
	if second != first {
		t.Fatalf("grace pair = %+v, want %+v", second, first)
	}
	if got := atomic.LoadInt32(&h.refreshCalls); got != 1 {
		t.Fatalf("Hydra calls inside grace = %d, want 1", got)
	}

	// After grace the old token reaches Hydra again: reuse is detected
	// there and surfaces as TOKEN_INVALID (Hydra revokes the family).
	h.refreshErr = apperr.TokenInvalid()
	now = now.Add(2 * time.Second)
	_, err = uc.Refresh(context.Background(), biz.RefreshInput{RefreshToken: "refresh-old"})
	var appErr *apperr.Error
	if !errors.As(err, &appErr) || appErr.Code != "TOKEN_INVALID" {
		t.Fatalf("post-grace reuse err = %v, want TOKEN_INVALID", err)
	}
	if got := atomic.LoadInt32(&h.refreshCalls); got != 2 {
		t.Fatalf("Hydra calls after grace = %d, want 2 (reuse presented upstream)", got)
	}
}

func TestRefreshErrorNotGraceCached(t *testing.T) {
	h := &fakeHydra{refreshErr: apperr.TokenInvalid()}
	now := time.Now()
	uc := newRefreshRaceUsecase(h, &now, 10*time.Second)

	if _, err := uc.Refresh(context.Background(), biz.RefreshInput{RefreshToken: "refresh-old"}); err == nil {
		t.Fatal("expected first refresh to fail")
	}
	h.refreshErr = nil
	tokens, err := uc.Refresh(context.Background(), biz.RefreshInput{RefreshToken: "refresh-old"})
	if err != nil {
		t.Fatalf("retry after failure: %v", err)
	}
	if tokens.RefreshToken != "refresh-2" {
		t.Fatalf("retry tokens = %+v", tokens)
	}
	if got := atomic.LoadInt32(&h.refreshCalls); got != 2 {
		t.Fatalf("Hydra calls = %d, want 2 (failures are never grace-cached)", got)
	}
}

func TestRefreshNonRotatingResponseNotGraceCached(t *testing.T) {
	h := &fakeHydra{refreshResult: biz.TokenSet{AccessToken: "access-9", RefreshToken: "refresh-old", TokenType: "bearer", ExpiresIn: 900}}
	now := time.Now()
	uc := newRefreshRaceUsecase(h, &now, 10*time.Second)

	for i := 0; i < 2; i++ {
		if _, err := uc.Refresh(context.Background(), biz.RefreshInput{RefreshToken: "refresh-old"}); err != nil {
			t.Fatalf("refresh %d: %v", i, err)
		}
	}
	if got := atomic.LoadInt32(&h.refreshCalls); got != 2 {
		t.Fatalf("Hydra calls = %d, want 2 (no rotation -> nothing to grace-cache)", got)
	}
}

func TestRefreshDifferentTokensAreIndependent(t *testing.T) {
	h := &fakeHydra{}
	now := time.Now()
	uc := newRefreshRaceUsecase(h, &now, 10*time.Second)

	for _, rt := range []string{"refresh-a", "refresh-b"} {
		if _, err := uc.Refresh(context.Background(), biz.RefreshInput{RefreshToken: rt}); err != nil {
			t.Fatalf("refresh %s: %v", rt, err)
		}
	}
	if got := atomic.LoadInt32(&h.refreshCalls); got != 2 {
		t.Fatalf("Hydra calls = %d, want 2 (distinct tokens never share a flight)", got)
	}
}
