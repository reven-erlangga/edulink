//go:build e2e

package e2e_test

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/edulink/platform/tests/testutil"
)

func decodeJSONMap(t *testing.T, raw []byte) map[string]any {
	t.Helper()
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatalf("decode json: %v\nbody: %s", err, raw)
	}
	return out
}

func TestSchoolAdminPeopleAndOperationsE2EPostgres(t *testing.T) {
	s := newE2EStack(t)
	operator := testutil.AccessToken(operatorID)

	staffUser := s.createUserViaHTTP(operator, "staff-e2e@example.com", "staff")
	studentUser := s.createUserViaHTTP(operator, "student-e2e@example.com", "student")
	parentUser := s.createUserViaHTTP(operator, "parent-e2e@example.com", "parent")

	// Student + parent + guardian link.
	resp := s.do(http.MethodPost, "/students", operator, map[string]any{
		"user_id": studentUser.Id, "nis": "E2E-001",
	}).expect(t, http.StatusCreated)
	studentBody := decodeJSONMap(t, resp.body)
	studentID := studentBody["student"].(map[string]any)["id"].(string)

	resp = s.do(http.MethodPost, "/parents", operator, map[string]any{
		"user_id": parentUser.Id, "relationship": "mother",
	}).expect(t, http.StatusCreated)
	parentID := decodeJSONMap(t, resp.body)["parent"].(map[string]any)["id"].(string)

	s.do(http.MethodPost, "/students/"+studentID+"/guardians", operator, map[string]any{
		"guardian_id": parentID, "is_primary": true,
	}).expect(t, http.StatusCreated)
	if s.count(`SELECT count(*) FROM student_guardians WHERE student_id=$1::uuid AND guardian_id=$2::uuid`, studentID, parentID) != 1 {
		t.Fatal("guardian link not persisted")
	}
	resp = s.do(http.MethodGet, "/my-children", testutil.AccessToken(parentUser.Id), nil).expect(t, http.StatusOK)
	if items := decodeJSONMap(t, resp.body)["items"].([]any); len(items) != 1 {
		t.Fatalf("my-children = %s", resp.body)
	}

	// Teachers.
	resp = s.do(http.MethodPost, "/teachers", operator, map[string]any{
		"user_id": staffUser.Id, "nip": "E2E-T-001",
	}).expect(t, http.StatusCreated)
	teacherID := decodeJSONMap(t, resp.body)["id"].(string)
	if s.count(`SELECT count(*) FROM teachers WHERE id=$1::uuid`, teacherID) != 1 {
		t.Fatal("teacher not persisted")
	}

	// Activation code issue -> activate.
	resp = s.do(http.MethodPost, "/activation-codes", operator, map[string]any{
		"role": "student", "student_id": studentID,
	}).expect(t, http.StatusCreated)
	code := decodeJSONMap(t, resp.body)["code"].(string)
	s.do(http.MethodPost, "/activation-codes/activate", operator, map[string]any{
		"code": code,
	}).expect(t, http.StatusOK)
	if s.count(`SELECT count(*) FROM activation_codes WHERE code=$1 AND status='used'`, code) != 1 {
		t.Fatal("activation code not marked used in postgres")
	}

	// Student import preview + confirm + export.
	csvText := "nis,full_name,gender,birth_date\nE2E-IMP-1,Import Satu,L,2013-01-01\nE2E-IMP-2,Import Dua,P,2013-02-02\n"
	resp = s.do(http.MethodPost, "/student-imports/preview", operator, map[string]any{"csv_text": csvText}).expect(t, http.StatusOK)
	if decodeJSONMap(t, resp.body)["valid"].(float64) != 2 {
		t.Fatalf("import preview = %s", resp.body)
	}
	resp = s.do(http.MethodPost, "/student-imports/confirm", operator, map[string]any{"csv_text": csvText}).expect(t, http.StatusOK)
	if decodeJSONMap(t, resp.body)["created"].(float64) != 2 {
		t.Fatalf("import confirm = %s", resp.body)
	}
	if s.count(`SELECT count(*) FROM students WHERE nis LIKE 'E2E-IMP-%'`) != 2 {
		t.Fatal("imported students not persisted")
	}
	resp = s.do(http.MethodGet, "/student-imports/export", operator, nil).expect(t, http.StatusOK)
	if !strings.Contains(decodeJSONMap(t, resp.body)["csv"].(string), "E2E-IMP-1") {
		t.Fatalf("export = %s", resp.body)
	}

	// Operations: PPDB, staff attendance, leave, extracurricular, task.
	resp = s.do(http.MethodPost, "/ppdb/applications", operator, map[string]any{
		"full_name": "Calon E2E", "parent_name": "Ortu E2E", "parent_phone": "0812",
	}).expect(t, http.StatusCreated)
	ppdbID := decodeJSONMap(t, resp.body)["id"].(string)
	s.do(http.MethodPost, "/ppdb/applications/"+ppdbID+"/convert", operator, map[string]any{
		"student_id": studentID,
	}).expect(t, http.StatusOK)
	if s.count(`SELECT count(*) FROM ppdb_applications WHERE id=$1::uuid AND status='converted'`, ppdbID) != 1 {
		t.Fatal("ppdb not converted in postgres")
	}

	s.do(http.MethodPost, "/staff-attendances", operator, map[string]any{
		"user_id": staffUser.Id, "attendance_date": "2026-01-05",
	}).expect(t, http.StatusOK)
	s.do(http.MethodPost, "/staff-attendances", operator, map[string]any{
		"user_id": staffUser.Id, "attendance_date": "2026-01-05", "is_checkout": true,
	}).expect(t, http.StatusOK)
	if s.count(`SELECT count(*) FROM staff_attendances WHERE user_id=$1::uuid AND check_in_at IS NOT NULL AND check_out_at IS NOT NULL`, staffUser.Id) != 1 {
		t.Fatal("staff attendance not updated in postgres")
	}

	resp = s.do(http.MethodPost, "/teacher-leaves", operator, map[string]any{
		"user_id": staffUser.Id, "start_date": "2026-01-10", "end_date": "2026-01-11", "leave_type": "izin",
	}).expect(t, http.StatusCreated)
	leaveID := decodeJSONMap(t, resp.body)["id"].(string)
	s.do(http.MethodPatch, "/teacher-leaves/"+leaveID+"/status", operator, map[string]any{"status": "approved"}).
		expect(t, http.StatusOK)
	if s.count(`SELECT count(*) FROM teacher_leaves WHERE id=$1::uuid AND status='approved'`, leaveID) != 1 {
		t.Fatal("teacher leave not persisted")
	}

	s.do(http.MethodPost, "/extracurriculars", operator, map[string]any{
		"name": "Paskibra", "coach_user_id": staffUser.Id,
	}).expect(t, http.StatusCreated)
	if s.count(`SELECT count(*) FROM extracurriculars WHERE name='Paskibra'`) != 1 {
		t.Fatal("extracurricular not persisted")
	}

	staffToken := testutil.AccessToken(staffUser.Id)
	resp = s.do(http.MethodPost, "/staff-tasks", staffToken, map[string]any{
		"title": "Tugas E2E", "assignee_user_id": staffUser.Id,
	}).expect(t, http.StatusCreated)
	taskID := decodeJSONMap(t, resp.body)["id"].(string)
	s.do(http.MethodPatch, "/staff-tasks/"+taskID+"/status", staffToken, map[string]any{"status": "done"}).
		expect(t, http.StatusOK)
	if s.count(`SELECT count(*) FROM staff_tasks WHERE id=$1::uuid AND status='done' AND completed_at IS NOT NULL`, taskID) != 1 {
		t.Fatal("staff task not persisted")
	}
	s.do(http.MethodDelete, "/staff-tasks/"+taskID, operator, nil).expect(t, http.StatusOK)
	if s.count(`SELECT count(*) FROM staff_tasks WHERE id=$1::uuid`, taskID) != 0 {
		t.Fatal("staff task not deleted")
	}
}
