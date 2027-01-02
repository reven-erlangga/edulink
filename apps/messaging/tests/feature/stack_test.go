package feature_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"testing"
	"time"

	"github.com/go-kratos/kratos/v2/log"
	khttp "github.com/go-kratos/kratos/v2/transport/http"

	"github.com/edulink/messaging/internal/conf"
	announcementsbiz "github.com/edulink/messaging/internal/feature/announcements/biz"
	announcementsdata "github.com/edulink/messaging/internal/feature/announcements/data"
	announcementsservice "github.com/edulink/messaging/internal/feature/announcements/service"
	notificationsbiz "github.com/edulink/messaging/internal/feature/notifications/biz"
	notificationsdata "github.com/edulink/messaging/internal/feature/notifications/data"
	notificationsservice "github.com/edulink/messaging/internal/feature/notifications/service"
	"github.com/edulink/messaging/internal/server"
	"github.com/edulink/messaging/internal/shared/authctx"
	"github.com/edulink/messaging/tests/testutil"
)

type stack struct {
	t      *testing.T
	base   string
	client *http.Client
	cancel context.CancelFunc
}

func newStack(t *testing.T) *stack {
	t.Helper()
	cfg := conf.Default()
	cfg.Auth.JWTSecret = testutil.Secret
	cfg.Auth.JWTIssuer = "edulink"
	cfg.Auth.InternalSecret = "test-internal-secret"
	notifRepo := notificationsdata.NewMemoryRepository()
	annRepo := announcementsdata.NewMemoryRepository()
	notifUC := notificationsbiz.NewUsecase(notifRepo, notificationsbiz.Policy{MaxTitleLen: 200, MaxBodyLen: 5000, FetchLimit: 50})
	annUC := announcementsbiz.NewUsecase(annRepo, notifUC, announcementsbiz.Policy{MaxTitleLen: 200, MaxBodyLen: 5000, FetchLimit: 50})
	logger := log.NewStdLogger(io.Discard)
	notifSvc := notificationsservice.New(notifUC, logger)
	annSvc := announcementsservice.New(annUC, logger)
	verifier, err := authctx.NewVerifier(authctx.Config{Secret: testutil.Secret, Issuer: "edulink", Leeway: 5 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	register := func(r *khttp.Router) {
		notifSvc.Register(r)
		annSvc.Register(r)
	}
	srv := server.NewHTTPServer(cfg, verifier, logger, register, khttp.Listener(ln))
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- srv.Start(ctx) }()
	base := "http://" + ln.Addr().String()
	client := &http.Client{Timeout: 5 * time.Second}
	for i := 0; i < 100; i++ {
		resp, err := client.Get(base + "/healthz")
		if err == nil {
			resp.Body.Close()
			if resp.StatusCode == 200 {
				return &stack{t: t, base: base, client: client, cancel: cancel}
			}
		}
		time.Sleep(20 * time.Millisecond)
	}
	cancel()
	t.Fatalf("server did not start")
	return nil
}

func (s *stack) stop() {
	if s.cancel != nil {
		s.cancel()
	}
}

func (s *stack) do(method, path, token string, body any) (int, map[string]any) {
	s.t.Helper()
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			s.t.Fatal(err)
		}
		reader = bytes.NewReader(raw)
	}
	req, err := http.NewRequest(method, s.base+path, reader)
	if err != nil {
		s.t.Fatal(err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := s.client.Do(req)
	if err != nil {
		s.t.Fatalf("%s %s: %v", method, path, err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	out := map[string]any{}
	_ = json.Unmarshal(raw, &out)
	return resp.StatusCode, out
}

func (s *stack) doWithHeaders(method, path, token string, body any, headers map[string]string) (int, map[string]any) {
	s.t.Helper()
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			s.t.Fatal(err)
		}
		reader = bytes.NewReader(raw)
	}
	req, err := http.NewRequest(method, s.base+path, reader)
	if err != nil {
		s.t.Fatal(err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := s.client.Do(req)
	if err != nil {
		s.t.Fatalf("%s %s: %v", method, path, err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	out := map[string]any{}
	_ = json.Unmarshal(raw, &out)
	return resp.StatusCode, out
}

func requireStatus(t *testing.T, got int, want int, body map[string]any) {
	t.Helper()
	if got != want {
		t.Fatalf("status = %d, want %d, body=%v", got, want, body)
	}
}

func requireError(t *testing.T, status int, body map[string]any, wantStatus int, wantReason string) {
	t.Helper()
	requireStatus(t, status, wantStatus, body)
	reason, _ := body["reason"].(string)
	if reason == "" {
		reason, _ = body["code"].(string)
	}
	if reason != wantReason {
		t.Fatalf("reason = %q, want %q, body=%v", reason, wantReason, body)
	}
}
