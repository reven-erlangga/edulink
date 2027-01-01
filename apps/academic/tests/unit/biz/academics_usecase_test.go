package biz_test

import (
	"net/http"
	"testing"

	"github.com/edulink/academic/internal/conf"
	academicsbiz "github.com/edulink/academic/internal/feature/academics/biz"
	"github.com/edulink/academic/tests/testutil"
)

func TestAcademicContextResolution(t *testing.T) {
	h := newHarness(t)

	empty, err := h.acad.GetAcademicContext(testutil.OwnerCtx(), "", "", "")
	if err != nil {
		t.Fatalf("context without year: %v", err)
	}
	if empty.SchoolID != testutil.SchoolID || empty.SchoolName != "SMA Demo" || empty.AcademicYearID != "" {
		t.Fatalf("empty context = %+v", empty)
	}

	year := h.seedYear()
	sems, err := h.acad.ListSemesters(testutil.TeacherCtx(), year.ID)
	if err != nil {
		t.Fatalf("list semesters: %v", err)
	}
	if len(sems) != 2 || sems[0].Name != "Ganjil" || sems[1].Name != "Genap" {
		t.Fatalf("semesters = %+v", sems)
	}

	ctxInfo, err := h.acad.GetAcademicContext(testutil.TeacherCtx(), "", "", "")
	if err != nil {
		t.Fatalf("teacher context: %v", err)
	}
	if ctxInfo.AcademicYearID != year.ID || !ctxInfo.AcademicYearIsActive || ctxInfo.AcademicYearName != "2026/2027" {
		t.Fatalf("year context = %+v", ctxInfo)
	}
	if ctxInfo.SemesterID != sems[1].ID || ctxInfo.SemesterName != "Genap" {
		t.Fatalf("semester context = %+v", ctxInfo)
	}
	if ctxInfo.Today != "2027-01-04" || ctxInfo.Weekday != 0 || ctxInfo.NowMinutes != 1020 {
		t.Fatalf("time context = %+v", ctxInfo)
	}
	if ctxInfo.LocalTime != "2027-01-04T17:00:00+07:00" || ctxInfo.Timezone != "Asia/Jakarta" {
		t.Fatalf("local time = %s tz=%s", ctxInfo.LocalTime, ctxInfo.Timezone)
	}

	explicit, err := h.acad.GetAcademicContext(testutil.OwnerCtx(), testutil.SchoolID, year.ID, sems[0].ID)
	if err != nil {
		t.Fatalf("explicit context: %v", err)
	}
	if explicit.SemesterID != sems[0].ID || explicit.SemesterName != "Ganjil" {
		t.Fatalf("explicit semester = %+v", explicit)
	}

	other := h.seedSecondYear()
	otherSems, err := h.acad.ListSemesters(testutil.OwnerCtx(), other.ID)
	if err != nil || len(otherSems) == 0 {
		t.Fatalf("second year semesters: %v %v", otherSems, err)
	}
	_, err = h.acad.GetAcademicContext(testutil.OwnerCtx(), testutil.SchoolID, year.ID, otherSems[0].ID)
	wantErr(t, err, http.StatusNotFound, "NOT_FOUND")

	_, err = h.acad.GetAcademicContext(testutil.TeacherCtx(), testutil.OtherSchoolID, "", "")
	wantErr(t, err, http.StatusNotFound, "NOT_FOUND")
	_, err = h.acad.GetAcademicContext(testutil.TeacherCtx(), "not-a-uuid", "", "")
	wantErr(t, err, http.StatusBadRequest, "BAD_REQUEST")
	_, err = h.acad.GetAcademicContext(testutil.TeacherCtx(), "", "not-a-uuid", "")
	wantErr(t, err, http.StatusBadRequest, "BAD_REQUEST")
	_, err = h.acad.GetAcademicContext(testutil.TeacherCtx(), "", "", "not-a-uuid")
	wantErr(t, err, http.StatusBadRequest, "BAD_REQUEST")

	noSchool := testutil.IdentityCtx(testutil.TeacherID, []string{"teacher"}, nil)
	_, err = h.acad.GetAcademicContext(noSchool, "", "", "")
	wantErr(t, err, http.StatusNotFound, "NOT_FOUND")
}

func TestPeriodCreationYearRulesAndSemesters(t *testing.T) {
	h := newHarness(t)

	_, err := h.acad.CreatePeriod(testutil.StudentCtx(), academicsbiz.CreatePeriodInput{})
	wantErr(t, err, http.StatusForbidden, "PERMISSION_DENIED")

	_, err = h.acad.CreatePeriod(testutil.OwnerCtx(), academicsbiz.CreatePeriodInput{
		StartDate: "2026-07-01", EndDate: "2026-07-10", CurriculumCode: "MERDEKA-SMA",
	})
	wantErr(t, err, http.StatusBadRequest, "BAD_REQUEST")
	_, err = h.acad.CreatePeriod(testutil.OwnerCtx(), academicsbiz.CreatePeriodInput{
		StartDate: "2026-07-01", EndDate: "2027-06-30", CurriculumCode: "MERDEKA-SMA", AutoYears: 99,
	})
	wantErr(t, err, http.StatusBadRequest, "BAD_REQUEST")
	_, err = h.acad.CreatePeriod(testutil.OwnerCtx(), academicsbiz.CreatePeriodInput{
		StartDate: "2026-07-01", EndDate: "2027-06-30", CurriculumCode: "BOGUS",
	})
	wantErr(t, err, http.StatusBadRequest, "BAD_REQUEST")

	years, err := h.acad.CreatePeriod(testutil.OwnerCtx(), academicsbiz.CreatePeriodInput{
		StartDate: "2026-07-01", EndDate: "2027-06-30", CurriculumCode: "MERDEKA-SMA", AutoYears: 2, MakeActive: true,
	})
	if err != nil {
		t.Fatalf("create period: %v", err)
	}
	if len(years) != 2 || years[0].Name != "2026/2027" || years[1].Name != "2027/2028" {
		t.Fatalf("years = %+v", years)
	}
	if !years[0].IsActive || years[1].IsActive {
		t.Fatalf("active flags = %v/%v", years[0].IsActive, years[1].IsActive)
	}
	if years[0].CurriculumCode != "MERDEKA-SMA" || years[0].StartDate != "2026-07-01" {
		t.Fatalf("year details = %+v", years[0])
	}
	for _, y := range years {
		sems, err := h.acad.ListSemesters(testutil.TeacherCtx(), y.ID)
		if err != nil {
			t.Fatalf("list semesters: %v", err)
		}
		if len(sems) != 2 || sems[0].Name != "Ganjil" || sems[1].Name != "Genap" {
			t.Fatalf("semesters for %s = %+v", y.Name, sems)
		}
	}

	_, err = h.acad.CreatePeriod(testutil.OwnerCtx(), academicsbiz.CreatePeriodInput{
		StartDate: "2026-07-01", EndDate: "2027-06-30", CurriculumCode: "MERDEKA-SMA",
	})
	wantErr(t, err, http.StatusConflict, "CONFLICT")
	_, err = h.acad.CreateYear(testutil.OwnerCtx(), academicsbiz.CreateYearInput{Name: "2026/2027"})
	wantErr(t, err, http.StatusConflict, "CONFLICT")
	_, err = h.acad.CreateYear(testutil.OwnerCtx(), academicsbiz.CreateYearInput{Name: " "})
	wantErr(t, err, http.StatusBadRequest, "BAD_REQUEST")

	created, err := h.acad.CreateYear(testutil.OwnerCtx(), academicsbiz.CreateYearInput{Name: "2028/2029"})
	if err != nil {
		t.Fatalf("create year: %v", err)
	}
	active, err := h.acad.SetActiveYear(testutil.OwnerCtx(), created.ID, false)
	if err != nil || !active {
		t.Fatalf("set active: %v %v", active, err)
	}
	list, err := h.acad.ListYears(testutil.OwnerCtx(), academicsbiz.ListYearsInput{})
	if err != nil {
		t.Fatalf("list years: %v", err)
	}
	activeCount := 0
	for _, y := range list {
		if y.IsActive {
			activeCount++
		}
	}
	if activeCount != 1 {
		t.Fatalf("active years = %d (%+v)", activeCount, list)
	}
	_, err = h.acad.SetActiveYear(testutil.OwnerCtx(), "not-a-uuid", false)
	wantErr(t, err, http.StatusBadRequest, "BAD_REQUEST")

	otherYear, err := h.acad.CreateYear(testutil.OwnerCtx(), academicsbiz.CreateYearInput{
		SchoolID: testutil.OtherSchoolID, Name: "2028/2029",
	})
	if err != nil {
		t.Fatalf("create other school year: %v", err)
	}
	_, err = h.acad.SetActiveYear(testutil.TeacherCtx(), otherYear.ID, false)
	wantErr(t, err, http.StatusForbidden, "PERMISSION_DENIED")

	// UpdatePeriod protection and forced update.
	_, err = h.acad.UpdatePeriod(testutil.OwnerCtx(), academicsbiz.UpdatePeriodInput{
		ID: years[0].ID, StartDate: "2026-07-02", EndDate: "2027-06-30",
	})
	wantErr(t, err, http.StatusPreconditionFailed, "PRECONDITION_FAILED")
	updated, err := h.acad.UpdatePeriod(testutil.OwnerCtx(), academicsbiz.UpdatePeriodInput{
		ID: years[0].ID, StartDate: "2026-07-02", EndDate: "2027-06-30", Force: true,
		CurriculumCode: ptr("K13-SMA"),
	})
	if err != nil {
		t.Fatalf("force update period: %v", err)
	}
	if updated.StartDate != "2026-07-02" || updated.CurriculumCode != "K13-SMA" {
		t.Fatalf("updated year = %+v", updated)
	}
	sems, err := h.acad.ListSemesters(testutil.OwnerCtx(), years[0].ID)
	if err != nil || len(sems) != 2 || sems[0].StartDate != "2026-07-02" {
		t.Fatalf("semesters after update = %+v err=%v", sems, err)
	}
	_, err = h.acad.UpdatePeriod(testutil.OwnerCtx(), academicsbiz.UpdatePeriodInput{
		ID: years[0].ID, StartDate: "2026-07-02", EndDate: "2027-06-30", Force: true,
		CurriculumCode: ptr("NOPE"),
	})
	wantErr(t, err, http.StatusBadRequest, "BAD_REQUEST")
	_, err = h.acad.UpdatePeriod(testutil.OwnerCtx(), academicsbiz.UpdatePeriodInput{
		ID: "missing", StartDate: "2026-07-02", EndDate: "2027-06-30",
	})
	wantErr(t, err, http.StatusBadRequest, "BAD_REQUEST")

	// Semesters: duplicate conflict and activation toggles.
	_, err = h.acad.CreateSemester(testutil.OwnerCtx(), academicsbiz.CreateSemesterInput{
		AcademicYearID: years[0].ID, Name: "Ganjil",
	})
	wantErr(t, err, http.StatusConflict, "CONFLICT")
	extra, err := h.acad.CreateSemester(testutil.OwnerCtx(), academicsbiz.CreateSemesterInput{
		AcademicYearID: years[0].ID, Name: "Pendek", IsActive: true,
	})
	if err != nil {
		t.Fatalf("create semester: %v", err)
	}
	sems, _ = h.acad.ListSemesters(testutil.OwnerCtx(), years[0].ID)
	activeSemesters := 0
	for _, s := range sems {
		if s.IsActive {
			activeSemesters++
		}
		if s.ID == extra.ID && s.Name != "Pendek" {
			t.Fatalf("created semester mismatch: %+v", s)
		}
	}
	if activeSemesters != 1 || len(sems) != 3 {
		t.Fatalf("semesters = %+v", sems)
	}
	_, err = h.acad.CreateSemester(testutil.OwnerCtx(), academicsbiz.CreateSemesterInput{
		AcademicYearID: "missing", Name: "X",
	})
	wantErr(t, err, http.StatusBadRequest, "BAD_REQUEST")
}

func TestSubjectsClassesAndTimetableLifecycle(t *testing.T) {
	h := newHarness(t)

	curricula, err := h.acad.ListCurricula(testutil.StudentCtx())
	if err != nil || len(curricula) < 8 {
		t.Fatalf("curricula = %d err=%v", len(curricula), err)
	}
	_, err = h.acad.CreateSubject(testutil.ITCtx(), academicsbiz.CreateSubjectInput{Code: "MTK", Name: "Matematika"})
	wantErr(t, err, http.StatusForbidden, "PERMISSION_DENIED")
	_, err = h.acad.CreateSubject(testutil.OwnerCtx(), academicsbiz.CreateSubjectInput{Code: " ", Name: "Matematika"})
	wantErr(t, err, http.StatusBadRequest, "BAD_REQUEST")

	mtk, err := h.acad.CreateSubject(testutil.TeacherCtx(), academicsbiz.CreateSubjectInput{Code: "MTK", Name: "Matematika"})
	if err != nil {
		t.Fatalf("create subject: %v", err)
	}
	_, err = h.acad.CreateSubject(testutil.OwnerCtx(), academicsbiz.CreateSubjectInput{Code: "mtk", Name: "Duplikat"})
	wantErr(t, err, http.StatusConflict, "CONFLICT")
	renamed, err := h.acad.UpdateSubject(testutil.TeacherCtx(), academicsbiz.UpdateSubjectInput{
		ID: mtk.ID, Name: ptr("Matematika Lanjut"), IsActive: ptr(false),
	})
	if err != nil || !renamed {
		t.Fatalf("update subject: %v %v", renamed, err)
	}
	_, err = h.acad.UpdateSubject(testutil.OwnerCtx(), academicsbiz.UpdateSubjectInput{ID: mtk.ID, Name: ptr("  ")})
	wantErr(t, err, http.StatusBadRequest, "BAD_REQUEST")
	subjects, err := h.acad.ListSubjects(testutil.StudentCtx())
	if err != nil || len(subjects) != 1 || subjects[0].Name != "Matematika Lanjut" || subjects[0].IsActive {
		t.Fatalf("subjects = %+v err=%v", subjects, err)
	}

	year := h.seedYear()
	_, err = h.acad.CreateClass(testutil.OwnerCtx(), academicsbiz.CreateClassInput{AcademicYearID: year.ID, Name: ""})
	wantErr(t, err, http.StatusBadRequest, "BAD_REQUEST")
	_, err = h.acad.CreateClass(testutil.OwnerCtx(), academicsbiz.CreateClassInput{AcademicYearID: "missing", Name: "X"})
	wantErr(t, err, http.StatusBadRequest, "BAD_REQUEST")
	_, err = h.acad.CreateClass(testutil.OwnerCtx(), academicsbiz.CreateClassInput{
		AcademicYearID: year.ID, Name: "X", Capacity: 999,
	})
	wantErr(t, err, http.StatusBadRequest, "BAD_REQUEST")
	_, err = h.acad.CreateClass(testutil.OwnerCtx(), academicsbiz.CreateClassInput{AcademicYearID: year.ID, Name: "X", Capacity: -1})
	wantErr(t, err, http.StatusBadRequest, "BAD_REQUEST")

	class, err := h.acad.CreateClass(testutil.OwnerCtx(), academicsbiz.CreateClassInput{
		AcademicYearID: year.ID, Name: "X IPA 1", HomeroomTeacherID: testutil.TeacherID,
	})
	if err != nil {
		t.Fatalf("create class: %v", err)
	}
	if class.Capacity != h.cfg.Academic.ClassDefaultCapacity || class.SchoolID != testutil.SchoolID {
		t.Fatalf("class defaults = %+v", class)
	}
	_, err = h.acad.CreateClass(testutil.OwnerCtx(), academicsbiz.CreateClassInput{AcademicYearID: year.ID, Name: "X IPA 1"})
	wantErr(t, err, http.StatusConflict, "CONFLICT")

	detail, err := h.acad.GetClass(testutil.TeacherCtx(), class.ID)
	if err != nil {
		t.Fatalf("get class: %v", err)
	}
	if detail.HomeroomTeacherName != "Ibu Guru" || detail.StudentCount != 0 {
		t.Fatalf("class detail = %+v", detail)
	}
	_, err = h.acad.UpdateClass(testutil.OwnerCtx(), academicsbiz.UpdateClassInput{
		ID: class.ID, Name: ptr("X IPA 2"), Capacity: ptr(int32(0)),
	})
	wantErr(t, err, http.StatusBadRequest, "BAD_REQUEST")
	updatedClass, err := h.acad.UpdateClass(testutil.OwnerCtx(), academicsbiz.UpdateClassInput{
		ID: class.ID, Name: ptr("X IPA 2"), Capacity: ptr(int32(40)),
	})
	if err != nil || !updatedClass {
		t.Fatalf("update class: %v %v", updatedClass, err)
	}
	detail, err = h.acad.GetClass(testutil.OwnerCtx(), class.ID)
	if err != nil || detail.Name != "X IPA 2" || detail.Capacity != 40 {
		t.Fatalf("updated class = %+v err=%v", detail, err)
	}

	// Class-subject validation and upsert.
	_, err = h.acad.UpsertClassSubject(testutil.OwnerCtx(), academicsbiz.UpsertClassSubjectInput{
		ClassID: class.ID, SubjectID: mtk.ID, TeacherID: testutil.StudentUserID,
	})
	wantErr(t, err, http.StatusForbidden, "PERMISSION_DENIED")
	unknownTeacher := "99999999-9999-4999-8999-999999999999"
	_, err = h.acad.UpsertClassSubject(testutil.OwnerCtx(), academicsbiz.UpsertClassSubjectInput{
		ClassID: class.ID, SubjectID: mtk.ID, TeacherID: unknownTeacher,
	})
	wantErr(t, err, http.StatusForbidden, "PERMISSION_DENIED")
	_, err = h.acad.UpsertClassSubject(testutil.OwnerCtx(), academicsbiz.UpsertClassSubjectInput{
		ClassID: class.ID, SubjectID: mtk.ID, WeeklyHours: 99,
	})
	wantErr(t, err, http.StatusBadRequest, "BAD_REQUEST")
	_, err = h.acad.UpsertClassSubject(testutil.OwnerCtx(), academicsbiz.UpsertClassSubjectInput{
		ClassID: "bad", SubjectID: mtk.ID,
	})
	wantErr(t, err, http.StatusBadRequest, "BAD_REQUEST")

	cs, err := h.acad.UpsertClassSubject(testutil.OwnerCtx(), academicsbiz.UpsertClassSubjectInput{
		ClassID: class.ID, SubjectID: mtk.ID, TeacherID: testutil.TeacherID,
	})
	if err != nil {
		t.Fatalf("upsert class subject: %v", err)
	}
	if cs.WeeklyHours != h.cfg.Academic.WeeklyHoursDefault || cs.PassingGrade != h.cfg.Academic.DefaultPassingGrade {
		t.Fatalf("class subject defaults = %+v", cs)
	}
	same, err := h.acad.UpsertClassSubject(testutil.OwnerCtx(), academicsbiz.UpsertClassSubjectInput{
		ClassID: class.ID, SubjectID: mtk.ID, WeeklyHours: 4, PassingGrade: ptr(75.0),
	})
	if err != nil || same.ID != cs.ID || same.WeeklyHours != 4 || same.PassingGrade != 75 {
		t.Fatalf("upsert existing = %+v err=%v", same, err)
	}
	_, err = h.acad.UpdateClassSubject(testutil.OwnerCtx(), academicsbiz.UpdateClassSubjectInput{
		ClassID: class.ID, SubjectID: mtk.ID, WeeklyHours: ptr(int32(0)),
	})
	wantErr(t, err, http.StatusBadRequest, "BAD_REQUEST")
	_, err = h.acad.UpdateClassSubject(testutil.OwnerCtx(), academicsbiz.UpdateClassSubjectInput{
		ClassID: class.ID, SubjectID: mtk.ID, PassingGrade: ptr(101.0),
	})
	wantErr(t, err, http.StatusBadRequest, "BAD_REQUEST")
	ok, err := h.acad.UpdateClassSubject(testutil.TeacherCtx(), academicsbiz.UpdateClassSubjectInput{
		ClassID: class.ID, SubjectID: mtk.ID, WeeklyHours: ptr(int32(5)), PassingGrade: ptr(80.0),
	})
	if err != nil || !ok {
		t.Fatalf("update class subject: %v %v", ok, err)
	}
	none, err := h.acad.UpdateClassSubject(testutil.OwnerCtx(), academicsbiz.UpdateClassSubjectInput{
		ClassID: class.ID, SubjectID: mtk.ID,
	})
	if err != nil || !none {
		t.Fatalf("noop update class subject: %v %v", none, err)
	}

	// Copy structure to second year (idempotent).
	secondYear := h.seedSecondYear()
	copied, err := h.acad.CopyClassStructure(testutil.OwnerCtx(), academicsbiz.CopyClassesInput{
		SchoolID: testutil.SchoolID, FromAcademicYearID: year.ID, ToAcademicYearID: secondYear.ID,
	})
	if err != nil || copied != 1 {
		t.Fatalf("copy structure = %d err=%v", copied, err)
	}
	copiedAgain, err := h.acad.CopyClassStructure(testutil.OwnerCtx(), academicsbiz.CopyClassesInput{
		SchoolID: testutil.SchoolID, FromAcademicYearID: year.ID, ToAcademicYearID: secondYear.ID,
	})
	if err != nil || copiedAgain != 0 {
		t.Fatalf("copy structure again = %d err=%v", copiedAgain, err)
	}
	secondClasses, err := h.acad.ListClasses(testutil.OwnerCtx(), academicsbiz.ListClassesInput{AcademicYearID: secondYear.ID})
	if err != nil || len(secondClasses) != 1 || secondClasses[0].Name != "X IPA 2" {
		t.Fatalf("copied classes = %+v err=%v", secondClasses, err)
	}
	_, err = h.acad.CopyClassStructure(testutil.TeacherCtx(), academicsbiz.CopyClassesInput{
		SchoolID: testutil.OtherSchoolID, FromAcademicYearID: year.ID, ToAcademicYearID: secondYear.ID,
	})
	wantErr(t, err, http.StatusForbidden, "PERMISSION_DENIED")

	// Timetable slots: validation, conflicts, listing, deletion.
	_, err = h.acad.CreateTimetableSlot(testutil.OwnerCtx(), academicsbiz.CreateSlotInput{
		ClassID: class.ID, SubjectID: mtk.ID, DayOfWeek: 9, StartTime: "07:00", EndTime: "08:00",
	})
	wantErr(t, err, http.StatusBadRequest, "BAD_REQUEST")
	_, err = h.acad.CreateTimetableSlot(testutil.OwnerCtx(), academicsbiz.CreateSlotInput{
		ClassID: class.ID, SubjectID: mtk.ID, DayOfWeek: 0, StartTime: "08:00", EndTime: "07:00",
	})
	wantErr(t, err, http.StatusBadRequest, "BAD_REQUEST")
	_, err = h.acad.CreateTimetableSlot(testutil.OwnerCtx(), academicsbiz.CreateSlotInput{
		ClassID: class.ID, SubjectID: mtk.ID, DayOfWeek: 0, StartTime: "7am", EndTime: "08:00",
	})
	wantErr(t, err, http.StatusBadRequest, "BAD_REQUEST")

	slot, err := h.acad.CreateTimetableSlot(testutil.OwnerCtx(), academicsbiz.CreateSlotInput{
		ClassID: class.ID, SubjectID: mtk.ID, TeacherID: testutil.TeacherID,
		DayOfWeek: 0, StartTime: "07:00:00", EndTime: "08:00", Room: "R1",
	})
	if err != nil {
		t.Fatalf("create slot: %v", err)
	}
	if slot.Slot.StartTime != "07:00" || slot.TeacherJPWarning {
		t.Fatalf("slot = %+v", slot)
	}
	_, err = h.acad.CreateTimetableSlot(testutil.OwnerCtx(), academicsbiz.CreateSlotInput{
		ClassID: class.ID, SubjectID: mtk.ID, DayOfWeek: 0, StartTime: "07:30", EndTime: "08:30",
	})
	wantErr(t, err, http.StatusConflict, "CONFLICT")

	// Teacher conflict across another class.
	class2, err := h.acad.CreateClass(testutil.OwnerCtx(), academicsbiz.CreateClassInput{AcademicYearID: year.ID, Name: "XI IPS 1"})
	if err != nil {
		t.Fatalf("create second class: %v", err)
	}
	_, err = h.acad.CreateTimetableSlot(testutil.OwnerCtx(), academicsbiz.CreateSlotInput{
		ClassID: class2.ID, SubjectID: mtk.ID, TeacherID: testutil.TeacherID,
		DayOfWeek: 0, StartTime: "07:00", EndTime: "08:00",
	})
	wantErr(t, err, http.StatusConflict, "CONFLICT")
	// Room conflict across another class/teacher-free slot.
	_, err = h.acad.CreateTimetableSlot(testutil.OwnerCtx(), academicsbiz.CreateSlotInput{
		ClassID: class2.ID, SubjectID: mtk.ID, DayOfWeek: 0, StartTime: "07:00", EndTime: "08:00", Room: "R1",
	})
	wantErr(t, err, http.StatusConflict, "CONFLICT")

	// Semester from another year is rejected.
	secondSems, _ := h.acad.ListSemesters(testutil.OwnerCtx(), secondYear.ID)
	_, err = h.acad.CreateTimetableSlot(testutil.OwnerCtx(), academicsbiz.CreateSlotInput{
		ClassID: class.ID, SubjectID: mtk.ID, DayOfWeek: 1, StartTime: "09:00", EndTime: "10:00",
		SemesterID: secondSems[0].ID,
	})
	wantErr(t, err, http.StatusBadRequest, "BAD_REQUEST")

	slot2, err := h.acad.CreateTimetableSlot(testutil.TeacherCtx(), academicsbiz.CreateSlotInput{
		ClassID: class.ID, SubjectID: mtk.ID, DayOfWeek: 1, StartTime: "09:00", EndTime: "10:00", Room: "R2",
	})
	if err != nil {
		t.Fatalf("create second slot: %v", err)
	}
	slots, err := h.acad.ListTimetableSlots(testutil.TeacherCtx(), academicsbiz.ListSlotsInput{ClassID: class.ID})
	if err != nil || len(slots) != 2 || slots[0].DayOfWeek != 0 || slots[1].DayOfWeek != 1 {
		t.Fatalf("slots = %+v err=%v", slots, err)
	}
	otherSlots, err := h.acad.ListTimetableSlots(testutil.TeacherCtx(), academicsbiz.ListSlotsInput{SchoolID: testutil.OtherSchoolID})
	if err != nil || len(otherSlots) != 0 {
		t.Fatalf("out-of-scope slots = %+v err=%v", otherSlots, err)
	}
	deleted, err := h.acad.DeleteTimetableSlot(testutil.OwnerCtx(), slot2.Slot.ID)
	if err != nil || !deleted {
		t.Fatalf("delete slot: %v %v", deleted, err)
	}
	missing, err := h.acad.DeleteTimetableSlot(testutil.OwnerCtx(), slot2.Slot.ID)
	if err != nil || !missing {
		t.Fatalf("delete missing slot idempotent: %v %v", missing, err)
	}
	_, err = h.acad.DeleteTimetableSlot(testutil.OwnerCtx(), "bad")
	wantErr(t, err, http.StatusBadRequest, "BAD_REQUEST")

	// Delete class cascades dependent class-subject links.
	deleted, err = h.acad.DeleteClass(testutil.OwnerCtx(), class.ID)
	if err != nil || !deleted {
		t.Fatalf("delete class: %v %v", deleted, err)
	}
	_, err = h.acad.GetClass(testutil.OwnerCtx(), class.ID)
	wantErr(t, err, http.StatusNotFound, "NOT_FOUND")

	// Teacher weekly JP warning uses configured threshold.
	h2 := newHarness(t, func(c *conf.Config) { c.Academic.TeacherWeeklyJPWarning = 1 })
	year2 := h2.seedYear()
	cls := h2.seedClass(year2.ID, "XII IPA")
	subj := h2.seedSubject("FIS", "Fisika")
	first, err := h2.acad.CreateTimetableSlot(testutil.OwnerCtx(), academicsbiz.CreateSlotInput{
		ClassID: cls.ID, SubjectID: subj.ID, TeacherID: testutil.TeacherID, DayOfWeek: 0, StartTime: "07:00", EndTime: "08:00",
	})
	if err != nil || first.TeacherJPWarning {
		t.Fatalf("first slot = %+v err=%v", first, err)
	}
	second, err := h2.acad.CreateTimetableSlot(testutil.OwnerCtx(), academicsbiz.CreateSlotInput{
		ClassID: cls.ID, SubjectID: subj.ID, TeacherID: testutil.TeacherID, DayOfWeek: 1, StartTime: "07:00", EndTime: "08:00",
	})
	if err != nil || !second.TeacherJPWarning {
		t.Fatalf("second slot warning = %+v err=%v", second, err)
	}
}
