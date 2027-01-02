// Package metrics provides a dependency-free Prometheus counter registry for
// the auth service. Only counters required by the auth audit/observability
// contract are exposed; the registry stays in-process and is rendered at
// `/metrics` for internal scraping.
package metrics

import (
	"fmt"
	"net/http"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
)

// Canonical metric names. Keep these stable: dashboards and alerts reference
// them directly.
const (
	MetricLoginFailed = "edulink_auth_login_failed_total"
	MetricLockout     = "edulink_auth_account_lockout_total"
	MetricRateLimited = "edulink_auth_rate_limited_total"
)

var help = map[string]string{
	MetricLoginFailed: "Auth login attempts rejected, labelled by reason.",
	MetricLockout:     "Auth accounts locked out after repeated failed attempts.",
	MetricRateLimited: "Auth requests rejected by an IP or account rate limit.",
}

type sample struct {
	labels map[string]string
	value  atomic.Uint64
}

// Registry is a concurrency-safe counter registry. The zero value is not
// usable; construct it with NewRegistry.
type Registry struct {
	mu     sync.RWMutex
	series map[string][]*sample
}

// NewRegistry returns an empty counter registry.
func NewRegistry() *Registry {
	return &Registry{series: make(map[string][]*sample)}
}

// Inc increments the named counter for the given label set.
func (r *Registry) Inc(name string, labels map[string]string) {
	if r == nil || name == "" {
		return
	}
	cloned := cloneLabels(labels)
	key := labelKey(cloned)

	r.mu.RLock()
	for _, item := range r.series[name] {
		if labelKey(item.labels) == key {
			r.mu.RUnlock()
			item.value.Add(1)
			return
		}
	}
	r.mu.RUnlock()

	r.mu.Lock()
	defer r.mu.Unlock()
	for _, item := range r.series[name] {
		if labelKey(item.labels) == key {
			item.value.Add(1)
			return
		}
	}
	item := &sample{labels: cloned}
	item.value.Store(1)
	r.series[name] = append(r.series[name], item)
}

// Value returns the current counter value for a metric and label set.
func (r *Registry) Value(name string, labels map[string]string) uint64 {
	if r == nil {
		return 0
	}
	key := labelKey(labels)
	r.mu.RLock()
	defer r.mu.RUnlock()
	for _, item := range r.series[name] {
		if labelKey(item.labels) == key {
			return item.value.Load()
		}
	}
	return 0
}

// LoginFailed records a rejected login attempt.
func (r *Registry) LoginFailed(reason string) {
	r.Inc(MetricLoginFailed, map[string]string{"reason": reason})
}

// Lockout records a new account lockout.
func (r *Registry) Lockout() {
	r.Inc(MetricLockout, nil)
}

// RateLimited records a rate-limit rejection. Scope is `login`,
// `password_reset_ip`, or `password_reset_account`.
func (r *Registry) RateLimited(scope string) {
	r.Inc(MetricRateLimited, map[string]string{"scope": scope})
}

// Render returns the registry in Prometheus text exposition format.
func (r *Registry) Render() string {
	if r == nil {
		return ""
	}
	r.mu.RLock()
	defer r.mu.RUnlock()

	names := make([]string, 0, len(r.series))
	for name := range r.series {
		if len(r.series[name]) > 0 {
			names = append(names, name)
		}
	}
	sort.Strings(names)

	var b strings.Builder
	for _, name := range names {
		description := help[name]
		if description == "" {
			description = "Auth service counter."
		}
		fmt.Fprintf(&b, "# HELP %s %s\n", name, description)
		fmt.Fprintf(&b, "# TYPE %s counter\n", name)
		samples := append([]*sample(nil), r.series[name]...)
		sort.Slice(samples, func(i, j int) bool {
			return labelKey(samples[i].labels) < labelKey(samples[j].labels)
		})
		for _, item := range samples {
			fmt.Fprintf(&b, "%s%s %d\n", name, formatLabels(item.labels), item.value.Load())
		}
	}
	return b.String()
}

// Handler serves the Prometheus text exposition for internal scraping.
func (r *Registry) Handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		_, _ = w.Write([]byte(r.Render()))
	})
}

func cloneLabels(labels map[string]string) map[string]string {
	if len(labels) == 0 {
		return nil
	}
	cloned := make(map[string]string, len(labels))
	for key, value := range labels {
		cloned[key] = value
	}
	return cloned
}

func labelKey(labels map[string]string) string {
	if len(labels) == 0 {
		return ""
	}
	keys := make([]string, 0, len(labels))
	for key := range labels {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	var b strings.Builder
	for _, key := range keys {
		b.WriteString(key)
		b.WriteString("=")
		b.WriteString(labels[key])
		b.WriteString(";")
	}
	return b.String()
}

func formatLabels(labels map[string]string) string {
	if len(labels) == 0 {
		return ""
	}
	keys := make([]string, 0, len(labels))
	for key := range labels {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, key := range keys {
		parts = append(parts, fmt.Sprintf(`%s="%s"`, key, escapeLabel(labels[key])))
	}
	return "{" + strings.Join(parts, ",") + "}"
}

func escapeLabel(value string) string {
	value = strings.ReplaceAll(value, `\`, `\\`)
	value = strings.ReplaceAll(value, "\n", `\n`)
	return strings.ReplaceAll(value, `"`, `\"`)
}
