package service_test

// Feature test: parallel POST /api/v1/auth/refresh with the same token over
// HTTP must rotate once at Hydra, hand every caller the same replacement
// pair, and leave that pair active (no mass revoke from reuse detection).
// Reuse after the grace window must still be rejected.

import (
	"bytes"
	"encoding/json"
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/edulink/auth/internal/conf"
	"github.com/edulink/auth/internal/feature/auth/data"
)

func postRefreshRaw(endpoint, refreshToken string) (int, map[string]any, error) {
	raw, _ := json.Marshal(map[string]any{"refresh_token": refreshToken})
	resp, err := http.Post(endpoint, "application/json", bytes.NewReader(raw))
	if err != nil {
		return 0, nil, err
	}
	defer resp.Body.Close()
	var body map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		return resp.StatusCode, nil, err
	}
	return resp.StatusCode, body, nil
}

func featureLoginRefreshToken(t *testing.T, stack *featureStack) string {
	t.Helper()
	status, login := postJSON(t, stack.baseURL+"/api/v1/auth/login", map[string]any{
		"tenant":     "demo",
		"identifier": "teacher@demo.sch.id",
		"password":   "demo-password",
		"role":       "teacher",
	})
	if status != http.StatusOK {
		t.Fatalf("login status = %d body=%v", status, login)
	}
	refresh, _ := login["refresh_token"].(string)
	if refresh == "" {
		t.Fatalf("login without refresh_token: %v", login)
	}
	return refresh
}

func TestFeatureRefreshParallelSingleFlightAndGrace(t *testing.T) {
	stack := startFeatureStack(t)
	refresh := featureLoginRefreshToken(t, stack)
	before := stack.hydra.refreshCallCount()

	const callers = 8
	statuses := make([]int, callers)
	bodies := make([]map[string]any, callers)
	errs := make([]error, callers)
	var wg sync.WaitGroup
	for i := range statuses {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			statuses[i], bodies[i], errs[i] = postRefreshRaw(stack.baseURL+"/api/v1/auth/refresh", refresh)
		}(i)
	}
	wg.Wait()

	for i := range statuses {
		if errs[i] != nil {
			t.Fatalf("caller %d transport error: %v", i, errs[i])
		}
		if statuses[i] != http.StatusOK {
			t.Fatalf("caller %d refresh status = %d body=%v", i, statuses[i], bodies[i])
		}
		if bodies[i]["refresh_token"] == refresh || bodies[i]["refresh_token"] == "" {
			t.Fatalf("caller %d did not receive a rotated token: %v", i, bodies[i])
		}
		if bodies[i]["access_token"] != bodies[0]["access_token"] || bodies[i]["refresh_token"] != bodies[0]["refresh_token"] {
			t.Fatalf("caller %d received a different pair than caller 0: %v vs %v", i, bodies[i], bodies[0])
		}
	}
	if got := stack.hydra.refreshCallCount() - before; got != 1 {
		t.Fatalf("Hydra refresh calls = %d, want exactly 1 for %d parallel callers", got, callers)
	}

	newAccess, _ := bodies[0]["access_token"].(string)
	newRefresh, _ := bodies[0]["refresh_token"].(string)
	if stack.hydra.activeToken(refresh) {
		t.Fatal("rotated-out refresh token should be inactive at Hydra")
	}
	if !stack.hydra.activeToken(newAccess) || !stack.hydra.activeToken(newRefresh) {
		t.Fatal("replacement pair must stay active: parallel refresh must not trigger reuse mass-revoke")
	}

	// Latecomer inside the grace window with the OLD token: same pair, no
	// new Hydra rotation.
	status, again := postJSON(t, stack.baseURL+"/api/v1/auth/refresh", map[string]any{"refresh_token": refresh})
	if status != http.StatusOK || again["refresh_token"] != newRefresh {
		t.Fatalf("grace refresh = %d %v, want the replacement pair", status, again)
	}
	if got := stack.hydra.refreshCallCount() - before; got != 1 {
		t.Fatalf("Hydra refresh calls after grace hit = %d, want 1", got)
	}
}

func TestFeatureRefreshReuseAfterGraceRejected(t *testing.T) {
	stack := startFeatureStackWithUsers(t, data.DemoUsers(), func(cfg *conf.Config) {
		cfg.Security.RefreshGrace = conf.Duration{Duration: 100 * time.Millisecond}
	})
	refresh := featureLoginRefreshToken(t, stack)
	before := stack.hydra.refreshCallCount()

	status, refreshed := postJSON(t, stack.baseURL+"/api/v1/auth/refresh", map[string]any{"refresh_token": refresh})
	if status != http.StatusOK {
		t.Fatalf("refresh status = %d body=%v", status, refreshed)
	}

	// Within grace the old token still resolves to the replacement.
	status, graced := postJSON(t, stack.baseURL+"/api/v1/auth/refresh", map[string]any{"refresh_token": refresh})
	if status != http.StatusOK || graced["refresh_token"] != refreshed["refresh_token"] {
		t.Fatalf("grace refresh = %d %v", status, graced)
	}
	if got := stack.hydra.refreshCallCount() - before; got != 1 {
		t.Fatalf("Hydra calls inside grace = %d, want 1", got)
	}

	// After grace the reused token is presented to Hydra again and rejected.
	time.Sleep(250 * time.Millisecond)
	status, reuse := postJSON(t, stack.baseURL+"/api/v1/auth/refresh", map[string]any{"refresh_token": refresh})
	if status != http.StatusUnauthorized || reuse["reason"] != "TOKEN_INVALID" {
		t.Fatalf("post-grace reuse = %d %v, want 401 TOKEN_INVALID", status, reuse)
	}
	if got := stack.hydra.refreshCallCount() - before; got != 2 {
		t.Fatalf("Hydra calls after grace = %d, want 2 (reuse must reach Hydra)", got)
	}
}
