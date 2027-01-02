package metrics_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/edulink/auth/internal/shared/metrics"
)

func TestRegistryCountsLabelledCounters(t *testing.T) {
	registry := metrics.NewRegistry()
	registry.LoginFailed("bad_credentials")
	registry.LoginFailed("bad_credentials")
	registry.LoginFailed("account_locked")
	registry.Lockout()
	registry.RateLimited("login")

	if got := registry.Value(metrics.MetricLoginFailed, map[string]string{"reason": "bad_credentials"}); got != 2 {
		t.Fatalf("bad_credentials count = %d", got)
	}
	if got := registry.Value(metrics.MetricLoginFailed, map[string]string{"reason": "account_locked"}); got != 1 {
		t.Fatalf("account_locked count = %d", got)
	}
	if got := registry.Value(metrics.MetricLockout, nil); got != 1 {
		t.Fatalf("lockout count = %d", got)
	}
	if got := registry.Value(metrics.MetricRateLimited, map[string]string{"scope": "login"}); got != 1 {
		t.Fatalf("rate limit count = %d", got)
	}
}

func TestRegistryRendersPrometheusText(t *testing.T) {
	registry := metrics.NewRegistry()
	registry.LoginFailed("bad_credentials")
	registry.Lockout()

	output := registry.Render()
	for _, want := range []string{
		"# HELP " + metrics.MetricLoginFailed,
		"# TYPE " + metrics.MetricLoginFailed + " counter",
		`edulink_auth_login_failed_total{reason="bad_credentials"} 1`,
		"# TYPE " + metrics.MetricLockout + " counter",
		"edulink_auth_account_lockout_total 1",
	} {
		if !strings.Contains(output, want) {
			t.Fatalf("render missing %q:\n%s", want, output)
		}
	}

	recorder := httptest.NewRecorder()
	registry.Handler().ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	if recorder.Code != http.StatusOK {
		t.Fatalf("handler status = %d", recorder.Code)
	}
	if !strings.Contains(recorder.Header().Get("Content-Type"), "text/plain") {
		t.Fatalf("content type = %q", recorder.Header().Get("Content-Type"))
	}
}

func TestRegistryIsConcurrentSafe(t *testing.T) {
	registry := metrics.NewRegistry()
	var wg sync.WaitGroup
	for i := 0; i < 50; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 20; j++ {
				registry.LoginFailed("bad_credentials")
				_ = registry.Render()
			}
		}()
	}
	wg.Wait()
	if got := registry.Value(metrics.MetricLoginFailed, map[string]string{"reason": "bad_credentials"}); got != 1000 {
		t.Fatalf("concurrent count = %d, want 1000", got)
	}
}

func TestNilRegistryIsSafe(t *testing.T) {
	var registry *metrics.Registry
	registry.LoginFailed("bad_credentials")
	registry.Lockout()
	registry.RateLimited("login")
	if got := registry.Value(metrics.MetricLoginFailed, nil); got != 0 {
		t.Fatalf("nil registry count = %d", got)
	}
	if output := registry.Render(); output != "" {
		t.Fatalf("nil registry render = %q", output)
	}
}
