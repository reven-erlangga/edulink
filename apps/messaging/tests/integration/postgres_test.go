//go:build integration

package integration_test

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	announcementsbiz "github.com/edulink/messaging/internal/feature/announcements/biz"
	announcementsdata "github.com/edulink/messaging/internal/feature/announcements/data"
	notificationsbiz "github.com/edulink/messaging/internal/feature/notifications/biz"
	notificationsdata "github.com/edulink/messaging/internal/feature/notifications/data"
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
	url := dbURL()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	conn, err := pgxpool.New(ctx, url)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	if err := conn.Ping(ctx); err != nil {
		t.Skipf("postgres not reachable: %v", err)
	}
	migration, err := os.ReadFile("../../migrations/0001_init.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := conn.Exec(ctx, string(migration)); err != nil {
		// pgx extended protocol cannot run multi-statement SQL; fall back to simple protocol.
		cfg, _ := pgxpool.ParseConfig(url)
		cfg.ConnConfig.DefaultQueryExecMode = pgx.QueryExecModeSimpleProtocol
		conn.Close()
		conn, err = pgxpool.NewWithConfig(ctx, cfg)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := conn.Exec(ctx, string(migration)); err != nil {
			t.Fatalf("apply migration: %v", err)
		}
	}
	if _, err := conn.Exec(ctx, `TRUNCATE notif, ann`); err != nil {
		t.Fatalf("truncate: %v", err)
	}
	return conn
}

func TestNotificationAndAnnouncementPostgresRepositories(t *testing.T) {
	pool := setupPool(t)
	defer pool.Close()
	ctx := context.Background()
	notifRepo := notificationsdata.NewPostgresRepository(pool)
	annRepo := announcementsdata.NewPostgresRepository(pool)

	if err := notifRepo.Ping(ctx); err != nil {
		t.Fatal(err)
	}
	now := time.Date(2027, 1, 4, 9, 0, 0, 0, time.UTC)
	n1 := &notificationsbiz.Notification{
		ID: "11111111-1111-4111-8111-111111111111", OrgID: testutil.OrgID, UserID: testutil.StudentID,
		Title: "Satu", Body: "isi 1", Category: "exam", Link: strPtr("/exams/1"), CreatedAt: now,
	}
	n2 := &notificationsbiz.Notification{
		ID: "22222222-2222-4222-8222-222222222222", OrgID: testutil.OrgID, UserID: testutil.StudentID,
		Title: "Dua", Body: "isi 2", Category: "general", CreatedAt: now.Add(time.Second),
	}
	if err := notifRepo.Create(ctx, []*notificationsbiz.Notification{n1, n2}); err != nil {
		t.Fatal(err)
	}
	rows, err := notifRepo.List(ctx, testutil.OrgID, testutil.StudentID, false, 50)
	if err != nil || len(rows) != 2 {
		t.Fatalf("list = %+v err=%v", rows, err)
	}
	if rows[0].ID != n2.ID || rows[0].Link != nil {
		t.Fatalf("order/link = %+v", rows[0])
	}
	if count, err := notifRepo.CountUnread(ctx, testutil.OrgID, testutil.StudentID); err != nil || count != 2 {
		t.Fatalf("count = %d err=%v", count, err)
	}
	if err := notifRepo.MarkRead(ctx, testutil.OrgID, testutil.StudentID, n1.ID, now.Add(3*time.Second)); err != nil {
		t.Fatal(err)
	}
	unread, _ := notifRepo.List(ctx, testutil.OrgID, testutil.StudentID, true, 50)
	if len(unread) != 1 || unread[0].ID != n2.ID {
		t.Fatalf("unread = %+v", unread)
	}
	if err := notifRepo.MarkAllRead(ctx, testutil.OrgID, testutil.StudentID, now.Add(4*time.Second)); err != nil {
		t.Fatal(err)
	}
	if count, _ := notifRepo.CountUnread(ctx, testutil.OrgID, testutil.StudentID); count != 0 {
		t.Fatalf("count after read-all = %d", count)
	}

	school := testutil.SchoolID
	class := testutil.ClassID
	a1 := &announcementsbiz.Announcement{
		ID: "33333333-3333-4333-8333-333333333331", OrgID: testutil.OrgID, SchoolID: &school,
		AuthorID: testutil.OwnerID, Title: "Biasa", Body: "b", Audience: "all",
		PublishedAt: now, CreatedAt: now,
	}
	a2 := &announcementsbiz.Announcement{
		ID: "33333333-3333-4333-8333-333333333332", OrgID: testutil.OrgID, SchoolID: &school,
		ClassID: &class, AuthorID: testutil.OwnerID, Title: "Penting", Body: "b", Audience: "student",
		IsPinned: true, PublishedAt: now.Add(time.Second), CreatedAt: now.Add(time.Second),
	}
	if err := annRepo.Insert(ctx, a1); err != nil {
		t.Fatal(err)
	}
	if err := annRepo.Insert(ctx, a2); err != nil {
		t.Fatal(err)
	}
	anns, err := annRepo.List(ctx, testutil.OrgID, 50)
	if err != nil || len(anns) != 2 {
		t.Fatalf("anns = %+v err=%v", anns, err)
	}
	if !anns[0].IsPinned || anns[0].ID != a2.ID || anns[0].ClassID == nil || *anns[0].ClassID != class {
		t.Fatalf("pinned order = %+v", anns[0])
	}
	if err := annRepo.Ping(ctx); err != nil {
		t.Fatal(err)
	}
}

func strPtr(s string) *string { return &s }
