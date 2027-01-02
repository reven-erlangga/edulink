package data_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/edulink/auth/internal/conf"
	"github.com/edulink/auth/internal/feature/auth/biz"
	"github.com/edulink/auth/internal/feature/auth/data"
)

type recordedPlunkRequest struct {
	Method string
	Path   string
	Auth   string
	Body   map[string]any
}

func newFakePlunkServer(t *testing.T, handler func(w http.ResponseWriter, r *http.Request, body map[string]any)) (*httptest.Server, *[]recordedPlunkRequest) {
	t.Helper()
	var requests []recordedPlunkRequest
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		var body map[string]any
		_ = json.Unmarshal(raw, &body)
		requests = append(requests, recordedPlunkRequest{
			Method: r.Method,
			Path:   r.URL.Path,
			Auth:   r.Header.Get("Authorization"),
			Body:   body,
		})
		handler(w, r, body)
	}))
	t.Cleanup(srv.Close)
	return srv, &requests
}

func testPlunkConfig(url string) conf.PlunkConfig {
	return conf.PlunkConfig{
		BaseURL:                 url,
		APIKey:                  "sk_test_key",
		TemplateID:              "11111111-1111-4111-8111-111111111111",
		PasswordResetTemplateID: "11111111-1111-4111-8111-111111111111",
		FromEmail:               "noreply@edulink.local",
		FromName:                "EduLink",
		Timeout:                 conf.Duration{Duration: 2 * time.Second},
	}
}

func TestPlunkClientSendPasswordReset(t *testing.T) {
	srv, requests := newFakePlunkServer(t, func(w http.ResponseWriter, _ *http.Request, _ map[string]any) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"success":true,"data":{"emails":["teacher@demo.sch.id"],"timestamp":123}}`))
	})
	client := data.NewPlunkClient(testPlunkConfig(srv.URL + "/"))
	err := client.SendPasswordReset(context.Background(), biz.PasswordResetEmail{
		ToEmail:        "teacher@demo.sch.id",
		ToName:         "Demo teacher",
		Tenant:         "demo",
		ResetURL:       "http://localhost:4321/auth/reset-password?token=secret-token",
		LoginURL:       "http://localhost:4321/auth/login",
		ExpiresMinutes: 30,
	})
	if err != nil {
		t.Fatalf("SendPasswordReset: %v", err)
	}
	if len(*requests) != 1 {
		t.Fatalf("requests = %d, want 1", len(*requests))
	}
	rec := (*requests)[0]
	if rec.Method != http.MethodPost || rec.Path != "/v1/send" {
		t.Fatalf("request = %s %s", rec.Method, rec.Path)
	}
	if rec.Auth != "Bearer sk_test_key" {
		t.Fatalf("authorization = %q", rec.Auth)
	}
	if rec.Body["template"] != "11111111-1111-4111-8111-111111111111" {
		t.Fatalf("template = %v", rec.Body["template"])
	}
	to := rec.Body["to"].(map[string]any)
	if to["email"] != "teacher@demo.sch.id" {
		t.Fatalf("to = %v", to)
	}
	from := rec.Body["from"].(map[string]any)
	if from["email"] != "noreply@edulink.local" || from["name"] != "EduLink" {
		t.Fatalf("from = %v", from)
	}
	data := rec.Body["data"].(map[string]any)
	for key, want := range map[string]any{
		"name":            "Demo teacher",
		"email":           "teacher@demo.sch.id",
		"reset_url":       "http://localhost:4321/auth/reset-password?token=secret-token",
		"login_url":       "http://localhost:4321/auth/login",
		"expires_minutes": float64(30),
		"tenant":          "demo",
	} {
		entry, ok := data[key].(map[string]any)
		if !ok {
			t.Fatalf("data[%s] = %#v", key, data[key])
		}
		if entry["value"] != want {
			t.Fatalf("data[%s].value = %v, want %v", key, entry["value"], want)
		}
		if entry["persistent"] != false {
			t.Fatalf("data[%s].persistent = %v, want false", key, entry["persistent"])
		}
	}
	yearEntry, ok := data["year"].(map[string]any)
	if !ok || yearEntry["value"] != float64(time.Now().UTC().Year()) {
		t.Fatalf("data[year] = %#v, want current year", data["year"])
	}
}

func TestPlunkClientUsesDedicatedPasswordResetTemplate(t *testing.T) {
	srv, requests := newFakePlunkServer(t, func(w http.ResponseWriter, _ *http.Request, _ map[string]any) {
		_, _ = w.Write([]byte(`{"success":true}`))
	})
	cfg := testPlunkConfig(srv.URL)
	cfg.TemplateID = "generic-template"
	cfg.PasswordResetTemplateID = "reset-template-id"
	client := data.NewPlunkClient(cfg)
	if err := client.SendPasswordReset(context.Background(), biz.PasswordResetEmail{
		ToEmail: "teacher@demo.sch.id", Tenant: "demo",
		ResetURL: "http://demo.localhost:4321/auth/forgot-password?token=abc",
		LoginURL: "http://demo.localhost:4321/auth/login",
	}); err != nil {
		t.Fatalf("SendPasswordReset: %v", err)
	}
	if got := (*requests)[0].Body["template"]; got != "reset-template-id" {
		t.Fatalf("template = %v, want dedicated reset-template-id", got)
	}
}

func TestPlunkClientDefaultsDisplayName(t *testing.T) {
	srv, requests := newFakePlunkServer(t, func(w http.ResponseWriter, _ *http.Request, _ map[string]any) {
		_, _ = w.Write([]byte(`{"success":true}`))
	})
	cfg := testPlunkConfig(srv.URL)
	cfg.FromName = ""
	client := data.NewPlunkClient(cfg)
	err := client.SendPasswordReset(context.Background(), biz.PasswordResetEmail{
		ToEmail:  "user@demo.sch.id",
		Tenant:   "demo",
		ResetURL: "http://localhost:4321/auth/reset-password?token=abc",
	})
	if err != nil {
		t.Fatalf("SendPasswordReset: %v", err)
	}
	data := (*requests)[0].Body["data"].(map[string]any)
	name := data["name"].(map[string]any)
	if name["value"] != "Pengguna" {
		t.Fatalf("default name = %v, want Pengguna", name["value"])
	}
	from := (*requests)[0].Body["from"].(map[string]any)
	if _, exists := from["name"]; exists {
		t.Fatalf("empty fromName should omit from.name: %v", from)
	}
}

func TestPlunkClientErrorsDoNotLeakSecrets(t *testing.T) {
	email := biz.PasswordResetEmail{
		ToEmail:  "teacher@demo.sch.id",
		Tenant:   "demo",
		ResetURL: "http://localhost:4321/auth/reset-password?token=super-secret-token",
	}
	cases := []struct {
		name    string
		handler func(http.ResponseWriter, *http.Request)
		want    string
	}{
		{
			name: "non-2xx",
			handler: func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(http.StatusUnauthorized)
				_, _ = w.Write([]byte(`{"error":"invalid api key"}`))
			},
			want: "HTTP 401",
		},
		{
			name: "success false",
			handler: func(w http.ResponseWriter, _ *http.Request) {
				_, _ = w.Write([]byte(`{"success":false}`))
			},
			want: "not accepted",
		},
		{
			name: "invalid json",
			handler: func(w http.ResponseWriter, _ *http.Request) {
				_, _ = w.Write([]byte(`not-json`))
			},
			want: "decode response",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			srv, _ := newFakePlunkServer(t, func(w http.ResponseWriter, r *http.Request, _ map[string]any) {
				tc.handler(w, r)
			})
			client := data.NewPlunkClient(testPlunkConfig(srv.URL))
			err := client.SendPasswordReset(context.Background(), email)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("error = %v, want containing %q", err, tc.want)
			}
			for _, secret := range []string{"super-secret-token", "reset-password", "teacher@demo.sch.id", "sk_test_key"} {
				if strings.Contains(err.Error(), secret) {
					t.Fatalf("error leaked %q: %v", secret, err)
				}
			}
		})
	}
}

func TestPlunkClientTransportErrorAndTimeout(t *testing.T) {
	client := data.NewPlunkClient(testPlunkConfig("http://127.0.0.1:1"))
	err := client.SendPasswordReset(context.Background(), biz.PasswordResetEmail{
		ToEmail:  "teacher@demo.sch.id",
		ResetURL: "http://localhost:4321/auth/reset-password?token=super-secret",
	})
	if err == nil {
		t.Fatalf("expected transport error")
	}
	if strings.Contains(err.Error(), "super-secret") {
		t.Fatalf("transport error leaked token: %v", err)
	}

	release := make(chan struct{})
	slow := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-release:
		case <-r.Context().Done():
		}
	}))
	t.Cleanup(func() {
		close(release)
		slow.Close()
	})
	cfg := testPlunkConfig(slow.URL)
	cfg.Timeout = conf.Duration{Duration: 50 * time.Millisecond}
	err = data.NewPlunkClient(cfg).SendPasswordReset(context.Background(), biz.PasswordResetEmail{
		ToEmail:  "teacher@demo.sch.id",
		ResetURL: "http://localhost:4321/auth/reset-password?token=hidden",
	})
	if err == nil {
		t.Fatalf("expected timeout error")
	}
	var netErr interface{ Timeout() bool }
	if !errors.As(err, &netErr) && !strings.Contains(err.Error(), "timeout") && !strings.Contains(err.Error(), "deadline") {
		t.Fatalf("expected timeout-like error, got %v", err)
	}
}
