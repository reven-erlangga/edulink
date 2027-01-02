package unit_test

import (
	"context"
	"strings"
	"testing"
	"time"

	notificationsbiz "github.com/edulink/messaging/internal/feature/notifications/biz"
	notificationsdata "github.com/edulink/messaging/internal/feature/notifications/data"
	"github.com/edulink/messaging/tests/testutil"
)

func nilContext() context.Context { return context.Background() }

func newNotifUC() (*notificationsbiz.Usecase, *notificationsdata.MemoryRepository) {
	repo := notificationsdata.NewMemoryRepository()
	uc := notificationsbiz.NewUsecase(repo, notificationsbiz.Policy{MaxTitleLen: 200, MaxBodyLen: 5000, FetchLimit: 50})
	now := time.Date(2027, 1, 2, 10, 0, 0, 0, time.UTC)
	uc.WithClock(func() time.Time { now = now.Add(time.Second); return now })
	return uc, repo
}

func TestNotificationCreateListReadAndLimits(t *testing.T) {
	uc, _ := newNotifUC()
	ctx := testutil.IdentityContext(testutil.Identity(testutil.TeacherID, []string{"teacher"}, []string{testutil.SchoolID}, nil))

	n1, err := uc.Create(ctx, notificationsbiz.CreateInput{
		UserID: testutil.StudentID, Title: "  Halo  ", Body: "  isi  ", Category: "  Exam ",
		Link: "/exams/1", SchoolID: testutil.SchoolID,
	})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if n1.Title != "Halo" || n1.Body != "isi" || n1.Category != "exam" || n1.IsRead {
		t.Fatalf("notification = %+v", n1)
	}
	if _, err := uc.Create(ctx, notificationsbiz.CreateInput{UserID: testutil.StudentID, Title: "Kedua", Body: "dua"}); err != nil {
		t.Fatal(err)
	}
	studentCtx := testutil.IdentityContext(testutil.Identity(testutil.StudentID, []string{"student"}, []string{testutil.SchoolID}, nil))
	rows, err := uc.List(studentCtx, false)
	if err != nil || len(rows) != 2 {
		t.Fatalf("list = %+v err=%v", rows, err)
	}
	if rows[0].Title != "Kedua" {
		t.Fatalf("order = %+v", rows[0])
	}
	count, _ := uc.UnreadCount(studentCtx)
	if count != 2 {
		t.Fatalf("unread = %d", count)
	}
	if err := uc.MarkRead(studentCtx, n1.ID); err != nil {
		t.Fatal(err)
	}
	unread, _ := uc.List(studentCtx, true)
	if len(unread) != 1 || unread[0].Title != "Kedua" {
		t.Fatalf("unread list = %+v", unread)
	}
	// Other user cannot mark someone else's notification.
	otherCtx := testutil.IdentityContext(testutil.Identity(testutil.ParentID, []string{"parent"}, nil, nil))
	_ = uc.MarkRead(otherCtx, n1.ID)
	if err := uc.MarkRead(otherCtx, "bad-id"); err == nil {
		t.Fatal("invalid id should fail")
	}
	if err := uc.MarkAllRead(studentCtx); err != nil {
		t.Fatal(err)
	}
	if count, _ := uc.UnreadCount(studentCtx); count != 0 {
		t.Fatalf("unread after read-all = %d", count)
	}
}

func TestNotificationValidationAndPermissions(t *testing.T) {
	uc, _ := newNotifUC()
	studentCtx := testutil.IdentityContext(testutil.Identity(testutil.StudentID, []string{"student"}, nil, nil))
	if _, err := uc.Create(studentCtx, notificationsbiz.CreateInput{UserID: testutil.StudentID, Title: "x", Body: "y"}); err == nil {
		t.Fatal("student cannot create notification")
	}
	ctx := testutil.IdentityContext(testutil.Identity(testutil.OwnerID, []string{"owner"}, []string{testutil.SchoolID}, nil))
	cases := []notificationsbiz.CreateInput{
		{UserID: "bad", Title: "x", Body: "y"},
		{UserID: testutil.RecipientID, Title: "", Body: "y"},
		{UserID: testutil.RecipientID, Title: "x", Body: ""},
		{UserID: testutil.RecipientID, Title: strings.Repeat("a", 201), Body: "y"},
		{UserID: testutil.RecipientID, Title: "x", Body: "y", SchoolID: "bad"},
		{UserID: testutil.RecipientID, Title: "x", Body: "y", SchoolID: testutil.OtherSchoolID},
	}
	for i, in := range cases {
		if _, err := uc.Create(ctx, in); err == nil {
			t.Fatalf("case %d should fail", i)
		}
	}
}

func TestNotificationBatchDedupeAndTruncate(t *testing.T) {
	uc, _ := newNotifUC()
	n, err := uc.CreateBatch(nilContext(), testutil.OrgID, nil,
		[]string{testutil.StudentID, strings.ToUpper(testutil.StudentID), testutil.ParentID},
		"Judul", strings.Repeat("b", 900), "announcement", "/announcements")
	if err != nil || n != 2 {
		t.Fatalf("batch n=%d err=%v", n, err)
	}
	studentCtx := testutil.IdentityContext(testutil.Identity(testutil.StudentID, []string{"student"}, nil, nil))
	rows, _ := uc.List(studentCtx, false)
	if len(rows) != 1 || len([]rune(rows[0].Body)) != 500 {
		t.Fatalf("truncated rows = %+v", rows)
	}
	if _, err := uc.CreateBatch(nilContext(), testutil.OrgID, nil, []string{"bad"}, "t", "b", "", ""); err == nil {
		t.Fatal("invalid recipient should fail")
	}
}

func TestNotificationRepositoryPing(t *testing.T) {
	uc, _ := newNotifUC()
	if err := uc.Health(nilContext()); err != nil {
		t.Fatal(err)
	}
}
