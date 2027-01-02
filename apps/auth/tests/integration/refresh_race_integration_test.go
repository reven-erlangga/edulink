//go:build integration

package integration_test

// Integration test (real Hydra): parallel refresh with the same token over
// HTTP rotates once at Hydra and every caller receives the same active
// replacement pair — no reuse-triggered family revocation. Reuse after the
// grace window is presented to Hydra again and rejected (401).
//
// Run: pnpm test:auth:integration (requires Hydra at AUTH_E2E_HYDRA_*_URL)

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/edulink/auth/internal/feature/auth/biz"
	"github.com/edulink/auth/internal/feature/auth/data"
)

func TestIntegrationRefreshParallelAgainstRealHydra(t *testing.T) {
	h := newIntegrationHydra(t)
	baseURL := startIntegrationAuthServerWithRepo(t, h,
		data.NewMemoryUserRepository(data.DemoUsers()), nil,
		biz.WithRefreshGraceWindow(300*time.Millisecond),
	)

	status, login := postIntegrationJSON(t, baseURL+"/api/v1/auth/login", map[string]any{
		"tenant":     "demo",
		"identifier": "teacher@demo.sch.id",
		"password":   "demo-password",
		"role":       "teacher",
	})
	if status != http.StatusOK {
		t.Fatalf("login HTTP %d: %v", status, login)
	}
	refresh := fmt.Sprint(login["refresh_token"])
	if refresh == "" {
		t.Fatalf("login without refresh_token: %v", login)
	}

	const callers = 8
	statuses := make([]int, callers)
	bodies := make([]map[string]any, callers)
	errs := make([]error, callers)
	var wg sync.WaitGroup
	for i := range statuses {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			raw, _ := json.Marshal(map[string]any{"refresh_token": refresh})
			resp, err := http.Post(baseURL+"/api/v1/auth/refresh", "application/json", bytes.NewReader(raw))
			if err != nil {
				errs[i] = err
				return
			}
			defer resp.Body.Close()
			statuses[i] = resp.StatusCode
			_ = json.NewDecoder(resp.Body).Decode(&bodies[i])
		}(i)
	}
	wg.Wait()

	for i := range statuses {
		if errs[i] != nil {
			t.Fatalf("caller %d transport error: %v", i, errs[i])
		}
		if statuses[i] != http.StatusOK {
			t.Fatalf("caller %d refresh status = %d body=%v (parallel refresh must not mass-revoke)", i, statuses[i], bodies[i])
		}
		if bodies[i]["refresh_token"] == refresh || bodies[i]["access_token"] == "" {
			t.Fatalf("caller %d received no rotated pair: %v", i, bodies[i])
		}
		if bodies[i]["access_token"] != bodies[0]["access_token"] || bodies[i]["refresh_token"] != bodies[0]["refresh_token"] {
			t.Fatalf("caller %d pair differs from caller 0: %v vs %v", i, bodies[i], bodies[0])
		}
	}

	newAccess := fmt.Sprint(bodies[0]["access_token"])
	newRefresh := fmt.Sprint(bodies[0]["refresh_token"])
	if active, _ := h.introspect(t, newAccess)["active"].(bool); !active {
		t.Fatalf("replacement access token inactive at Hydra after parallel refresh: %v", h.introspect(t, newAccess))
	}
	if active, _ := h.introspect(t, newRefresh)["active"].(bool); !active {
		t.Fatalf("replacement refresh token inactive at Hydra after parallel refresh (family revoked?)")
	}
	if active, _ := h.introspect(t, refresh)["active"].(bool); active {
		t.Fatal("rotated-out refresh token should be inactive at Hydra")
	}

	// Inside the grace window the old token still resolves to the pair.
	status, graced := postIntegrationJSON(t, baseURL+"/api/v1/auth/refresh", map[string]any{"refresh_token": refresh})
	if status != http.StatusOK || fmt.Sprint(graced["refresh_token"]) != newRefresh {
		t.Fatalf("grace refresh = %d %v, want replacement pair", status, graced)
	}

	// After grace, reuse reaches Hydra and is rejected.
	time.Sleep(500 * time.Millisecond)
	status, reuse := postIntegrationJSON(t, baseURL+"/api/v1/auth/refresh", map[string]any{"refresh_token": refresh})
	if status != http.StatusUnauthorized || reuse["reason"] != "TOKEN_INVALID" {
		t.Fatalf("post-grace reuse = %d %v, want 401 TOKEN_INVALID", status, reuse)
	}
}
