package feature_test

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"google.golang.org/grpc/codes"

	academicv1 "github.com/edulink/academic/gen/academic/v1"
	assignmentsbiz "github.com/edulink/academic/internal/feature/assignments/biz"
	"github.com/edulink/academic/tests/testutil"
)

type academicWorld struct {
	yearID     string
	secondYear string
	semesterID string
	subjectID  string
	subject2ID string
	classID    string
}

func seedAcademicWorld(t *testing.T, s *stack) academicWorld {
	t.Helper()
	periodResp := s.requireStatus(s.do(http.MethodPost, "/academic-years/period", testutil.OwnerToken(), map[string]any{
		"school_id":       testutil.SchoolID,
		"start_date":      "2026-07-01",
		"end_date":        "2027-06-30",
		"curriculum_code": "MERDEKA-SMA",
		"auto_years":      2,
		"make_active":     true,
	}), http.StatusCreated)
	var period academicv1.CreateAcademicYearPeriodResponse
	periodResp.decode(t, &period)
	if len(period.GetItems()) != 2 {
		t.Fatalf("period years = %d", len(period.GetItems()))
	}
	year := period.GetItems()[0]
	second := period.GetItems()[1]

	semsResp := s.requireStatus(s.do(http.MethodGet, "/semesters?academic_year_id="+year.GetId(), testutil.TeacherToken(), nil), http.StatusOK)
	var sems academicv1.ListSemestersResponse
	semsResp.decode(t, &sems)
	if len(sems.GetItems()) != 2 {
		t.Fatalf("semesters = %d", len(sems.GetItems()))
	}

	subjResp := s.requireStatus(s.do(http.MethodPost, "/subjects", testutil.TeacherToken(), map[string]any{
		"code": "MTK", "name": "Matematika",
	}), http.StatusCreated)
	var subj academicv1.CreateSubjectResponse
	subjResp.decode(t, &subj)

	subj2Resp := s.requireStatus(s.do(http.MethodPost, "/subjects", testutil.TeacherToken(), map[string]any{
		"code": "FIS", "name": "Fisika",
	}), http.StatusCreated)
	var subj2 academicv1.CreateSubjectResponse
	subj2Resp.decode(t, &subj2)

	classResp := s.requireStatus(s.do(http.MethodPost, "/classes", testutil.OwnerToken(), map[string]any{
		"school_id":           testutil.SchoolID,
		"academic_year_id":    year.GetId(),
		"name":                "X IPA 1",
		"homeroom_teacher_id": testutil.TeacherID,
	}), http.StatusCreated)
	var cl academicv1.CreateClassResponse
	classResp.decode(t, &cl)

	for _, sid := range []string{subj.GetItem().GetId(), subj2.GetItem().GetId()} {
		s.requireStatus(s.do(http.MethodPost, "/classes/"+cl.GetItem().GetId()+"/subjects", testutil.OwnerToken(), map[string]any{
			"subject_id": sid, "teacher_id": testutil.TeacherID, "weekly_hours": 4,
		}), http.StatusOK)
	}

	return academicWorld{
		yearID:     year.GetId(),
		secondYear: second.GetId(),
		semesterID: sems.GetItems()[0].GetId(),
		subjectID:  subj.GetItem().GetId(),
		subject2ID: subj2.GetItem().GetId(),
		classID:    cl.GetItem().GetId(),
	}
}

func TestAcademicsHTTPAndGRPCFlow(t *testing.T) {
	s := newStack(t)
	owner := testutil.OwnerToken()
	teacher := testutil.TeacherToken()
	it := testutil.Token(testutil.AdminID, map[string]any{"roles": []string{"it"}, "schools": []string{testutil.SchoolID}})
	student := testutil.StudentToken()

	// Academic context before any year: defaults from config integration.
	ctxResp := s.requireStatus(s.do(http.MethodGet, "/academic/context", teacher, nil), http.StatusOK)
	var ctxOut academicv1.GetAcademicContextResponse
	ctxResp.decode(t, &ctxOut)
	if ctxOut.GetContext().GetSchoolId() != testutil.SchoolID ||
		ctxOut.GetContext().GetTimezone() != "Asia/Jakarta" ||
		ctxOut.GetContext().GetAcademicYearId() != "" {
		t.Fatalf("initial context = %+v", ctxOut.GetContext())
	}

	// Curricula are seeded and readable by teachers.
	curResp := s.requireStatus(s.do(http.MethodGet, "/curricula", teacher, nil), http.StatusOK)
	var curricula academicv1.ListCurriculaResponse
	curResp.decode(t, &curricula)
	if len(curricula.GetItems()) < 8 {
		t.Fatalf("curricula = %d", len(curricula.GetItems()))
	}

	// Period creation creates years + semesters.
	periodResp := s.requireStatus(s.do(http.MethodPost, "/academic-years/period", owner, map[string]any{
		"school_id":       testutil.SchoolID,
		"start_date":      "2026-07-01",
		"end_date":        "2027-06-30",
		"curriculum_code": "MERDEKA-SMA",
		"auto_years":      2,
		"make_active":     true,
	}), http.StatusCreated)
	periodMap := periodResp.asMap(t)
	items, _ := periodMap["items"].([]any)
	if len(items) != 2 {
		t.Fatalf("period items = %v", periodMap)
	}
	firstItem, _ := items[0].(map[string]any)
	if firstItem["name"] != "2026/2027" || firstItem["is_active"] != true {
		t.Fatalf("first year = %v", firstItem)
	}
	var period academicv1.CreateAcademicYearPeriodResponse
	periodResp.decode(t, &period)
	year := period.GetItems()[0]
	second := period.GetItems()[1]

	// Duplicate period and duplicate year names conflict.
	s.requireError(s.do(http.MethodPost, "/academic-years/period", owner, map[string]any{
		"start_date": "2026-07-01", "end_date": "2027-06-30", "curriculum_code": "MERDEKA-SMA",
	}), http.StatusConflict, "CONFLICT")
	s.requireError(s.do(http.MethodPost, "/academic-years", owner, map[string]any{"name": "2026/2027"}), http.StatusConflict, "CONFLICT")

	// RBAC: IT and students cannot manage curriculum structures.
	s.requireError(s.do(http.MethodPost, "/subjects", it, map[string]any{"code": "X", "name": "X"}), http.StatusForbidden, "PERMISSION_DENIED")
	s.requireError(s.do(http.MethodPost, "/classes", student, map[string]any{"academic_year_id": year.GetId(), "name": "X"}), http.StatusForbidden, "PERMISSION_DENIED")

	// List years / semesters.
	yearsResp := s.requireStatus(s.do(http.MethodGet, "/academic-years?school_id="+testutil.SchoolID, owner, nil), http.StatusOK)
	var years academicv1.ListAcademicYearsResponse
	yearsResp.decode(t, &years)
	if len(years.GetItems()) != 2 {
		t.Fatalf("years = %d", len(years.GetItems()))
	}
	semsResp := s.requireStatus(s.do(http.MethodGet, "/semesters?academic_year_id="+year.GetId(), teacher, nil), http.StatusOK)
	var sems academicv1.ListSemestersResponse
	semsResp.decode(t, &sems)
	if len(sems.GetItems()) != 2 || sems.GetItems()[0].GetName() != "Ganjil" || sems.GetItems()[1].GetName() != "Genap" {
		t.Fatalf("semesters = %+v", sems.GetItems())
	}
	// Extra semester conflicts and activation toggles.
	s.requireError(s.do(http.MethodPost, "/semesters", owner, map[string]any{
		"academic_year_id": year.GetId(), "name": "Ganjil",
	}), http.StatusConflict, "CONFLICT")
	extraSem := s.requireStatus(s.do(http.MethodPost, "/semesters", owner, map[string]any{
		"academic_year_id": year.GetId(), "name": "Pendek", "is_active": true,
	}), http.StatusCreated)
	var extra academicv1.CreateSemesterResponse
	extraSem.decode(t, &extra)
	if !extra.GetItem().GetIsActive() {
		t.Fatalf("extra semester = %+v", extra.GetItem())
	}

	// Create standalone year and activate it.
	yrResp := s.requireStatus(s.do(http.MethodPost, "/academic-years", owner, map[string]any{
		"school_id": testutil.SchoolID, "name": "2029/2030",
	}), http.StatusCreated)
	var createdYear academicv1.CreateAcademicYearResponse
	yrResp.decode(t, &createdYear)
	actResp := s.requireStatus(s.do(http.MethodPost, "/academic-years/"+createdYear.GetItem().GetId()+"/activate", owner, map[string]any{"force": false}), http.StatusOK)
	var act academicv1.SetActiveAcademicYearResponse
	actResp.decode(t, &act)
	if !act.GetOk() {
		t.Fatal("set active year returned false")
	}
	// Update period date range on the active year.
	updResp := s.requireStatus(s.do(http.MethodPut, "/academic-years/"+createdYear.GetItem().GetId()+"/period", owner, map[string]any{
		"start_date": "2029-07-01", "end_date": "2030-06-30", "curriculum_code": "MERDEKA-SMA", "force": true,
	}), http.StatusOK)
	var upd academicv1.UpdateAcademicYearPeriodResponse
	updResp.decode(t, &upd)
	if upd.GetItem().GetStartDate() != "2029-07-01" {
		t.Fatalf("updated period = %+v", upd.GetItem())
	}

	// Context now resolves the active year and its semester.
	ctxResp = s.requireStatus(s.do(http.MethodGet, "/academic/context", teacher, nil), http.StatusOK)
	ctxResp.decode(t, &ctxOut)
	if ctxOut.GetContext().GetAcademicYearId() != year.GetId() && ctxOut.GetContext().GetAcademicYearId() != createdYear.GetItem().GetId() {
		t.Fatalf("context year = %+v", ctxOut.GetContext())
	}

	// Subjects: create, conflict, update, list.
	subjResp := s.requireStatus(s.do(http.MethodPost, "/subjects", teacher, map[string]any{
		"code": "MTK", "name": "Matematika",
	}), http.StatusCreated)
	var subj academicv1.CreateSubjectResponse
	subjResp.decode(t, &subj)
	s.requireError(s.do(http.MethodPost, "/subjects", owner, map[string]any{
		"code": "mtk", "name": "Duplikat",
	}), http.StatusConflict, "CONFLICT")
	s.requireStatus(s.do(http.MethodPut, "/subjects/"+subj.GetItem().GetId(), teacher, map[string]any{
		"name": "Matematika Lanjut", "is_active": false,
	}), http.StatusOK)
	subj2Resp := s.requireStatus(s.do(http.MethodPost, "/subjects", owner, map[string]any{
		"code": "FIS", "name": "Fisika",
	}), http.StatusCreated)
	var subj2 academicv1.CreateSubjectResponse
	subj2Resp.decode(t, &subj2)
	subjectsResp := s.requireStatus(s.do(http.MethodGet, "/subjects", student, nil), http.StatusOK)
	var subjects academicv1.ListSubjectsResponse
	subjectsResp.decode(t, &subjects)
	if len(subjects.GetItems()) != 2 {
		t.Fatalf("subjects = %+v", subjects.GetItems())
	}

	// Classes: create, detail, update, list, duplicate conflict.
	classResp := s.requireStatus(s.do(http.MethodPost, "/classes", owner, map[string]any{
		"school_id": testutil.SchoolID, "academic_year_id": year.GetId(),
		"name": "X IPA 1", "homeroom_teacher_id": testutil.TeacherID,
	}), http.StatusCreated)
	var cl academicv1.CreateClassResponse
	classResp.decode(t, &cl)
	classID := cl.GetItem().GetId()
	if cl.GetItem().GetCapacity() != 32 {
		t.Fatalf("class default capacity = %d", cl.GetItem().GetCapacity())
	}
	detailResp := s.requireStatus(s.do(http.MethodGet, "/classes/"+classID, teacher, nil), http.StatusOK)
	var detail academicv1.GetClassResponse
	detailResp.decode(t, &detail)
	if detail.GetDetail().GetHomeroomTeacherName() != "Ibu Guru" || detail.GetDetail().GetStudentCount() != 0 {
		t.Fatalf("class detail = %+v", detail.GetDetail())
	}
	s.requireError(s.do(http.MethodPost, "/classes", owner, map[string]any{
		"academic_year_id": year.GetId(), "name": "X IPA 1",
	}), http.StatusConflict, "CONFLICT")
	s.requireStatus(s.do(http.MethodPut, "/classes/"+classID, owner, map[string]any{
		"name": "X IPA 1A", "capacity": 36, "homeroom_teacher_id": testutil.TeacherID,
	}), http.StatusOK)
	listClassesResp := s.requireStatus(s.do(http.MethodGet, "/classes?academic_year_id="+year.GetId(), teacher, nil), http.StatusOK)
	var classes academicv1.ListClassesResponse
	listClassesResp.decode(t, &classes)
	if len(classes.GetItems()) != 1 || classes.GetItems()[0].GetName() != "X IPA 1A" || classes.GetItems()[0].GetCapacity() != 36 {
		t.Fatalf("classes = %+v", classes.GetItems())
	}

	// Class-subject upsert + update and teacher validation.
	s.requireError(s.do(http.MethodPost, "/classes/"+classID+"/subjects", owner, map[string]any{
		"subject_id": subj.GetItem().GetId(), "teacher_id": testutil.StudentUserID,
	}), http.StatusForbidden, "PERMISSION_DENIED")
	csResp := s.requireStatus(s.do(http.MethodPost, "/classes/"+classID+"/subjects", owner, map[string]any{
		"subject_id": subj.GetItem().GetId(), "teacher_id": testutil.TeacherID, "weekly_hours": 4,
	}), http.StatusOK)
	var cs academicv1.UpsertClassSubjectResponse
	csResp.decode(t, &cs)
	if cs.GetItem().GetWeeklyHours() != 4 || cs.GetItem().GetPassingGrade() != 70 {
		t.Fatalf("class subject = %+v", cs.GetItem())
	}
	s.requireStatus(s.do(http.MethodPut, "/classes/"+classID+"/subjects/"+subj2.GetItem().GetId(), owner, map[string]any{
		"subject_id": subj2.GetItem().GetId(),
	}), http.StatusOK)
	s.requireStatus(s.do(http.MethodPost, "/classes/"+classID+"/subjects", owner, map[string]any{
		"subject_id": subj2.GetItem().GetId(), "teacher_id": testutil.TeacherID, "weekly_hours": 2,
	}), http.StatusOK)
	s.requireStatus(s.do(http.MethodPut, "/classes/"+classID+"/subjects/"+subj2.GetItem().GetId(), teacher, map[string]any{
		"weekly_hours": 5, "passing_grade": 75.0,
	}), http.StatusOK)

	// Copy class structure to the second year (idempotent).
	copyResp := s.requireStatus(s.do(http.MethodPost, "/classes/copy", owner, map[string]any{
		"school_id": testutil.SchoolID, "from_academic_year_id": year.GetId(), "to_academic_year_id": second.GetId(),
	}), http.StatusCreated)
	var copied academicv1.CopyClassStructureResponse
	copyResp.decode(t, &copied)
	if copied.GetCopied() != 1 {
		t.Fatalf("copied = %d", copied.GetCopied())
	}
	copyAgain := s.requireStatus(s.do(http.MethodPost, "/classes/copy", owner, map[string]any{
		"school_id": testutil.SchoolID, "from_academic_year_id": year.GetId(), "to_academic_year_id": second.GetId(),
	}), http.StatusCreated)
	copyAgain.decode(t, &copied)
	if copied.GetCopied() != 0 {
		t.Fatalf("copied again = %d", copied.GetCopied())
	}

	// Timetable: create, conflict, list, delete.
	slotResp := s.requireStatus(s.do(http.MethodPost, "/timetable-slots", owner, map[string]any{
		"class_id": classID, "subject_id": subj.GetItem().GetId(), "teacher_id": testutil.TeacherID,
		"day_of_week": 0, "start_time": "07:00", "end_time": "08:00", "room": "R1",
		"semester_id": sems.GetItems()[0].GetId(),
	}), http.StatusCreated)
	var slot academicv1.CreateTimetableSlotResponse
	slotResp.decode(t, &slot)
	if slot.GetItem().GetStartTime() != "07:00" || slot.GetTeacherJpWarning() {
		t.Fatalf("slot = %+v", slot.GetItem())
	}
	s.requireError(s.do(http.MethodPost, "/timetable-slots", owner, map[string]any{
		"class_id": classID, "subject_id": subj.GetItem().GetId(),
		"day_of_week": 0, "start_time": "07:30", "end_time": "08:30",
	}), http.StatusConflict, "CONFLICT")
	slotsResp := s.requireStatus(s.do(http.MethodGet, "/timetable-slots?class_id="+classID, teacher, nil), http.StatusOK)
	var slots academicv1.ListTimetableSlotsResponse
	slotsResp.decode(t, &slots)
	if len(slots.GetItems()) != 1 {
		t.Fatalf("slots = %+v", slots.GetItems())
	}
	s.requireStatus(s.do(http.MethodDelete, "/timetable-slots/"+slot.GetItem().GetId(), owner, nil), http.StatusOK)

	// Delete class cascades related rows.
	s.requireStatus(s.do(http.MethodDelete, "/classes/"+classID, owner, nil), http.StatusOK)
	s.requireError(s.do(http.MethodGet, "/classes/"+classID, owner, nil), http.StatusNotFound, "NOT_FOUND")

	// gRPC parity: create subject, conflict mapping, RBAC mapping.
	var gsubj academicv1.CreateSubjectResponse
	if err := s.grpcCall(owner, grpcMethod("AcademicsService", "CreateSubject"), &academicv1.CreateSubjectRequest{
		Code: "KIM", Name: "Kimia",
	}, &gsubj); err != nil {
		t.Fatalf("grpc create subject: %v", err)
	}
	err := s.grpcCall(owner, grpcMethod("AcademicsService", "CreateSubject"), &academicv1.CreateSubjectRequest{
		Code: "kim", Name: "Duplicate",
	}, &academicv1.CreateSubjectResponse{})
	s.requireGRPCCode(err, codes.AlreadyExists)
	err = s.grpcCall(testutil.StudentToken(), grpcMethod("AcademicsService", "CreateSubject"), &academicv1.CreateSubjectRequest{
		Code: "BIO", Name: "Biologi",
	}, &academicv1.CreateSubjectResponse{})
	s.requireGRPCCode(err, codes.PermissionDenied)
	var glist academicv1.ListAcademicYearsResponse
	if err := s.grpcCall(teacher, grpcMethod("AcademicsService", "ListAcademicYears"), &academicv1.ListAcademicYearsRequest{}, &glist); err != nil {
		t.Fatalf("grpc list years: %v", err)
	}
	if len(glist.GetItems()) != 3 {
		t.Fatalf("grpc years = %d", len(glist.GetItems()))
	}
	var gctx academicv1.GetAcademicContextResponse
	if err := s.grpcCall(teacher, grpcMethod("AcademicsService", "GetAcademicContext"), &academicv1.GetAcademicContextRequest{}, &gctx); err != nil {
		t.Fatalf("grpc context: %v", err)
	}
	if gctx.GetContext().GetTimezone() != "Asia/Jakarta" {
		t.Fatalf("grpc context = %+v", gctx.GetContext())
	}
}

func TestAssessmentsHTTPAndGRPCFlow(t *testing.T) {
	s := newStack(t)
	w := seedAcademicWorld(t, s)
	owner := testutil.OwnerToken()
	teacher := testutil.TeacherToken()
	student := testutil.StudentToken()
	principal := testutil.Token(testutil.OwnerID, map[string]any{"roles": []string{"principal"}, "schools": []string{testutil.SchoolID}})

	// Create assessment with defaults.
	assessResp := s.requireStatus(s.do(http.MethodPost, "/assessments", teacher, map[string]any{
		"class_id": w.classID, "subject_id": w.subjectID, "title": "UH 1 Matematika",
	}), http.StatusCreated)
	assessMap := assessResp.asMap(t)
	item, _ := assessMap["item"].(map[string]any)
	if item["class_id"] != w.classID || item["category"] != "daily" || item["max_score"] != float64(100) || item["assessment_type"] != "uh" {
		t.Fatalf("assessment item = %v", assessMap)
	}
	var mathAssess academicv1.CreateAssessmentResponse
	assessResp.decode(t, &mathAssess)
	mathID := mathAssess.GetItem().GetId()

	// RBAC and validation errors.
	s.requireError(s.do(http.MethodPost, "/assessments", principal, map[string]any{
		"class_id": w.classID, "title": "x",
	}), http.StatusForbidden, "PERMISSION_DENIED")
	s.requireError(s.do(http.MethodPost, "/assessments", owner, map[string]any{
		"class_id": w.classID, "title": " ",
	}), http.StatusBadRequest, "BAD_REQUEST")
	s.requireError(s.do(http.MethodPost, "/assessments", owner, map[string]any{
		"class_id": w.classID, "title": "x", "max_score": 2000,
	}), http.StatusBadRequest, "BAD_REQUEST")

	// List assessments filtered by class.
	listResp := s.requireStatus(s.do(http.MethodGet, "/assessments?class_id="+w.classID, teacher, nil), http.StatusOK)
	var assessments academicv1.ListAssessmentsResponse
	listResp.decode(t, &assessments)
	if len(assessments.GetItems()) != 1 {
		t.Fatalf("assessments = %+v", assessments.GetItems())
	}

	// Record subject 2 assessment and grades for two students across both subjects.
	physResp := s.requireStatus(s.do(http.MethodPost, "/assessments", teacher, map[string]any{
		"class_id": w.classID, "subject_id": w.subject2ID, "title": "UH Fisika", "category": "daily",
	}), http.StatusCreated)
	var physAssess academicv1.CreateAssessmentResponse
	physResp.decode(t, &physAssess)
	physID := physAssess.GetItem().GetId()

	gradeResp := s.requireStatus(s.do(http.MethodPut, "/assessments/"+mathID+"/grades/"+testutil.StudentID, teacher, map[string]any{
		"score": 85.04, "comment": "bagus",
	}), http.StatusOK)
	var gradeOK academicv1.RecordGradeResponse
	gradeResp.decode(t, &gradeOK)
	if !gradeOK.GetOk() {
		t.Fatal("record grade returned false")
	}
	batchResp := s.requireStatus(s.do(http.MethodPost, "/assessments/"+mathID+"/grades", teacher, map[string]any{
		"entries": []map[string]any{
			{"student_id": testutil.StudentID, "score": 85.04, "comment": "bagus"},
			{"student_id": testutil.OtherStudentID, "score": 90},
		},
	}), http.StatusOK)
	var batch academicv1.RecordGradesResponse
	batchResp.decode(t, &batch)
	if batch.GetSaved() != 2 {
		t.Fatalf("saved = %d", batch.GetSaved())
	}
	s.requireStatus(s.do(http.MethodPut, "/assessments/"+physID+"/grades/"+testutil.StudentID, teacher, map[string]any{
		"score": 70,
	}), http.StatusOK)
	s.requireStatus(s.do(http.MethodPost, "/assessments/"+physID+"/grades", teacher, map[string]any{
		"entries": []map[string]any{{"student_id": testutil.OtherStudentID, "score": 60}},
	}), http.StatusOK)
	s.requireError(s.do(http.MethodPut, "/assessments/"+mathID+"/grades/"+testutil.StudentID, teacher, map[string]any{
		"score": 101,
	}), http.StatusBadRequest, "BAD_REQUEST")
	gradesResp := s.requireStatus(s.do(http.MethodGet, "/assessments/"+mathID+"/grades", teacher, nil), http.StatusOK)
	var grades academicv1.ListGradesResponse
	gradesResp.decode(t, &grades)
	if len(grades.GetItems()) != 2 {
		t.Fatalf("grades = %+v", grades.GetItems())
	}
	found := false
	for _, g := range grades.GetItems() {
		if g.GetStudentId() == testutil.StudentID && g.GetScore() == 85 && g.GetComment() == "bagus" {
			found = true
		}
	}
	if !found {
		t.Fatalf("student grade not found: %+v", grades.GetItems())
	}

	// Remedial lifecycle: one per parent, non-remedial parents only, quota per subject.
	remResp := s.requireStatus(s.do(http.MethodPost, "/assessments/"+mathID+"/remedial", owner, map[string]any{
		"title": "Remedial UH 1",
	}), http.StatusCreated)
	var rem academicv1.CreateRemedialResponse
	remResp.decode(t, &rem)
	if rem.GetItem().GetCategory() != "remedial" || rem.GetItem().GetParentAssessmentId() != mathID {
		t.Fatalf("remedial = %+v", rem.GetItem())
	}
	s.requireError(s.do(http.MethodPost, "/assessments/"+mathID+"/remedial", owner, map[string]any{}), http.StatusConflict, "CONFLICT")
	s.requireError(s.do(http.MethodPost, "/assessments/"+rem.GetItem().GetId()+"/remedial", owner, map[string]any{}), http.StatusPreconditionFailed, "PRECONDITION_FAILED")

	// Report card generation, publish, immutability, PDF.
	genResp := s.requireStatus(s.do(http.MethodPost, "/report-cards/generate", owner, map[string]any{
		"school_id": testutil.SchoolID, "student_id": testutil.StudentID, "academic_year_id": w.yearID,
	}), http.StatusCreated)
	var gen academicv1.GenerateReportCardResponse
	genResp.decode(t, &gen)
	rc := gen.GetItem()
	if rc.GetStatus() == "blocked" {
		t.Fatalf("report blocked unexpectedly: %s", rc.GetPayloadJson())
	}
	var payload map[string]any
	if err := json.Unmarshal([]byte(rc.GetPayloadJson()), &payload); err != nil {
		t.Fatalf("report payload json: %v", err)
	}
	if payload["student_name"] != "Budi Santoso" {
		t.Fatalf("report payload = %v", payload)
	}
	s.requireError(s.do(http.MethodPost, "/report-cards/generate", student, map[string]any{
		"school_id": testutil.SchoolID, "student_id": testutil.StudentID, "academic_year_id": w.yearID,
	}), http.StatusForbidden, "PERMISSION_DENIED")
	s.requireError(s.do(http.MethodPost, "/report-cards/"+rc.GetId()+"/publish", teacher, map[string]any{}), http.StatusForbidden, "PERMISSION_DENIED")
	pubResp := s.requireStatus(s.do(http.MethodPost, "/report-cards/"+rc.GetId()+"/publish", owner, map[string]any{}), http.StatusOK)
	var pub academicv1.PublishReportCardResponse
	pubResp.decode(t, &pub)
	if pub.GetItem().GetStatus() != "published" || pub.GetItem().GetPublishedAt() == "" {
		t.Fatalf("published report = %+v", pub.GetItem())
	}
	s.requireError(s.do(http.MethodPost, "/report-cards/"+rc.GetId()+"/publish", owner, map[string]any{}), http.StatusConflict, "CONFLICT")
	pdfResp := s.requireStatus(s.do(http.MethodPost, "/report-cards/"+rc.GetId()+"/pdf", teacher, map[string]any{}), http.StatusOK)
	var pdf academicv1.GenerateReportCardPdfResponse
	pdfResp.decode(t, &pdf)
	if pdf.GetUrl() != "http://academic.test/media/object/reports/"+rc.GetId()+".pdf" {
		t.Fatalf("pdf url = %s", pdf.GetUrl())
	}
	if ok, err := s.storage.Exists(context.Background(), "reports/"+rc.GetId()+".pdf"); err != nil || !ok {
		t.Fatalf("report pdf missing in storage ok=%v err=%v", ok, err)
	}
	// Student can list own published report card, not others.
	ownList := s.requireStatus(s.do(http.MethodGet, "/report-cards", student, nil), http.StatusOK)
	var ownCards academicv1.ListReportCardsResponse
	ownList.decode(t, &ownCards)
	if len(ownCards.GetItems()) != 1 || ownCards.GetItems()[0].GetStudentId() != testutil.StudentID {
		t.Fatalf("student report cards = %+v", ownCards.GetItems())
	}
	s.requireError(s.do(http.MethodGet, "/report-cards?student_id="+testutil.OtherStudentID, student, nil), http.StatusForbidden, "PERMISSION_DENIED")

	// Analytics and export payloads.
	anResp := s.requireStatus(s.do(http.MethodGet, "/students/"+testutil.StudentID+"/analytics", owner, nil), http.StatusOK)
	var an academicv1.StudentAnalyticsResponse
	anResp.decode(t, &an)
	var analytics map[string]any
	if err := json.Unmarshal([]byte(an.GetJson()), &analytics); err != nil {
		t.Fatalf("analytics json: %v", err)
	}
	studentObj, _ := analytics["student"].(map[string]any)
	if studentObj["id"] != testutil.StudentID || studentObj["fullName"] != "Budi Santoso" {
		t.Fatalf("analytics student = %v", analytics["student"])
	}
	expResp := s.requireStatus(s.do(http.MethodGet, "/schools/"+testutil.SchoolID+"/export", owner, nil), http.StatusOK)
	var exp academicv1.ExportSchoolDataResponse
	expResp.decode(t, &exp)
	var exported map[string]any
	if err := json.Unmarshal([]byte(exp.GetJson()), &exported); err != nil {
		t.Fatalf("export json: %v", err)
	}
	if exported["school_id"] != testutil.SchoolID {
		t.Fatalf("export = %v", exported)
	}
	expClasses, _ := exported["classes"].([]any)
	if len(expClasses) != 1 {
		t.Fatalf("export classes = %v", exported["classes"])
	}
	s.requireError(s.do(http.MethodGet, "/schools/not-a-uuid/export", owner, nil), http.StatusBadRequest, "BAD_REQUEST")

	// gRPC parity: RBAC, create, list, PDF and analytics.
	var gAsm academicv1.ListAssessmentsResponse
	if err := s.grpcCall(teacher, grpcMethod("AssessmentsService", "ListAssessments"), &academicv1.ListAssessmentsRequest{
		ClassId: w.classID,
	}, &gAsm); err != nil {
		t.Fatalf("grpc list assessments: %v", err)
	}
	if len(gAsm.GetItems()) < 3 {
		t.Fatalf("grpc assessments = %d", len(gAsm.GetItems()))
	}
	err := s.grpcCall(principal, grpcMethod("AssessmentsService", "CreateAssessment"), &academicv1.CreateAssessmentRequest{
		ClassId: w.classID, Title: "Forbidden",
	}, &academicv1.CreateAssessmentResponse{})
	s.requireGRPCCode(err, codes.PermissionDenied)
	var gPDF academicv1.GenerateReportCardPdfResponse
	if err := s.grpcCall(teacher, grpcMethod("AssessmentsService", "GenerateReportCardPdf"), &academicv1.GenerateReportCardPdfRequest{
		ReportCardId: rc.GetId(),
	}, &gPDF); err != nil {
		t.Fatalf("grpc report pdf: %v", err)
	}
	if gPDF.GetUrl() != pdf.GetUrl() {
		t.Fatalf("grpc pdf url = %s", gPDF.GetUrl())
	}
	var gAnalytics academicv1.StudentAnalyticsResponse
	if err := s.grpcCall(owner, grpcMethod("AssessmentsService", "StudentAnalytics"), &academicv1.StudentAnalyticsRequest{
		StudentId: testutil.StudentID,
	}, &gAnalytics); err != nil {
		t.Fatalf("grpc analytics: %v", err)
	}
	if gAnalytics.GetJson() == "" {
		t.Fatal("grpc analytics empty")
	}
}

func TestAssignmentsMaterialsAndVideosHTTPAndGRPCFlow(t *testing.T) {
	s := newStack(t)
	w := seedAcademicWorld(t, s)
	teacher := testutil.TeacherToken()
	student := testutil.StudentToken()
	parent := testutil.ParentToken()

	// Student must be a member of the class via a recorded grade (no enrollment).
	assessResp := s.requireStatus(s.do(http.MethodPost, "/assessments", teacher, map[string]any{
		"class_id": w.classID, "subject_id": w.subjectID, "title": "UH 1",
	}), http.StatusCreated)
	var assess academicv1.CreateAssessmentResponse
	assessResp.decode(t, &assess)
	s.requireStatus(s.do(http.MethodPut, "/assessments/"+assess.GetItem().GetId()+"/grades/"+testutil.StudentID, teacher, map[string]any{
		"score": 80,
	}), http.StatusOK)

	// Create assignment; validation and RBAC errors.
	s.requireError(s.do(http.MethodPost, "/assignments", student, map[string]any{
		"class_id": w.classID, "title": "Tugas",
	}), http.StatusForbidden, "PERMISSION_DENIED")
	s.requireError(s.do(http.MethodPost, "/assignments", teacher, map[string]any{
		"class_id": w.classID, "title": "x", "attachment_url": "http://x/a.pdf",
	}), http.StatusBadRequest, "BAD_REQUEST")
	s.requireError(s.do(http.MethodPost, "/assignments", teacher, map[string]any{
		"class_id": w.classID, "title": "x", "attachment_url": "http://x/materials/../evil.pdf",
	}), http.StatusBadRequest, "BAD_REQUEST")
	asgResp := s.requireStatus(s.do(http.MethodPost, "/assignments", teacher, map[string]any{
		"class_id": w.classID, "subject_id": w.subjectID, "title": "Tugas 1",
		"description": "  kerjakan  ", "due_at": "2026-12-01T08:00:00+07:00", "max_score": 100,
	}), http.StatusCreated)
	var asg academicv1.CreateAssignmentResponse
	asgResp.decode(t, &asg)
	assignment := asg.GetItem()
	if assignment.GetStatus() != "published" || assignment.GetMaxScore() != 100 || assignment.GetTeacherId() != testutil.TeacherID {
		t.Fatalf("assignment = %+v", assignment)
	}

	// List assignments with scope and class filtering.
	listResp := s.requireStatus(s.do(http.MethodGet, "/assignments?class_id="+w.classID+"&limit=10", student, nil), http.StatusOK)
	var asgList academicv1.ListAssignmentsResponse
	listResp.decode(t, &asgList)
	if len(asgList.GetItems()) != 1 {
		t.Fatalf("assignments = %+v", asgList.GetItems())
	}
	s.requireError(s.do(http.MethodGet, "/assignments", testutil.Token(testutil.AdminID, map[string]any{
		"roles": []string{"it"}, "schools": []string{testutil.SchoolID},
	}), nil), http.StatusForbidden, "PERMISSION_DENIED")

	// Student assignment listing narrowed by identity.
	studentRowsResp := s.requireStatus(s.do(http.MethodGet, "/students/"+testutil.StudentID+"/assignments?class_id="+w.classID, student, nil), http.StatusOK)
	var studentRows academicv1.ListStudentAssignmentsResponse
	studentRowsResp.decode(t, &studentRows)
	if len(studentRows.GetItems()) != 1 || studentRows.GetItems()[0].GetSubmitted() {
		t.Fatalf("student assignments = %+v", studentRows.GetItems())
	}
	s.requireError(s.do(http.MethodGet, "/students/"+testutil.OtherStudentID+"/assignments", student, nil), http.StatusForbidden, "FORBIDDEN")
	parentRowsResp := s.requireStatus(s.do(http.MethodGet, "/students/"+testutil.StudentID+"/assignments", parent, nil), http.StatusOK)
	var parentRows academicv1.ListStudentAssignmentsResponse
	parentRowsResp.decode(t, &parentRows)
	if len(parentRows.GetItems()) != 1 {
		t.Fatalf("parent assignments = %+v", parentRows.GetItems())
	}

	// Submit assignment and revise.
	s.requireError(s.do(http.MethodPost, "/assignments/"+assignment.GetId()+"/submit", student, map[string]any{}), http.StatusBadRequest, "BAD_REQUEST")
	subResp := s.requireStatus(s.do(http.MethodPost, "/assignments/"+assignment.GetId()+"/submit", student, map[string]any{
		"content": "jawaban pertama",
	}), http.StatusCreated)
	var sub academicv1.SubmitAssignmentResponse
	subResp.decode(t, &sub)
	if sub.GetItem().GetStudentId() != testutil.StudentID || sub.GetItem().GetStudentName() != "Budi Santoso" || !sub.GetItem().GetLate() {
		t.Fatalf("submission = %+v", sub.GetItem())
	}
	revResp := s.requireStatus(s.do(http.MethodPost, "/assignments/"+assignment.GetId()+"/submit", student, map[string]any{
		"content": "jawaban revisi",
	}), http.StatusCreated)
	var revised academicv1.SubmitAssignmentResponse
	revResp.decode(t, &revised)
	if revised.GetItem().GetContent() != "jawaban revisi" {
		t.Fatalf("revised submission = %+v", revised.GetItem())
	}

	myResp := s.requireStatus(s.do(http.MethodGet, "/my-submissions?assignment_id="+assignment.GetId(), student, nil), http.StatusOK)
	var mine academicv1.ListMySubmissionsResponse
	myResp.decode(t, &mine)
	if len(mine.GetItems()) != 1 {
		t.Fatalf("my submissions = %+v", mine.GetItems())
	}
	subsResp := s.requireStatus(s.do(http.MethodGet, "/assignments/"+assignment.GetId()+"/submissions", teacher, nil), http.StatusOK)
	var subs academicv1.ListAssignmentSubmissionsResponse
	subsResp.decode(t, &subs)
	if len(subs.GetItems()) != 1 {
		t.Fatalf("submissions = %+v", subs.GetItems())
	}
	// Parent listing only sees their child's submissions.
	parentSubsResp := s.requireStatus(s.do(http.MethodGet, "/assignments/"+assignment.GetId()+"/submissions", parent, nil), http.StatusOK)
	var parentSubs academicv1.ListAssignmentSubmissionsResponse
	parentSubsResp.decode(t, &parentSubs)
	if len(parentSubs.GetItems()) != 1 || parentSubs.GetItems()[0].GetStudentId() != testutil.StudentID {
		t.Fatalf("parent submissions = %+v", parentSubs.GetItems())
	}

	// Grade submission and verify read-only lock.
	s.requireError(s.do(http.MethodPut, "/submissions/"+sub.GetItem().GetId()+"/grade", student, map[string]any{
		"score": 80,
	}), http.StatusForbidden, "PERMISSION_DENIED")
	s.requireError(s.do(http.MethodPut, "/submissions/"+sub.GetItem().GetId()+"/grade", teacher, map[string]any{
		"score": 101,
	}), http.StatusBadRequest, "BAD_REQUEST")
	gradeResp := s.requireStatus(s.do(http.MethodPut, "/submissions/"+sub.GetItem().GetId()+"/grade", teacher, map[string]any{
		"score": 89.96, "feedback": "  baik  ",
	}), http.StatusOK)
	var graded academicv1.GradeSubmissionResponse
	gradeResp.decode(t, &graded)
	if graded.GetItem().GetScore() != 90 || graded.GetItem().GetGradedAt() == "" {
		t.Fatalf("graded submission = %+v", graded.GetItem())
	}
	s.requireError(s.do(http.MethodPost, "/assignments/"+assignment.GetId()+"/submit", student, map[string]any{
		"content": "ubah",
	}), http.StatusConflict, "CONFLICT")
	studentRowsResp = s.requireStatus(s.do(http.MethodGet, "/students/"+testutil.StudentID+"/assignments", student, nil), http.StatusOK)
	studentRows.Reset()
	studentRowsResp.decode(t, &studentRows)
	if len(studentRows.GetItems()) != 1 || !studentRows.GetItems()[0].GetSubmitted() || studentRows.GetItems()[0].GetScore() != 90 {
		t.Fatalf("student rows after grade = %+v", studentRows.GetItems())
	}

	// Material attachments: must exist in storage, URL and size clamping.
	materialKey := "materials/0123456789abcdef0123456789abcdef.pdf"
	s.requireError(s.do(http.MethodPost, "/materials", teacher, map[string]any{
		"class_id": w.classID, "title": "Materi", "attachments": []map[string]any{{"key": materialKey}},
	}), http.StatusBadRequest, "BAD_REQUEST")
	if err := s.storage.Put(context.Background(), materialKey, []byte("isi"), "application/pdf"); err != nil {
		t.Fatalf("put storage: %v", err)
	}
	matResp := s.requireStatus(s.do(http.MethodPost, "/materials", teacher, map[string]any{
		"class_id": w.classID, "subject_id": w.subjectID, "title": "Materi 1",
		"description": "  catatan  ", "url": "https://example.test/baca",
		"attachments": []map[string]any{
			{"key": materialKey, "name": " modul.pdf ", "mime": " Application/PDF ", "size": 1024},
		},
	}), http.StatusCreated)
	var mat academicv1.CreateMaterialResponse
	matResp.decode(t, &mat)
	if mat.GetItem().GetDescription() != "catatan" || len(mat.GetItem().GetAttachments()) != 1 {
		t.Fatalf("material = %+v", mat.GetItem())
	}
	att := mat.GetItem().GetAttachments()[0]
	if att.GetName() != "modul.pdf" || att.GetMime() != "application/pdf" ||
		att.GetUrl() != "http://academic.test/media/object/"+materialKey {
		t.Fatalf("attachment = %+v", att)
	}
	matListResp := s.requireStatus(s.do(http.MethodGet, "/materials?class_id="+w.classID, student, nil), http.StatusOK)
	var materials academicv1.ListMaterialsResponse
	matListResp.decode(t, &materials)
	if len(materials.GetItems()) != 1 {
		t.Fatalf("materials = %+v", materials.GetItems())
	}
	s.requireStatus(s.do(http.MethodDelete, "/materials/"+mat.GetItem().GetId(), teacher, nil), http.StatusOK)
	if ok, err := s.storage.Exists(context.Background(), materialKey); err != nil || ok {
		t.Fatalf("material storage not deleted ok=%v err=%v", ok, err)
	}

	// Learning videos are ingested elsewhere; seed directly into the store.
	videoID := "55555555-5555-4555-8555-555555555551"
	stream := "http://academic.test/media/t/demo/videos/" + videoID
	now := "2027-01-04T10:00:00Z"
	s.store.Mu.Lock()
	s.store.Videos[videoID] = &assignmentsbiz.LearningVideo{
		ID: videoID, OrgID: testutil.OrgID, SchoolID: testutil.SchoolID,
		ClassID: w.classID, SubjectID: w.subjectID, TeacherID: testutil.TeacherID,
		Title: "Video Siap", Description: "desk", OriginalFilename: "video.mp4", SourceMime: "video/mp4",
		SourceKey: "videos/" + testutil.OrgID + "/" + videoID + "/source.mp4",
		Status:    "ready", ThumbnailKey: "videos/" + testutil.OrgID + "/" + videoID + "/thumb.jpg",
		RenditionsJSON: `[{"name":"720p","width":1280,"height":720,"bandwidth":2000000,"playlist":"720p/index.m3u8"}]`,
		CreatedAt:      mustTime(t, now), UpdatedAt: mustTime(t, now),
	}
	s.store.Mu.Unlock()
	videoResp := s.requireStatus(s.do(http.MethodGet, "/learning-videos/"+videoID, student, nil), http.StatusOK)
	var video academicv1.GetLearningVideoResponse
	videoResp.decode(t, &video)
	if video.GetVideo().GetHlsUrl() != stream+"/master.m3u8" ||
		video.GetVideo().GetMp4Url() != stream+"/source" ||
		video.GetVideo().GetThumbnailUrl() != stream+"/thumb.jpg" ||
		len(video.GetVideo().GetRenditions()) != 1 ||
		video.GetVideo().GetRenditions()[0].GetPlaylistUrl() != stream+"/720p/index.m3u8" {
		t.Fatalf("video = %+v", video.GetVideo())
	}
	videosResp := s.requireStatus(s.do(http.MethodGet, "/learning-videos?class_id="+w.classID+"&status=ready", teacher, nil), http.StatusOK)
	var videos academicv1.ListLearningVideosResponse
	videosResp.decode(t, &videos)
	if len(videos.GetItems()) != 1 {
		t.Fatalf("videos = %+v", videos.GetItems())
	}
	updVideoResp := s.requireStatus(s.do(http.MethodPut, "/learning-videos/"+videoID, teacher, map[string]any{
		"title": "  Video Baru  ", "description": "  baru  ",
	}), http.StatusOK)
	var updVideo academicv1.UpdateLearningVideoResponse
	updVideoResp.decode(t, &updVideo)
	if updVideo.GetVideo().GetTitle() != "Video Baru" || updVideo.GetVideo().GetDescription() != "baru" {
		t.Fatalf("updated video = %+v", updVideo.GetVideo())
	}
	delVideoResp := s.requireStatus(s.do(http.MethodDelete, "/learning-videos/"+videoID, teacher, nil), http.StatusOK)
	var delVideo academicv1.DeleteLearningVideoResponse
	delVideoResp.decode(t, &delVideo)
	if !delVideo.GetOk() {
		t.Fatal("delete video returned false")
	}
	s.requireError(s.do(http.MethodGet, "/learning-videos/"+videoID, teacher, nil), http.StatusNotFound, "NOT_FOUND")

	// gRPC parity for assignments.
	var gAsg academicv1.ListAssignmentsResponse
	if err := s.grpcCall(teacher, grpcMethod("AssignmentsService", "ListAssignments"), &academicv1.ListAssignmentsRequest{
		ClassId: w.classID,
	}, &gAsg); err != nil {
		t.Fatalf("grpc list assignments: %v", err)
	}
	if len(gAsg.GetItems()) != 1 {
		t.Fatalf("grpc assignments = %d", len(gAsg.GetItems()))
	}
	err := s.grpcCall(student, grpcMethod("AssignmentsService", "CreateAssignment"), &academicv1.CreateAssignmentRequest{
		ClassId: w.classID, Title: "Forbidden",
	}, &academicv1.CreateAssignmentResponse{})
	s.requireGRPCCode(err, codes.PermissionDenied)
	var gMat academicv1.ListMaterialsResponse
	if err := s.grpcCall(student, grpcMethod("AssignmentsService", "ListMaterials"), &academicv1.ListMaterialsRequest{
		ClassId: w.classID,
	}, &gMat); err != nil {
		t.Fatalf("grpc list materials: %v", err)
	}
	var gMy academicv1.ListMySubmissionsResponse
	if err := s.grpcCall(student, grpcMethod("AssignmentsService", "ListMySubmissions"), &academicv1.ListMySubmissionsRequest{}, &gMy); err != nil {
		t.Fatalf("grpc my submissions: %v", err)
	}
	if len(gMy.GetItems()) != 1 {
		t.Fatalf("grpc my submissions = %+v", gMy.GetItems())
	}
}
