package unit_test

import (
	"testing"
	"time"

	announcementsbiz "github.com/edulink/messaging/internal/feature/announcements/biz"
	announcementsdata "github.com/edulink/messaging/internal/feature/announcements/data"
	notificationsbiz "github.com/edulink/messaging/internal/feature/notifications/biz"
	notificationsdata "github.com/edulink/messaging/internal/feature/notifications/data"
	"github.com/edulink/messaging/tests/testutil"
)

type annFixture struct {
	annUC   *announcementsbiz.Usecase
	notifUC *notificationsbiz.Usecase
}

func newAnnFixture() *annFixture {
	notifRepo := notificationsdata.NewMemoryRepository()
	notifUC := notificationsbiz.NewUsecase(notifRepo, notificationsbiz.Policy{MaxTitleLen: 200, MaxBodyLen: 5000, FetchLimit: 50})
	now := time.Date(2027, 1, 3, 8, 0, 0, 0, time.UTC)
	clock := func() time.Time { now = now.Add(time.Second); return now }
	notifUC.WithClock(clock)
	annRepo := announcementsdata.NewMemoryRepository()
	annUC := announcementsbiz.NewUsecase(annRepo, notifUC, announcementsbiz.Policy{
		MaxTitleLen: 200, MaxBodyLen: 5000, FetchLimit: 50,
	}).WithClock(clock)
	return &annFixture{annUC: annUC, notifUC: notifUC}
}

func TestAnnouncementHierarchyCreateAndNotifications(t *testing.T) {
	f := newAnnFixture()
	ownerCtx := testutil.IdentityContext(testutil.Identity(testutil.OwnerID, []string{"owner"}, []string{testutil.SchoolID}, nil))
	principalCtx := testutil.IdentityContext(testutil.Identity(testutil.PrincipalID, []string{"principal"}, []string{testutil.SchoolID}, nil))
	teacherCtx := testutil.IdentityContext(testutil.Identity(testutil.TeacherID, []string{"teacher"}, []string{testutil.SchoolID}, []string{testutil.ClassID}))
	studentCtx := testutil.IdentityContext(testutil.Identity(testutil.StudentID, []string{"student"}, []string{testutil.SchoolID}, []string{testutil.ClassID}))
	studentBCtx := testutil.IdentityContext(testutil.Identity(testutil.StudentBID, []string{"student"}, []string{testutil.SchoolID}, []string{testutil.OtherClassID}))
	parentCtx := testutil.IdentityContext(testutil.Identity(testutil.ParentID, []string{"parent"}, []string{testutil.SchoolID}, []string{testutil.ClassID}))
	financeCtx := testutil.IdentityContext(testutil.Identity(testutil.FinanceID, []string{"finance"}, []string{testutil.SchoolID}, nil))

	// Teacher -> class student (class claim required; recipient fan-out).
	ann1, err := f.annUC.Create(teacherCtx, announcementsbiz.CreateInput{
		Title: "PR IPA", Body: "kerjakan bab 3", Audience: "student",
		ClassID: testutil.ClassID, SchoolID: testutil.SchoolID,
		RecipientIDs: []string{testutil.StudentID},
	})
	if err != nil {
		t.Fatalf("teacher create: %v", err)
	}
	if ann1.Audience != "student" || ann1.ClassID == nil || *ann1.ClassID != testutil.ClassID {
		t.Fatalf("ann1 = %+v", ann1)
	}
	rows, _ := f.notifUC.List(studentCtx, false)
	if len(rows) != 1 || rows[0].Category != "announcement" || rows[0].Link == nil || *rows[0].Link != "/announcements" {
		t.Fatalf("student notifications = %+v", rows)
	}
	if _, err := f.annUC.Create(teacherCtx, announcementsbiz.CreateInput{
		Title: "Salah kelas", Body: "x", Audience: "student", ClassID: testutil.OtherClassID, SchoolID: testutil.SchoolID,
	}); err == nil {
		t.Fatal("teacher other class must be forbidden")
	}
	if _, err := f.annUC.Create(teacherCtx, announcementsbiz.CreateInput{
		Title: "Staf", Body: "x", Audience: "staff", ClassID: testutil.ClassID, SchoolID: testutil.SchoolID,
	}); err == nil {
		t.Fatal("teacher staff announcement must be forbidden")
	}
	if _, err := f.annUC.Create(teacherCtx, announcementsbiz.CreateInput{
		Title: "Tanpa kelas", Body: "x", Audience: "student", SchoolID: testutil.SchoolID,
	}); err == nil {
		t.Fatal("teacher needs class")
	}

	// Principal -> staff school, recipients notified.
	if _, err := f.annUC.Create(principalCtx, announcementsbiz.CreateInput{
		Title: "Rapat guru", Body: "Senin 07.00", Audience: "staff", SchoolID: testutil.SchoolID,
		RecipientIDs: []string{testutil.TeacherID, testutil.FinanceID},
	}); err != nil {
		t.Fatalf("principal staff: %v", err)
	}
	if _, err := f.annUC.Create(principalCtx, announcementsbiz.CreateInput{
		Title: "Foundation palsu", Body: "x", Audience: "foundation", SchoolID: testutil.SchoolID,
	}); err == nil {
		t.Fatal("principal foundation must be forbidden")
	}

	// Owner -> school_admin; foundation forbidden via tenant API.
	if _, err := f.annUC.Create(ownerCtx, announcementsbiz.CreateInput{
		Title: "Instruksi yayasan", Body: "laporan Jumat", Audience: "school_admin",
		RecipientIDs: []string{testutil.PrincipalID},
	}); err != nil {
		t.Fatalf("owner create: %v", err)
	}
	if _, err := f.annUC.Create(ownerCtx, announcementsbiz.CreateInput{
		Title: "Foundation palsu", Body: "x", Audience: "foundation",
	}); err == nil {
		t.Fatal("owner foundation must be forbidden")
	}

	// Student cannot create.
	if _, err := f.annUC.Create(studentCtx, announcementsbiz.CreateInput{
		Title: "Aksi", Body: "x", Audience: "all", SchoolID: testutil.SchoolID,
	}); err == nil {
		t.Fatal("student create must be forbidden")
	}

	// Visibility rules.
	studentList, _ := f.annUC.List(studentCtx)
	titles := map[string]bool{}
	for _, a := range studentList {
		titles[a.Title] = true
	}
	if !titles["PR IPA"] || titles["Rapat guru"] || titles["Instruksi yayasan"] {
		t.Fatalf("student visible = %v", titles)
	}
	studentBList, _ := f.annUC.List(studentBCtx)
	for _, a := range studentBList {
		if a.Title == "PR IPA" {
			t.Fatal("student other class must not see class announcement")
		}
	}
	parentList, _ := f.annUC.List(parentCtx)
	for _, a := range parentList {
		if a.Title == "PR IPA" {
			t.Fatal("parent must not see student-audience announcement")
		}
	}
	financeList, _ := f.annUC.List(financeCtx)
	foundStaff := false
	for _, a := range financeList {
		if a.Title == "Rapat guru" {
			foundStaff = true
		}
		if a.Title == "Instruksi yayasan" {
			t.Fatal("finance must not see school_admin announcement")
		}
	}
	if !foundStaff {
		t.Fatal("finance should see staff announcement")
	}
	principalList, _ := f.annUC.List(principalCtx)
	principalSeesSchoolAdmin := false
	for _, a := range principalList {
		if a.Title == "Instruksi yayasan" {
			principalSeesSchoolAdmin = true
		}
	}
	if !principalSeesSchoolAdmin {
		t.Fatal("principal should see school_admin announcement per hierarchy")
	}
	ownerList, _ := f.annUC.List(ownerCtx)
	if len(ownerList) != 3 {
		t.Fatalf("owner should see all org announcements, got %d", len(ownerList))
	}
}

func TestAnnouncementValidationAndPinnedOrder(t *testing.T) {
	f := newAnnFixture()
	ownerCtx := testutil.IdentityContext(testutil.Identity(testutil.OwnerID, []string{"owner"}, []string{testutil.SchoolID}, nil))
	bad := []announcementsbiz.CreateInput{
		{Title: "", Body: "x", Audience: "all"},
		{Title: "x", Body: "", Audience: "all"},
		{Title: "x", Body: "y", Audience: "nope"},
		{Title: "x", Body: "y", Audience: "all", SchoolID: "bad"},
		{Title: "x", Body: "y", Audience: "all", ClassID: "bad"},
		{Title: "x", Body: "y", Audience: "all", RecipientIDs: []string{"bad"}},
		{Title: "x", Body: "y", Audience: "staff"},
		{Title: "x", Body: "y", Audience: "all", SchoolID: testutil.OtherSchoolID},
	}
	for i, in := range bad {
		if _, err := f.annUC.Create(ownerCtx, in); err == nil {
			t.Fatalf("bad case %d should fail", i)
		}
	}
	first, err := f.annUC.Create(ownerCtx, announcementsbiz.CreateInput{Title: "Biasa", Body: "b", Audience: "all", SchoolID: testutil.SchoolID})
	if err != nil {
		t.Fatal(err)
	}
	pinned, err := f.annUC.Create(ownerCtx, announcementsbiz.CreateInput{Title: "Penting", Body: "b", Audience: "all", SchoolID: testutil.SchoolID, IsPinned: true})
	if err != nil {
		t.Fatal(err)
	}
	rows, _ := f.annUC.List(ownerCtx)
	if len(rows) != 2 || rows[0].ID != pinned.ID || rows[1].ID != first.ID {
		t.Fatalf("order = %+v", rows)
	}
	if err := f.annUC.Health(nilContext()); err != nil {
		t.Fatal(err)
	}
}
