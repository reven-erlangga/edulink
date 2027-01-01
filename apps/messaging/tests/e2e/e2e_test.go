//go:build e2e

package e2e_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"os"
	"testing"
	"time"

	"github.com/go-kratos/kratos/v2/log"
	khttp "github.com/go-kratos/kratos/v2/transport/http"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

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

func dbURL() string {
	if v := os.Getenv("MESSAGING_E2E_DATABASE_URL"); v != "" {
		return v
	}
	return "postgres://messaging:messaging@127.0.0.1:5440/edulink_messaging?sslmode=disable"
}

func setupPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	url := dbURL()
	migration, err := os.ReadFile("../../migrations/0001_init.sql")
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		t.Fatal(err)
	}
	cfg.ConnConfig.DefaultQueryExecMode = pgx.QueryExecModeSimpleProtocol
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		t.Skipf("postgres not reachable: %v", err)
	}
	if _, err := pool.Exec(ctx, string(migration)); err != nil {
		pool.Close()
		t.Fatalf("apply migration: %v", err)
	}
	if _, err := pool.Exec(ctx, `TRUNCATE notif, ann`); err != nil {
		pool.Close()
		t.Fatalf("truncate: %v", err)
	}
	return pool
}

func TestMessagingE2EWithPostgres(t *testing.T) {
	pool := setupPool(t)
	defer pool.Close()
	cfg := conf.Default()
	cfg.Auth.JWTSecret = testutil.Secret
	cfg.Auth.JWTIssuer = "edulink"
	notifRepo := notificationsdata.NewPostgresRepository(pool)
	annRepo := announcementsdata.NewPostgresRepository(pool)
	notifUC := notificationsbiz.NewUsecase(notifRepo, notificationsbiz.Policy{MaxTitleLen: 200, MaxBodyLen: 5000, FetchLimit: 50})
	annUC := announcementsbiz.NewUsecase(annRepo, notifUC, announcementsbiz.Policy{MaxTitleLen: 200, MaxBodyLen: 5000, FetchLimit: 50})
	logger := log.NewStdLogger(io.Discard)
	notifSvc := notificationsservice.New(notifUC, logger)
	annSvc := announcementsservice.New(annUC, logger)
	verifier, _ := authctx.NewVerifier(authctx.Config{Secret: testutil.Secret, Issuer: "edulink"})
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
	defer cancel()
	go func() { _ = srv.Start(ctx) }()
	base := "http://" + ln.Addr().String()
	client := &http.Client{Timeout: 5 * time.Second}
	for i := 0; i < 100; i++ {
		if resp, err := client.Get(base + "/healthz"); err == nil {
			resp.Body.Close()
			if resp.StatusCode == 200 {
				break
			}
		}
		time.Sleep(20 * time.Millisecond)
	}

	do := func(method, path, token string, body any) (int, map[string]any) {
		t.Helper()
		var reader io.Reader
		if body != nil {
			raw, _ := json.Marshal(body)
			reader = bytes.NewReader(raw)
		}
		req, _ := http.NewRequest(method, base+path, reader)
		if body != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		resp, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		raw, _ := io.ReadAll(resp.Body)
		out := map[string]any{}
		_ = json.Unmarshal(raw, &out)
		return resp.StatusCode, out
	}

	owner := testutil.OwnerToken()
	teacher := testutil.TeacherToken()
	student := testutil.StudentToken()
	status, body := do("POST", "/api/v1/notifications", teacher, map[string]any{
		"user_id": testutil.StudentID, "title": "Ujian", "body": "Besok UTS", "category": "exam", "link": "/exams/1",
	})
	if status != 201 {
		t.Fatalf("create notif status=%d body=%v", status, body)
	}
	status, list := do("GET", "/api/v1/notifications", student, nil)
	if status != 200 || len(list["items"].([]any)) != 1 {
		t.Fatalf("list notif status=%d body=%v", status, list)
	}
	status, _ = do("POST", "/api/v1/notifications/read-all", student, nil)
	if status != 200 {
		t.Fatalf("read-all status=%d", status)
	}

	// Announcement creation + fan-out + visibility + DB persistence.
	status, body = do("POST", "/api/v1/announcements", owner, map[string]any{
		"title": "Info Yayasan", "body": "Libur Jumat", "audience": "all",
		"recipient_ids": []string{testutil.StudentID, testutil.ParentID},
	})
	if status != 201 {
		t.Fatalf("create announcement status=%d body=%v", status, body)
	}
	status, list = do("GET", "/api/v1/announcements", student, nil)
	if status != 200 || len(list["items"].([]any)) != 1 {
		t.Fatalf("student announcements status=%d body=%v", status, list)
	}
	status, list = do("GET", "/api/v1/notifications", student, nil)
	if status != 200 || len(list["items"].([]any)) != 2 {
		t.Fatalf("fanout notifications status=%d body=%v", status, list)
	}
	var notifCount, annCount int
	if err := pool.QueryRow(context.Background(), `SELECT count(*) FROM notif WHERE org_id=$1::uuid`, testutil.OrgID).Scan(&notifCount); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(context.Background(), `SELECT count(*) FROM ann WHERE org_id=$1::uuid`, testutil.OrgID).Scan(&annCount); err != nil {
		t.Fatal(err)
	}
	if notifCount != 3 || annCount != 1 {
		t.Fatalf("db counts notif=%d ann=%d", notifCount, annCount)
	}
}
