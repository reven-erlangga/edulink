package feature_test

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/edulink/platform/tests/testutil"
)

func decodeMap(t *testing.T, r response) map[string]any {
	t.Helper()
	var out map[string]any
	if err := json.Unmarshal(r.body, &out); err != nil {
		t.Fatalf("decode json: %v\nbody: %s", err, r.body)
	}
	return out
}

func itemsList(t *testing.T, m map[string]any) []any {
	t.Helper()
	raw, ok := m["items"].([]any)
	if !ok {
		t.Fatalf("items missing in %v", m)
	}
	return raw
}

func createStudentHTTP(t *testing.T, s *stack, token, userID, nis string) string {
	t.Helper()
	r := s.requireStatus(s.do(http.MethodPost, "/students", token, map[string]any{
		"user_id": userID, "nis": nis,
	}), http.StatusCreated)
	body := decodeMap(t, r)
	student, ok := body["student"].(map[string]any)
	if !ok {
		t.Fatalf("student wrapper missing: %v", body)
	}
	return student["id"].(string)
}

func createParentHTTP(t *testing.T, s *stack, token, userID string) string {
	t.Helper()
	r := s.requireStatus(s.do(http.MethodPost, "/parents", token, map[string]any{
		"user_id": userID, "relationship": "father",
	}), http.StatusCreated)
	body := decodeMap(t, r)
	parent, ok := body["parent"].(map[string]any)
	if !ok {
		t.Fatalf("parent wrapper missing: %v", body)
	}
	return parent["id"].(string)
}

func TestGuardianLinksAndMyChildren(t *testing.T) {
	s := newStack(t)
	operatorToken := testutil.AccessToken(operatorID)

	studentUser := createUserHTTP(t, s, operatorToken, "guardian-link-student@example.com", "student")
	parentUser := createUserHTTP(t, s, operatorToken, "guardian-link-parent@example.com", "parent")
	studentID := createStudentHTTP(t, s, operatorToken, studentUser.Id, "GL-001")
	guardianID := createParentHTTP(t, s, operatorToken, parentUser.Id)

	// Invalid UUIDs and unknown references.
	s.requireError(s.do(http.MethodPost, "/students/not-a-uuid/guardians", operatorToken, map[string]any{
		"guardian_id": guardianID,
	}), http.StatusBadRequest, "VALIDATION_FAILED")
	s.requireError(s.do(http.MethodPost, "/students/"+studentID+"/guardians", operatorToken, map[string]any{
		"guardian_id": "11111111-1111-4111-8111-111111111111",
	}), http.StatusNotFound, "NOT_FOUND")

	// Link.
	r := s.requireStatus(s.do(http.MethodPost, "/students/"+studentID+"/guardians", operatorToken, map[string]any{
		"guardian_id": guardianID,
		"is_primary":  true,
	}), http.StatusCreated)
	link := decodeMap(t, r)
	if link["student_id"] != studentID || link["guardian_id"] != guardianID || link["is_primary"] != true {
		t.Fatalf("link = %v", link)
	}
	s.requireError(s.do(http.MethodPost, "/students/"+studentID+"/guardians", operatorToken, map[string]any{
		"guardian_id": guardianID,
	}), http.StatusConflict, "CONFLICT")

	// List by student.
	r = s.requireStatus(s.do(http.MethodGet, "/students/"+studentID+"/guardians", operatorToken, nil), http.StatusOK)
	if items := itemsList(t, decodeMap(t, r)); len(items) != 1 {
		t.Fatalf("student guardians = %v", items)
	}
	// List by guardian.
	r = s.requireStatus(s.do(http.MethodGet, "/guardians/"+guardianID+"/students", operatorToken, nil), http.StatusOK)
	if items := itemsList(t, decodeMap(t, r)); len(items) != 1 {
		t.Fatalf("guardian students = %v", items)
	}

	// My children uses the authenticated parent user identity.
	r = s.requireStatus(s.do(http.MethodGet, "/my-children", testutil.AccessToken(parentUser.Id), nil), http.StatusOK)
	children := itemsList(t, decodeMap(t, r))
	if len(children) != 1 || children[0].(map[string]any)["student_id"] != studentID {
		t.Fatalf("my-children = %v", children)
	}
	// Non-parent gets an empty list.
	r = s.requireStatus(s.do(http.MethodGet, "/my-children", testutil.AccessToken(studentUser.Id), nil), http.StatusOK)
	if items := itemsList(t, decodeMap(t, r)); len(items) != 0 {
		t.Fatalf("non-parent my-children = %v", items)
	}

	// Unlink and repeat.
	s.requireStatus(s.do(http.MethodDelete, "/students/"+studentID+"/guardians/"+guardianID, operatorToken, nil), http.StatusOK)
	s.requireError(s.do(http.MethodDelete, "/students/"+studentID+"/guardians/"+guardianID, operatorToken, nil),
		http.StatusNotFound, "NOT_FOUND")
}

func TestTeachersCRUD(t *testing.T) {
	s := newStack(t)
	operatorToken := testutil.AccessToken(operatorID)
	user1 := createUserHTTP(t, s, operatorToken, "teacher1@example.com", "teacher")
	user2 := createUserHTTP(t, s, operatorToken, "teacher2@example.com", "teacher")

	s.requireError(s.do(http.MethodPost, "/teachers", operatorToken, map[string]any{
		"user_id": "not-a-uuid",
	}), http.StatusBadRequest, "VALIDATION_FAILED")
	s.requireError(s.do(http.MethodPost, "/teachers", operatorToken, map[string]any{
		"user_id": "11111111-1111-4111-8111-111111111111",
	}), http.StatusNotFound, "NOT_FOUND")

	r := s.requireStatus(s.do(http.MethodPost, "/teachers", operatorToken, map[string]any{
		"user_id": user1.Id, "nip": "198001012005011001",
	}), http.StatusCreated)
	teacher := decodeMap(t, r)
	teacherID := teacher["id"].(string)
	if teacher["user_id"] != user1.Id || teacher["nip"] != "198001012005011001" || teacher["is_active"] != true {
		t.Fatalf("teacher = %v", teacher)
	}
	// 1:1 user and unique NIP.
	s.requireError(s.do(http.MethodPost, "/teachers", operatorToken, map[string]any{
		"user_id": user1.Id,
	}), http.StatusConflict, "CONFLICT")
	s.requireError(s.do(http.MethodPost, "/teachers", operatorToken, map[string]any{
		"user_id": user2.Id, "nip": "198001012005011001",
	}), http.StatusConflict, "CONFLICT")

	// Get, by-user, list.
	s.requireStatus(s.do(http.MethodGet, "/teachers/"+teacherID, operatorToken, nil), http.StatusOK)
	r = s.requireStatus(s.do(http.MethodGet, "/teachers/by-user/"+user1.Id, operatorToken, nil), http.StatusOK)
	if decodeMap(t, r)["id"] != teacherID {
		t.Fatalf("by-user = %v", decodeMap(t, r))
	}
	r = s.requireStatus(s.do(http.MethodGet, "/teachers?search=19800101", operatorToken, nil), http.StatusOK)
	if body := decodeMap(t, r); body["total"].(float64) != 1 {
		t.Fatalf("teachers list = %v", body)
	}

	// Update.
	r = s.requireStatus(s.do(http.MethodPut, "/teachers/"+teacherID, operatorToken, map[string]any{
		"nip": "198001012005011002", "is_active": false,
	}), http.StatusOK)
	updated := decodeMap(t, r)
	if updated["nip"] != "198001012005011002" || updated["is_active"] != false {
		t.Fatalf("updated = %v", updated)
	}

	// Delete.
	s.requireStatus(s.do(http.MethodDelete, "/teachers/"+teacherID, operatorToken, nil), http.StatusOK)
	s.requireError(s.do(http.MethodGet, "/teachers/"+teacherID, operatorToken, nil), http.StatusNotFound, "NOT_FOUND")
}

func TestActivationCodes(t *testing.T) {
	s := newStack(t)
	operatorToken := testutil.AccessToken(operatorID)
	studentUser := createUserHTTP(t, s, operatorToken, "activation-student@example.com", "student")
	studentID := createStudentHTTP(t, s, operatorToken, studentUser.Id, "AC-001")

	s.requireError(s.do(http.MethodPost, "/activation-codes", operatorToken, map[string]any{
		"role": "admin",
	}), http.StatusBadRequest, "VALIDATION_FAILED")

	r := s.requireStatus(s.do(http.MethodPost, "/activation-codes", operatorToken, map[string]any{
		"role": "student", "student_id": studentID, "expires_in_hours": 48,
	}), http.StatusCreated)
	code := decodeMap(t, r)
	codeValue := code["code"].(string)
	if !strings.HasPrefix(codeValue, "EDU-") || code["status"] != "active" || code["student_id"] != studentID {
		t.Fatalf("activation code = %v", code)
	}
	codeID := code["id"].(string)

	// List and filter.
	r = s.requireStatus(s.do(http.MethodGet, "/activation-codes?status=active", operatorToken, nil), http.StatusOK)
	if items := itemsList(t, decodeMap(t, r)); len(items) != 1 {
		t.Fatalf("active codes = %v", items)
	}

	// Activate once, then reject reuse.
	r = s.requireStatus(s.do(http.MethodPost, "/activation-codes/activate", operatorToken, map[string]any{
		"code": strings.ToLower(codeValue),
	}), http.StatusOK)
	used := decodeMap(t, r)
	if used["status"] != "used" || used["used_at"] == nil {
		t.Fatalf("activated = %v", used)
	}
	s.requireError(s.do(http.MethodPost, "/activation-codes/activate", operatorToken, map[string]any{
		"code": codeValue,
	}), http.StatusBadRequest, "VALIDATION_FAILED")
	s.requireError(s.do(http.MethodPost, "/activation-codes/activate", operatorToken, map[string]any{
		"code": "EDU-NOPE-NOPE",
	}), http.StatusNotFound, "NOT_FOUND")

	// Revoke a second code.
	r = s.requireStatus(s.do(http.MethodPost, "/activation-codes", operatorToken, map[string]any{
		"role": "parent",
	}), http.StatusCreated)
	secondID := decodeMap(t, r)["id"].(string)
	r = s.requireStatus(s.do(http.MethodDelete, "/activation-codes/"+secondID, operatorToken, nil), http.StatusOK)
	if decodeMap(t, r)["status"] != "revoked" {
		t.Fatalf("revoked = %v", decodeMap(t, r))
	}
	// Revoking a used code is rejected.
	s.requireError(s.do(http.MethodDelete, "/activation-codes/"+codeID, operatorToken, nil),
		http.StatusBadRequest, "VALIDATION_FAILED")
}

func TestStudentImports(t *testing.T) {
	s := newStack(t)
	operatorToken := testutil.AccessToken(operatorID)

	r := s.requireStatus(s.do(http.MethodGet, "/student-imports/template", operatorToken, nil), http.StatusOK)
	if !strings.Contains(decodeMap(t, r)["csv"].(string), "nis,full_name") {
		t.Fatalf("template = %s", r.body)
	}

	// Preview with one invalid row (bad gender) and duplicate NIS.
	previewCSV := "nis,full_name,gender,birth_date\nIMP-001,Siswa Satu,L,2013-01-12\nIMP-002,Siswa Dua,X,2013-02-01\nIMP-001,Duplikat,P,2013-03-01\n"
	r = s.requireStatus(s.do(http.MethodPost, "/student-imports/preview", operatorToken, map[string]any{
		"csv_text": previewCSV,
	}), http.StatusOK)
	preview := decodeMap(t, r)
	if preview["total"].(float64) != 3 || preview["valid"].(float64) != 1 {
		t.Fatalf("preview = %v", preview)
	}
	if errs := preview["errors"].([]any); len(errs) != 2 {
		t.Fatalf("preview errors = %v", errs)
	}

	// Confirm valid rows.
	confirmCSV := "nis,full_name,gender,birth_date,email\nIMP-001,Siswa Satu,L,2013-01-12,imp1@example.com\nIMP-003,Siswa Tiga,P,2013-03-01,\n"
	r = s.requireStatus(s.do(http.MethodPost, "/student-imports/confirm", operatorToken, map[string]any{
		"csv_text": confirmCSV,
	}), http.StatusOK)
	confirm := decodeMap(t, r)
	if confirm["created"].(float64) != 2 {
		t.Fatalf("confirm = %v", confirm)
	}
	// Re-importing the same NIS is rejected as already registered.
	r = s.requireStatus(s.do(http.MethodPost, "/student-imports/preview", operatorToken, map[string]any{
		"rows": []map[string]any{{"nis": "IMP-001", "full_name": "Siswa Satu"}},
	}), http.StatusOK)
	if decodeMap(t, r)["valid"].(float64) != 0 {
		t.Fatalf("duplicate preview = %s", r.body)
	}

	// Export contains imported students.
	r = s.requireStatus(s.do(http.MethodGet, "/student-imports/export", operatorToken, nil), http.StatusOK)
	exported := decodeMap(t, r)["csv"].(string)
	if !strings.Contains(exported, "IMP-001") || !strings.Contains(exported, "Siswa Satu") {
		t.Fatalf("export = %s", exported)
	}
}

func TestOperations(t *testing.T) {
	s := newStack(t)
	operatorToken := testutil.AccessToken(operatorID)
	staffUser := createUserHTTP(t, s, operatorToken, "ops-staff@example.com", "staff")
	studentUser := createUserHTTP(t, s, operatorToken, "ops-student@example.com", "student")
	studentID := createStudentHTTP(t, s, operatorToken, studentUser.Id, "OPS-001")

	// --- PPDB ---
	s.requireError(s.do(http.MethodPost, "/ppdb/applications", operatorToken, map[string]any{
		"parent_name": "Ortu", "parent_phone": "0812",
	}), http.StatusBadRequest, "VALIDATION_FAILED")
	r := s.requireStatus(s.do(http.MethodPost, "/ppdb/applications", operatorToken, map[string]any{
		"full_name": "Calon Siswa", "nisn": "0099887766", "parent_name": "Ortu",
		"parent_phone": "081200001111", "previous_school": "SD Negeri 1", "target_grade": "1",
	}), http.StatusCreated)
	app := decodeMap(t, r)
	appID := app["id"].(string)
	if !strings.HasPrefix(app["registration_no"].(string), "PPDB-") || app["status"] != "submitted" {
		t.Fatalf("ppdb = %v", app)
	}
	r = s.requireStatus(s.do(http.MethodPatch, "/ppdb/applications/"+appID+"/status", operatorToken, map[string]any{
		"status": "verified",
	}), http.StatusOK)
	if decodeMap(t, r)["status"] != "verified" {
		t.Fatalf("ppdb status = %s", r.body)
	}
	s.requireStatus(s.do(http.MethodGet, "/ppdb/applications/"+appID, operatorToken, nil), http.StatusOK)
	r = s.requireStatus(s.do(http.MethodGet, "/ppdb/applications?status=verified", operatorToken, nil), http.StatusOK)
	if items := itemsList(t, decodeMap(t, r)); len(items) != 1 {
		t.Fatalf("ppdb list = %v", items)
	}
	s.requireError(s.do(http.MethodPost, "/ppdb/applications/"+appID+"/convert", operatorToken, map[string]any{
		"student_id": "11111111-1111-4111-8111-111111111111",
	}), http.StatusNotFound, "NOT_FOUND")
	r = s.requireStatus(s.do(http.MethodPost, "/ppdb/applications/"+appID+"/convert", operatorToken, map[string]any{
		"student_id": studentID,
	}), http.StatusOK)
	converted := decodeMap(t, r)
	if converted["status"] != "converted" || converted["converted_student_id"] != studentID {
		t.Fatalf("converted = %v", converted)
	}

	// --- Staff attendance ---
	s.requireError(s.do(http.MethodPost, "/staff-attendances", operatorToken, map[string]any{
		"user_id": staffUser.Id, "attendance_date": "02-01-2026",
	}), http.StatusBadRequest, "VALIDATION_FAILED")
	r = s.requireStatus(s.do(http.MethodPost, "/staff-attendances", operatorToken, map[string]any{
		"user_id": staffUser.Id, "attendance_date": "2026-01-05", "status": "present",
	}), http.StatusOK)
	att := decodeMap(t, r)
	if att["check_in_at"] == nil || att["check_out_at"] != nil {
		t.Fatalf("check-in = %v", att)
	}
	r = s.requireStatus(s.do(http.MethodPost, "/staff-attendances", operatorToken, map[string]any{
		"user_id": staffUser.Id, "attendance_date": "2026-01-05", "is_checkout": true, "status": "present",
	}), http.StatusOK)
	if decodeMap(t, r)["check_out_at"] == nil {
		t.Fatalf("check-out = %s", r.body)
	}
	r = s.requireStatus(s.do(http.MethodGet, "/staff-attendances?user_id="+staffUser.Id+"&date=2026-01-05", operatorToken, nil), http.StatusOK)
	if items := itemsList(t, decodeMap(t, r)); len(items) != 1 {
		t.Fatalf("staff attendances = %v", items)
	}
	s.requireError(s.do(http.MethodGet, "/staff-attendances?date=bad", operatorToken, nil), http.StatusBadRequest, "VALIDATION_FAILED")

	// --- Teacher leaves ---
	s.requireError(s.do(http.MethodPost, "/teacher-leaves", operatorToken, map[string]any{
		"user_id": staffUser.Id, "start_date": "2026-01-10", "end_date": "2026-01-09",
	}), http.StatusBadRequest, "VALIDATION_FAILED")
	r = s.requireStatus(s.do(http.MethodPost, "/teacher-leaves", operatorToken, map[string]any{
		"user_id": staffUser.Id, "start_date": "2026-01-10", "end_date": "2026-01-11",
		"leave_type": "sakit", "reason": "demam",
	}), http.StatusCreated)
	leave := decodeMap(t, r)
	leaveID := leave["id"].(string)
	if leave["status"] != "pending" {
		t.Fatalf("leave = %v", leave)
	}
	r = s.requireStatus(s.do(http.MethodGet, "/teacher-leaves?status=pending", operatorToken, nil), http.StatusOK)
	if items := itemsList(t, decodeMap(t, r)); len(items) != 1 {
		t.Fatalf("leaves = %v", items)
	}
	r = s.requireStatus(s.do(http.MethodPatch, "/teacher-leaves/"+leaveID+"/status", operatorToken, map[string]any{
		"status": "approved",
	}), http.StatusOK)
	if decodeMap(t, r)["status"] != "approved" {
		t.Fatalf("leave approved = %s", r.body)
	}

	// --- Extracurriculars ---
	s.requireError(s.do(http.MethodPost, "/extracurriculars", operatorToken, map[string]any{
		"name": "",
	}), http.StatusBadRequest, "VALIDATION_FAILED")
	r = s.requireStatus(s.do(http.MethodPost, "/extracurriculars", operatorToken, map[string]any{
		"name": "Pramuka", "coach_user_id": staffUser.Id, "schedule": "Jumat 15:00",
	}), http.StatusCreated)
	if decodeMap(t, r)["name"] != "Pramuka" {
		t.Fatalf("extracurricular = %s", r.body)
	}
	r = s.requireStatus(s.do(http.MethodGet, "/extracurriculars", operatorToken, nil), http.StatusOK)
	if items := itemsList(t, decodeMap(t, r)); len(items) != 1 {
		t.Fatalf("extracurriculars = %v", items)
	}

	// --- Staff tasks ---
	staffToken := testutil.AccessToken(staffUser.Id)
	r = s.requireStatus(s.do(http.MethodPost, "/staff-tasks", staffToken, map[string]any{
		"title": "Rekap nilai", "assignee_user_id": staffUser.Id, "due_date": "2026-01-15",
	}), http.StatusCreated)
	task := decodeMap(t, r)
	taskID := task["id"].(string)
	if task["assigned_by"] != staffUser.Id || task["status"] != "open" {
		t.Fatalf("task = %v", task)
	}
	r = s.requireStatus(s.do(http.MethodGet, "/my-tasks", staffToken, nil), http.StatusOK)
	if items := itemsList(t, decodeMap(t, r)); len(items) != 1 {
		t.Fatalf("my tasks = %v", items)
	}
	r = s.requireStatus(s.do(http.MethodPatch, "/staff-tasks/"+taskID+"/status", staffToken, map[string]any{
		"status": "done",
	}), http.StatusOK)
	if decodeMap(t, r)["completed_at"] == nil {
		t.Fatalf("task done = %s", r.body)
	}
	s.requireError(s.do(http.MethodPatch, "/staff-tasks/"+taskID+"/status", staffToken, map[string]any{
		"status": "unknown",
	}), http.StatusBadRequest, "VALIDATION_FAILED")
	s.requireStatus(s.do(http.MethodDelete, "/staff-tasks/"+taskID, operatorToken, nil), http.StatusOK)
	s.requireError(s.do(http.MethodDelete, "/staff-tasks/"+taskID, operatorToken, nil), http.StatusNotFound, "NOT_FOUND")
}
