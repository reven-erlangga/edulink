package feature_test

import (
	"bytes"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"strings"
	"testing"
	"time"

	academicv1 "github.com/edulink/academic/gen/academic/v1"
	"github.com/edulink/academic/internal/integration"
	"github.com/edulink/academic/tests/testutil"
)

func attendanceGetMap(t *testing.T, s *stack, path, token string) (int, map[string]any) {
	t.Helper()
	resp := s.do(http.MethodGet, path, token, nil)
	var body map[string]any
	if len(resp.body) > 0 {
		if err := json.Unmarshal(resp.body, &body); err != nil {
			t.Fatalf("decode %s: %v body=%s", path, err, resp.body)
		}
	}
	return resp.status, body
}

func attendanceItems(t *testing.T, body map[string]any) []any {
	t.Helper()
	items, _ := body["items"].([]any)
	return items
}

func TestAttendanceHTTPFlowQRMonitoringAndSync(t *testing.T) {
	s := newStack(t)
	world := seedAcademicWorld(t, s)
	owner := testutil.OwnerToken()
	teacher := testutil.TeacherToken()
	student := testutil.StudentToken()
	parent := testutil.ParentToken()

	// Platform geofence fallback + check-in config switch.
	lat, lng, radius, maxAcc := -6.2, 106.8, 200, 100
	s.platform.Geofences[testutil.SchoolID] = &integration.SchoolGeofence{
		SchoolID: testutil.SchoolID, SchoolName: "SMA Demo",
		Latitude: &lat, Longitude: &lng, RadiusM: &radius,
	}
	s.platform.Settings["attendance.checkin_enabled"] = true
	s.platform.Settings["attendance.geofence_max_accuracy_m"] = maxAcc
	s.platform.Settings["attendance.qr_ttl_grace_buckets"] = 1

	// Schedule slot on Thursday (2026-12-31) so session gets period bounds
	// entirely in the past (Asia/Jakarta 00:00–00:01 => after lesson).
	slotResp := s.requireStatus(s.do(http.MethodPost, "/timetable-slots", owner, map[string]any{
		"class_id": world.classID, "subject_id": world.subjectID, "teacher_id": testutil.TeacherID,
		"day_of_week": 3, "start_time": "00:00", "end_time": "00:01", "room": "R1",
	}), http.StatusCreated)
	var slot academicv1.CreateTimetableSlotResponse
	slotResp.decode(t, &slot)

	// Roster read-model.
	roster := s.do(http.MethodPut, "/attendance/classes/"+world.classID+"/roster", teacher, map[string]any{
		"students": []map[string]any{
			{"student_id": testutil.StudentID, "nis": "12345", "full_name": "Budi Santoso", "user_id": testutil.StudentUserID},
			{"student_id": testutil.OtherStudentID, "nis": "12346", "full_name": "Ani Lestari"},
		},
	})
	s.requireStatus(roster, http.StatusOK)
	var rosterOut map[string]any
	if err := json.Unmarshal(roster.body, &rosterOut); err != nil {
		t.Fatalf("decode roster: %v", err)
	}
	if len(attendanceItems(t, rosterOut)) != 2 {
		t.Fatalf("roster = %v", rosterOut)
	}
	s.requireError(s.do(http.MethodPut, "/attendance/classes/"+world.classID+"/roster", teacher, map[string]any{
		"students": []map[string]any{{"student_id": "bad"}},
	}), http.StatusBadRequest, "BAD_REQUEST")
	status, rosterGet := attendanceGetMap(t, s, "/attendance/classes/"+world.classID+"/roster", teacher)
	if status != http.StatusOK || len(attendanceItems(t, rosterGet)) != 2 {
		t.Fatalf("get roster status=%d body=%v", status, rosterGet)
	}

	// Class geofence set/validation/clear (fallback then uses platform school geofence).
	setGeo := s.do(http.MethodPut, "/attendance/classes/"+world.classID+"/geofence", teacher, map[string]any{
		"room_name": " Lab ", "latitude": -6.21, "longitude": 106.81, "radius_m": 100,
	})
	s.requireStatus(setGeo, http.StatusOK)
	var classGeo map[string]any
	_ = json.Unmarshal(setGeo.body, &classGeo)
	if classGeo["room_name"] != "Lab" || classGeo["radius_m"].(float64) != 100 {
		t.Fatalf("class geofence = %v", classGeo)
	}
	s.requireError(s.do(http.MethodPut, "/attendance/classes/"+world.classID+"/geofence", teacher, map[string]any{
		"latitude": -6.21,
	}), http.StatusBadRequest, "BAD_REQUEST")
	s.requireError(s.do(http.MethodPut, "/attendance/classes/"+world.classID+"/geofence", teacher, map[string]any{
		"latitude": -6.21, "longitude": 106.81, "radius_m": 5,
	}), http.StatusBadRequest, "BAD_REQUEST")
	clearGeo := s.do(http.MethodPut, "/attendance/classes/"+world.classID+"/geofence", teacher, map[string]any{
		"room_name": "", "latitude": nil, "longitude": nil, "radius_m": nil,
	})
	s.requireStatus(clearGeo, http.StatusOK)

	// Session creation: forbidden role, checkin precondition, bound schedule.
	s.requireError(s.do(http.MethodPost, "/attendance/sessions", student, map[string]any{
		"class_id": world.classID, "session_date": "2026-12-31",
	}), http.StatusForbidden, "PERMISSION_DENIED")
	otherTeacher := testutil.Token(testutil.TeacherID, map[string]any{
		"roles": []string{"teacher"}, "schools": []string{testutil.OtherSchoolID},
	})
	s.requireError(s.do(http.MethodPost, "/attendance/sessions", otherTeacher, map[string]any{
		"class_id": world.classID, "session_date": "2026-12-31",
	}), http.StatusNotFound, "NOT_FOUND")

	// Disable check-in first to assert precondition, then re-enable.
	s.platform.Settings["attendance.checkin_enabled"] = false
	s.requireError(s.do(http.MethodPost, "/attendance/sessions", teacher, map[string]any{
		"class_id": world.classID, "session_date": "2026-12-31", "checkin_enabled": true, "checkin_mode": "qr",
	}), http.StatusPreconditionFailed, "PRECONDITION_FAILED")
	s.platform.Settings["attendance.checkin_enabled"] = true

	createResp := s.do(http.MethodPost, "/attendance/sessions", teacher, map[string]any{
		"class_id": world.classID, "session_date": "2026-12-31",
	})
	s.requireStatus(createResp, http.StatusCreated)
	var session map[string]any
	if err := json.Unmarshal(createResp.body, &session); err != nil {
		t.Fatalf("decode session: %v", err)
	}
	sessionID := session["id"].(string)
	if session["timetable_slot_id"] != slot.GetItem().GetId() || session["subject_id"] != world.subjectID {
		t.Fatalf("bound session = %v", session)
	}
	if session["period_start_at"] == nil || session["period_end_at"] == nil ||
		session["phase"] != "after" || session["edit_requires_reason"] != true {
		t.Fatalf("session schedule/phase = %v", session)
	}
	// Idempotent get-or-create returns same ID.
	againResp := s.do(http.MethodPost, "/attendance/sessions", teacher, map[string]any{
		"class_id": world.classID, "session_date": "2026-12-31",
	})
	s.requireStatus(againResp, http.StatusCreated)
	var again map[string]any
	_ = json.Unmarshal(againResp.body, &again)
	if again["id"] != sessionID {
		t.Fatalf("idempotent session id = %v want %s", again["id"], sessionID)
	}
	// Session list/detail.
	status, sessions := attendanceGetMap(t, s, "/attendance/sessions?class_id="+world.classID, teacher)
	if status != http.StatusOK || len(attendanceItems(t, sessions)) != 1 {
		t.Fatalf("list sessions status=%d body=%v", status, sessions)
	}
	status, detail := attendanceGetMap(t, s, "/attendance/sessions/"+sessionID, parent)
	if status != http.StatusOK || detail["id"] != sessionID {
		t.Fatalf("session detail status=%d body=%v", status, detail)
	}

	// Start check-in: opens QR window with geofence snapshot.
	startResp := s.do(http.MethodPost, "/attendance/sessions/"+sessionID+"/start-checkin", teacher, map[string]any{"mode": "qr"})
	s.requireStatus(startResp, http.StatusOK)
	var started map[string]any
	_ = json.Unmarshal(startResp.body, &started)
	if started["checkin_enabled"] != true || started["checkin_mode"] != "qr" ||
		started["checkin_deadline"] == nil || started["geo_lat"].(float64) != -6.2 ||
		started["geo_radius_m"].(float64) != 200 {
		t.Fatalf("started session = %v", started)
	}

	// QR token.
	qrResp := s.do(http.MethodGet, "/attendance/sessions/"+sessionID+"/qr-token", teacher, nil)
	s.requireStatus(qrResp, http.StatusOK)
	var qr map[string]any
	_ = json.Unmarshal(qrResp.body, &qr)
	token, _ := qr["token"].(string)
	if !strings.HasPrefix(token, "v1|"+sessionID+"|") || qr["expires_at"] == "" {
		t.Fatalf("qr token = %v", qr)
	}
	s.requireError(s.do(http.MethodGet, "/attendance/sessions/"+sessionID+"/qr-token", student, nil),
		http.StatusForbidden, "PERMISSION_DENIED")

	// Check-in info.
	status, info := attendanceGetMap(t, s, "/attendance/sessions/"+sessionID+"/checkin-info", student)
	if status != http.StatusOK || info["checkin_active"] != true || info["already_checked_in"] != false ||
		info["student_name"] != "Budi Santoso" {
		t.Fatalf("checkin info status=%d body=%v", status, info)
	}
	s.requireError(s.do(http.MethodGet, "/attendance/sessions/"+sessionID+"/checkin-info", teacher, nil),
		http.StatusForbidden, "PERMISSION_DENIED")

	// Check-in validation errors.
	s.requireError(s.do(http.MethodPost, "/attendance/sessions/"+sessionID+"/checkin", teacher, map[string]any{
		"method": "qr", "token": token, "latitude": -6.2, "longitude": 106.8, "accuracy_m": 10,
	}), http.StatusForbidden, "PERMISSION_DENIED")
	s.requireError(s.do(http.MethodPost, "/attendance/sessions/"+sessionID+"/checkin", student, map[string]any{
		"method": "qr", "token": "v1|wrong|1|sig", "latitude": -6.2, "longitude": 106.8, "accuracy_m": 10,
	}), http.StatusBadRequest, "QR_INVALID")
	s.requireError(s.do(http.MethodPost, "/attendance/sessions/"+sessionID+"/checkin", student, map[string]any{
		"method": "qr", "token": token, "latitude": -6.3, "longitude": 106.9, "accuracy_m": 10,
	}), http.StatusBadRequest, "OUTSIDE_GEOFENCE")
	s.requireError(s.do(http.MethodPost, "/attendance/sessions/"+sessionID+"/checkin", student, map[string]any{
		"method": "qr", "token": token, "latitude": -6.2, "longitude": 106.8, "accuracy_m": 500,
	}), http.StatusBadRequest, "LOCATION_INACCURATE")
	s.requireError(s.do(http.MethodPost, "/attendance/sessions/"+sessionID+"/checkin", student, map[string]any{
		"method": "qr", "token": token,
	}), http.StatusBadRequest, "LOCATION_REQUIRED")

	// Successful check-in and idempotent repeat.
	checkinResp := s.do(http.MethodPost, "/attendance/sessions/"+sessionID+"/checkin", student, map[string]any{
		"method": "qr", "token": token, "latitude": -6.2, "longitude": 106.8, "accuracy_m": 12,
	})
	s.requireStatus(checkinResp, http.StatusOK)
	var checkin map[string]any
	_ = json.Unmarshal(checkinResp.body, &checkin)
	if checkin["status"] != "hadir" || checkin["already_checked_in"] != false ||
		checkin["student_id"] != testutil.StudentID || checkin["distance_m"] == nil {
		t.Fatalf("checkin = %v", checkin)
	}
	repeatResp := s.do(http.MethodPost, "/attendance/sessions/"+sessionID+"/checkin", student, map[string]any{
		"method": "qr", "token": token, "latitude": -6.2, "longitude": 106.8, "accuracy_m": 12,
	})
	s.requireStatus(repeatResp, http.StatusOK)
	var repeat map[string]any
	_ = json.Unmarshal(repeatResp.body, &repeat)
	if repeat["already_checked_in"] != true || repeat["status"] != "hadir" {
		t.Fatalf("repeat checkin = %v", repeat)
	}
	status, infoAfter := attendanceGetMap(t, s, "/attendance/sessions/"+sessionID+"/checkin-info", student)
	if status != http.StatusOK || infoAfter["already_checked_in"] != true || infoAfter["my_status"] != "hadir" {
		t.Fatalf("checkin info after status=%d body=%v", status, infoAfter)
	}

	// Live monitoring (teacher) vs denied for student.
	status, live := attendanceGetMap(t, s, "/attendance/sessions/"+sessionID+"/live", teacher)
	if status != http.StatusOK || live["checkin_count"].(float64) != 1 {
		t.Fatalf("live status=%d body=%v", status, live)
	}
	liveStudents := live["students"].([]any)
	if len(liveStudents) != 2 {
		t.Fatalf("live students = %v", liveStudents)
	}
	var budiLive map[string]any
	for _, raw := range liveStudents {
		item := raw.(map[string]any)
		if item["student_id"] == testutil.StudentID {
			budiLive = item
		}
	}
	if budiLive == nil || budiLive["status"] != "hadir" ||
		budiLive["source"] != "qr" || budiLive["checkin_method"] != "qr" {
		t.Fatalf("budi live = %v (all=%v)", budiLive, liveStudents)
	}
	s.requireError(s.do(http.MethodGet, "/attendance/sessions/"+sessionID+"/live", student, nil),
		http.StatusForbidden, "PERMISSION_DENIED")

	// Single record validation + submit with edit reason.
	s.requireError(s.do(http.MethodPost, "/attendance/sessions/"+sessionID+"/records", teacher, map[string]any{
		"student_id": testutil.OtherStudentID, "status": "izin",
	}), http.StatusBadRequest, "BAD_REQUEST")
	s.requireError(s.do(http.MethodPost, "/attendance/sessions/"+sessionID+"/records", teacher, map[string]any{
		"student_id": testutil.OtherStudentID, "status": "izin", "note": "Surat dokter",
	}), http.StatusBadRequest, "REASON_REQUIRED")
	s.requireStatus(s.do(http.MethodPost, "/attendance/sessions/"+sessionID+"/records", teacher, map[string]any{
		"student_id": testutil.OtherStudentID, "status": "izin", "note": "Surat dokter", "reason": "Input awal",
	}), http.StatusOK)
	s.requireError(s.do(http.MethodPost, "/attendance/sessions/"+sessionID+"/submit", teacher, map[string]any{
		"items": []map[string]any{{"student_id": testutil.OtherStudentID, "status": "sakit", "note": "Demam"}},
	}), http.StatusBadRequest, "REASON_REQUIRED")
	s.requireStatus(s.do(http.MethodPost, "/attendance/sessions/"+sessionID+"/submit", teacher, map[string]any{
		"items": []map[string]any{
			{"student_id": testutil.OtherStudentID, "status": "sakit", "note": "Demam"},
		},
		"source": "manual", "reason": "Koreksi presensi",
	}), http.StatusOK)
	s.requireError(s.do(http.MethodPost, "/attendance/sessions/"+sessionID+"/submit", teacher, map[string]any{
		"items": []map[string]any{{"student_id": testutil.OtherStudentID, "status": "hadir"}},
	}), http.StatusBadRequest, "REASON_REQUIRED")
	s.requireStatus(s.do(http.MethodPost, "/attendance/sessions/"+sessionID+"/submit", teacher, map[string]any{
		"items":  []map[string]any{},
		"source": "manual", "reason": "Tidak ada perubahan",
	}), http.StatusOK)

	// Records list; student/parent see only own record.
	status, recordsResp := attendanceGetMap(t, s, "/attendance/sessions/"+sessionID+"/records", teacher)
	if status != http.StatusOK || len(attendanceItems(t, recordsResp)) != 2 {
		t.Fatalf("records status=%d body=%v", status, recordsResp)
	}
	status, studentRecords := attendanceGetMap(t, s, "/attendance/sessions/"+sessionID+"/records", student)
	if status != http.StatusOK || len(attendanceItems(t, studentRecords)) != 1 {
		t.Fatalf("student records status=%d body=%v", status, studentRecords)
	}
	var aniRecordID string
	for _, raw := range attendanceItems(t, recordsResp) {
		rec := raw.(map[string]any)
		if rec["student_id"] == testutil.OtherStudentID {
			aniRecordID = rec["id"].(string)
			if rec["status"] != "sakit" || rec["note"] != "Demam" {
				t.Fatalf("ani record = %v", rec)
			}
		}
	}
	if aniRecordID == "" {
		t.Fatal("missing Ani record")
	}
	// Record history includes reason.
	status, histResp := attendanceGetMap(t, s, "/attendance/records/"+aniRecordID+"/history", teacher)
	if status != http.StatusOK || len(attendanceItems(t, histResp)) < 2 {
		t.Fatalf("history status=%d body=%v", status, histResp)
	}
	foundReason := false
	for _, raw := range attendanceItems(t, histResp) {
		if raw.(map[string]any)["reason"] == "Koreksi presensi" {
			foundReason = true
		}
	}
	if !foundReason {
		t.Fatalf("history missing reason: %v", histResp)
	}

	// Attachments: upload, add with required reason, list, delete with reason.
	var mp bytes.Buffer
	writer := multipart.NewWriter(&mp)
	part, _ := writer.CreateFormFile("file", "surat-dokter.pdf")
	_, _ = io.WriteString(part, "surat dokter content")
	_ = writer.Close()
	req, _ := http.NewRequest(http.MethodPost, s.apiURL+"/attendance/uploads", &mp)
	req.Header.Set("Authorization", "Bearer "+teacher)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	upResp, err := s.client.Do(req)
	if err != nil {
		t.Fatalf("upload: %v", err)
	}
	upRaw, _ := io.ReadAll(upResp.Body)
	upResp.Body.Close()
	if upResp.StatusCode != http.StatusCreated {
		t.Fatalf("upload status=%d body=%s", upResp.StatusCode, upRaw)
	}
	var uploaded map[string]any
	_ = json.Unmarshal(upRaw, &uploaded)
	storageKey := uploaded["storage_key"].(string)
	if !strings.HasPrefix(storageKey, "attendance/") || uploaded["url"] == "" {
		t.Fatalf("uploaded = %v", uploaded)
	}
	s.requireError(s.do(http.MethodPost, "/attendance/records/"+aniRecordID+"/attachments", teacher, map[string]any{
		"storage_key": storageKey, "file_name": "surat-dokter.pdf", "mime_type": "application/pdf",
	}), http.StatusBadRequest, "REASON_REQUIRED")
	attResp := s.do(http.MethodPost, "/attendance/records/"+aniRecordID+"/attachments", teacher, map[string]any{
		"storage_key": storageKey, "file_name": "surat-dokter.pdf", "mime_type": "application/pdf",
		"size_bytes": 20, "reason": "Bukti surat",
	})
	s.requireStatus(attResp, http.StatusCreated)
	var att map[string]any
	_ = json.Unmarshal(attResp.body, &att)
	attachmentID := att["id"].(string)
	if att["storage_key"] != storageKey || !strings.Contains(att["url"].(string), "/media/object/") {
		t.Fatalf("attachment = %v", att)
	}
	status, recordsAtt := attendanceGetMap(t, s, "/attendance/sessions/"+sessionID+"/records", teacher)
	if status != http.StatusOK {
		t.Fatalf("records status = %d", status)
	}
	foundAtt := false
	for _, raw := range attendanceItems(t, recordsAtt) {
		rec := raw.(map[string]any)
		if rec["id"] == aniRecordID {
			if list, ok := rec["attachments"].([]any); ok && len(list) == 1 {
				foundAtt = true
			}
		}
	}
	if !foundAtt {
		t.Fatalf("attachment not listed: %v", recordsAtt)
	}
	s.requireError(s.do(http.MethodDelete, "/attendance/attachments/"+attachmentID, teacher, nil),
		http.StatusBadRequest, "REASON_REQUIRED")
	s.requireStatus(s.do(http.MethodDelete, "/attendance/attachments/"+attachmentID+"?reason=Hapus+lampiran", teacher, nil),
		http.StatusOK)

	// Student/parent views.
	status, studentList := attendanceGetMap(t, s, "/attendance/students/"+testutil.StudentID, student)
	if status != http.StatusOK || len(attendanceItems(t, studentList)) != 1 {
		t.Fatalf("student attendance status=%d body=%v", status, studentList)
	}
	row := attendanceItems(t, studentList)[0].(map[string]any)
	if row["session_id"] != sessionID || row["status"] != "hadir" || row["checkin_method"] != "qr" {
		t.Fatalf("student attendance row = %v", row)
	}
	status, parentList := attendanceGetMap(t, s, "/attendance/students/"+testutil.StudentID, parent)
	if status != http.StatusOK || len(attendanceItems(t, parentList)) != 1 {
		t.Fatalf("parent attendance status=%d body=%v", status, parentList)
	}
	s.requireError(s.do(http.MethodGet, "/attendance/students/"+testutil.OtherStudentID, student, nil),
		http.StatusNotFound, "NOT_FOUND")
	s.requireError(s.do(http.MethodGet, "/attendance/students/"+testutil.OtherStudentID, parent, nil),
		http.StatusNotFound, "NOT_FOUND")
	status, myList := attendanceGetMap(t, s, "/attendance/students/me", student)
	if status != http.StatusOK || len(attendanceItems(t, myList)) != 1 {
		t.Fatalf("student me status=%d body=%v", status, myList)
	}
	status, studentDetail := attendanceGetMap(t, s, "/attendance/students/"+testutil.StudentID+"/sessions/"+sessionID, student)
	if status != http.StatusOK || studentDetail["session_id"] != sessionID || studentDetail["status"] != "hadir" {
		t.Fatalf("student detail status=%d body=%v", status, studentDetail)
	}

	// Recap.
	status, recap := attendanceGetMap(t, s, "/attendance/recap?class_id="+world.classID+"&year=2026&month=12", teacher)
	if status != http.StatusOK || len(attendanceItems(t, recap)) < 2 {
		t.Fatalf("recap status=%d body=%v", status, recap)
	}
	foundBudiRecap := false
	for _, raw := range attendanceItems(t, recap) {
		item := raw.(map[string]any)
		if item["nis"] == "12345" {
			foundBudiRecap = true
			if item["name"] != "Budi Santoso" || item["hadir"].(float64) < 1 {
				t.Fatalf("budi recap = %v", item)
			}
		}
	}
	if !foundBudiRecap {
		t.Fatalf("budi missing from recap: %v", recap)
	}

	// Offline sync: new session, applied, duplicate idempotent, conflict.
	create2 := s.do(http.MethodPost, "/attendance/sessions", teacher, map[string]any{
		"class_id": world.classID, "session_date": "2026-12-30",
	})
	s.requireStatus(create2, http.StatusCreated)
	var session2 map[string]any
	_ = json.Unmarshal(create2.body, &session2)
	session2ID := session2["id"].(string)
	nowISO := time.Now().UTC().Format(time.RFC3339)
	syncResp := s.do(http.MethodPost, "/attendance/sync", teacher, map[string]any{
		"school_id": testutil.SchoolID, "session_id": session2ID, "idempotency_key": "offline-1",
		"items": []map[string]any{{
			"student_id": testutil.StudentID, "status": "hadir", "recorded_at": nowISO, "notes": "offline",
		}},
	})
	s.requireStatus(syncResp, http.StatusOK)
	var syncOut map[string]any
	_ = json.Unmarshal(syncResp.body, &syncOut)
	if syncOut["status"] != "applied" || syncOut["synced_count"].(float64) != 1 || syncOut["conflict_count"].(float64) != 0 {
		t.Fatalf("sync out = %v", syncOut)
	}
	dupSync := s.do(http.MethodPost, "/attendance/sync", teacher, map[string]any{
		"school_id": testutil.SchoolID, "session_id": session2ID, "idempotency_key": "offline-1",
		"items": []map[string]any{{
			"student_id": testutil.StudentID, "status": "hadir", "recorded_at": nowISO,
		}},
	})
	s.requireStatus(dupSync, http.StatusOK)
	var dupOut map[string]any
	_ = json.Unmarshal(dupSync.body, &dupOut)
	if dupOut["status"] != "duplicate_ignored" || dupOut["synced_count"].(float64) != 1 {
		t.Fatalf("dup sync = %v", dupOut)
	}
	oldISO := "2020-01-01T00:00:00Z"
	conflictSync := s.do(http.MethodPost, "/attendance/sync", teacher, map[string]any{
		"school_id": testutil.SchoolID, "session_id": session2ID, "idempotency_key": "offline-2",
		"items": []map[string]any{{
			"student_id": testutil.StudentID, "status": "alpa", "recorded_at": oldISO,
		}},
	})
	s.requireStatus(conflictSync, http.StatusOK)
	var conflictOut map[string]any
	_ = json.Unmarshal(conflictSync.body, &conflictOut)
	if conflictOut["status"] != "applied" || conflictOut["synced_count"].(float64) != 0 ||
		conflictOut["conflict_count"].(float64) != 1 || !strings.Contains(conflictOut["conflicts_json"].(string), "server_newer") {
		t.Fatalf("conflict sync = %v", conflictOut)
	}
}
