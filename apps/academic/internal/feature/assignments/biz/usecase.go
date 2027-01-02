package biz

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/edulink/academic/internal/conf"
	"github.com/edulink/academic/internal/integration"
	"github.com/edulink/academic/internal/shared/apperr"
	"github.com/edulink/academic/internal/shared/rbac"
	"github.com/edulink/academic/internal/shared/repoerr"
	"github.com/edulink/academic/internal/shared/scope"
	"github.com/edulink/academic/internal/shared/validate"
)

// Settings carries URL and tenant context used to serialize material/video URLs.
type Settings struct {
	PublicBaseURL string
	FrontendURL   string
	Subdomain     string
}

// Usecase implements assignments, submissions, materials, and video metadata.
type Usecase struct {
	repo       Repository
	cfg        conf.AcademicConfig
	settings   Settings
	platform   integration.PlatformClient
	thresholds integration.Thresholds
	storage    integration.Storage
	notifier   integration.Notifier
	now        func() time.Time
}

// NewUsecase builds the assignments usecase.
func NewUsecase(repo Repository, cfg conf.AcademicConfig, settings Settings, platform integration.PlatformClient, thresholds integration.Thresholds, storage integration.Storage) *Usecase {
	return &Usecase{
		repo:       repo,
		cfg:        cfg,
		settings:   settings,
		platform:   platform,
		thresholds: thresholds,
		storage:    storage,
		notifier:   integration.NoopNotifier,
		now:        time.Now,
	}
}

// WithNotifier sets the messaging event sink (nil keeps the noop sink).
func (uc *Usecase) WithNotifier(notifier integration.Notifier) *Usecase {
	if notifier != nil {
		uc.notifier = notifier
	}
	return uc
}

// requireTeacherClass restricts teacher writes to classes they teach or lead
// as homeroom teacher; admin roles keep school-wide access.
func (uc *Usecase) requireTeacherClass(ctx context.Context, sc scope.Scope, orgID, classID string) error {
	if isAdminRole(sc) || !hasRole(sc, "teacher") {
		return nil
	}
	assigned, err := uc.repo.ClassTeacherAssigned(ctx, orgID, classID, sc.UserID)
	if err != nil {
		return err
	}
	if !assigned {
		return apperr.PermissionDenied("bukan guru kelas ini")
	}
	return nil
}

// visibleClassIDs narrows student/parent reads to enrolled (or child) classes.
// Staff roles keep school-wide visibility; the boolean reports restricted.
func (uc *Usecase) visibleClassIDs(ctx context.Context, sc scope.Scope, orgID string) (map[string]bool, bool, error) {
	if staffish(sc) || uc.platform == nil {
		return nil, false, nil
	}
	studentIDs := []string{}
	if hasRole(sc, "student") {
		st, err := uc.platform.GetStudentByUser(ctx, sc.UserID)
		if err != nil || st == nil {
			return map[string]bool{}, true, nil
		}
		studentIDs = []string{st.ID}
	} else if hasRole(sc, "parent") {
		children, err := uc.platform.ListChildren(ctx, sc.UserID)
		if err != nil {
			return map[string]bool{}, true, nil
		}
		studentIDs = children
	} else {
		return nil, false, nil
	}
	out := map[string]bool{}
	for _, sid := range studentIDs {
		classes, err := uc.repo.StudentClassIDs(ctx, orgID, sid)
		if err != nil {
			return nil, false, err
		}
		for _, cid := range classes {
			out[cid] = true
		}
	}
	return out, true, nil
}

func (uc *Usecase) notifyAssignmentCreated(ctx context.Context, a *Assignment) {
	roster, err := uc.repo.ClassRosterStudents(ctx, a.OrgID, a.ClassID)
	if err != nil {
		return
	}
	userIDs := make([]string, 0, len(roster))
	for _, row := range roster {
		userIDs = append(userIDs, row.UserID)
		userIDs = append(userIDs, integration.GuardianUserIDs(ctx, uc.platform, row.StudentID)...)
	}
	// shortcut: best-effort fan-out, no retry/outbox yet — messaging down
	// must not fail assignment creation. Upgrade when delivery SLAs matter.
	integration.NotifyUsers(ctx, uc.notifier, integration.Event{
		Type: integration.EventAssignmentCreated, SchoolID: a.SchoolID,
		Title: "Tugas baru", Body: a.Title, Link: "/assignments/" + a.ID,
	}, userIDs)
}

func (uc *Usecase) notifyAssignmentGraded(ctx context.Context, sub *Submission) {
	userIDs := integration.GuardianUserIDs(ctx, uc.platform, sub.StudentID)
	if uc.platform != nil {
		if st, err := uc.platform.GetStudent(ctx, sub.StudentID); err == nil && st != nil && st.UserID != "" {
			userIDs = append([]string{st.UserID}, userIDs...)
		}
	}
	integration.NotifyUsers(ctx, uc.notifier, integration.Event{
		Type: integration.EventAssignmentGraded, SchoolID: sub.SchoolID,
		Title: "Nilai tugas tersedia", Body: "Tugas Anda sudah dinilai guru.", Link: "/assignments/" + sub.AssignmentID,
	}, userIDs)
}

// WithClock overrides the usecase clock for tests.
func (uc *Usecase) WithClock(now func() time.Time) *Usecase {
	if now != nil {
		uc.now = now
	}
	return uc
}

func mapRepoErr(err error) error {
	if err == nil {
		return nil
	}
	switch {
	case errors.Is(err, repoerr.ErrNotFound):
		return apperr.NotFound("")
	case errors.Is(err, repoerr.ErrConflict):
		return apperr.Conflict("")
	default:
		return err
	}
}

func caller(ctx context.Context, permission string) (scope.Scope, string, error) {
	sc, err := scope.FromContext(ctx)
	if err != nil {
		return scope.Scope{}, "", err
	}
	orgID, err := sc.RequireOrg()
	if err != nil {
		return scope.Scope{}, "", err
	}
	if permission != "" {
		if err := rbac.Require(sc.Roles, permission); err != nil {
			return scope.Scope{}, "", err
		}
	}
	return sc, orgID, nil
}

func hasRole(sc scope.Scope, role string) bool {
	for _, r := range sc.Roles {
		if strings.EqualFold(strings.TrimSpace(r), role) {
			return true
		}
	}
	return false
}

func isAdminRole(sc scope.Scope) bool {
	return hasRole(sc, "owner") || hasRole(sc, "admin") || hasRole(sc, "superadmin")
}

func staffish(sc scope.Scope) bool {
	if isAdminRole(sc) {
		return true
	}
	for _, role := range []string{"principal", "teacher", "finance", "librarian", "staff", "it"} {
		if hasRole(sc, role) {
			return true
		}
	}
	return false
}

func round1(v float64) float64 { return math.Round(v*10) / 10 }

func formatScore(v float64) string {
	if v == math.Trunc(v) {
		b, _ := json.Marshal(int64(v))
		return string(b)
	}
	b, _ := json.Marshal(v)
	return string(b)
}

func normalizeDueAt(value string) (string, error) {
	v := strings.TrimSpace(value)
	if v == "" {
		return "", nil
	}
	for _, layout := range []string{time.RFC3339Nano, time.RFC3339, "2006-01-02T15:04:05", "2006-01-02"} {
		if t, err := time.Parse(layout, v); err == nil {
			return t.UTC().Format(time.RFC3339), nil
		}
	}
	return "", apperr.BadRequest("due_at harus format ISO-8601")
}

func parseTimeString(v string) *time.Time {
	v = strings.TrimSpace(v)
	if v == "" {
		return nil
	}
	for _, layout := range []string{time.RFC3339Nano, time.RFC3339, "2006-01-02T15:04:05", "2006-01-02"} {
		if t, err := time.Parse(layout, v); err == nil {
			t = t.UTC()
			return &t
		}
	}
	return nil
}

func (uc *Usecase) baseURL() string {
	base := strings.TrimRight(strings.TrimSpace(uc.settings.PublicBaseURL), "/")
	if base == "" {
		base = "http://localhost:8105"
	}
	return base
}

func (uc *Usecase) objectURL(key string) string {
	return uc.baseURL() + "/media/object/" + key
}

func (uc *Usecase) resolveStudentName(ctx context.Context, studentID string) string {
	if uc.platform != nil {
		if st, err := uc.platform.GetStudent(ctx, studentID); err == nil && st != nil && st.UserID != "" {
			if user, err := uc.platform.GetUser(ctx, st.UserID); err == nil && user != nil && strings.TrimSpace(user.FullName) != "" {
				return user.FullName
			}
		}
	}
	return "Siswa"
}

func lateOf(due *time.Time, submitted *time.Time) bool {
	if due == nil || submitted == nil {
		return false
	}
	return due.Before(*submitted)
}

// ListAssignments lists assignments filtered by class with school scoping.
func (uc *Usecase) ListAssignments(ctx context.Context, in ListAssignmentsInput) ([]*Assignment, error) {
	sc, orgID, err := caller(ctx, rbac.ClassRead)
	if err != nil {
		return nil, err
	}
	if in.ClassID != "" && !validate.IsUUID(in.ClassID) {
		return nil, apperr.BadRequest("class_id tidak valid")
	}
	rows, err := uc.repo.ListAssignments(ctx, orgID, in)
	if err != nil {
		return nil, err
	}
	visible, restricted, err := uc.visibleClassIDs(ctx, sc, orgID)
	if err != nil {
		return nil, err
	}
	out := make([]*Assignment, 0, len(rows))
	for _, a := range rows {
		if !sc.CanAccessSchool(a.SchoolID) {
			continue
		}
		if restricted && !visible[a.ClassID] {
			continue
		}
		out = append(out, a)
	}
	return out, nil
}

// CreateAssignment creates a published assignment for a class.
func (uc *Usecase) CreateAssignment(ctx context.Context, in CreateAssignmentInput) (*Assignment, error) {
	sc, orgID, err := caller(ctx, rbac.GradeWrite)
	if err != nil {
		return nil, err
	}
	if !validate.IsUUID(in.ClassID) {
		return nil, apperr.BadRequest("class_id tidak valid")
	}
	title, ok := validate.RequiredText(in.Title, 255)
	if !ok {
		return nil, apperr.BadRequest("judul tugas wajib diisi")
	}
	attachment := strings.TrimSpace(in.AttachmentURL)
	if attachment != "" && (strings.Contains(attachment, "..") || !strings.Contains(attachment, "/materials/")) {
		return nil, apperr.BadRequest("Lampiran tugas tidak valid")
	}
	dueAt, err := normalizeDueAt(in.DueAt)
	if err != nil {
		return nil, err
	}
	maxScore := in.MaxScore
	if maxScore == 0 {
		maxScore = 100
	}
	if maxScore <= 0 || maxScore > 1000 {
		return nil, apperr.BadRequest("max_score 1–1000")
	}
	subjectID := strings.TrimSpace(in.SubjectID)
	if subjectID != "" && !validate.IsUUID(subjectID) {
		return nil, apperr.BadRequest("subject_id tidak valid")
	}
	class, err := uc.repo.GetClass(ctx, orgID, in.ClassID)
	if err != nil {
		if errors.Is(err, repoerr.ErrNotFound) {
			return nil, apperr.NotFound("class not found/out of scope")
		}
		return nil, err
	}
	if !sc.CanAccessSchool(class.SchoolID) {
		return nil, apperr.NotFound("class not found/out of scope")
	}
	if err := uc.requireTeacherClass(ctx, sc, orgID, class.ID); err != nil {
		return nil, err
	}
	schoolID := strings.TrimSpace(in.SchoolID)
	if schoolID != "" {
		if !validate.IsUUID(schoolID) {
			return nil, apperr.BadRequest("school_id tidak valid")
		}
		if !sc.CanAccessSchool(schoolID) {
			return nil, apperr.PermissionDenied("school out of scope")
		}
	} else {
		schoolID = class.SchoolID
	}
	now := uc.now().UTC()
	assignment := &Assignment{
		ID:            uuid.NewString(),
		OrgID:         orgID,
		SchoolID:      schoolID,
		ClassID:       class.ID,
		SubjectID:     subjectID,
		TeacherID:     sc.UserID,
		Title:         title,
		Description:   strings.TrimSpace(in.Description),
		DueAt:         dueAt,
		MaxScore:      maxScore,
		Status:        "published",
		AttachmentURL: attachment,
		CreatedAt:     now,
		UpdatedAt:     now,
	}
	if err := uc.repo.CreateAssignment(ctx, assignment); err != nil {
		return nil, mapRepoErr(err)
	}
	uc.notifyAssignmentCreated(ctx, assignment)
	return assignment, nil
}

// ListStudentAssignments lists assignments visible to a student with status.
func (uc *Usecase) ListStudentAssignments(ctx context.Context, studentID, classID string) ([]*StudentAssignment, error) {
	sc, orgID, err := caller(ctx, "")
	if err != nil {
		return nil, err
	}
	if !validate.IsUUID(studentID) {
		return nil, apperr.BadRequest("student_id tidak valid")
	}
	if classID != "" && !validate.IsUUID(classID) {
		return nil, apperr.BadRequest("class_id tidak valid")
	}
	if !staffish(sc) {
		if hasRole(sc, "parent") {
			allowed := false
			if uc.platform != nil {
				if children, err := uc.platform.ListChildren(ctx, sc.UserID); err == nil {
					for _, child := range children {
						if child == studentID {
							allowed = true
							break
						}
					}
				}
			}
			if !allowed {
				return nil, apperr.Forbidden("student not linked to this guardian")
			}
		} else if hasRole(sc, "student") {
			own := false
			if uc.platform != nil {
				if st, err := uc.platform.GetStudentByUser(ctx, sc.UserID); err == nil && st != nil && st.ID == studentID {
					own = true
				}
			}
			if !own {
				return nil, apperr.Forbidden("student can only view own assignments")
			}
		} else if !isAdminRole(sc) {
			// Other roles fall back to class.read scope; deny unless role has it.
			if err := rbac.Require(sc.Roles, rbac.ClassRead); err != nil {
				return nil, err
			}
		}
	}
	classes, err := uc.repo.StudentClassIDs(ctx, orgID, studentID)
	if err != nil {
		return nil, err
	}
	if classID != "" {
		found := false
		for _, cid := range classes {
			if cid == classID {
				found = true
				break
			}
		}
		if !found {
			return []*StudentAssignment{}, nil
		}
		classes = []string{classID}
	}
	if len(classes) == 0 {
		return []*StudentAssignment{}, nil
	}
	rows, err := uc.repo.ListStudentAssignments(ctx, orgID, studentID, classes)
	if err != nil {
		return nil, err
	}
	return rows, nil
}

// ListAssignmentSubmissions lists submissions for an assignment with narrowing.
func (uc *Usecase) ListAssignmentSubmissions(ctx context.Context, assignmentID string) ([]*Submission, error) {
	sc, orgID, err := caller(ctx, rbac.GradeRead)
	if err != nil {
		return nil, err
	}
	if !validate.IsUUID(assignmentID) {
		return nil, apperr.BadRequest("assignment_id tidak valid")
	}
	assignment, err := uc.repo.GetAssignment(ctx, orgID, assignmentID)
	if err != nil {
		if errors.Is(err, repoerr.ErrNotFound) {
			return nil, apperr.NotFound("assignment not found/out of scope")
		}
		return nil, err
	}
	if !sc.CanAccessSchool(assignment.SchoolID) {
		return nil, apperr.NotFound("assignment not found/out of scope")
	}
	if err := uc.requireTeacherClass(ctx, sc, orgID, assignment.ClassID); err != nil {
		return nil, err
	}
	var allowedIDs []string
	if !staffish(sc) {
		if hasRole(sc, "student") {
			if uc.platform != nil {
				if st, err := uc.platform.GetStudentByUser(ctx, sc.UserID); err == nil && st != nil {
					allowedIDs = []string{st.ID}
				}
			}
			if len(allowedIDs) == 0 {
				allowedIDs = []string{"__none__"}
			}
		} else if hasRole(sc, "parent") {
			if uc.platform != nil {
				if children, err := uc.platform.ListChildren(ctx, sc.UserID); err == nil {
					allowedIDs = children
				}
			}
			if len(allowedIDs) == 0 {
				allowedIDs = []string{"__none__"}
			}
		}
	}
	var rows []*Submission
	if allowedIDs == nil {
		rows, err = uc.repo.ListSubmissions(ctx, orgID, assignmentID, "")
		if err != nil {
			return nil, err
		}
	} else {
		for _, sid := range allowedIDs {
			if sid == "__none__" {
				continue
			}
			part, err := uc.repo.ListSubmissions(ctx, orgID, assignmentID, sid)
			if err != nil {
				return nil, err
			}
			rows = append(rows, part...)
		}
	}
	for _, sub := range rows {
		sub.DueAt = nil
		if assignment.DueAt != "" {
			if t := parseTimeString(assignment.DueAt); t != nil {
				sub.DueAt = t
			}
		}
		if submissionLate := lateOf(sub.DueAt, &sub.SubmittedAt); submissionLate {
			// Late is computed by the service from DueAt/SubmittedAt.
		}
	}
	return rows, nil
}

// IsLate reports whether a submission was submitted after its assignment due date.
func IsLate(sub *Submission) bool {
	if sub == nil || sub.DueAt == nil {
		return false
	}
	return sub.DueAt.Before(sub.SubmittedAt)
}

// ListMySubmissions lists the authenticated student's own submissions.
func (uc *Usecase) ListMySubmissions(ctx context.Context, assignmentID string) ([]*Submission, error) {
	sc, orgID, err := caller(ctx, "")
	if err != nil {
		return nil, err
	}
	if assignmentID != "" && !validate.IsUUID(assignmentID) {
		return nil, apperr.BadRequest("assignment_id tidak valid")
	}
	if uc.platform == nil {
		return []*Submission{}, nil
	}
	student, err := uc.platform.GetStudentByUser(ctx, sc.UserID)
	if err != nil || student == nil || student.ID == "" {
		return []*Submission{}, nil
	}
	rows, err := uc.repo.ListMySubmissions(ctx, orgID, student.ID, assignmentID)
	if err != nil {
		return nil, err
	}
	return rows, nil
}

// SubmitAssignment creates or updates a student's submission.
func (uc *Usecase) SubmitAssignment(ctx context.Context, in SubmitAssignmentInput) (*Submission, error) {
	sc, orgID, err := caller(ctx, "")
	if err != nil {
		return nil, err
	}
	if !validate.IsUUID(in.AssignmentID) {
		return nil, apperr.BadRequest("assignment_id tidak valid")
	}
	if uc.platform == nil {
		return nil, apperr.PermissionDenied("only enrolled students can submit")
	}
	student, err := uc.platform.GetStudentByUser(ctx, sc.UserID)
	if err != nil || student == nil || student.ID == "" {
		return nil, apperr.PermissionDenied("only enrolled students can submit")
	}
	assignment, err := uc.repo.GetAssignment(ctx, orgID, in.AssignmentID)
	if err != nil {
		if errors.Is(err, repoerr.ErrNotFound) {
			return nil, apperr.NotFound("assignment not found/out of scope")
		}
		return nil, err
	}
	if !sc.CanAccessSchool(assignment.SchoolID) {
		return nil, apperr.NotFound("assignment not found/out of scope")
	}
	classes, err := uc.repo.StudentClassIDs(ctx, orgID, student.ID)
	if err != nil {
		return nil, err
	}
	member := false
	for _, cid := range classes {
		if cid == assignment.ClassID {
			member = true
			break
		}
	}
	if !member {
		return nil, apperr.PermissionDenied("not enrolled in this assignment's class")
	}
	content := in.Content
	attachment := strings.TrimSpace(in.AttachmentURL)
	if strings.TrimSpace(content) == "" && attachment == "" {
		return nil, apperr.BadRequest("content or attachment required")
	}
	prev, err := uc.repo.GetSubmissionByAssignmentStudent(ctx, orgID, assignment.ID, student.ID)
	if err != nil && !errors.Is(err, repoerr.ErrNotFound) {
		return nil, err
	}
	if prev != nil && prev.GradedAt != nil {
		return nil, apperr.Conflict("already graded — read-only")
	}
	now := uc.now().UTC()
	name := uc.resolveStudentName(ctx, student.ID)
	if prev == nil {
		sub := &Submission{
			ID:            uuid.NewString(),
			OrgID:         orgID,
			SchoolID:      assignment.SchoolID,
			AssignmentID:  assignment.ID,
			StudentID:     student.ID,
			StudentName:   name,
			Content:       content,
			AttachmentURL: attachment,
			SubmittedAt:   now,
			CreatedAt:     now,
			UpdatedAt:     now,
		}
		if err := uc.repo.CreateSubmission(ctx, sub); err != nil {
			return nil, mapRepoErr(err)
		}
		if due := parseTimeString(assignment.DueAt); due != nil {
			sub.DueAt = due
		}
		return sub, nil
	}
	if err := uc.repo.UpdateSubmission(ctx, orgID, prev.ID, content, attachment, now); err != nil {
		return nil, mapRepoErr(err)
	}
	prev.Content = content
	prev.AttachmentURL = attachment
	prev.SubmittedAt = now
	prev.StudentName = name
	if due := parseTimeString(assignment.DueAt); due != nil {
		prev.DueAt = due
	}
	return prev, nil
}

// GradeSubmission grades a submission, capping at the assignment max score.
func (uc *Usecase) GradeSubmission(ctx context.Context, in GradeSubmissionInput) (*Submission, error) {
	sc, orgID, err := caller(ctx, rbac.GradeWrite)
	if err != nil {
		return nil, err
	}
	if !validate.IsUUID(in.SubmissionID) {
		return nil, apperr.BadRequest("submission_id tidak valid")
	}
	sub, err := uc.repo.GetSubmission(ctx, orgID, in.SubmissionID)
	if err != nil {
		if errors.Is(err, repoerr.ErrNotFound) {
			return nil, apperr.NotFound("submission not found/out of scope")
		}
		return nil, err
	}
	if !sc.CanAccessSchool(sub.SchoolID) {
		return nil, apperr.NotFound("submission not found/out of scope")
	}
	assignment, err := uc.repo.GetAssignment(ctx, orgID, sub.AssignmentID)
	if err != nil {
		if errors.Is(err, repoerr.ErrNotFound) {
			return nil, apperr.NotFound("submission not found/out of scope")
		}
		return nil, err
	}
	if err := uc.requireTeacherClass(ctx, sc, orgID, assignment.ClassID); err != nil {
		return nil, err
	}
	capScore := sub.AssignmentMaxScore
	if capScore <= 0 {
		capScore = 100
	}
	if in.Score < 0 || in.Score > capScore {
		return nil, apperr.BadRequest("score out of range 0–" + formatScore(capScore))
	}
	score := round1(in.Score)
	now := uc.now().UTC()
	updated, err := uc.repo.GradeSubmission(ctx, orgID, sub.ID, score, in.Feedback, now, sc.UserID)
	if err != nil {
		return nil, mapRepoErr(err)
	}
	uc.notifyAssignmentGraded(ctx, updated)
	return updated, nil
}

// ListMaterials lists class materials with attachments and URLs.
func (uc *Usecase) ListMaterials(ctx context.Context, classID string) ([]*Material, error) {
	sc, orgID, err := caller(ctx, rbac.ClassRead)
	if err != nil {
		return nil, err
	}
	if classID != "" && !validate.IsUUID(classID) {
		return nil, apperr.BadRequest("class_id tidak valid")
	}
	rows, err := uc.repo.ListMaterials(ctx, orgID, classID)
	if err != nil {
		return nil, err
	}
	visible, restricted, err := uc.visibleClassIDs(ctx, sc, orgID)
	if err != nil {
		return nil, err
	}
	filtered := make([]*Material, 0, len(rows))
	ids := make([]string, 0, len(rows))
	for _, m := range rows {
		if !sc.CanAccessSchool(m.SchoolID) {
			continue
		}
		if restricted && !visible[m.ClassID] {
			continue
		}
		filtered = append(filtered, m)
		ids = append(ids, m.ID)
	}
	if len(ids) == 0 {
		return filtered, nil
	}
	atts, err := uc.repo.ListAttachments(ctx, orgID, ids)
	if err != nil {
		return nil, err
	}
	byMaterial := map[string][]*MaterialAttachment{}
	for _, a := range atts {
		a.URL = uc.objectURL(a.Key)
		byMaterial[a.MaterialID] = append(byMaterial[a.MaterialID], a)
	}
	for _, m := range filtered {
		m.Attachments = byMaterial[m.ID]
		if m.Attachments == nil {
			m.Attachments = []*MaterialAttachment{}
		}
	}
	return filtered, nil
}

var materialKeyPattern = regexp.MustCompile(`^materials/[a-f0-9]{32}\.[a-z0-9]{1,8}$`)

// CreateMaterial creates a material after validating attachments and video link.
func (uc *Usecase) CreateMaterial(ctx context.Context, in CreateMaterialInput) (*Material, error) {
	sc, orgID, err := caller(ctx, rbac.AssessmentWrite)
	if err != nil {
		return nil, err
	}
	title, ok := validate.RequiredText(in.Title, 255)
	if !ok {
		return nil, apperr.BadRequest("Judul materi wajib diisi")
	}
	if !validate.IsUUID(in.ClassID) {
		return nil, apperr.BadRequest("class_id tidak valid")
	}
	if in.SubjectID != "" && !validate.IsUUID(in.SubjectID) {
		return nil, apperr.BadRequest("subject_id tidak valid")
	}
	if in.VideoID != "" && !validate.IsUUID(in.VideoID) {
		return nil, apperr.BadRequest("video_id tidak valid")
	}
	maxMB := uc.cfg.MaterialMaxUploadMB
	if uc.thresholds != nil {
		maxMB = uc.thresholds.MaterialMaxUploadMB(ctx, orgID)
	}
	maxBytes := maxMB * 1024 * 1024
	validated := make([]*MaterialAttachment, 0, len(in.Attachments))
	now := uc.now().UTC()
	for _, att := range in.Attachments {
		key := strings.TrimSpace(att.Key)
		if strings.Contains(key, "..") || !materialKeyPattern.MatchString(key) {
			return nil, apperr.BadRequest("Lampiran materi tidak valid")
		}
		exists := false
		if uc.storage != nil {
			exists, err = uc.storage.Exists(ctx, key)
			if err != nil {
				exists = false
			}
		}
		if !exists {
			return nil, apperr.BadRequest("File lampiran materi tidak ditemukan")
		}
		name := strings.TrimSpace(att.Name)
		if name == "" {
			name = "lampiran"
		}
		if utf8.RuneCountInString(name) > 255 {
			name = string([]rune(name)[:255])
		}
		mime := strings.ToLower(strings.TrimSpace(att.Mime))
		if mime == "" {
			mime = "application/octet-stream"
		}
		if len(mime) > 120 {
			mime = mime[:120]
		}
		size := att.Size
		if size < 0 {
			size = 0
		}
		if size > maxBytes {
			size = maxBytes
		}
		validated = append(validated, &MaterialAttachment{
			ID:        uuid.NewString(),
			OrgID:     orgID,
			Key:       key,
			Name:      name,
			Mime:      mime,
			SizeBytes: size,
			CreatedAt: now,
		})
	}
	class, err := uc.repo.GetClass(ctx, orgID, in.ClassID)
	if err != nil {
		if errors.Is(err, repoerr.ErrNotFound) {
			return nil, apperr.NotFound("class not found/out of scope")
		}
		return nil, err
	}
	if !sc.CanAccessSchool(class.SchoolID) {
		return nil, apperr.NotFound("class not found/out of scope")
	}
	if err := uc.requireTeacherClass(ctx, sc, orgID, class.ID); err != nil {
		return nil, err
	}
	if in.VideoID != "" {
		video, err := uc.repo.GetVideo(ctx, orgID, in.VideoID)
		if err != nil {
			if errors.Is(err, repoerr.ErrNotFound) {
				return nil, apperr.NotFound("video tidak ditemukan di sekolah ini")
			}
			return nil, err
		}
		if video.SchoolID != class.SchoolID {
			return nil, apperr.NotFound("video tidak ditemukan di sekolah ini")
		}
	}
	material := &Material{
		ID:          uuid.NewString(),
		OrgID:       orgID,
		SchoolID:    class.SchoolID,
		ClassID:     class.ID,
		SubjectID:   in.SubjectID,
		TeacherID:   sc.UserID,
		Title:       title,
		Description: strings.TrimSpace(in.Description),
		URL:         strings.TrimSpace(in.URL),
		VideoID:     in.VideoID,
		CreatedAt:   now,
		UpdatedAt:   now,
	}
	attachments := make([]*MaterialAttachment, 0, len(validated))
	for _, a := range validated {
		a.SchoolID = class.SchoolID
		a.MaterialID = material.ID
		a.URL = uc.objectURL(a.Key)
		attachments = append(attachments, a)
	}
	if err := uc.repo.CreateMaterial(ctx, material, attachments); err != nil {
		return nil, mapRepoErr(err)
	}
	material.Attachments = attachments
	return material, nil
}

// DeleteMaterial deletes a material, its attachments, and storage objects.
func (uc *Usecase) DeleteMaterial(ctx context.Context, materialID string) (bool, error) {
	sc, orgID, err := caller(ctx, rbac.AssessmentWrite)
	if err != nil {
		return false, err
	}
	if !validate.IsUUID(materialID) {
		return false, apperr.BadRequest("material_id tidak valid")
	}
	material, err := uc.repo.GetMaterial(ctx, orgID, materialID)
	if err != nil {
		return false, mapRepoErr(err)
	}
	if !sc.CanAccessSchool(material.SchoolID) {
		return false, apperr.NotFound("material not found/out of scope")
	}
	if err := uc.requireTeacherClass(ctx, sc, orgID, material.ClassID); err != nil {
		return false, err
	}
	keys, err := uc.repo.DeleteMaterial(ctx, orgID, materialID)
	if err != nil {
		return false, mapRepoErr(err)
	}
	if uc.storage != nil {
		for _, key := range keys {
			if strings.HasPrefix(key, "materials/") {
				_ = uc.storage.Delete(ctx, key)
			}
		}
	}
	return true, nil
}

// SerializeVideo computes streaming and embed URLs for a video row.
func (uc *Usecase) SerializeVideo(v *LearningVideo) *LearningVideoView {
	if v == nil {
		return nil
	}
	base := uc.baseURL()
	stream := base + "/media/t/" + uc.settings.Subdomain + "/videos/" + v.ID
	front := strings.TrimRight(strings.TrimSpace(uc.settings.FrontendURL), "/")
	if front == "" {
		front = "http://localhost:4321"
	}
	status := v.Status
	if status == "" {
		status = "processing"
	}
	ready := status == "ready"
	embedURL := front + "/embed/video/" + v.ID
	watchURL := front + "/videos/" + v.ID
	seg := v.SegmentSeconds
	if seg == 0 {
		seg = uc.cfg.VideoSegmentSeconds
	}
	v.SegmentSeconds = seg
	v.Status = status
	view := &LearningVideoView{
		LearningVideo: *v,
		EmbedURL:      embedURL,
		WatchURL:      watchURL,
		EmbedCode:     `<iframe src="` + embedURL + `" width="960" height="540" frameborder="0" allowfullscreen loading="lazy" title="Video pembelajaran EduLink"></iframe>`,
		Renditions:    ParseRenditions(v.RenditionsJSON, stream),
	}
	if ready {
		view.HLSURL = stream + "/master.m3u8"
		view.MasterPlaylistURL = stream + "/master.m3u8"
	}
	if v.SourceKey != "" {
		view.MP4URL = stream + "/source"
	}
	if v.ThumbnailKey != "" {
		view.ThumbnailURL = stream + "/thumb.jpg"
	}
	return view
}

// ListLearningVideos lists videos with optional class/status filter.
func (uc *Usecase) ListLearningVideos(ctx context.Context, in ListVideosInput) ([]*LearningVideoView, error) {
	sc, orgID, err := caller(ctx, rbac.ClassRead)
	if err != nil {
		return nil, err
	}
	if in.ClassID != "" && !validate.IsUUID(in.ClassID) {
		return nil, apperr.BadRequest("class_id tidak valid")
	}
	rows, err := uc.repo.ListVideos(ctx, orgID, in)
	if err != nil {
		return nil, err
	}
	visible, restricted, err := uc.visibleClassIDs(ctx, sc, orgID)
	if err != nil {
		return nil, err
	}
	out := make([]*LearningVideoView, 0, len(rows))
	for _, v := range rows {
		if !sc.CanAccessSchool(v.SchoolID) {
			continue
		}
		if restricted && !visible[v.ClassID] {
			continue
		}
		out = append(out, uc.SerializeVideo(v))
	}
	return out, nil
}

// GetLearningVideo returns one serialized video.
func (uc *Usecase) GetLearningVideo(ctx context.Context, id string) (*LearningVideoView, error) {
	sc, orgID, err := caller(ctx, rbac.ClassRead)
	if err != nil {
		return nil, err
	}
	if !validate.IsUUID(id) {
		return nil, apperr.BadRequest("video_id tidak valid")
	}
	video, err := uc.repo.GetVideo(ctx, orgID, id)
	if err != nil {
		if errors.Is(err, repoerr.ErrNotFound) {
			return nil, apperr.NotFound("Video tidak ditemukan")
		}
		return nil, err
	}
	if !sc.CanAccessSchool(video.SchoolID) {
		return nil, apperr.NotFound("Video tidak ditemukan")
	}
	visible, restricted, err := uc.visibleClassIDs(ctx, sc, orgID)
	if err != nil {
		return nil, err
	}
	if restricted && !visible[video.ClassID] {
		return nil, apperr.NotFound("Video tidak ditemukan")
	}
	return uc.SerializeVideo(video), nil
}

// UpdateLearningVideo updates title and/or description.
func (uc *Usecase) UpdateLearningVideo(ctx context.Context, in UpdateVideoInput) (*LearningVideoView, error) {
	sc, orgID, err := caller(ctx, rbac.AssessmentWrite)
	if err != nil {
		return nil, err
	}
	if !validate.IsUUID(in.ID) {
		return nil, apperr.BadRequest("video_id tidak valid")
	}
	video, err := uc.repo.GetVideo(ctx, orgID, in.ID)
	if err != nil {
		if errors.Is(err, repoerr.ErrNotFound) {
			return nil, apperr.NotFound("Video tidak ditemukan")
		}
		return nil, err
	}
	if !sc.CanAccessSchool(video.SchoolID) {
		return nil, apperr.NotFound("Video tidak ditemukan")
	}
	if err := uc.requireTeacherClass(ctx, sc, orgID, video.ClassID); err != nil {
		return nil, err
	}
	title := video.Title
	if in.Title != nil {
		if trimmed := strings.TrimSpace(*in.Title); trimmed != "" {
			title = trimmed
		}
	}
	if utf8.RuneCountInString(title) > 200 {
		return nil, apperr.BadRequest("Judul video maksimal 200 karakter")
	}
	description := video.Description
	if in.Description != nil {
		description = strings.TrimSpace(*in.Description)
	}
	updated, err := uc.repo.UpdateVideo(ctx, orgID, video.ID, title, description, uc.now().UTC())
	if err != nil {
		return nil, mapRepoErr(err)
	}
	return uc.SerializeVideo(updated), nil
}

// DeleteLearningVideo clears material links, removes the row, and purges files.
func (uc *Usecase) DeleteLearningVideo(ctx context.Context, id string) (bool, error) {
	sc, orgID, err := caller(ctx, rbac.AssessmentWrite)
	if err != nil {
		return false, err
	}
	if !validate.IsUUID(id) {
		return false, apperr.BadRequest("video_id tidak valid")
	}
	video, err := uc.repo.GetVideo(ctx, orgID, id)
	if err != nil {
		if errors.Is(err, repoerr.ErrNotFound) {
			return false, nil
		}
		return false, err
	}
	if !sc.CanAccessSchool(video.SchoolID) {
		return false, nil
	}
	if err := uc.requireTeacherClass(ctx, sc, orgID, video.ClassID); err != nil {
		return false, err
	}
	deleted, err := uc.repo.DeleteVideo(ctx, orgID, id)
	if err != nil {
		return false, mapRepoErr(err)
	}
	if deleted && uc.storage != nil {
		_ = uc.storage.DeletePrefix(ctx, "videos/"+orgID+"/"+id+"/")
	}
	return deleted, nil
}
