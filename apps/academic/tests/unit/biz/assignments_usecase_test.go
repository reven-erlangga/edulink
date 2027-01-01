package biz_test

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	academicsbiz "github.com/edulink/academic/internal/feature/academics/biz"
	assignmentsbiz "github.com/edulink/academic/internal/feature/assignments/biz"
	"github.com/edulink/academic/internal/integration"
	"github.com/edulink/academic/tests/testutil"
)

const (
	matKey1  = "materials/0123456789abcdef0123456789abcdef.pdf"
	matKey2  = "materials/fedcba9876543210fedcba9876543210.pdf"
	vidID1   = "55555555-5555-4555-8555-555555555551"
	vidID2   = "55555555-5555-4555-8555-555555555552"
	vidID3   = "55555555-5555-4555-8555-555555555553"
	otherSch = testutil.OtherSchoolID
)

func (h *harness) putVideo(v *assignmentsbiz.LearningVideo) {
	h.t.Helper()
	h.store.Mu.Lock()
	defer h.store.Mu.Unlock()
	cp := *v
	h.store.Videos[cp.ID] = &cp
}

func TestAssignmentsSubmissionsAndGrading(t *testing.T) {
	h := newHarness(t)
	year := h.seedYear()
	subj := h.seedSubject("MTK", "Matematika")
	class := h.seedClass(year.ID, "X IPA 1")
	h.seedClassSubject(class.ID, subj.ID)
	h.seedGrade(class.ID, subj.ID, testutil.StudentID, 80)

	// Create assignment validations.
	_, err := h.asg.CreateAssignment(testutil.StudentCtx(), assignmentsbiz.CreateAssignmentInput{
		ClassID: class.ID, Title: "Tugas 1",
	})
	wantErr(t, err, http.StatusForbidden, "PERMISSION_DENIED")
	_, err = h.asg.CreateAssignment(testutil.TeacherCtx(), assignmentsbiz.CreateAssignmentInput{ClassID: "bad", Title: "x"})
	wantErr(t, err, http.StatusBadRequest, "BAD_REQUEST")
	_, err = h.asg.CreateAssignment(testutil.TeacherCtx(), assignmentsbiz.CreateAssignmentInput{ClassID: class.ID, Title: " "})
	wantErr(t, err, http.StatusBadRequest, "BAD_REQUEST")
	_, err = h.asg.CreateAssignment(testutil.TeacherCtx(), assignmentsbiz.CreateAssignmentInput{
		ClassID: class.ID, Title: "x", AttachmentURL: "http://x/a.pdf",
	})
	wantErr(t, err, http.StatusBadRequest, "BAD_REQUEST")
	_, err = h.asg.CreateAssignment(testutil.TeacherCtx(), assignmentsbiz.CreateAssignmentInput{
		ClassID: class.ID, Title: "x", AttachmentURL: "http://x/materials/../evil.pdf",
	})
	wantErr(t, err, http.StatusBadRequest, "BAD_REQUEST")
	_, err = h.asg.CreateAssignment(testutil.TeacherCtx(), assignmentsbiz.CreateAssignmentInput{
		ClassID: class.ID, Title: "x", DueAt: "tomorrow",
	})
	wantErr(t, err, http.StatusBadRequest, "BAD_REQUEST")
	_, err = h.asg.CreateAssignment(testutil.TeacherCtx(), assignmentsbiz.CreateAssignmentInput{
		ClassID: class.ID, Title: "x", MaxScore: 2000,
	})
	wantErr(t, err, http.StatusBadRequest, "BAD_REQUEST")
	_, err = h.asg.CreateAssignment(testutil.TeacherCtx(), assignmentsbiz.CreateAssignmentInput{
		ClassID: class.ID, Title: "x", SubjectID: "bad",
	})
	wantErr(t, err, http.StatusBadRequest, "BAD_REQUEST")
	_, err = h.asg.CreateAssignment(testutil.TeacherCtx(), assignmentsbiz.CreateAssignmentInput{
		ClassID: "00000000-0000-4000-8000-000000000001", Title: "x",
	})
	wantErr(t, err, http.StatusNotFound, "NOT_FOUND")
	_, err = h.asg.CreateAssignment(testutil.TeacherCtx(), assignmentsbiz.CreateAssignmentInput{
		ClassID: class.ID, Title: "x", SchoolID: otherSch,
	})
	wantErr(t, err, http.StatusForbidden, "PERMISSION_DENIED")

	past, err := h.asg.CreateAssignment(testutil.TeacherCtx(), assignmentsbiz.CreateAssignmentInput{
		ClassID: class.ID, SubjectID: subj.ID, Title: "Tugas Lampau",
		Description: "  kerjakan  ", DueAt: "2027-01-01T00:00:00Z",
		AttachmentURL: "http://academic.test/media/object/materials/abc.pdf",
	})
	if err != nil {
		t.Fatalf("create past assignment: %v", err)
	}
	if past.Status != "published" || past.MaxScore != 100 || past.TeacherID != testutil.TeacherID ||
		past.Description != "kerjakan" || past.DueAt != "2027-01-01T00:00:00Z" {
		t.Fatalf("past assignment = %+v", past)
	}
	future, err := h.asg.CreateAssignment(testutil.OwnerCtx(), assignmentsbiz.CreateAssignmentInput{
		ClassID: class.ID, SubjectID: subj.ID, Title: "Tugas Depan",
		DueAt: "2027-02-01T08:00:00+07:00", MaxScore: 50,
	})
	if err != nil {
		t.Fatalf("create future assignment: %v", err)
	}
	if future.DueAt != "2027-02-01T01:00:00Z" || future.MaxScore != 50 {
		t.Fatalf("future assignment = %+v", future)
	}

	// Other school assignment is filtered out for school-scoped callers.
	otherYear, err := h.acad.CreateYear(testutil.OwnerCtx(), academicsbiz.CreateYearInput{
		SchoolID: otherSch, Name: "2026/2027",
	})
	if err != nil {
		t.Fatalf("other year: %v", err)
	}
	otherClass, err := h.acad.CreateClass(testutil.OwnerCtx(), academicsbiz.CreateClassInput{
		SchoolID: otherSch, AcademicYearID: otherYear.ID, Name: "X Lain",
	})
	if err != nil {
		t.Fatalf("other class: %v", err)
	}
	otherAssignment, err := h.asg.CreateAssignment(testutil.OwnerCtx(), assignmentsbiz.CreateAssignmentInput{
		ClassID: otherClass.ID, Title: "Tugas Sekolah Lain",
	})
	if err != nil {
		t.Fatalf("other assignment: %v", err)
	}
	list, err := h.asg.ListAssignments(testutil.TeacherCtx(), assignmentsbiz.ListAssignmentsInput{})
	if err != nil || len(list) != 2 {
		t.Fatalf("teacher assignments = %+v err=%v", list, err)
	}
	for _, a := range list {
		if a.ID == otherAssignment.ID {
			t.Fatal("other school assignment leaked")
		}
	}
	filtered, err := h.asg.ListAssignments(testutil.StudentCtx(), assignmentsbiz.ListAssignmentsInput{
		ClassID: class.ID, Limit: 1, Offset: 0,
	})
	if err != nil || len(filtered) != 1 {
		t.Fatalf("filtered assignments = %+v err=%v", filtered, err)
	}
	_, err = h.asg.ListAssignments(testutil.OwnerCtx(), assignmentsbiz.ListAssignmentsInput{ClassID: "bad"})
	wantErr(t, err, http.StatusBadRequest, "BAD_REQUEST")
	_, err = h.asg.ListAssignments(testutil.ITCtx(), assignmentsbiz.ListAssignmentsInput{})
	wantErr(t, err, http.StatusForbidden, "PERMISSION_DENIED")

	// ListStudentAssignments role-based narrowing and class membership.
	studentRows, err := h.asg.ListStudentAssignments(testutil.StudentCtx(), testutil.StudentID, "")
	if err != nil || len(studentRows) != 2 {
		t.Fatalf("student assignments = %+v err=%v", studentRows, err)
	}
	for _, row := range studentRows {
		if row.Submitted {
			t.Fatalf("unexpected submitted row: %+v", row)
		}
	}
	_, err = h.asg.ListStudentAssignments(testutil.StudentCtx(), testutil.OtherStudentID, "")
	wantErr(t, err, http.StatusForbidden, "FORBIDDEN")
	parentRows, err := h.asg.ListStudentAssignments(testutil.ParentCtx(), testutil.StudentID, "")
	if err != nil || len(parentRows) != 2 {
		t.Fatalf("parent assignments = %+v err=%v", parentRows, err)
	}
	_, err = h.asg.ListStudentAssignments(testutil.ParentCtx(), testutil.OtherStudentID, "")
	wantErr(t, err, http.StatusForbidden, "FORBIDDEN")
	teacherRows, err := h.asg.ListStudentAssignments(testutil.TeacherCtx(), testutil.StudentID, class.ID)
	if err != nil || len(teacherRows) != 2 {
		t.Fatalf("teacher student assignments = %+v err=%v", teacherRows, err)
	}
	emptyRows, err := h.asg.ListStudentAssignments(testutil.TeacherCtx(), testutil.StudentID, otherClass.ID)
	if err != nil || len(emptyRows) != 0 {
		t.Fatalf("mismatched class rows = %+v err=%v", emptyRows, err)
	}
	_, err = h.asg.ListStudentAssignments(testutil.OwnerCtx(), "bad", "")
	wantErr(t, err, http.StatusBadRequest, "BAD_REQUEST")

	// Submit validations and lifecycle.
	_, err = h.asg.SubmitAssignment(testutil.OwnerCtx(), assignmentsbiz.SubmitAssignmentInput{
		AssignmentID: past.ID, Content: "x",
	})
	wantErr(t, err, http.StatusForbidden, "PERMISSION_DENIED")
	_, err = h.asg.SubmitAssignment(testutil.StudentCtx(), assignmentsbiz.SubmitAssignmentInput{AssignmentID: "bad", Content: "x"})
	wantErr(t, err, http.StatusBadRequest, "BAD_REQUEST")
	_, err = h.asg.SubmitAssignment(testutil.StudentCtx(), assignmentsbiz.SubmitAssignmentInput{
		AssignmentID: "00000000-0000-4000-8000-000000000099", Content: "x",
	})
	wantErr(t, err, http.StatusNotFound, "NOT_FOUND")
	_, err = h.asg.SubmitAssignment(testutil.StudentCtx(), assignmentsbiz.SubmitAssignmentInput{AssignmentID: past.ID})
	wantErr(t, err, http.StatusBadRequest, "BAD_REQUEST")

	sub, err := h.asg.SubmitAssignment(testutil.StudentCtx(), assignmentsbiz.SubmitAssignmentInput{
		AssignmentID: past.ID, Content: "jawaban pertama",
	})
	if err != nil {
		t.Fatalf("submit past: %v", err)
	}
	if sub.StudentID != testutil.StudentID || sub.StudentName != "Budi Santoso" || !assignmentsbiz.IsLate(sub) {
		t.Fatalf("past submission = %+v", sub)
	}

	rowSubmitted, err := h.asg.ListStudentAssignments(testutil.StudentCtx(), testutil.StudentID, class.ID)
	if err != nil {
		t.Fatalf("list submitted rows: %v", err)
	}
	submittedCount := 0
	for _, row := range rowSubmitted {
		if row.ID == past.ID {
			if !row.Submitted || row.SubmittedAt == "" {
				t.Fatalf("row not marked submitted: %+v", row)
			}
			submittedCount++
		}
	}
	if submittedCount != 1 {
		t.Fatalf("submitted rows = %+v", rowSubmitted)
	}

	mine, err := h.asg.ListMySubmissions(testutil.StudentCtx(), "")
	if err != nil || len(mine) != 1 || mine[0].ID != sub.ID {
		t.Fatalf("my submissions = %+v err=%v", mine, err)
	}
	none, err := h.asg.ListMySubmissions(testutil.StudentCtx(), future.ID)
	if err != nil || len(none) != 0 {
		t.Fatalf("my submissions filtered = %+v err=%v", none, err)
	}
	_, err = h.asg.ListMySubmissions(testutil.StudentCtx(), "bad")
	wantErr(t, err, http.StatusBadRequest, "BAD_REQUEST")

	// Revise before grading.
	h.now = h.now.Add(time.Hour)
	revised, err := h.asg.SubmitAssignment(testutil.StudentCtx(), assignmentsbiz.SubmitAssignmentInput{
		AssignmentID: past.ID, Content: "jawaban revisi",
	})
	if err != nil || revised.ID != sub.ID || revised.Content != "jawaban revisi" || !revised.SubmittedAt.After(sub.SubmittedAt) {
		t.Fatalf("revised submission = %+v err=%v", revised, err)
	}

	// Future assignment on-time submission.
	h.now = h.now.Add(time.Hour)
	onTime, err := h.asg.SubmitAssignment(testutil.StudentCtx(), assignmentsbiz.SubmitAssignmentInput{
		AssignmentID: future.ID, Content: "tepat waktu",
	})
	if err != nil || assignmentsbiz.IsLate(onTime) {
		t.Fatalf("on-time submission late=%v err=%v", assignmentsbiz.IsLate(onTime), err)
	}

	// Non-member student is denied.
	h.platform.Students[testutil.OtherStudentID] = &integration.Student{
		ID: testutil.OtherStudentID, UserID: testutil.StudentUserID,
	}
	h.platform.ByUser[testutil.StudentUserID] = testutil.OtherStudentID
	_, err = h.asg.SubmitAssignment(testutil.StudentCtx(), assignmentsbiz.SubmitAssignmentInput{
		AssignmentID: future.ID, Content: "bukan anggota",
	})
	wantErr(t, err, http.StatusForbidden, "PERMISSION_DENIED")
	h.platform.ByUser[testutil.StudentUserID] = testutil.StudentID

	// Second student joins the class via a recorded grade and submits.
	h.seedGrade(class.ID, subj.ID, testutil.OtherStudentID, 75)
	h.platform.ByUser[testutil.StudentUserID] = testutil.OtherStudentID
	otherSub, err := h.asg.SubmitAssignment(testutil.StudentCtx(), assignmentsbiz.SubmitAssignmentInput{
		AssignmentID: future.ID, Content: "jawaban siswa lain",
	})
	if err != nil {
		t.Fatalf("other student submit: %v", err)
	}
	h.platform.ByUser[testutil.StudentUserID] = testutil.StudentID

	// Listing submissions narrows by role.
	allSubs, err := h.asg.ListAssignmentSubmissions(testutil.TeacherCtx(), future.ID)
	if err != nil || len(allSubs) != 2 {
		t.Fatalf("teacher submissions = %+v err=%v", allSubs, err)
	}
	ownSubs, err := h.asg.ListAssignmentSubmissions(testutil.StudentCtx(), future.ID)
	if err != nil || len(ownSubs) != 1 || ownSubs[0].StudentID != testutil.StudentID {
		t.Fatalf("student submissions = %+v err=%v", ownSubs, err)
	}
	parentSubs, err := h.asg.ListAssignmentSubmissions(testutil.ParentCtx(), future.ID)
	if err != nil || len(parentSubs) != 1 || parentSubs[0].StudentID != testutil.StudentID {
		t.Fatalf("parent submissions = %+v err=%v", parentSubs, err)
	}
	if len(allSubs) == 2 && allSubs[0].DueAt == nil {
		t.Fatalf("submission due date not hydrated: %+v", allSubs[0])
	}
	_, err = h.asg.ListAssignmentSubmissions(testutil.TeacherCtx(), "bad")
	wantErr(t, err, http.StatusBadRequest, "BAD_REQUEST")
	_, err = h.asg.ListAssignmentSubmissions(testutil.TeacherCtx(), "00000000-0000-4000-8000-000000000098")
	wantErr(t, err, http.StatusNotFound, "NOT_FOUND")

	// Grading caps at assignment max score and locks the submission.
	_, err = h.asg.GradeSubmission(testutil.StudentCtx(), assignmentsbiz.GradeSubmissionInput{SubmissionID: sub.ID, Score: 80})
	wantErr(t, err, http.StatusForbidden, "PERMISSION_DENIED")
	_, err = h.asg.GradeSubmission(testutil.TeacherCtx(), assignmentsbiz.GradeSubmissionInput{SubmissionID: "bad", Score: 80})
	wantErr(t, err, http.StatusBadRequest, "BAD_REQUEST")
	_, err = h.asg.GradeSubmission(testutil.TeacherCtx(), assignmentsbiz.GradeSubmissionInput{
		SubmissionID: "00000000-0000-4000-8000-000000000097", Score: 80,
	})
	wantErr(t, err, http.StatusNotFound, "NOT_FOUND")
	_, err = h.asg.GradeSubmission(testutil.TeacherCtx(), assignmentsbiz.GradeSubmissionInput{SubmissionID: sub.ID, Score: -1})
	wantErr(t, err, http.StatusBadRequest, "BAD_REQUEST")
	_, err = h.asg.GradeSubmission(testutil.TeacherCtx(), assignmentsbiz.GradeSubmissionInput{SubmissionID: sub.ID, Score: 101})
	wantErr(t, err, http.StatusBadRequest, "BAD_REQUEST")
	_, err = h.asg.GradeSubmission(testutil.TeacherCtx(), assignmentsbiz.GradeSubmissionInput{
		SubmissionID: onTime.ID, Score: 51,
	})
	wantErr(t, err, http.StatusBadRequest, "BAD_REQUEST")

	graded, err := h.asg.GradeSubmission(testutil.TeacherCtx(), assignmentsbiz.GradeSubmissionInput{
		SubmissionID: sub.ID, Score: 89.96, Feedback: "  baik  ",
	})
	if err != nil {
		t.Fatalf("grade submission: %v", err)
	}
	if graded.Score == nil || !approx(*graded.Score, 90) || graded.Feedback != "  baik  " || graded.GradedAt == nil || graded.GradedBy != testutil.TeacherID {
		t.Fatalf("graded submission = %+v", graded)
	}
	_, err = h.asg.SubmitAssignment(testutil.StudentCtx(), assignmentsbiz.SubmitAssignmentInput{
		AssignmentID: past.ID, Content: "coba ubah",
	})
	wantErr(t, err, http.StatusConflict, "CONFLICT")

	rows, err := h.asg.ListStudentAssignments(testutil.StudentCtx(), testutil.StudentID, class.ID)
	if err != nil {
		t.Fatalf("rows after grading: %v", err)
	}
	for _, row := range rows {
		if row.ID == past.ID {
			if row.Score == nil || !approx(*row.Score, 90) || row.Feedback != "  baik  " {
				t.Fatalf("graded row = %+v", row)
			}
		}
	}
	_ = otherSub
}

func TestMaterialsAndLearningVideos(t *testing.T) {
	h := newHarness(t)
	year := h.seedYear()
	subj := h.seedSubject("KIM", "Kimia")
	class := h.seedClass(year.ID, "XI IPA 1")
	h.seedClassSubject(class.ID, subj.ID)
	h.seedGrade(class.ID, subj.ID, testutil.StudentID, 80)

	// Seed videos directly into the shared store (ingestion is owned elsewhere).
	ready := &assignmentsbiz.LearningVideo{
		ID: vidID1, OrgID: testutil.OrgID, SchoolID: testutil.SchoolID, ClassID: class.ID, SubjectID: subj.ID,
		TeacherID: testutil.TeacherID, Title: "Video Siap", Description: "desk",
		OriginalFilename: "video.mp4", SourceMime: "video/mp4",
		SourceKey: "videos/" + testutil.OrgID + "/" + vidID1 + "/source.mp4",
		Status:    "ready", ThumbnailKey: "videos/" + testutil.OrgID + "/" + vidID1 + "/thumb.jpg",
		RenditionsJSON: `[{"name":"720p","width":1280,"height":720,"bandwidth":2000000,"playlist":"720p/index.m3u8"}]`,
	}
	processing := &assignmentsbiz.LearningVideo{
		ID: vidID2, OrgID: testutil.OrgID, SchoolID: testutil.SchoolID, ClassID: class.ID, SubjectID: subj.ID,
		Title: "Video Proses", Status: "processing", SegmentSeconds: 4, RenditionsJSON: "not-json",
	}
	otherSchoolVideo := &assignmentsbiz.LearningVideo{
		ID: vidID3, OrgID: testutil.OrgID, SchoolID: otherSch, ClassID: "66666666-6666-4666-8666-666666666661",
		Title: "Video Lain", Status: "ready",
	}
	h.putVideo(ready)
	h.putVideo(processing)
	h.putVideo(otherSchoolVideo)

	// Create material validations.
	_, err := h.asg.CreateMaterial(testutil.StudentCtx(), assignmentsbiz.CreateMaterialInput{
		ClassID: class.ID, Title: "Materi 1",
	})
	wantErr(t, err, http.StatusForbidden, "PERMISSION_DENIED")
	_, err = h.asg.CreateMaterial(testutil.TeacherCtx(), assignmentsbiz.CreateMaterialInput{ClassID: class.ID, Title: " "})
	wantErr(t, err, http.StatusBadRequest, "BAD_REQUEST")
	_, err = h.asg.CreateMaterial(testutil.TeacherCtx(), assignmentsbiz.CreateMaterialInput{ClassID: "bad", Title: "x"})
	wantErr(t, err, http.StatusBadRequest, "BAD_REQUEST")
	_, err = h.asg.CreateMaterial(testutil.TeacherCtx(), assignmentsbiz.CreateMaterialInput{ClassID: class.ID, Title: "x", SubjectID: "bad"})
	wantErr(t, err, http.StatusBadRequest, "BAD_REQUEST")
	_, err = h.asg.CreateMaterial(testutil.TeacherCtx(), assignmentsbiz.CreateMaterialInput{ClassID: class.ID, Title: "x", VideoID: "bad"})
	wantErr(t, err, http.StatusBadRequest, "BAD_REQUEST")
	_, err = h.asg.CreateMaterial(testutil.TeacherCtx(), assignmentsbiz.CreateMaterialInput{
		ClassID: class.ID, Title: "x", Attachments: []assignmentsbiz.MaterialAttachmentInput{{Key: "materials/evil.pdf"}},
	})
	wantErr(t, err, http.StatusBadRequest, "BAD_REQUEST")
	_, err = h.asg.CreateMaterial(testutil.TeacherCtx(), assignmentsbiz.CreateMaterialInput{
		ClassID: class.ID, Title: "x", Attachments: []assignmentsbiz.MaterialAttachmentInput{{Key: matKey1}},
	})
	wantErr(t, err, http.StatusBadRequest, "BAD_REQUEST")
	_, err = h.asg.CreateMaterial(testutil.TeacherCtx(), assignmentsbiz.CreateMaterialInput{
		ClassID: "00000000-0000-4000-8000-000000000002", Title: "x",
	})
	wantErr(t, err, http.StatusNotFound, "NOT_FOUND")
	_, err = h.asg.CreateMaterial(testutil.TeacherCtx(), assignmentsbiz.CreateMaterialInput{
		ClassID: class.ID, Title: "x", VideoID: "00000000-0000-4000-8000-000000000003",
	})
	wantErr(t, err, http.StatusNotFound, "NOT_FOUND")
	_, err = h.asg.CreateMaterial(testutil.TeacherCtx(), assignmentsbiz.CreateMaterialInput{
		ClassID: class.ID, Title: "x", VideoID: vidID3,
	})
	wantErr(t, err, http.StatusNotFound, "NOT_FOUND")

	for _, key := range []string{matKey1, matKey2} {
		if err := h.storage.Put(testutil.OwnerCtx(), key, []byte("isi"), "application/pdf"); err != nil {
			t.Fatalf("put storage: %v", err)
		}
	}
	longName := strings.Repeat("a", 300)
	material, err := h.asg.CreateMaterial(testutil.TeacherCtx(), assignmentsbiz.CreateMaterialInput{
		ClassID: class.ID, SubjectID: subj.ID, Title: "Materi 1", Description: "  catatan  ",
		URL: "https://example.test/baca", VideoID: vidID1,
		Attachments: []assignmentsbiz.MaterialAttachmentInput{
			{Key: matKey1, Name: "  modul.pdf ", Mime: " Application/PDF ", Size: 1024},
			{Key: matKey2, Name: "", Mime: "", Size: 999999999},
		},
	})
	if err != nil {
		t.Fatalf("create material: %v", err)
	}
	if material.Description != "catatan" || material.VideoID != vidID1 || len(material.Attachments) != 2 {
		t.Fatalf("material = %+v", material)
	}
	a1, a2 := material.Attachments[0], material.Attachments[1]
	if a1.Key != matKey1 || a1.Name != "modul.pdf" || a1.Mime != "application/pdf" || a1.SizeBytes != 1024 ||
		a1.URL != "http://academic.test/media/object/"+matKey1 {
		t.Fatalf("attachment1 = %+v", a1)
	}
	if a2.Name != "lampiran" || a2.Mime != "application/octet-stream" ||
		a2.SizeBytes != h.cfg.Academic.MaterialMaxUploadMB*1024*1024 {
		t.Fatalf("attachment2 = %+v", a2)
	}
	// Valid attachment with long name truncates to 255 runes.
	if _, err := h.asg.CreateMaterial(testutil.TeacherCtx(), assignmentsbiz.CreateMaterialInput{
		ClassID: class.ID, Title: "Panjang", Attachments: []assignmentsbiz.MaterialAttachmentInput{
			{Key: matKey1, Name: longName, Size: 10},
		},
	}); err != nil {
		t.Fatalf("create material long name: %v", err)
	}
	allMaterials, err := h.asg.ListMaterials(testutil.StudentCtx(), "")
	if err != nil || len(allMaterials) != 2 {
		t.Fatalf("materials = %+v err=%v", allMaterials, err)
	}
	truncatedFound := false
	for _, m := range allMaterials {
		if m.Title == "Panjang" && len(m.Attachments) == 1 {
			if got := len([]rune(m.Attachments[0].Name)); got != 255 {
				t.Fatalf("long attachment name length = %d", got)
			}
			truncatedFound = true
		}
	}
	if !truncatedFound {
		t.Fatal("long-name material not found")
	}
	listed, err := h.asg.ListMaterials(testutil.TeacherCtx(), class.ID)
	if err != nil || len(listed) != 2 {
		t.Fatalf("materials filtered = %+v err=%v", listed, err)
	}
	for _, m := range listed {
		if m.ID == material.ID {
			wantURLs := map[string]bool{
				"http://academic.test/media/object/" + matKey1: true,
				"http://academic.test/media/object/" + matKey2: true,
			}
			if len(m.Attachments) != 2 {
				t.Fatalf("listed material attachments = %+v", m.Attachments)
			}
			for _, a := range m.Attachments {
				if !wantURLs[a.URL] {
					t.Fatalf("unexpected attachment URL %q in %+v", a.URL, m.Attachments)
				}
				delete(wantURLs, a.URL)
			}
			if len(wantURLs) != 0 {
				t.Fatalf("missing attachment URLs %v", wantURLs)
			}
		}
	}
	empty, err := h.asg.ListMaterials(testutil.TeacherCtx(), "66666666-6666-4666-8666-666666666661")
	if err != nil || len(empty) != 0 {
		t.Fatalf("empty materials = %+v err=%v", empty, err)
	}
	_, err = h.asg.ListMaterials(testutil.OwnerCtx(), "bad")
	wantErr(t, err, http.StatusBadRequest, "BAD_REQUEST")

	// Delete material removes attachments and stored objects.
	_, err = h.asg.DeleteMaterial(testutil.StudentCtx(), material.ID)
	wantErr(t, err, http.StatusForbidden, "PERMISSION_DENIED")
	_, err = h.asg.DeleteMaterial(testutil.OwnerCtx(), "bad")
	wantErr(t, err, http.StatusBadRequest, "BAD_REQUEST")
	deleted, err := h.asg.DeleteMaterial(testutil.TeacherCtx(), material.ID)
	if err != nil || !deleted {
		t.Fatalf("delete material: %v %v", deleted, err)
	}
	if ok, _ := h.storage.Exists(testutil.OwnerCtx(), matKey1); ok {
		t.Fatal("stored material object was not deleted")
	}
	if ok, _ := h.storage.Exists(testutil.OwnerCtx(), matKey2); ok {
		t.Fatal("second stored material object was not deleted")
	}

	// Video serialization and scoping.
	view, err := h.asg.GetLearningVideo(testutil.StudentCtx(), vidID1)
	if err != nil {
		t.Fatalf("get ready video: %v", err)
	}
	stream := "http://academic.test/media/t/demo/videos/" + vidID1
	if view.HLSURL != stream+"/master.m3u8" || view.MasterPlaylistURL != stream+"/master.m3u8" ||
		view.MP4URL != stream+"/source" || view.ThumbnailURL != stream+"/thumb.jpg" {
		t.Fatalf("video URLs = %+v", view)
	}
	if view.EmbedURL != "http://app.test/embed/video/"+vidID1 || view.WatchURL != "http://app.test/videos/"+vidID1 ||
		!strings.Contains(view.EmbedCode, view.EmbedURL) {
		t.Fatalf("video embed = %+v", view)
	}
	if view.SegmentSeconds != h.cfg.Academic.VideoSegmentSeconds {
		t.Fatalf("segment seconds = %d", view.SegmentSeconds)
	}
	if len(view.Renditions) != 1 || view.Renditions[0].Name != "720p" ||
		view.Renditions[0].PlaylistURL != stream+"/720p/index.m3u8" {
		t.Fatalf("renditions = %+v", view.Renditions)
	}

	procView, err := h.asg.GetLearningVideo(testutil.TeacherCtx(), vidID2)
	if err != nil {
		t.Fatalf("get processing video: %v", err)
	}
	if procView.Status != "processing" || procView.HLSURL != "" || procView.MP4URL != "" || procView.ThumbnailURL != "" ||
		procView.SegmentSeconds != 4 || len(procView.Renditions) != 0 {
		t.Fatalf("processing view = %+v", procView)
	}
	if got := assignmentsbiz.ParseRenditions("", stream); len(got) != 0 {
		t.Fatalf("empty renditions = %+v", got)
	}
	_, err = h.asg.GetLearningVideo(testutil.TeacherCtx(), vidID3)
	wantErr(t, err, http.StatusNotFound, "NOT_FOUND")
	_, err = h.asg.GetLearningVideo(testutil.OwnerCtx(), "bad")
	wantErr(t, err, http.StatusBadRequest, "BAD_REQUEST")
	_, err = h.asg.GetLearningVideo(testutil.OwnerCtx(), "00000000-0000-4000-8000-000000000004")
	wantErr(t, err, http.StatusNotFound, "NOT_FOUND")

	teacherVideos, err := h.asg.ListLearningVideos(testutil.TeacherCtx(), assignmentsbiz.ListVideosInput{})
	if err != nil || len(teacherVideos) != 2 {
		t.Fatalf("teacher videos = %+v err=%v", teacherVideos, err)
	}
	readyOnly, err := h.asg.ListLearningVideos(testutil.TeacherCtx(), assignmentsbiz.ListVideosInput{
		ClassID: class.ID, Status: "ready",
	})
	if err != nil || len(readyOnly) != 1 || readyOnly[0].ID != vidID1 {
		t.Fatalf("ready videos = %+v err=%v", readyOnly, err)
	}
	ownerVideos, err := h.asg.ListLearningVideos(testutil.OwnerCtx(), assignmentsbiz.ListVideosInput{})
	if err != nil || len(ownerVideos) != 3 {
		t.Fatalf("owner videos = %+v err=%v", ownerVideos, err)
	}
	_, err = h.asg.ListLearningVideos(testutil.TeacherCtx(), assignmentsbiz.ListVideosInput{ClassID: "bad"})
	wantErr(t, err, http.StatusBadRequest, "BAD_REQUEST")

	// Update video metadata.
	_, err = h.asg.UpdateLearningVideo(testutil.StudentCtx(), assignmentsbiz.UpdateVideoInput{ID: vidID1, Title: ptr("x")})
	wantErr(t, err, http.StatusForbidden, "PERMISSION_DENIED")
	_, err = h.asg.UpdateLearningVideo(testutil.TeacherCtx(), assignmentsbiz.UpdateVideoInput{ID: "bad"})
	wantErr(t, err, http.StatusBadRequest, "BAD_REQUEST")
	_, err = h.asg.UpdateLearningVideo(testutil.TeacherCtx(), assignmentsbiz.UpdateVideoInput{ID: vidID3, Title: ptr("x")})
	wantErr(t, err, http.StatusNotFound, "NOT_FOUND")
	_, err = h.asg.UpdateLearningVideo(testutil.TeacherCtx(), assignmentsbiz.UpdateVideoInput{ID: vidID1, Title: ptr(strings.Repeat("b", 201))})
	wantErr(t, err, http.StatusBadRequest, "BAD_REQUEST")
	updatedVideo, err := h.asg.UpdateLearningVideo(testutil.TeacherCtx(), assignmentsbiz.UpdateVideoInput{
		ID: vidID1, Title: ptr("  Video Baru  "), Description: ptr("  baru  "),
	})
	if err != nil || updatedVideo.Title != "Video Baru" || updatedVideo.Description != "baru" {
		t.Fatalf("updated video = %+v err=%v", updatedVideo, err)
	}

	// Delete video clears material links and purges storage prefix.
	linked, err := h.asg.CreateMaterial(testutil.TeacherCtx(), assignmentsbiz.CreateMaterialInput{
		ClassID: class.ID, SubjectID: subj.ID, Title: "Materi Video", VideoID: vidID1,
	})
	if err != nil {
		t.Fatalf("create linked material: %v", err)
	}
	if err := h.storage.Put(testutil.OwnerCtx(), "videos/"+testutil.OrgID+"/"+vidID1+"/seg0.ts", []byte("x"), "video/mp2t"); err != nil {
		t.Fatal(err)
	}
	_, err = h.asg.DeleteLearningVideo(testutil.StudentCtx(), vidID1)
	wantErr(t, err, http.StatusForbidden, "PERMISSION_DENIED")
	_, err = h.asg.DeleteLearningVideo(testutil.OwnerCtx(), "bad")
	wantErr(t, err, http.StatusBadRequest, "BAD_REQUEST")
	deletedOther, err := h.asg.DeleteLearningVideo(testutil.TeacherCtx(), vidID3)
	if err != nil || deletedOther {
		t.Fatalf("delete out-of-scope video = %v err=%v", deletedOther, err)
	}
	deletedVideo, err := h.asg.DeleteLearningVideo(testutil.TeacherCtx(), vidID1)
	if err != nil || !deletedVideo {
		t.Fatalf("delete video = %v err=%v", deletedVideo, err)
	}
	if ok, _ := h.storage.Exists(testutil.OwnerCtx(), "videos/"+testutil.OrgID+"/"+vidID1+"/seg0.ts"); ok {
		t.Fatal("video segments were not purged")
	}
	_, err = h.asg.GetLearningVideo(testutil.TeacherCtx(), vidID1)
	wantErr(t, err, http.StatusNotFound, "NOT_FOUND")
	materialsAfter, err := h.asg.ListMaterials(testutil.TeacherCtx(), class.ID)
	if err != nil {
		t.Fatalf("list materials after video delete: %v", err)
	}
	for _, m := range materialsAfter {
		if m.ID == linked.ID && m.VideoID != "" {
			t.Fatalf("material video link not cleared: %+v", m)
		}
	}
	missingDelete, err := h.asg.DeleteLearningVideo(testutil.TeacherCtx(), vidID1)
	if err != nil || missingDelete {
		t.Fatalf("delete missing video = %v err=%v", missingDelete, err)
	}

	// JSON shape sanity for video view payload fields.
	raw, _ := json.Marshal(view)
	if !strings.Contains(string(raw), `"HLSURL"`) {
		t.Fatalf("video view JSON = %s", raw)
	}
}
