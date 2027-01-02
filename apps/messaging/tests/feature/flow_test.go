package feature_test

import (
	"testing"

	"github.com/edulink/messaging/tests/testutil"
)

func TestHealthAndAuthErrors(t *testing.T) {
	s := newStack(t)
	defer s.stop()
	status, body := s.do("GET", "/healthz", "", nil)
	requireStatus(t, status, 200, body)
	if body["status"] != "ok" {
		t.Fatalf("health = %v", body)
	}
	status, body = s.do("GET", "/api/v1/notifications", "", nil)
	requireError(t, status, body, 401, "UNAUTHORIZED")
	status, body = s.do("GET", "/api/v1/notifications", "bad-token", nil)
	requireError(t, status, body, 401, "UNAUTHORIZED")
	status, body = s.do("POST", "/api/v1/notifications", testutil.TeacherToken(), map[string]any{
		"user_id": testutil.StudentID, "title": "Halo", "body": "Isi", "category": "exam",
	})
	requireStatus(t, status, 201, body)
	if body["title"] != "Halo" || body["is_read"] != false {
		t.Fatalf("created = %v", body)
	}
	id := body["id"].(string)
	student := testutil.StudentToken()
	status, list := s.do("GET", "/api/v1/notifications", student, nil)
	requireStatus(t, status, 200, list)
	items := list["items"].([]any)
	if len(items) != 1 {
		t.Fatalf("notifications = %v", list)
	}
	status, count := s.do("GET", "/api/v1/notifications/unread-count", student, nil)
	requireStatus(t, status, 200, count)
	if count["unread_count"].(float64) != 1 {
		t.Fatalf("unread = %v", count)
	}
	status, body = s.do("POST", "/api/v1/notifications/"+id+"/read", student, nil)
	requireStatus(t, status, 200, body)
	status, count = s.do("GET", "/api/v1/notifications/unread-count", student, nil)
	requireStatus(t, status, 200, count)
	if count["unread_count"].(float64) != 0 {
		t.Fatalf("unread after read = %v", count)
	}
	status, body = s.do("POST", "/api/v1/notifications/read-all", student, nil)
	requireStatus(t, status, 200, body)
	status, body = s.do("POST", "/api/v1/notifications", student, map[string]any{
		"user_id": testutil.StudentID, "title": "x", "body": "y",
	})
	requireError(t, status, body, 403, "PERMISSION_DENIED")
	status, body = s.do("POST", "/api/v1/notifications", testutil.TeacherToken(), map[string]any{
		"user_id": "bad", "title": "x", "body": "y",
	})
	requireError(t, status, body, 400, "VALIDATION_FAILED")
}

// TestInternalSecretCreateNotification proves service-to-service creation
// (academic events) works for student-originated flows, while wrong/missing
// org still falls back to JWT auth and is rejected.
func TestInternalSecretCreateNotification(t *testing.T) {
	s := newStack(t)
	defer s.stop()
	payload := map[string]any{
		"user_id": testutil.StudentID, "title": "Tugas baru", "body": "PR Aljabar",
		"category": "assignment.created", "link": "/assignments/x", "school_id": testutil.SchoolID,
	}
	status, body := s.doWithHeaders("POST", "/api/v1/notifications", testutil.StudentToken(), payload, map[string]string{
		"X-Internal-Secret": "wrong", "X-Org-Id": testutil.OrgID, "X-School-Id": testutil.SchoolID,
	})
	requireError(t, status, body, 403, "PERMISSION_DENIED")
	status, body = s.doWithHeaders("POST", "/api/v1/notifications", "", payload, map[string]string{
		"X-Internal-Secret": "test-internal-secret",
	})
	requireError(t, status, body, 401, "UNAUTHORIZED")
	status, body = s.doWithHeaders("POST", "/api/v1/notifications", testutil.StudentToken(), payload, map[string]string{
		"X-Internal-Secret": "test-internal-secret", "X-Org-Id": testutil.OrgID, "X-School-Id": testutil.SchoolID,
	})
	requireStatus(t, status, 201, body)
	if body["category"] != "assignment.created" || body["title"] != "Tugas baru" {
		t.Fatalf("created = %v", body)
	}
	status, list := s.do("GET", "/api/v1/notifications", testutil.StudentToken(), nil)
	requireStatus(t, status, 200, list)
	if items := list["items"].([]any); len(items) != 1 {
		t.Fatalf("student notifications = %v", list)
	}
}

func TestAnnouncementsHierarchyAndVisibilityHTTP(t *testing.T) {
	s := newStack(t)
	defer s.stop()
	owner := testutil.OwnerToken()
	principal := testutil.PrincipalToken()
	teacher := testutil.TeacherToken()
	student := testutil.StudentToken()
	studentB := testutil.StudentBToken()
	parent := testutil.ParentToken()
	finance := testutil.FinanceToken()

	// Teacher creates class announcement for students and fans out to one recipient.
	status, body := s.do("POST", "/api/v1/announcements", teacher, map[string]any{
		"title": "PR IPA", "body": "kerjakan bab 3", "audience": "student",
		"school_id": testutil.SchoolID, "class_id": testutil.ClassID,
		"recipient_ids": []string{testutil.StudentID},
	})
	requireStatus(t, status, 201, body)
	if body["audience"] != "student" || body["class_id"] != testutil.ClassID {
		t.Fatalf("announcement = %v", body)
	}
	// Student got notification.
	status, notifications := s.do("GET", "/api/v1/notifications", student, nil)
	requireStatus(t, status, 200, notifications)
	items := notifications["items"].([]any)
	if len(items) != 1 || items[0].(map[string]any)["category"] != "announcement" {
		t.Fatalf("fanout notifications = %v", notifications)
	}
	// Teacher other class or staff forbidden.
	status, body = s.do("POST", "/api/v1/announcements", teacher, map[string]any{
		"title": "Salah", "body": "x", "audience": "student", "school_id": testutil.SchoolID, "class_id": testutil.OtherClassID,
	})
	requireError(t, status, body, 403, "FORBIDDEN")
	status, body = s.do("POST", "/api/v1/announcements", teacher, map[string]any{
		"title": "Salah", "body": "x", "audience": "staff", "school_id": testutil.SchoolID, "class_id": testutil.ClassID,
	})
	requireError(t, status, body, 403, "FORBIDDEN")

	// Principal creates staff announcement.
	status, body = s.do("POST", "/api/v1/announcements", principal, map[string]any{
		"title": "Rapat guru", "body": "Senin", "audience": "staff", "school_id": testutil.SchoolID,
	})
	requireStatus(t, status, 201, body)
	// Owner creates school_admin announcement, foundation forbidden.
	status, body = s.do("POST", "/api/v1/announcements", owner, map[string]any{
		"title": "Instruksi yayasan", "body": "laporan", "audience": "school_admin",
	})
	requireStatus(t, status, 201, body)
	status, body = s.do("POST", "/api/v1/announcements", owner, map[string]any{
		"title": "Foundation", "body": "x", "audience": "foundation",
	})
	requireError(t, status, body, 403, "FORBIDDEN")
	// Student forbidden create.
	status, body = s.do("POST", "/api/v1/announcements", student, map[string]any{
		"title": "Aksi", "body": "x", "audience": "all", "school_id": testutil.SchoolID,
	})
	requireError(t, status, body, 403, "FORBIDDEN")

	// Visibility checks.
	status, list := s.do("GET", "/api/v1/announcements", student, nil)
	requireStatus(t, status, 200, list)
	if got := annTitles(list); len(got) != 1 || got["PR IPA"] == false {
		t.Fatalf("student announcements = %v", got)
	}
	status, list = s.do("GET", "/api/v1/announcements", studentB, nil)
	requireStatus(t, status, 200, list)
	if got := annTitles(list); got["PR IPA"] {
		t.Fatalf("student other class should not see PR IPA: %v", got)
	}
	status, list = s.do("GET", "/api/v1/announcements", parent, nil)
	requireStatus(t, status, 200, list)
	if got := annTitles(list); got["PR IPA"] {
		t.Fatalf("parent should not see student announcement: %v", got)
	}
	status, list = s.do("GET", "/api/v1/announcements", finance, nil)
	requireStatus(t, status, 200, list)
	if got := annTitles(list); !got["Rapat guru"] || got["Instruksi yayasan"] {
		t.Fatalf("finance announcements = %v", got)
	}
	status, list = s.do("GET", "/api/v1/announcements", owner, nil)
	requireStatus(t, status, 200, list)
	if got := annTitles(list); len(got) != 3 {
		t.Fatalf("owner should see all 3 announcements: %v", got)
	}
}

func annTitles(body map[string]any) map[string]bool {
	out := map[string]bool{}
	items, _ := body["items"].([]any)
	for _, raw := range items {
		if m, ok := raw.(map[string]any); ok {
			if title, ok := m["title"].(string); ok {
				out[title] = true
			}
		}
	}
	return out
}
