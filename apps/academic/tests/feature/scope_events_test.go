package feature_test

import (
	"net/http"
	"testing"

	academicv1 "github.com/edulink/academic/gen/academic/v1"
	"github.com/edulink/academic/internal/integration"
	"github.com/edulink/academic/tests/testutil"
)

// TestScopeDenyAndAcademicEventsHTTP proves cross-teacher/cross-school deny
// and academic→messaging event fan-out through the real HTTP stack.
func TestScopeDenyAndAcademicEventsHTTP(t *testing.T) {
	s := newStack(t)
	world := seedAcademicWorld(t, s)
	teacher := testutil.TeacherToken()
	student := testutil.StudentToken()
	otherTeacher := testutil.Token("33333333-3333-4333-8333-333333333399", map[string]any{
		"roles": []string{"teacher"}, "schools": []string{testutil.SchoolID},
	})
	otherSchoolTeacher := testutil.Token(testutil.TeacherID, map[string]any{
		"roles": []string{"teacher"}, "schools": []string{testutil.OtherSchoolID},
	})

	// Roster read-model so created-event recipients resolve.
	s.requireStatus(s.do(http.MethodPut, "/attendance/classes/"+world.classID+"/roster", teacher, map[string]any{
		"students": []map[string]any{
			{"student_id": testutil.StudentID, "nis": "12345", "full_name": "Budi Santoso", "user_id": testutil.StudentUserID},
		},
	}), http.StatusOK)

	// Student membership in this service is derived from a recorded grade.
	assessResp := s.requireStatus(s.do(http.MethodPost, "/assessments", teacher, map[string]any{
		"class_id": world.classID, "subject_id": world.subjectID, "title": "UH 1",
	}), http.StatusCreated)
	var assess academicv1.CreateAssessmentResponse
	assessResp.decode(t, &assess)
	s.requireStatus(s.do(http.MethodPut, "/assessments/"+assess.GetItem().GetId()+"/grades/"+testutil.StudentID, teacher, map[string]any{
		"score": 80,
	}), http.StatusOK)

	// Another teacher in the same school cannot create for this class.
	s.requireError(s.do(http.MethodPost, "/assignments", otherTeacher, map[string]any{
		"class_id": world.classID, "title": "Tugas Orang Lain",
	}), http.StatusForbidden, "PERMISSION_DENIED")
	// A teacher scoped to another school gets not-found, not the class.
	s.requireError(s.do(http.MethodPost, "/assignments", otherSchoolTeacher, map[string]any{
		"class_id": world.classID, "title": "Tugas Lintas Sekolah",
	}), http.StatusNotFound, "NOT_FOUND")

	created := s.requireStatus(s.do(http.MethodPost, "/assignments", teacher, map[string]any{
		"class_id": world.classID, "subject_id": world.subjectID, "title": "PR Aljabar", "max_score": 100,
	}), http.StatusCreated)
	var createdResp academicv1.CreateAssignmentResponse
	created.decode(t, &createdResp)
	assignmentID := createdResp.GetItem().GetId()
	if !s.notifier.has(integration.EventAssignmentCreated, testutil.StudentUserID) {
		t.Fatalf("missing assignment.created event")
	}
	if !s.notifier.has(integration.EventAssignmentCreated, testutil.ParentID) {
		t.Fatalf("missing assignment.created parent event")
	}

	submitted := s.requireStatus(s.do(http.MethodPost, "/assignments/"+assignmentID+"/submit", student, map[string]any{
		"content": "jawaban",
	}), http.StatusCreated)
	var submitResp academicv1.SubmitAssignmentResponse
	submitted.decode(t, &submitResp)
	submissionID := submitResp.GetItem().GetId()

	s.requireError(s.do(http.MethodPut, "/submissions/"+submissionID+"/grade", otherTeacher, map[string]any{
		"score": 90,
	}), http.StatusForbidden, "PERMISSION_DENIED")
	s.requireStatus(s.do(http.MethodPut, "/submissions/"+submissionID+"/grade", teacher, map[string]any{
		"score": 90, "feedback": "baik",
	}), http.StatusOK)
	if !s.notifier.has(integration.EventAssignmentGraded, testutil.StudentUserID) {
		t.Fatalf("missing assignment.graded event")
	}
	if !s.notifier.has(integration.EventAssignmentGraded, testutil.ParentID) {
		t.Fatalf("missing assignment.graded parent event")
	}

	// Attendance excuse flow end to end.
	sessionResp := s.requireStatus(s.do(http.MethodPost, "/attendance/sessions", teacher, map[string]any{
		"class_id": world.classID, "session_date": "2027-01-05",
	}), http.StatusCreated)
	sessionID, _ := sessionResp.asMap(t)["id"].(string)
	if sessionID == "" {
		t.Fatalf("session id missing: %s", sessionResp.body)
	}
	excuseResp := s.requireStatus(s.do(http.MethodPost, "/attendance/sessions/"+sessionID+"/excuse", student, map[string]any{
		"status": "izin", "note": "demam",
	}), http.StatusCreated)
	excuseID, _ := excuseResp.asMap(t)["id"].(string)
	if excuseID == "" {
		t.Fatalf("excuse id missing: %s", excuseResp.body)
	}
	if !s.notifier.has(integration.EventAttendanceExcuseSubmit, testutil.TeacherID) {
		t.Fatalf("missing attendance.excuse.submitted event")
	}
	s.requireError(s.do(http.MethodPost, "/attendance/excuses/"+excuseID+"/decide", otherTeacher, map[string]any{
		"decision": "approved",
	}), http.StatusForbidden, "PERMISSION_DENIED")
	decided := s.requireStatus(s.do(http.MethodPost, "/attendance/excuses/"+excuseID+"/decide", teacher, map[string]any{
		"decision": "approved",
	}), http.StatusOK)
	if decided.asMap(t)["state"] != "approved" {
		t.Fatalf("decided = %s", decided.body)
	}

	// Approved excuse is visible in the student's own attendance list.
	status, list := attendanceGetMap(t, s, "/attendance/students/"+testutil.StudentID, student)
	if status != http.StatusOK {
		t.Fatalf("student attendance status=%d body=%v", status, list)
	}
	foundIzin := false
	for _, raw := range attendanceItems(t, list) {
		item, _ := raw.(map[string]any)
		if item["session_id"] == sessionID && item["status"] == "izin" {
			foundIzin = true
		}
	}
	if !foundIzin {
		t.Fatalf("izin record not found: %v", list)
	}

	// Teacher-recorded alpa fans out attendance.alpa to the student user.
	s.requireStatus(s.do(http.MethodPost, "/attendance/sessions/"+sessionID+"/records", teacher, map[string]any{
		"student_id": testutil.StudentID, "status": "alpa", "note": "tanpa keterangan",
	}), http.StatusOK)
	if !s.notifier.has(integration.EventAttendanceAbsent, testutil.StudentUserID) {
		t.Fatalf("missing attendance.alpa event")
	}
	if !s.notifier.has(integration.EventAttendanceAbsent, testutil.ParentID) {
		t.Fatalf("missing attendance.alpa parent event")
	}
}
