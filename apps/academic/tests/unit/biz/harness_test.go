package biz_test

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/edulink/academic/internal/conf"
	academicsbiz "github.com/edulink/academic/internal/feature/academics/biz"
	academicsdata "github.com/edulink/academic/internal/feature/academics/data"
	assessmentsbiz "github.com/edulink/academic/internal/feature/assessments/biz"
	assessmentsdata "github.com/edulink/academic/internal/feature/assessments/data"
	assignmentsbiz "github.com/edulink/academic/internal/feature/assignments/biz"
	assignmentsdata "github.com/edulink/academic/internal/feature/assignments/data"
	attendancebiz "github.com/edulink/academic/internal/feature/attendance/biz"
	attendancedata "github.com/edulink/academic/internal/feature/attendance/data"
	"github.com/edulink/academic/internal/integration"
	"github.com/edulink/academic/internal/shared/apperr"
	"github.com/edulink/academic/internal/shared/memdb"
	"github.com/edulink/academic/tests/testutil"
)

type harness struct {
	t        *testing.T
	cfg      *conf.Config
	store    *memdb.Store
	platform *testutil.FakePlatform
	storage  integration.Storage
	acad     *academicsbiz.Usecase
	asm      *assessmentsbiz.Usecase
	asg      *assignmentsbiz.Usecase
	att      *attendancebiz.Usecase
	now      time.Time
}

func newHarness(t *testing.T, mutate ...func(*conf.Config)) *harness {
	t.Helper()
	cfg := conf.Default()
	cfg.Integration.DefaultSchoolID = testutil.SchoolID
	cfg.Integration.DefaultSchoolName = "SMA Demo"
	cfg.Integration.Timezone = "Asia/Jakarta"
	cfg.Integration.PublicBaseURL = "http://academic.test"
	cfg.Integration.FrontendURL = "http://app.test"
	cfg.Integration.Subdomain = "demo"
	for _, fn := range mutate {
		fn(cfg)
	}
	store := memdb.NewStore()
	acadRepo := academicsdata.NewMemoryRepositoryWithStore(store)
	asmRepo := assessmentsdata.NewMemoryRepositoryWithStore(store)
	asgRepo := assignmentsdata.NewMemoryRepositoryWithStore(store)
	attRepo := attendancedata.NewMemoryRepositoryWithStore(store)
	platform := testutil.NewFakePlatform()
	storage := integration.NewMemoryStorage()
	thresholds := integration.NewResolver(cfg.Academic, platform)

	h := &harness{
		t:        t,
		cfg:      cfg,
		store:    store,
		platform: platform,
		storage:  storage,
		now:      time.Date(2027, 1, 4, 10, 0, 0, 0, time.UTC),
	}
	clock := func() time.Time { return h.now }
	h.acad = academicsbiz.NewUsecase(acadRepo, cfg.Academic, academicsbiz.Settings{
		DefaultSchoolID:   cfg.Integration.DefaultSchoolID,
		DefaultSchoolName: cfg.Integration.DefaultSchoolName,
		Timezone:          cfg.Integration.Timezone,
	}, platform, thresholds).WithClock(clock)
	h.asm = assessmentsbiz.NewUsecase(asmRepo, cfg.Academic, assessmentsbiz.Settings{
		DefaultSchoolID:   cfg.Integration.DefaultSchoolID,
		DefaultSchoolName: cfg.Integration.DefaultSchoolName,
		PublicBaseURL:     cfg.Integration.PublicBaseURL,
	}, platform, thresholds, storage).WithClock(clock)
	h.asg = assignmentsbiz.NewUsecase(asgRepo, cfg.Academic, assignmentsbiz.Settings{
		PublicBaseURL: cfg.Integration.PublicBaseURL,
		FrontendURL:   cfg.Integration.FrontendURL,
		Subdomain:     cfg.Integration.Subdomain,
	}, platform, thresholds, storage).WithClock(clock)
	h.att = attendancebiz.NewUsecase(attRepo, cfg.Academic, attendancebiz.Settings{
		PublicBaseURL: cfg.Integration.PublicBaseURL,
		Timezone:      cfg.Integration.Timezone,
	}, platform, storage).WithClock(clock)
	return h
}

func (h *harness) seedYear() *academicsbiz.AcademicYear {
	h.t.Helper()
	years, err := h.acad.CreatePeriod(testutil.OwnerCtx(), academicsbiz.CreatePeriodInput{
		StartDate:      "2026-07-01",
		EndDate:        "2027-06-30",
		CurriculumCode: "MERDEKA-SMA",
		AutoYears:      1,
		MakeActive:     true,
	})
	if err != nil {
		h.t.Fatalf("seed year: %v", err)
	}
	return years[0]
}

func (h *harness) seedSecondYear() *academicsbiz.AcademicYear {
	h.t.Helper()
	years, err := h.acad.CreatePeriod(testutil.OwnerCtx(), academicsbiz.CreatePeriodInput{
		StartDate:      "2027-07-01",
		EndDate:        "2028-06-30",
		CurriculumCode: "MERDEKA-SMA",
		AutoYears:      1,
	})
	if err != nil {
		h.t.Fatalf("seed second year: %v", err)
	}
	return years[0]
}

func (h *harness) seedSubject(code, name string) *academicsbiz.Subject {
	h.t.Helper()
	s, err := h.acad.CreateSubject(testutil.OwnerCtx(), academicsbiz.CreateSubjectInput{Code: code, Name: name})
	if err != nil {
		h.t.Fatalf("seed subject: %v", err)
	}
	return s
}

func (h *harness) seedClass(yearID, name string) *academicsbiz.Class {
	h.t.Helper()
	c, err := h.acad.CreateClass(testutil.OwnerCtx(), academicsbiz.CreateClassInput{AcademicYearID: yearID, Name: name})
	if err != nil {
		h.t.Fatalf("seed class: %v", err)
	}
	return c
}

func (h *harness) seedClassSubject(classID, subjectID string) *academicsbiz.ClassSubject {
	h.t.Helper()
	cs, err := h.acad.UpsertClassSubject(testutil.OwnerCtx(), academicsbiz.UpsertClassSubjectInput{
		ClassID: classID, SubjectID: subjectID, TeacherID: testutil.TeacherID,
	})
	if err != nil {
		h.t.Fatalf("seed class subject: %v", err)
	}
	return cs
}

func (h *harness) createAssessment(classID, subjectID, title, category string) *assessmentsbiz.Assessment {
	h.t.Helper()
	a, err := h.asm.CreateAssessment(testutil.OwnerCtx(), assessmentsbiz.CreateAssessmentInput{
		ClassID: classID, SubjectID: subjectID, Title: title, Category: category,
	})
	if err != nil {
		h.t.Fatalf("create assessment: %v", err)
	}
	return a
}

func (h *harness) seedGrade(classID, subjectID, studentID string, score float64) *assessmentsbiz.Assessment {
	h.t.Helper()
	a := h.createAssessment(classID, subjectID, "Penilaian "+studentID[len(studentID)-2:], "daily")
	if _, err := h.asm.RecordGrade(testutil.OwnerCtx(), assessmentsbiz.RecordGradeInput{
		AssessmentID: a.ID, StudentID: studentID, Score: score,
	}); err != nil {
		h.t.Fatalf("record grade: %v", err)
	}
	return a
}

func wantErr(t *testing.T, err error, status int, code string) {
	t.Helper()
	if err == nil {
		t.Fatalf("expected error %s (%d), got nil", code, status)
	}
	appErr, ok := err.(*apperr.Error)
	if !ok {
		t.Fatalf("expected *apperr.Error, got %T: %v", err, err)
	}
	if appErr.Status != status || (code != "" && appErr.Code != code) {
		t.Fatalf("error = %s (%d) %q, want code %s status %d", appErr.Code, appErr.Status, appErr.Message, code, status)
	}
}

func mustJSON(t *testing.T, raw string, target any) {
	t.Helper()
	if err := json.Unmarshal([]byte(raw), target); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, raw)
	}
}

func ptr[T any](v T) *T { return &v }

var _ = context.Background
