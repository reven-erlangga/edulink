package biz_test

import (
	"encoding/json"
	"math"
	"net/http"
	"sort"
	"strings"
	"testing"

	academicsbiz "github.com/edulink/academic/internal/feature/academics/biz"
	assessmentsbiz "github.com/edulink/academic/internal/feature/assessments/biz"
	"github.com/edulink/academic/tests/testutil"
)

func approx(a, b float64) bool { return math.Abs(a-b) < 1e-6 }

func TestAssessmentsGradesRemedialsAndReportCards(t *testing.T) {
	h := newHarness(t)
	year := h.seedYear()
	mathSubj := h.seedSubject("MTK", "Matematika")
	physSubj := h.seedSubject("FIS", "Fisika")
	chemSubj := h.seedSubject("KIM", "Kimia")
	class := h.seedClass(year.ID, "X IPA 1")
	h.seedClassSubject(class.ID, mathSubj.ID)
	h.seedClassSubject(class.ID, physSubj.ID)
	h.seedClassSubject(class.ID, chemSubj.ID)

	// Create assessment validations.
	_, err := h.asm.CreateAssessment(testutil.PrincipalCtx(), assessmentsbiz.CreateAssessmentInput{
		ClassID: class.ID, SubjectID: mathSubj.ID, Title: "UH 1",
	})
	wantErr(t, err, http.StatusForbidden, "PERMISSION_DENIED")
	_, err = h.asm.CreateAssessment(testutil.OwnerCtx(), assessmentsbiz.CreateAssessmentInput{ClassID: "bad", Title: "x"})
	wantErr(t, err, http.StatusBadRequest, "BAD_REQUEST")
	_, err = h.asm.CreateAssessment(testutil.OwnerCtx(), assessmentsbiz.CreateAssessmentInput{ClassID: class.ID, Title: " "})
	wantErr(t, err, http.StatusBadRequest, "BAD_REQUEST")
	_, err = h.asm.CreateAssessment(testutil.OwnerCtx(), assessmentsbiz.CreateAssessmentInput{ClassID: class.ID, Title: "x", Category: "weekly"})
	wantErr(t, err, http.StatusBadRequest, "BAD_REQUEST")
	_, err = h.asm.CreateAssessment(testutil.OwnerCtx(), assessmentsbiz.CreateAssessmentInput{ClassID: class.ID, Title: "x", MaxScore: 2000})
	wantErr(t, err, http.StatusBadRequest, "BAD_REQUEST")
	_, err = h.asm.CreateAssessment(testutil.OwnerCtx(), assessmentsbiz.CreateAssessmentInput{ClassID: class.ID, Title: "x", AssessmentDate: "04-01-2027"})
	wantErr(t, err, http.StatusBadRequest, "BAD_REQUEST")
	_, err = h.asm.CreateAssessment(testutil.OwnerCtx(), assessmentsbiz.CreateAssessmentInput{ClassID: class.ID, Title: "x", SubjectID: "bad"})
	wantErr(t, err, http.StatusBadRequest, "BAD_REQUEST")
	_, err = h.asm.CreateAssessment(testutil.OwnerCtx(), assessmentsbiz.CreateAssessmentInput{
		ClassID: class.ID, Title: "x", SubjectID: "00000000-0000-4000-8000-000000000000",
	})
	wantErr(t, err, http.StatusNotFound, "NOT_FOUND")
	_, err = h.asm.CreateAssessment(testutil.OwnerCtx(), assessmentsbiz.CreateAssessmentInput{
		ClassID: "00000000-0000-4000-8000-000000000001", Title: "x",
	})
	wantErr(t, err, http.StatusNotFound, "NOT_FOUND")

	defaults, err := h.asm.CreateAssessment(testutil.TeacherCtx(), assessmentsbiz.CreateAssessmentInput{
		ClassID: class.ID, Title: "UH Default",
	})
	if err != nil {
		t.Fatalf("create default assessment: %v", err)
	}
	if defaults.Category != "daily" || defaults.AssessmentType != "uh" || defaults.MaxScore != 100 || defaults.CreatedBy != testutil.TeacherID {
		t.Fatalf("assessment defaults = %+v", defaults)
	}

	daily, err := h.asm.CreateAssessment(testutil.OwnerCtx(), assessmentsbiz.CreateAssessmentInput{
		ClassID: class.ID, SubjectID: mathSubj.ID, Title: "UH 1 Matematika", Category: "daily", AssessmentDate: "2026-08-01",
	})
	if err != nil {
		t.Fatalf("create daily assessment: %v", err)
	}
	midterm, err := h.asm.CreateAssessment(testutil.OwnerCtx(), assessmentsbiz.CreateAssessmentInput{
		ClassID: class.ID, SubjectID: mathSubj.ID, Title: "PTS Matematika", Category: "midterm",
	})
	if err != nil {
		t.Fatalf("create midterm assessment: %v", err)
	}
	final, err := h.asm.CreateAssessment(testutil.OwnerCtx(), assessmentsbiz.CreateAssessmentInput{
		ClassID: class.ID, SubjectID: mathSubj.ID, Title: "PAS Matematika", Category: "final", MaxScore: 100,
	})
	if err != nil {
		t.Fatalf("create final assessment: %v", err)
	}
	physics, err := h.asm.CreateAssessment(testutil.OwnerCtx(), assessmentsbiz.CreateAssessmentInput{
		ClassID: class.ID, SubjectID: physSubj.ID, Title: "UH Fisika", Category: "daily",
	})
	if err != nil {
		t.Fatalf("create physics assessment: %v", err)
	}

	// Cross-school assessments are hidden and unwritable.
	otherYear, err := h.acad.CreateYear(testutil.OwnerCtx(), academicsbiz.CreateYearInput{
		SchoolID: testutil.OtherSchoolID, Name: "2026/2027",
	})
	if err != nil {
		t.Fatalf("other year: %v", err)
	}
	otherClass, err := h.acad.CreateClass(testutil.OwnerCtx(), academicsbiz.CreateClassInput{
		SchoolID: testutil.OtherSchoolID, AcademicYearID: otherYear.ID, Name: "X Lain",
	})
	if err != nil {
		t.Fatalf("other class: %v", err)
	}
	otherAssess, err := h.asm.CreateAssessment(testutil.OwnerCtx(), assessmentsbiz.CreateAssessmentInput{
		ClassID: otherClass.ID, Title: "UH Lain",
	})
	if err != nil {
		t.Fatalf("other assessment: %v", err)
	}
	visible, err := h.asm.ListAssessments(testutil.TeacherCtx(), assessmentsbiz.ListAssessmentsInput{ClassID: class.ID})
	if err != nil {
		t.Fatalf("list assessments: %v", err)
	}
	for _, a := range visible {
		if a.ID == otherAssess.ID {
			t.Fatal("cross-school assessment leaked into list")
		}
	}
	_, err = h.asm.RecordGrade(testutil.TeacherCtx(), assessmentsbiz.RecordGradeInput{
		AssessmentID: otherAssess.ID, StudentID: testutil.StudentID, Score: 80,
	})
	wantErr(t, err, http.StatusNotFound, "NOT_FOUND")
	_, err = h.asm.ListAssessments(testutil.OwnerCtx(), assessmentsbiz.ListAssessmentsInput{ClassID: "bad"})
	wantErr(t, err, http.StatusBadRequest, "BAD_REQUEST")

	// Grades validation, rounding, upsert.
	_, err = h.asm.RecordGrades(testutil.StudentCtx(), daily.ID, []assessmentsbiz.GradeEntryInput{{StudentID: testutil.StudentID, Score: 80}})
	wantErr(t, err, http.StatusForbidden, "PERMISSION_DENIED")
	_, err = h.asm.RecordGrades(testutil.TeacherCtx(), "bad", nil)
	wantErr(t, err, http.StatusBadRequest, "BAD_REQUEST")
	many := make([]assessmentsbiz.GradeEntryInput, 501)
	_, err = h.asm.RecordGrades(testutil.TeacherCtx(), daily.ID, many)
	wantErr(t, err, http.StatusBadRequest, "BAD_REQUEST")
	_, err = h.asm.RecordGrades(testutil.TeacherCtx(), daily.ID, []assessmentsbiz.GradeEntryInput{
		{StudentID: "bad", Score: 80},
	})
	wantErr(t, err, http.StatusBadRequest, "BAD_REQUEST")
	_, err = h.asm.RecordGrades(testutil.TeacherCtx(), daily.ID, []assessmentsbiz.GradeEntryInput{
		{StudentID: testutil.StudentID, Score: 101},
	})
	wantErr(t, err, http.StatusBadRequest, "BAD_REQUEST")

	count, err := h.asm.RecordGrades(testutil.TeacherCtx(), daily.ID, []assessmentsbiz.GradeEntryInput{
		{StudentID: testutil.StudentID, Score: 80.04, Comment: "bagus"},
		{StudentID: testutil.OtherStudentID, Score: 90},
	})
	if err != nil || count != 2 {
		t.Fatalf("record grades = %d err=%v", count, err)
	}
	grades, err := h.asm.ListGrades(testutil.TeacherCtx(), daily.ID)
	if err != nil || len(grades) != 2 {
		t.Fatalf("list grades = %+v err=%v", grades, err)
	}
	if grades[0].StudentID != testutil.StudentID || !approx(grades[0].Score, 80) || grades[0].Comment != "bagus" {
		t.Fatalf("grade row = %+v", grades[0])
	}
	ok, err := h.asm.RecordGrade(testutil.TeacherCtx(), assessmentsbiz.RecordGradeInput{
		AssessmentID: daily.ID, StudentID: testutil.StudentID, Score: 80.04,
	})
	if err != nil || !ok {
		t.Fatalf("upsert grade: %v %v", ok, err)
	}
	_, err = h.asm.RecordGrade(testutil.TeacherCtx(), assessmentsbiz.RecordGradeInput{
		AssessmentID: daily.ID, StudentID: testutil.StudentID, Score: -1,
	})
	wantErr(t, err, http.StatusBadRequest, "BAD_REQUEST")
	_, err = h.asm.RecordGrade(testutil.TeacherCtx(), assessmentsbiz.RecordGradeInput{
		AssessmentID: daily.ID, StudentID: "bad", Score: 10,
	})
	wantErr(t, err, http.StatusBadRequest, "BAD_REQUEST")
	_, err = h.asm.ListGrades(testutil.OwnerCtx(), "bad")
	wantErr(t, err, http.StatusBadRequest, "BAD_REQUEST")
	_, err = h.asm.ListGrades(testutil.OwnerCtx(), "00000000-0000-4000-8000-000000000009")
	wantErr(t, err, http.StatusNotFound, "NOT_FOUND")

	for _, in := range []struct {
		assessmentID string
		studentID    string
		score        float64
	}{
		{midterm.ID, testutil.StudentID, 90},
		{final.ID, testutil.StudentID, 70},
		{physics.ID, testutil.StudentID, 70},
	} {
		if _, err := h.asm.RecordGrade(testutil.TeacherCtx(), assessmentsbiz.RecordGradeInput{
			AssessmentID: in.assessmentID, StudentID: in.studentID, Score: in.score,
		}); err != nil {
			t.Fatalf("record grade %s: %v", in.assessmentID, err)
		}
	}

	// Remedials: exactly one per parent, subject quota from config.
	rem1, err := h.asm.CreateRemedial(testutil.TeacherCtx(), assessmentsbiz.CreateRemedialInput{AssessmentID: daily.ID})
	if err != nil {
		t.Fatalf("create remedial: %v", err)
	}
	if rem1.Category != "remedial" || rem1.AssessmentType != "remedial" || rem1.ParentAssessmentID != daily.ID || !strings.HasPrefix(rem1.Title, "Remedial — ") {
		t.Fatalf("remedial = %+v", rem1)
	}
	_, err = h.asm.CreateRemedial(testutil.OwnerCtx(), assessmentsbiz.CreateRemedialInput{AssessmentID: daily.ID})
	wantErr(t, err, http.StatusConflict, "CONFLICT")
	_, err = h.asm.CreateRemedial(testutil.OwnerCtx(), assessmentsbiz.CreateRemedialInput{AssessmentID: rem1.ID})
	wantErr(t, err, http.StatusPreconditionFailed, "PRECONDITION_FAILED")
	_, err = h.asm.CreateRemedial(testutil.OwnerCtx(), assessmentsbiz.CreateRemedialInput{AssessmentID: "00000000-0000-4000-8000-000000000010"})
	wantErr(t, err, http.StatusNotFound, "NOT_FOUND")
	_, err = h.asm.CreateRemedial(testutil.OwnerCtx(), assessmentsbiz.CreateRemedialInput{AssessmentID: "bad"})
	wantErr(t, err, http.StatusBadRequest, "BAD_REQUEST")

	secondParent, err := h.asm.CreateAssessment(testutil.OwnerCtx(), assessmentsbiz.CreateAssessmentInput{
		ClassID: class.ID, SubjectID: mathSubj.ID, Title: "UH 2 Matematika", Category: "daily",
	})
	if err != nil {
		t.Fatalf("second parent assessment: %v", err)
	}
	rem2, err := h.asm.CreateRemedial(testutil.OwnerCtx(), assessmentsbiz.CreateRemedialInput{
		AssessmentID: secondParent.ID, Title: ptr("Remedial UH 2"),
	})
	if err != nil || rem2.Title != "Remedial UH 2" {
		t.Fatalf("second remedial = %+v err=%v", rem2, err)
	}
	thirdParent, err := h.asm.CreateAssessment(testutil.OwnerCtx(), assessmentsbiz.CreateAssessmentInput{
		ClassID: class.ID, SubjectID: mathSubj.ID, Title: "UH 3 Matematika", Category: "daily",
	})
	if err != nil {
		t.Fatalf("third parent assessment: %v", err)
	}
	_, err = h.asm.CreateRemedial(testutil.OwnerCtx(), assessmentsbiz.CreateRemedialInput{AssessmentID: thirdParent.ID})
	wantErr(t, err, http.StatusPreconditionFailed, "PRECONDITION_FAILED")

	// Generate report card: weighted average, coverage, rank, predicate.
	rc, err := h.asm.GenerateReportCard(testutil.TeacherCtx(), assessmentsbiz.GenerateReportCardInput{
		SchoolID: testutil.SchoolID, StudentID: testutil.StudentID, AcademicYearID: year.ID,
	})
	if err != nil {
		t.Fatalf("generate report card: %v", err)
	}
	if rc.Status != "draft" || rc.FinalAverage == nil || !approx(*rc.FinalAverage, 75) {
		t.Fatalf("report card = %+v", rc)
	}
	var payload assessmentsbiz.ReportPayload
	mustJSON(t, rc.PayloadJSON, &payload)
	if payload.SchemaVersion != 1 || payload.StudentID != testutil.StudentID || payload.StudentName != "Budi Santoso" {
		t.Fatalf("payload header = %+v", payload)
	}
	if payload.AcademicYear != year.Name || !approx(payload.OverallAverage, 75) || payload.Blocked {
		t.Fatalf("payload summary = %+v", payload)
	}
	if !approx(payload.Coverage, 2.0/3.0) {
		t.Fatalf("coverage = %v", payload.Coverage)
	}
	if payload.Rank == nil || *payload.Rank != 2 || payload.ClassSize == nil || *payload.ClassSize != 2 {
		t.Fatalf("rank/size = %v/%v", payload.Rank, payload.ClassSize)
	}
	if len(payload.Subjects) != 2 {
		t.Fatalf("subjects = %+v", payload.Subjects)
	}
	sort.Slice(payload.Subjects, func(i, j int) bool { return payload.Subjects[i].SubjectName < payload.Subjects[j].SubjectName })
	physRow, mathRow := payload.Subjects[0], payload.Subjects[1]
	if mathRow.SubjectName != "Matematika" || !approx(mathRow.FinalScore, 80) || mathRow.Predicate != "B" || !mathRow.Passed || mathRow.PassingGrade != 70 {
		t.Fatalf("math report row = %+v", mathRow)
	}
	if physRow.SubjectName != "Fisika" || !approx(physRow.FinalScore, 70) || physRow.Predicate != "C" || !physRow.Passed {
		t.Fatalf("physics report row = %+v", physRow)
	}

	// Blocked report: only one of three subjects has grades (coverage 1/3).
	blockedRC, err := h.asm.GenerateReportCard(testutil.OwnerCtx(), assessmentsbiz.GenerateReportCardInput{
		SchoolID: testutil.SchoolID, StudentID: testutil.OtherStudentID, AcademicYearID: year.ID,
	})
	if err != nil {
		t.Fatalf("generate blocked report: %v", err)
	}
	if blockedRC.Status != "blocked" || blockedRC.FinalAverage != nil {
		t.Fatalf("blocked report = %+v", blockedRC)
	}
	var blockedPayload assessmentsbiz.ReportPayload
	mustJSON(t, blockedRC.PayloadJSON, &blockedPayload)
	if !blockedPayload.Blocked || len(blockedPayload.Subjects) != 1 || blockedPayload.StudentName != "Siswa" {
		t.Fatalf("blocked payload = %+v", blockedPayload)
	}
	_, err = h.asm.PublishReportCard(testutil.OwnerCtx(), blockedRC.ID)
	wantErr(t, err, http.StatusPreconditionFailed, "PRECONDITION_FAILED")

	// Empty student: blocked without grades.
	noGradesRC, err := h.asm.GenerateReportCard(testutil.OwnerCtx(), assessmentsbiz.GenerateReportCardInput{
		SchoolID: testutil.SchoolID, StudentID: "44444444-4444-4444-8444-444444444449", AcademicYearID: year.ID,
	})
	if err != nil || noGradesRC.Status != "blocked" {
		t.Fatalf("no grades report = %+v err=%v", noGradesRC, err)
	}

	// Report generation validations.
	_, err = h.asm.GenerateReportCard(testutil.StudentCtx(), assessmentsbiz.GenerateReportCardInput{
		SchoolID: testutil.SchoolID, StudentID: testutil.StudentID, AcademicYearID: year.ID,
	})
	wantErr(t, err, http.StatusForbidden, "PERMISSION_DENIED")
	_, err = h.asm.GenerateReportCard(testutil.OwnerCtx(), assessmentsbiz.GenerateReportCardInput{SchoolID: "bad"})
	wantErr(t, err, http.StatusBadRequest, "BAD_REQUEST")
	_, err = h.asm.GenerateReportCard(testutil.TeacherCtx(), assessmentsbiz.GenerateReportCardInput{
		SchoolID: testutil.OtherSchoolID, StudentID: testutil.StudentID, AcademicYearID: year.ID,
	})
	wantErr(t, err, http.StatusNotFound, "NOT_FOUND")
	_, err = h.asm.GenerateReportCard(testutil.OwnerCtx(), assessmentsbiz.GenerateReportCardInput{
		SchoolID: testutil.SchoolID, StudentID: testutil.StudentID, AcademicYearID: otherYear.ID,
	})
	wantErr(t, err, http.StatusNotFound, "NOT_FOUND")

	// Publish permissions and immutability.
	_, err = h.asm.PublishReportCard(testutil.TeacherCtx(), rc.ID)
	wantErr(t, err, http.StatusForbidden, "PERMISSION_DENIED")
	_, err = h.asm.PublishReportCard(testutil.OwnerCtx(), "bad")
	wantErr(t, err, http.StatusBadRequest, "BAD_REQUEST")
	_, err = h.asm.PublishReportCard(testutil.OwnerCtx(), "00000000-0000-4000-8000-000000000020")
	wantErr(t, err, http.StatusNotFound, "NOT_FOUND")
	published, err := h.asm.PublishReportCard(testutil.OwnerCtx(), rc.ID)
	if err != nil || published.Status != "published" || published.PublishedAt == "" || published.PublishedBy != testutil.OwnerID {
		t.Fatalf("publish = %+v err=%v", published, err)
	}
	_, err = h.asm.PublishReportCard(testutil.OwnerCtx(), rc.ID)
	wantErr(t, err, http.StatusConflict, "CONFLICT")

	// PDF generation stores the file in storage.
	pdfURL, err := h.asm.GenerateReportCardPDF(testutil.TeacherCtx(), rc.ID)
	if err != nil {
		t.Fatalf("generate pdf: %v", err)
	}
	wantURL := "http://academic.test/media/object/reports/" + rc.ID + ".pdf"
	if pdfURL != wantURL {
		t.Fatalf("pdf url = %s want %s", pdfURL, wantURL)
	}
	data, err := h.storage.Get(testutil.OwnerCtx(), "reports/"+rc.ID+".pdf")
	if err != nil || !strings.HasPrefix(string(data), "%PDF-1.4") || !strings.Contains(string(data), "Budi Santoso") {
		t.Fatalf("pdf data invalid err=%v len=%d", err, len(data))
	}
	_, err = h.asm.GenerateReportCardPDF(testutil.OwnerCtx(), "bad")
	wantErr(t, err, http.StatusBadRequest, "BAD_REQUEST")
	_, err = h.asm.GenerateReportCardPDF(testutil.OwnerCtx(), "00000000-0000-4000-8000-000000000021")
	wantErr(t, err, http.StatusNotFound, "NOT_FOUND")

	// Report card listing narrows student and parent to their own data.
	list, err := h.asm.ListReportCards(testutil.TeacherCtx(), assessmentsbiz.ListReportCardsInput{})
	if err != nil || len(list) < 2 {
		t.Fatalf("teacher report cards = %d err=%v", len(list), err)
	}
	studentList, err := h.asm.ListReportCards(testutil.StudentCtx(), assessmentsbiz.ListReportCardsInput{})
	if err != nil || len(studentList) != 1 || studentList[0].StudentID != testutil.StudentID {
		t.Fatalf("student report cards = %+v err=%v", studentList, err)
	}
	_, err = h.asm.ListReportCards(testutil.StudentCtx(), assessmentsbiz.ListReportCardsInput{StudentID: testutil.OtherStudentID})
	wantErr(t, err, http.StatusForbidden, "PERMISSION_DENIED")
	parentList, err := h.asm.ListReportCards(testutil.ParentCtx(), assessmentsbiz.ListReportCardsInput{StudentID: testutil.StudentID})
	if err != nil || len(parentList) != 1 {
		t.Fatalf("parent report cards = %+v err=%v", parentList, err)
	}
	_, err = h.asm.ListReportCards(testutil.ParentCtx(), assessmentsbiz.ListReportCardsInput{StudentID: testutil.OtherStudentID})
	wantErr(t, err, http.StatusForbidden, "PERMISSION_DENIED")
	_, err = h.asm.ListReportCards(testutil.ITCtx(), assessmentsbiz.ListReportCardsInput{})
	wantErr(t, err, http.StatusForbidden, "PERMISSION_DENIED")
	_, err = h.asm.ListReportCards(testutil.OwnerCtx(), assessmentsbiz.ListReportCardsInput{StudentID: "bad"})
	wantErr(t, err, http.StatusBadRequest, "BAD_REQUEST")
	filtered, err := h.asm.ListReportCards(testutil.OwnerCtx(), assessmentsbiz.ListReportCardsInput{
		StudentID: testutil.StudentID, AcademicYearID: year.ID,
	})
	if err != nil || len(filtered) != 1 || filtered[0].ID != rc.ID {
		t.Fatalf("filtered report cards = %+v err=%v", filtered, err)
	}

	// Platform threshold override changes resolved KKM on generated payload.
	h.platform.Settings = map[string]any{"assessment.default_passing_grade": 85.0}
	rcHighKKM, err := h.asm.GenerateReportCard(testutil.OwnerCtx(), assessmentsbiz.GenerateReportCardInput{
		SchoolID: testutil.SchoolID, StudentID: testutil.StudentID, AcademicYearID: year.ID,
	})
	if err != nil {
		t.Fatalf("generate high kkm report: %v", err)
	}
	var highPayload assessmentsbiz.ReportPayload
	mustJSON(t, rcHighKKM.PayloadJSON, &highPayload)
	for _, row := range highPayload.Subjects {
		if row.PassingGrade != 85 {
			t.Fatalf("passing grade override not applied: %+v", row)
		}
		if row.SubjectName == "Matematika" && (row.Passed || row.Predicate != "D") {
			t.Fatalf("expected math failed at KKM 85: %+v", row)
		}
	}
}

func TestStudentAnalyticsAndSchoolExport(t *testing.T) {
	h := newHarness(t)
	year := h.seedYear()
	subj := h.seedSubject("MTK", "Matematika")
	class := h.seedClass(year.ID, "X IPA 1")
	h.seedClassSubject(class.ID, subj.ID)
	h.seedGrade(class.ID, subj.ID, testutil.StudentID, 80)
	h.seedGrade(class.ID, subj.ID, testutil.StudentID, 90)
	h.seedGrade(class.ID, subj.ID, testutil.OtherStudentID, 70)

	raw, err := h.asm.StudentAnalytics(testutil.OwnerCtx(), testutil.StudentID)
	if err != nil {
		t.Fatalf("student analytics: %v", err)
	}
	var doc struct {
		Student    map[string]any `json:"student"`
		Attendance map[string]any `json:"attendance"`
		Grades     []struct {
			Label string  `json:"label"`
			Value float64 `json:"value"`
		} `json:"grades"`
		Bills map[string]any `json:"bills"`
	}
	mustJSON(t, raw, &doc)
	if doc.Student["id"] != testutil.StudentID || doc.Student["fullName"] != "Budi Santoso" || doc.Student["nis"] != "12345" {
		t.Fatalf("analytics student = %+v", doc.Student)
	}
	for _, key := range []string{"hadir", "terlambat", "sakit", "izin", "alpa"} {
		if _, ok := doc.Attendance[key]; !ok {
			t.Fatalf("attendance missing %s: %+v", key, doc.Attendance)
		}
	}
	for _, key := range []string{"paid", "unpaid", "outstanding"} {
		if _, ok := doc.Bills[key]; !ok {
			t.Fatalf("bills missing %s: %+v", key, doc.Bills)
		}
	}
	if len(doc.Grades) != 1 || doc.Grades[0].Label != "Matematika" || !approx(doc.Grades[0].Value, 85) {
		t.Fatalf("analytics grades = %+v", doc.Grades)
	}

	// Student own analytics allowed; other denied.
	if _, err := h.asm.StudentAnalytics(testutil.StudentCtx(), testutil.StudentID); err != nil {
		t.Fatalf("student own analytics: %v", err)
	}
	_, err = h.asm.StudentAnalytics(testutil.StudentCtx(), testutil.OtherStudentID)
	wantErr(t, err, http.StatusNotFound, "NOT_FOUND")
	if _, err := h.asm.StudentAnalytics(testutil.ParentCtx(), testutil.StudentID); err != nil {
		t.Fatalf("parent analytics: %v", err)
	}
	_, err = h.asm.StudentAnalytics(testutil.ParentCtx(), testutil.OtherStudentID)
	wantErr(t, err, http.StatusNotFound, "NOT_FOUND")
	_, err = h.asm.StudentAnalytics(testutil.TeacherCtx(), testutil.StudentID)
	wantErr(t, err, http.StatusForbidden, "PERMISSION_DENIED")
	_, err = h.asm.StudentAnalytics(testutil.OwnerCtx(), "bad")
	wantErr(t, err, http.StatusBadRequest, "BAD_REQUEST")
	_, err = h.asm.StudentAnalytics(testutil.OwnerCtx(), "44444444-4444-4444-8444-444444444448")
	wantErr(t, err, http.StatusNotFound, "NOT_FOUND")

	// Empty student id resolves to no student with empty maps.
	emptyRaw, err := h.asm.StudentAnalytics(testutil.OwnerCtx(), "")
	if err != nil {
		t.Fatalf("empty analytics: %v", err)
	}
	var emptyDoc map[string]json.RawMessage
	mustJSON(t, emptyRaw, &emptyDoc)
	if string(emptyDoc["student"]) != "null" || string(emptyDoc["attendance"]) != "{}" || string(emptyDoc["grades"]) != "[]" || string(emptyDoc["bills"]) != "{}" {
		t.Fatalf("empty analytics raw = %s", emptyRaw)
	}

	// Export school data.
	exportRaw, err := h.asm.ExportSchoolData(testutil.TeacherCtx(), testutil.SchoolID)
	if err != nil {
		t.Fatalf("export school: %v", err)
	}
	var exp struct {
		ExportedAt string `json:"exported_at"`
		SchoolID   string `json:"school_id"`
		Students   []any  `json:"students"`
		Classes    []struct {
			ID   string `json:"id"`
			Name string `json:"name"`
		} `json:"classes"`
	}
	mustJSON(t, exportRaw, &exp)
	if exp.SchoolID != testutil.SchoolID || exp.ExportedAt == "" || len(exp.Classes) != 1 || exp.Classes[0].Name != "X IPA 1" {
		t.Fatalf("export = %+v", exp)
	}
	if exp.Students == nil || len(exp.Students) != 0 {
		t.Fatalf("export students should be empty array: %+v", exp.Students)
	}
	_, err = h.asm.ExportSchoolData(testutil.StudentCtx(), testutil.SchoolID)
	wantErr(t, err, http.StatusForbidden, "PERMISSION_DENIED")
	_, err = h.asm.ExportSchoolData(testutil.TeacherCtx(), testutil.OtherSchoolID)
	wantErr(t, err, http.StatusForbidden, "PERMISSION_DENIED")
	_, err = h.asm.ExportSchoolData(testutil.OwnerCtx(), "bad")
	wantErr(t, err, http.StatusBadRequest, "BAD_REQUEST")

}
