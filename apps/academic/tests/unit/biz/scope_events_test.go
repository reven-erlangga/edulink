package biz_test

import (
	"context"
	"net/http"
	"testing"

	assignmentsbiz "github.com/edulink/academic/internal/feature/assignments/biz"
	attendancebiz "github.com/edulink/academic/internal/feature/attendance/biz"
	"github.com/edulink/academic/internal/integration"
	"github.com/edulink/academic/tests/testutil"
)

type recordingNotifier struct {
	events []integration.Event
}

func (r *recordingNotifier) Notify(_ context.Context, event integration.Event) error {
	r.events = append(r.events, event)
	return nil
}

func (r *recordingNotifier) has(eventType, userID string) bool {
	for _, e := range r.events {
		if e.Type == eventType && e.UserID == userID {
			return true
		}
	}
	return false
}

const otherTeacherID = "33333333-3333-4333-8333-333333333399"

func otherTeacherCtx() context.Context {
	return testutil.IdentityCtx(otherTeacherID, []string{"teacher"}, []string{testutil.SchoolID})
}

// TestScopeDenyCrossTeacherCrossSchoolAndEvents covers the foundation audit:
// teacher writes are narrowed to taught/homeroom classes, other-school and
// other-student callers are denied or see nothing, and domain events fan out.
func TestScopeDenyCrossTeacherCrossSchoolAndEvents(t *testing.T) {
	h := newHarness(t)
	rec := &recordingNotifier{}
	h.asg.WithNotifier(rec)
	h.att.WithNotifier(rec)

	year := h.seedYear()
	subj := h.seedSubject("MTK", "Matematika")
	class := h.seedClass(year.ID, "X IPA 1")
	h.seedClassSubject(class.ID, subj.ID)
	h.seedGrade(class.ID, subj.ID, testutil.StudentID, 80)

	if _, err := h.att.ReplaceRoster(testutil.TeacherCtx(), class.ID, []attendancebiz.RosterInput{
		{StudentID: testutil.StudentID, NIS: "12345", FullName: "Budi Santoso", UserID: testutil.StudentUserID},
	}); err != nil {
		t.Fatalf("roster: %v", err)
	}

	// Cross-teacher: another teacher in the same school cannot create.
	_, err := h.asg.CreateAssignment(otherTeacherCtx(), assignmentsbiz.CreateAssignmentInput{
		ClassID: class.ID, Title: "Tugas Orang Lain",
	})
	wantErr(t, err, http.StatusForbidden, "PERMISSION_DENIED")

	// Cross-school: teacher scoped to another school cannot see the class.
	otherSchoolTeacher := testutil.IdentityCtx(testutil.TeacherID, []string{"teacher"}, []string{testutil.OtherSchoolID})
	_, err = h.asg.CreateAssignment(otherSchoolTeacher, assignmentsbiz.CreateAssignmentInput{
		ClassID: class.ID, Title: "Tugas Lintas Sekolah",
	})
	wantErr(t, err, http.StatusNotFound, "NOT_FOUND")

	// Owning teacher creates; roster student user gets assignment.created.
	assignment, err := h.asg.CreateAssignment(testutil.TeacherCtx(), assignmentsbiz.CreateAssignmentInput{
		ClassID: class.ID, SubjectID: subj.ID, Title: "PR Aljabar", MaxScore: 100,
	})
	if err != nil {
		t.Fatalf("create assignment: %v", err)
	}
	if !rec.has(integration.EventAssignmentCreated, testutil.StudentUserID) {
		t.Fatalf("missing assignment.created event: %+v", rec.events)
	}
	if !rec.has(integration.EventAssignmentCreated, testutil.ParentID) {
		t.Fatalf("missing assignment.created parent event: %+v", rec.events)
	}

	// Unknown student sees no assignments (restricted visibility, no leak).
	stranger := testutil.IdentityCtx("33333333-3333-4333-8333-333333333398", []string{"student"}, []string{testutil.SchoolID})
	rows, err := h.asg.ListAssignments(stranger, assignmentsbiz.ListAssignmentsInput{})
	if err != nil || len(rows) != 0 {
		t.Fatalf("stranger assignments = %+v err=%v", rows, err)
	}

	// Student submits; another teacher cannot grade or list submissions.
	sub, err := h.asg.SubmitAssignment(testutil.StudentCtx(), assignmentsbiz.SubmitAssignmentInput{
		AssignmentID: assignment.ID, Content: "jawaban",
	})
	if err != nil {
		t.Fatalf("submit: %v", err)
	}
	_, err = h.asg.GradeSubmission(otherTeacherCtx(), assignmentsbiz.GradeSubmissionInput{
		SubmissionID: sub.ID, Score: 90,
	})
	wantErr(t, err, http.StatusForbidden, "PERMISSION_DENIED")
	_, err = h.asg.ListAssignmentSubmissions(otherTeacherCtx(), assignment.ID)
	wantErr(t, err, http.StatusForbidden, "PERMISSION_DENIED")

	graded, err := h.asg.GradeSubmission(testutil.TeacherCtx(), assignmentsbiz.GradeSubmissionInput{
		SubmissionID: sub.ID, Score: 90, Feedback: "baik",
	})
	if err != nil || graded.Score == nil || *graded.Score != 90 {
		t.Fatalf("grade: %+v err=%v", graded, err)
	}
	if !rec.has(integration.EventAssignmentGraded, testutil.StudentUserID) {
		t.Fatalf("missing assignment.graded event: %+v", rec.events)
	}
	if !rec.has(integration.EventAssignmentGraded, testutil.ParentID) {
		t.Fatalf("missing assignment.graded parent event: %+v", rec.events)
	}

	// Attendance excuse: student files, parent cannot file for another child,
	// another teacher cannot decide, owning teacher approves.
	session, err := h.att.CreateSession(testutil.TeacherCtx(), attendancebiz.CreateSessionInput{
		ClassID: class.ID, SessionDate: "2027-01-05",
	})
	if err != nil {
		t.Fatalf("create session: %v", err)
	}
	_, err = h.att.SubmitExcuse(testutil.ParentCtx(), session.ID, testutil.OtherStudentID, "sakit", "demam")
	wantErr(t, err, http.StatusNotFound, "NOT_FOUND")
	_, err = h.att.SubmitExcuse(testutil.StudentCtx(), session.ID, testutil.OtherStudentID, "izin", "urusan")
	wantErr(t, err, http.StatusNotFound, "NOT_FOUND")

	excuse, err := h.att.SubmitExcuse(testutil.StudentCtx(), session.ID, "", "izin", "demam")
	if err != nil || excuse.State != "pending" {
		t.Fatalf("excuse: %+v err=%v", excuse, err)
	}
	if !rec.has(integration.EventAttendanceExcuseSubmit, testutil.TeacherID) {
		t.Fatalf("missing attendance.excuse.submitted event: %+v", rec.events)
	}
	_, err = h.att.DecideExcuse(otherTeacherCtx(), excuse.ID, "approved")
	wantErr(t, err, http.StatusForbidden, "PERMISSION_DENIED")

	decided, err := h.att.DecideExcuse(testutil.TeacherCtx(), excuse.ID, "approved")
	if err != nil || decided.State != "approved" {
		t.Fatalf("decide: %+v err=%v", decided, err)
	}
	attRows, err := h.att.StudentAttendance(testutil.StudentCtx(), testutil.StudentID, "", "")
	if err != nil {
		t.Fatalf("student attendance: %v", err)
	}
	foundIzin := false
	for _, row := range attRows {
		if row.SessionID == session.ID && row.Status == "izin" {
			foundIzin = true
		}
	}
	if !foundIzin {
		t.Fatalf("approved excuse record not visible to student: %+v", attRows)
	}

	// Alpa record by the teacher fans out attendance.alpa to the student.
	if err := h.att.RecordAttendance(testutil.TeacherCtx(), session.ID, testutil.StudentID, "alpa", "tanpa keterangan", "", ""); err != nil {
		t.Fatalf("record alpa: %v", err)
	}
	if !rec.has(integration.EventAttendanceAbsent, testutil.StudentUserID) {
		t.Fatalf("missing attendance.alpa event: %+v", rec.events)
	}
	if !rec.has(integration.EventAttendanceAbsent, testutil.ParentID) {
		t.Fatalf("missing attendance.alpa parent event: %+v", rec.events)
	}
}
