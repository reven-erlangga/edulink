package biz_test

import (
	"strings"
	"testing"

	"github.com/edulink/auth/internal/feature/auth/biz"
)

// Host is the tenant authority: a body tenant that disagrees with a
// host-derived tenant is a spoof attempt and must be rejected in every env.
func TestUnitResolveTenantHostWinsAndRejectsSpoofedBody(t *testing.T) {
	cases := []struct {
		name        string
		host        string
		forwarded   string
		body        string
		production  bool
		want        string
		wantErr     bool
		errContains string
	}{
		{name: "tenant host wins over matching body", host: "demo.edulink.id", body: "demo", want: "demo"},
		{name: "spoofed body against tenant host rejected", host: "demo.edulink.id", body: "evil", wantErr: true},
		{name: "spoofed body against tenant host rejected in prod", host: "demo.edulink.id", body: "evil", production: true, wantErr: true},
		{name: "surface guru host resolves tenant label", host: "guru.demo.localhost:4323", want: "demo"},
		{name: "surface belajar host resolves tenant label", host: "belajar.yadika.edulink.id", want: "yadika"},
		{name: "dev slug.localhost resolves", host: "demo.localhost", want: "demo"},
		{name: "forwarded host used when direct host is internal", host: "auth:8102", forwarded: "demo.edulink.id", body: "demo", want: "demo"},
		{name: "forwarded host wins over spoofed body", host: "auth:8102", forwarded: "demo.edulink.id", body: "evil", wantErr: true},
		{name: "unknown login host falls through to dev body fallback", host: "login.edulink.com", body: "demo", want: "demo"},
		{name: "unknown host rejected in production without forwarded host", host: "login.edulink.com", body: "demo", production: true, wantErr: true, errContains: "host server"},
		{name: "root domain has no tenant in production", host: "edulink.id", body: "demo", production: true, wantErr: true},
		{name: "bare localhost dev body fallback", host: "localhost:8102", body: "demo", want: "demo"},
		{name: "invalid body slug rejected in dev", host: "localhost:8102", body: "EVIL!!/..", wantErr: true},
		{name: "empty everything resolves empty in dev", host: "", want: ""},
		{name: "www host is not a tenant", host: "www.edulink.id", body: "demo", want: "demo"}, // dev fallback: www yields no host tenant
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := biz.ResolveTenant(tc.host, tc.forwarded, tc.body, tc.production)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("ResolveTenant(%q,%q,%q,prod=%v) = %q, want error", tc.host, tc.forwarded, tc.body, tc.production, got)
				}
				if tc.errContains != "" && !strings.Contains(err.Error(), tc.errContains) {
					t.Fatalf("error %q does not contain %q", err.Error(), tc.errContains)
				}
				return
			}
			if err != nil {
				t.Fatalf("ResolveTenant error: %v", err)
			}
			if got != tc.want {
				t.Fatalf("ResolveTenant = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestUnitTenantFromHostUnknownHosts(t *testing.T) {
	for host, want := range map[string]string{
		"":                      "",
		"localhost":             "",
		"127.0.0.1:8102":        "",
		"edulink.id":            "",
		"login.edulink.com":     "",
		"login.localhost":       "",
		"www.edulink.id":        "",
		"admin.edulink.id":      "",
		"auth.edulink.id":       "",
		"demo.edulink.id":       "demo",
		"demo.localhost:4321":   "demo",
		"guru.demo.localhost":   "demo",
		"belajar.demo.edulink.id": "demo",
		"guru.edulink.id":       "",
		"auth:8102":             "",
	} {
		if got := biz.TenantFromHost(host); got != want {
			t.Errorf("TenantFromHost(%q) = %q, want %q", host, got, want)
		}
	}
}
