package biz

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/edulink/academic/internal/conf"
	"github.com/edulink/academic/internal/integration"
	"github.com/edulink/academic/internal/shared/apperr"
	"github.com/edulink/academic/internal/shared/rbac"
	"github.com/edulink/academic/internal/shared/repoerr"
	"github.com/edulink/academic/internal/shared/scope"
	"github.com/edulink/academic/internal/shared/validate"
)

// Settings carries configured fallbacks used for report PDFs.
type Settings struct {
	DefaultSchoolID   string
	DefaultSchoolName string
	PublicBaseURL     string
}

// Usecase implements assessment, grade, and report-card orchestration.
type Usecase struct {
	repo       Repository
	cfg        conf.AcademicConfig
	settings   Settings
	platform   integration.PlatformClient
	thresholds integration.Thresholds
	storage    integration.Storage
	now        func() time.Time
}

// NewUsecase builds the assessments usecase.
func NewUsecase(repo Repository, cfg conf.AcademicConfig, settings Settings, platform integration.PlatformClient, thresholds integration.Thresholds, storage integration.Storage) *Usecase {
	return &Usecase{
		repo:       repo,
		cfg:        cfg,
		settings:   settings,
		platform:   platform,
		thresholds: thresholds,
		storage:    storage,
		now:        time.Now,
	}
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

func defaultScore(v float64) float64 {
	if v == 0 {
		return 100
	}
	return v
}

func round1(v float64) float64 {
	return math.Round(v*10) / 10
}

func round2(v float64) float64 {
	return math.Round(v*100) / 100
}

// ListAssessments lists assessments filtered by class/year.
func (uc *Usecase) ListAssessments(ctx context.Context, in ListAssessmentsInput) ([]*Assessment, error) {
	sc, orgID, err := caller(ctx, rbac.AssessmentRead)
	if err != nil {
		return nil, err
	}
	if in.ClassID != "" && !validate.IsUUID(in.ClassID) {
		return nil, apperr.BadRequest("class_id tidak valid")
	}
	rows, err := uc.repo.ListAssessments(ctx, orgID, in)
	if err != nil {
		return nil, err
	}
	out := make([]*Assessment, 0, len(rows))
	for _, a := range rows {
		if !sc.CanAccessSchool(a.SchoolID) {
			continue
		}
		out = append(out, a)
	}
	return out, nil
}

// CreateAssessment creates an assessment header.
func (uc *Usecase) CreateAssessment(ctx context.Context, in CreateAssessmentInput) (*Assessment, error) {
	sc, orgID, err := caller(ctx, rbac.AssessmentWrite)
	if err != nil {
		return nil, err
	}
	if !validate.IsUUID(in.ClassID) {
		return nil, apperr.BadRequest("class_id tidak valid")
	}
	title, ok := validate.RequiredText(in.Title, 255)
	if !ok {
		return nil, apperr.BadRequest("title required")
	}
	cat := strings.ToLower(strings.TrimSpace(in.Category))
	if cat == "" {
		cat = "daily"
	}
	if cat != "daily" && cat != "midterm" && cat != "final" && cat != "remedial" {
		return nil, apperr.BadRequest("category must be daily|midterm|final|remedial")
	}
	maxScore := defaultScore(in.MaxScore)
	if maxScore <= 0 || maxScore > 1000 {
		return nil, apperr.BadRequest("max_score 1–1000")
	}
	assessmentDate := strings.TrimSpace(in.AssessmentDate)
	if assessmentDate != "" {
		if _, ok := validate.Date(assessmentDate); !ok {
			return nil, apperr.BadRequest("assessment_date harus format YYYY-MM-DD")
		}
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
	subjectID := strings.TrimSpace(in.SubjectID)
	if subjectID != "" {
		if !validate.IsUUID(subjectID) {
			return nil, apperr.BadRequest("subject_id tidak valid")
		}
		exists, err := uc.repo.SubjectExists(ctx, orgID, subjectID)
		if err != nil {
			return nil, err
		}
		if !exists {
			return nil, apperr.NotFound("subject tidak ditemukan/out-of-scope")
		}
	}
	assessmentType := strings.TrimSpace(in.AssessmentType)
	if assessmentType == "" {
		assessmentType = "uh"
	}
	now := uc.now().UTC()
	a := &Assessment{
		ID:             uuid.NewString(),
		OrgID:          orgID,
		SchoolID:       class.SchoolID,
		ClassID:        class.ID,
		SubjectID:      subjectID,
		AcademicYearID: class.AcademicYearID,
		Title:          title,
		AssessmentType: assessmentType,
		Category:       cat,
		MaxScore:       maxScore,
		AssessmentDate: assessmentDate,
		CreatedBy:      sc.UserID,
		CreatedAt:      now,
		UpdatedAt:      now,
	}
	if err := uc.repo.CreateAssessment(ctx, a); err != nil {
		return nil, mapRepoErr(err)
	}
	return a, nil
}

// CreateRemedial creates a single remedial assessment under a parent.
func (uc *Usecase) CreateRemedial(ctx context.Context, in CreateRemedialInput) (*Assessment, error) {
	sc, orgID, err := caller(ctx, rbac.AssessmentWrite)
	if err != nil {
		return nil, err
	}
	if !validate.IsUUID(in.AssessmentID) {
		return nil, apperr.BadRequest("assessment_id tidak valid")
	}
	parent, err := uc.repo.GetAssessment(ctx, orgID, in.AssessmentID)
	if err != nil {
		if errors.Is(err, repoerr.ErrNotFound) {
			return nil, apperr.NotFound("assessment not found/out of scope")
		}
		return nil, err
	}
	if !sc.CanAccessSchool(parent.SchoolID) {
		return nil, apperr.NotFound("assessment not found/out of scope")
	}
	if parent.Category == "remedial" {
		return nil, apperr.PreconditionFailed("cannot remediate a remedial")
	}
	dup, err := uc.repo.RemedialExists(ctx, orgID, parent.ID)
	if err != nil {
		return nil, err
	}
	if dup {
		return nil, apperr.Conflict("remedial already exists for this assessment (max 1)")
	}
	maxN := uc.cfg.MaxRemedialPerSubject
	if uc.thresholds != nil {
		maxN = uc.thresholds.MaxRemedialPerSubject(ctx, orgID)
	}
	if parent.SubjectID != "" {
		n, err := uc.repo.CountSubjectRemedials(ctx, orgID, parent.ClassID, parent.SubjectID)
		if err != nil {
			return nil, err
		}
		if n >= maxN {
			return nil, apperr.PreconditionFailed("subject remedial quota reached (" + itoa(maxN) + ") — needs admin approval")
		}
	}
	title := ""
	if in.Title != nil {
		title = strings.TrimSpace(*in.Title)
	}
	if title == "" {
		title = "Remedial — " + parent.Title
	}
	now := uc.now().UTC()
	remedial := &Assessment{
		ID:                 uuid.NewString(),
		OrgID:              orgID,
		SchoolID:           parent.SchoolID,
		ClassID:            parent.ClassID,
		SubjectID:          parent.SubjectID,
		AcademicYearID:     parent.AcademicYearID,
		Title:              title,
		AssessmentType:     "remedial",
		Category:           "remedial",
		MaxScore:           parent.MaxScore,
		ParentAssessmentID: parent.ID,
		CreatedBy:          sc.UserID,
		CreatedAt:          now,
		UpdatedAt:          now,
	}
	if err := uc.repo.CreateAssessment(ctx, remedial); err != nil {
		return nil, mapRepoErr(err)
	}
	return remedial, nil
}

// ListGrades lists grades for an assessment.
func (uc *Usecase) ListGrades(ctx context.Context, assessmentID string) ([]*Grade, error) {
	sc, orgID, err := caller(ctx, rbac.GradeRead)
	if err != nil {
		return nil, err
	}
	if !validate.IsUUID(assessmentID) {
		return nil, apperr.BadRequest("assessment_id tidak valid")
	}
	a, err := uc.repo.GetAssessment(ctx, orgID, assessmentID)
	if err != nil {
		if errors.Is(err, repoerr.ErrNotFound) {
			return nil, apperr.NotFound("assessment not found/out of scope")
		}
		return nil, err
	}
	if !sc.CanAccessSchool(a.SchoolID) {
		return nil, apperr.NotFound("assessment not found/out of scope")
	}
	return uc.repo.ListGrades(ctx, orgID, assessmentID)
}

// RecordGrades bulk upserts grades after validating every entry.
func (uc *Usecase) RecordGrades(ctx context.Context, assessmentID string, entries []GradeEntryInput) (int, error) {
	sc, orgID, err := caller(ctx, rbac.GradeWrite)
	if err != nil {
		return 0, err
	}
	if !validate.IsUUID(assessmentID) {
		return 0, apperr.BadRequest("assessment_id tidak valid")
	}
	if len(entries) > uc.cfg.MaxGradesPerBatch {
		return 0, apperr.BadRequest("max " + itoa(uc.cfg.MaxGradesPerBatch) + " rows per save")
	}
	a, err := uc.repo.GetAssessment(ctx, orgID, assessmentID)
	if err != nil {
		if errors.Is(err, repoerr.ErrNotFound) {
			return 0, apperr.NotFound("assessment not found/out of scope")
		}
		return 0, err
	}
	if !sc.CanAccessSchool(a.SchoolID) {
		return 0, apperr.NotFound("assessment not found/out of scope")
	}
	capScore := a.MaxScore
	if capScore <= 0 {
		capScore = 100
	}
	now := uc.now().UTC()
	prepared := make([]*Grade, 0, len(entries))
	for _, e := range entries {
		if !validate.IsUUID(e.StudentID) {
			return 0, apperr.BadRequest("student_id tidak valid")
		}
		if e.Score < 0 || e.Score > capScore {
			return 0, apperr.BadRequest("score out of range 0–" + formatScore(capScore) + " (" + e.StudentID + ")")
		}
		prepared = append(prepared, &Grade{
			ID:           uuid.NewString(),
			OrgID:        orgID,
			AssessmentID: a.ID,
			StudentID:    e.StudentID,
			Score:        round1(e.Score),
			Comment:      strings.TrimSpace(e.Comment),
			GradedBy:     sc.UserID,
			CreatedAt:    now,
			UpdatedAt:    now,
		})
	}
	for _, g := range prepared {
		if err := uc.repo.UpsertGrade(ctx, g); err != nil {
			return 0, mapRepoErr(err)
		}
	}
	return len(prepared), nil
}

// RecordGrade upserts one grade.
func (uc *Usecase) RecordGrade(ctx context.Context, in RecordGradeInput) (bool, error) {
	sc, orgID, err := caller(ctx, rbac.GradeWrite)
	if err != nil {
		return false, err
	}
	if !validate.IsUUID(in.AssessmentID) || !validate.IsUUID(in.StudentID) {
		return false, apperr.BadRequest("assessment_id atau student_id tidak valid")
	}
	a, err := uc.repo.GetAssessment(ctx, orgID, in.AssessmentID)
	if err != nil {
		if errors.Is(err, repoerr.ErrNotFound) {
			return false, apperr.NotFound("assessment not found/out of scope")
		}
		return false, err
	}
	if !sc.CanAccessSchool(a.SchoolID) {
		return false, apperr.NotFound("assessment not found/out of scope")
	}
	capScore := a.MaxScore
	if capScore <= 0 {
		capScore = 100
	}
	if in.Score < 0 || in.Score > capScore {
		return false, apperr.BadRequest("score out of range 0–" + formatScore(capScore))
	}
	now := uc.now().UTC()
	g := &Grade{
		ID:           uuid.NewString(),
		OrgID:        orgID,
		AssessmentID: a.ID,
		StudentID:    in.StudentID,
		Score:        round1(in.Score),
		Comment:      strings.TrimSpace(in.Comment),
		GradedBy:     sc.UserID,
		CreatedAt:    now,
		UpdatedAt:    now,
	}
	if err := uc.repo.UpsertGrade(ctx, g); err != nil {
		return false, mapRepoErr(err)
	}
	return true, nil
}

func formatScore(v float64) string {
	if v == math.Trunc(v) {
		return itoa(int(v))
	}
	b, _ := json.Marshal(v)
	return string(b)
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}

// studentName resolves a student's display name through the platform service.
func (uc *Usecase) studentName(ctx context.Context, studentID string) string {
	if uc.platform == nil {
		return "Siswa"
	}
	st, err := uc.platform.GetStudent(ctx, studentID)
	if err != nil || st == nil {
		return "Siswa"
	}
	if st.UserID != "" {
		if user, err := uc.platform.GetUser(ctx, st.UserID); err == nil && user != nil && strings.TrimSpace(user.FullName) != "" {
			return user.FullName
		}
	}
	return "Siswa"
}

func (uc *Usecase) studentOwnedByUser(ctx context.Context, studentID, userID string) bool {
	if uc.platform == nil {
		return false
	}
	st, err := uc.platform.GetStudent(ctx, studentID)
	if err != nil || st == nil {
		return false
	}
	return st.UserID == userID
}

func (uc *Usecase) guardianHasChild(ctx context.Context, studentID, userID string) bool {
	if uc.platform == nil {
		return false
	}
	children, err := uc.platform.ListChildren(ctx, userID)
	if err != nil {
		return false
	}
	for _, child := range children {
		if child == studentID {
			return true
		}
	}
	return false
}

// ListReportCards lists report cards with student/parent narrowing.
func (uc *Usecase) ListReportCards(ctx context.Context, in ListReportCardsInput) ([]*ReportCard, error) {
	sc, orgID, err := caller(ctx, rbac.GradeRead)
	if err != nil {
		return nil, err
	}
	if in.StudentID != "" && !validate.IsUUID(in.StudentID) {
		return nil, apperr.BadRequest("student_id tidak valid")
	}
	if in.AcademicYearID != "" && !validate.IsUUID(in.AcademicYearID) {
		return nil, apperr.BadRequest("academic_year_id tidak valid")
	}
	staffish := isAdminRole(sc) || hasRole(sc, "principal") || hasRole(sc, "teacher")
	var allowedIDs []string
	if !staffish {
		if in.StudentID != "" {
			allowed := false
			if hasRole(sc, "student") && uc.studentOwnedByUser(ctx, in.StudentID, sc.UserID) {
				allowed = true
			}
			if !allowed && uc.guardianHasChild(ctx, in.StudentID, sc.UserID) {
				allowed = true
			}
			if !allowed {
				return nil, apperr.PermissionDenied("tidak boleh melihat rapor siswa ini")
			}
			allowedIDs = []string{in.StudentID}
		} else if hasRole(sc, "student") {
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
	var rows []*ReportCard
	if allowedIDs == nil {
		rows, err = uc.repo.ListReportCards(ctx, orgID, in.StudentID, in.AcademicYearID)
		if err != nil {
			return nil, err
		}
	} else {
		for _, sid := range allowedIDs {
			if sid == "__none__" {
				continue
			}
			part, err := uc.repo.ListReportCards(ctx, orgID, sid, in.AcademicYearID)
			if err != nil {
				return nil, err
			}
			rows = append(rows, part...)
		}
	}
	out := make([]*ReportCard, 0, len(rows))
	for _, rc := range rows {
		if !sc.CanAccessSchool(rc.SchoolID) {
			continue
		}
		out = append(out, rc)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].CreatedAt.Equal(out[j].CreatedAt) {
			return out[i].ID < out[j].ID
		}
		return out[i].CreatedAt.After(out[j].CreatedAt)
	})
	return out, nil
}

func computePredicate(score, kkm float64) string {
	const eps = 1e-9
	if score+eps < kkm {
		return "D"
	}
	span := (100 - kkm) / 3
	if score+eps >= kkm+span*2 {
		return "A"
	}
	if score+eps >= kkm+span {
		return "B"
	}
	return "C"
}

func buildPayload(studentID, studentName, yearLabel string, rows []GradeRow, weights integration.Weights, kkm float64, generatedAt string) (float64, []SubjectReport) {
	type bucket struct {
		name  string
		byCat map[string][]float64
		order []string
	}
	buckets := map[string]*bucket{}
	order := make([]string, 0)
	for _, row := range rows {
		sid := row.SubjectID
		if sid == "" {
			sid = "general"
		}
		b, ok := buckets[sid]
		if !ok {
			b = &bucket{name: row.SubjectName, byCat: map[string][]float64{}}
			buckets[sid] = b
			order = append(order, sid)
		}
		if _, seen := b.byCat[row.Category]; !seen {
			b.order = append(b.order, row.Category)
		}
		b.byCat[row.Category] = append(b.byCat[row.Category], row.Score)
	}
	subjects := make([]SubjectReport, 0, len(order))
	totals := make([]float64, 0, len(order))
	for _, sid := range order {
		b := buckets[sid]
		weightedSum := 0.0
		weightUsed := 0.0
		for _, cat := range b.order {
			scores := b.byCat[cat]
			if len(scores) == 0 {
				continue
			}
			avg := 0.0
			for _, s := range scores {
				avg += s
			}
			avg /= float64(len(scores))
			w := 1.0
			switch cat {
			case "daily":
				w = weights.Daily
			case "midterm":
				w = weights.Midterm
			case "final":
				w = weights.Final
			}
			weightedSum += avg * w
			weightUsed += w
		}
		finalScore := 0.0
		if weightUsed > 0 {
			finalScore = round2(weightedSum / weightUsed)
		}
		passed := finalScore+1e-9 >= kkm
		subjects = append(subjects, SubjectReport{
			SubjectID:    sid,
			SubjectName:  b.name,
			FinalScore:   finalScore,
			PassingGrade: kkm,
			Passed:       passed,
			Predicate:    computePredicate(finalScore, kkm),
		})
		totals = append(totals, finalScore)
	}
	overall := 0.0
	if len(totals) > 0 {
		sum := 0.0
		for _, v := range totals {
			sum += v
		}
		overall = round2(sum / float64(len(totals)))
	}
	return overall, subjects
}

// GenerateReportCard builds and stores a report-card snapshot.
func (uc *Usecase) GenerateReportCard(ctx context.Context, in GenerateReportCardInput) (*ReportCard, error) {
	sc, orgID, err := caller(ctx, rbac.GradeWrite)
	if err != nil {
		return nil, err
	}
	if !validate.IsUUID(in.SchoolID) || !validate.IsUUID(in.StudentID) || !validate.IsUUID(in.AcademicYearID) {
		return nil, apperr.BadRequest("school_id, student_id, atau academic_year_id tidak valid")
	}
	if !sc.CanAccessSchool(in.SchoolID) {
		return nil, apperr.NotFound("sekolah tidak ditemukan/out-of-scope")
	}
	year, err := uc.repo.GetYear(ctx, orgID, in.AcademicYearID)
	if err != nil {
		if errors.Is(err, repoerr.ErrNotFound) {
			return nil, apperr.NotFound("tahun ajaran tidak ditemukan")
		}
		return nil, err
	}
	if year.SchoolID != in.SchoolID {
		return nil, apperr.NotFound("tahun ajaran tidak ditemukan di sekolah ini")
	}
	kkm := uc.cfg.DefaultPassingGrade
	if uc.thresholds != nil {
		kkm = uc.thresholds.DefaultPassingGrade(ctx, orgID)
	}
	if in.PassingGrade != nil {
		kkm = *in.PassingGrade
	}
	weights := integration.Weights{Daily: uc.cfg.WeightDaily, Midterm: uc.cfg.WeightMidterm, Final: uc.cfg.WeightFinal}
	completenessMin := uc.cfg.CompletenessMin
	if uc.thresholds != nil {
		weights = uc.thresholds.Weights(ctx, orgID)
		completenessMin = uc.thresholds.CompletenessMin(ctx, orgID)
	}
	now := uc.now().UTC()
	rows, err := uc.repo.StudentGradeRows(ctx, orgID, in.StudentID)
	if err != nil {
		return nil, err
	}
	name := uc.studentName(ctx, in.StudentID)
	overall, subjects := buildPayload(in.StudentID, name, year.Name, rows, weights, kkm, now.Format(time.RFC3339))
	subjectsTotal, err := uc.repo.SubjectCountForStudent(ctx, orgID, in.StudentID, in.AcademicYearID)
	if err != nil {
		return nil, err
	}
	coverage := 1.0
	if subjectsTotal > 0 {
		coverage = float64(len(subjects)) / float64(subjectsTotal)
	}
	blocked := coverage < completenessMin || len(rows) == 0
	status := "draft"
	if blocked {
		status = "blocked"
	}
	var rank *int
	var classSize *int
	classIDs, err := uc.repo.StudentClassIDs(ctx, orgID, in.StudentID, in.AcademicYearID)
	if err == nil && len(classIDs) > 0 {
		peers, err := uc.repo.PeerAverages(ctx, orgID, classIDs[0])
		if err == nil && len(peers) > 0 {
			sort.SliceStable(peers, func(i, j int) bool {
				if peers[i].Average == peers[j].Average {
					return peers[i].StudentID < peers[j].StudentID
				}
				return peers[i].Average > peers[j].Average
			})
			n := len(peers)
			classSize = &n
			for _, p := range peers {
				if p.StudentID == in.StudentID {
					r := 1
					for _, other := range peers {
						if other.Average > p.Average {
							r++
						}
					}
					rank = &r
					break
				}
			}
		}
	}
	payload := ReportPayload{
		SchemaVersion:  1,
		GeneratedAt:    now.Format(time.RFC3339),
		StudentID:      in.StudentID,
		StudentName:    name,
		AcademicYear:   year.Name,
		OverallAverage: overall,
		Subjects:       subjects,
		Coverage:       coverage,
		Blocked:        blocked,
		Rank:           rank,
		ClassSize:      classSize,
	}
	encoded, err := json.Marshal(payload)
	if err != nil {
		return nil, apperr.Internal("")
	}
	var finalAvg *float64
	if !blocked {
		v := overall
		finalAvg = &v
	}
	rc := &ReportCard{
		ID:             uuid.NewString(),
		OrgID:          orgID,
		SchoolID:       in.SchoolID,
		StudentID:      in.StudentID,
		AcademicYearID: in.AcademicYearID,
		Status:         status,
		FinalAverage:   finalAvg,
		PayloadJSON:    string(encoded),
		CreatedAt:      now,
		UpdatedAt:      now,
	}
	if err := uc.repo.CreateReportCard(ctx, rc); err != nil {
		return nil, mapRepoErr(err)
	}
	return rc, nil
}

// PublishReportCard publishes a draft report card immutably.
func (uc *Usecase) PublishReportCard(ctx context.Context, id string) (*ReportCard, error) {
	sc, orgID, err := caller(ctx, rbac.ReportCardPublish)
	if err != nil {
		return nil, err
	}
	if !validate.IsUUID(id) {
		return nil, apperr.BadRequest("report_card_id tidak valid")
	}
	rc, err := uc.repo.GetReportCard(ctx, orgID, id)
	if err != nil {
		if errors.Is(err, repoerr.ErrNotFound) {
			return nil, apperr.NotFound("report not found")
		}
		return nil, err
	}
	if !sc.CanAccessSchool(rc.SchoolID) {
		return nil, apperr.NotFound("report not found")
	}
	if rc.Status == "blocked" {
		return nil, apperr.PreconditionFailed("report blocked: grade completeness below minimum — complete grades first")
	}
	if rc.Status == "published" {
		return nil, apperr.Conflict("already published (immutable) — reopen first")
	}
	now := uc.now().UTC()
	updated, err := uc.repo.PublishReportCard(ctx, orgID, id, sc.UserID, now.Format(time.RFC3339), now.Format(time.RFC3339))
	if err != nil {
		return nil, mapRepoErr(err)
	}
	return updated, nil
}

// GenerateReportCardPDF renders the stored report card payload into a PDF URL.
func (uc *Usecase) GenerateReportCardPDF(ctx context.Context, id string) (string, error) {
	sc, orgID, err := caller(ctx, rbac.GradeRead)
	if err != nil {
		return "", err
	}
	if !validate.IsUUID(id) {
		return "", apperr.BadRequest("report_card_id tidak valid")
	}
	rc, err := uc.repo.GetReportCard(ctx, orgID, id)
	if err != nil {
		if errors.Is(err, repoerr.ErrNotFound) {
			return "", apperr.NotFound("report not found")
		}
		return "", err
	}
	if !sc.CanAccessSchool(rc.SchoolID) {
		return "", apperr.NotFound("report not found")
	}
	var payload map[string]any
	if strings.TrimSpace(rc.PayloadJSON) != "" {
		_ = json.Unmarshal([]byte(rc.PayloadJSON), &payload)
	}
	if payload == nil {
		payload = map[string]any{}
	}
	yearLabel := ""
	if year, err := uc.repo.GetYear(ctx, orgID, rc.AcademicYearID); err == nil && year != nil {
		yearLabel = year.Name
	}
	schoolName := uc.settings.DefaultSchoolName
	if schoolName == "" {
		schoolName = "Sekolah"
	}
	pdf := integration.RenderReportPDF(schoolName, uc.studentName(ctx, rc.StudentID), yearLabel, payload)
	key := "reports/" + rc.ID + ".pdf"
	if uc.storage != nil {
		if err := uc.storage.Put(ctx, key, pdf, "application/pdf"); err != nil {
			return "", apperr.Internal("")
		}
	}
	base := strings.TrimRight(strings.TrimSpace(uc.settings.PublicBaseURL), "/")
	if base == "" {
		base = "http://localhost:8105"
	}
	return base + "/media/object/" + key, nil
}

type analyticsStudent struct {
	ID       string `json:"id"`
	FullName string `json:"fullName"`
	NIS      string `json:"nis"`
}

type analyticsGrade struct {
	Label string  `json:"label"`
	Value float64 `json:"value"`
}

// StudentAnalytics returns dashboard chart JSON for a student.
func (uc *Usecase) StudentAnalytics(ctx context.Context, studentID string) (string, error) {
	sc, orgID, err := caller(ctx, "")
	if err != nil {
		return "", err
	}
	var target *integration.Student
	if strings.TrimSpace(studentID) != "" {
		if !validate.IsUUID(studentID) {
			return "", apperr.BadRequest("student_id tidak valid")
		}
		if uc.platform != nil {
			st, err := uc.platform.GetStudent(ctx, studentID)
			if err != nil {
				if errors.Is(err, integration.ErrUnavailable) {
					target = &integration.Student{ID: studentID}
				} else if errors.Is(err, integration.ErrNotFound) {
					return "", apperr.NotFound("siswa tidak ditemukan")
				} else {
					return "", apperr.Internal("")
				}
			} else {
				target = st
			}
		} else {
			target = &integration.Student{ID: studentID}
		}
		allowed := isAdminRole(sc) || hasRole(sc, "principal")
		if !allowed && hasRole(sc, "student") && uc.studentOwnedByUser(ctx, studentID, sc.UserID) {
			allowed = true
		}
		if !allowed && uc.guardianHasChild(ctx, studentID, sc.UserID) {
			allowed = true
		}
		if !allowed {
			return "", apperr.PermissionDenied("tidak boleh melihat data siswa ini")
		}
	} else {
		if uc.platform == nil {
			return marshalAnalytics(nil, nil), nil
		}
		st, err := uc.platform.GetStudentByUser(ctx, sc.UserID)
		if err != nil || st == nil {
			return marshalAnalytics(nil, nil), nil
		}
		target = st
	}
	if target == nil || target.ID == "" {
		return marshalAnalytics(nil, nil), nil
	}
	name := "Siswa"
	if target.UserID != "" && uc.platform != nil {
		if user, err := uc.platform.GetUser(ctx, target.UserID); err == nil && user != nil && strings.TrimSpace(user.FullName) != "" {
			name = user.FullName
		}
	}
	averages, err := uc.repo.StudentGradeAverages(ctx, orgID, target.ID)
	if err != nil {
		return "", err
	}
	grades := make([]analyticsGrade, 0, len(averages))
	for _, row := range averages {
		grades = append(grades, analyticsGrade{Label: row.Label, Value: round1(row.Value)})
	}
	attendance := map[string]int{"hadir": 0, "terlambat": 0, "sakit": 0, "izin": 0, "alpa": 0}
	bills := map[string]int{"paid": 0, "unpaid": 0, "outstanding": 0}
	doc := map[string]any{
		"student":    analyticsStudent{ID: target.ID, FullName: name, NIS: target.NIS},
		"attendance": attendance,
		"grades":     grades,
		"bills":      bills,
	}
	raw, err := json.Marshal(doc)
	if err != nil {
		return "", apperr.Internal("")
	}
	return string(raw), nil
}

func marshalAnalytics(student *analyticsStudent, grades []analyticsGrade) string {
	if grades == nil {
		grades = []analyticsGrade{}
	}
	var studentValue any
	if student != nil {
		studentValue = student
	}
	doc := map[string]any{
		"student":    studentValue,
		"attendance": map[string]int{},
		"grades":     grades,
		"bills":      map[string]int{},
	}
	raw, _ := json.Marshal(doc)
	return string(raw)
}

type exportClass struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// ExportSchoolData returns the school dataset as JSON.
func (uc *Usecase) ExportSchoolData(ctx context.Context, schoolID string) (string, error) {
	sc, orgID, err := caller(ctx, rbac.SchoolRead)
	if err != nil {
		return "", err
	}
	if !validate.IsUUID(schoolID) {
		return "", apperr.BadRequest("school_id tidak valid")
	}
	if !sc.CanAccessSchool(schoolID) {
		return "", apperr.PermissionDenied("sekolah di luar scope")
	}
	classes, err := uc.repo.ExportClasses(ctx, orgID, schoolID)
	if err != nil {
		return "", err
	}
	outClasses := make([]exportClass, 0, len(classes))
	for _, c := range classes {
		outClasses = append(outClasses, exportClass{ID: c.ID, Name: c.Name})
	}
	doc := struct {
		ExportedAt string        `json:"exported_at"`
		SchoolID   string        `json:"school_id"`
		Students   []any         `json:"students"`
		Classes    []exportClass `json:"classes"`
	}{
		ExportedAt: uc.now().UTC().Format(time.RFC3339),
		SchoolID:   schoolID,
		Students:   []any{},
		Classes:    outClasses,
	}
	raw, err := json.Marshal(doc)
	if err != nil {
		return "", apperr.Internal("")
	}
	return string(raw), nil
}
