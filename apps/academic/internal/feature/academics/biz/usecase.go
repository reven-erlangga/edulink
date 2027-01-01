package biz

import (
	"context"
	"errors"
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

// Settings carries the configured fallbacks used when no school master data is
// owned by this service.
type Settings struct {
	DefaultSchoolID   string
	DefaultSchoolName string
	Timezone          string
}

// Usecase implements academics orchestration and validation.
type Usecase struct {
	repo       Repository
	cfg        conf.AcademicConfig
	settings   Settings
	platform   integration.PlatformClient
	thresholds integration.Thresholds
	now        func() time.Time
}

// NewUsecase builds the academics usecase.
func NewUsecase(repo Repository, cfg conf.AcademicConfig, settings Settings, platform integration.PlatformClient, thresholds integration.Thresholds) *Usecase {
	if platform == nil {
		platform = nil
	}
	return &Usecase{
		repo:       repo,
		cfg:        cfg,
		settings:   settings,
		platform:   platform,
		thresholds: thresholds,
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

func (uc *Usecase) periodRules() PeriodRules {
	return PeriodRules{
		MinDays: uc.cfg.PeriodMinDays,
		MaxDays: uc.cfg.PeriodMaxDays,
		AutoMin: uc.cfg.AutoYearsMin,
		AutoMax: uc.cfg.AutoYearsMax,
	}
}

func (uc *Usecase) location() *time.Location {
	name := strings.TrimSpace(uc.settings.Timezone)
	if name != "" {
		if loc, err := time.LoadLocation(name); err == nil {
			return loc
		}
	}
	return time.UTC
}

// caller extracts the scope and checks permission, returning org id.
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

func (uc *Usecase) resolveSchool(sc scope.Scope, requested string) (string, error) {
	return sc.ResolveSchool(requested, uc.settings.DefaultSchoolID)
}

func (uc *Usecase) requireTeacher(ctx context.Context, teacherID string) error {
	if strings.TrimSpace(teacherID) == "" {
		return nil
	}
	if !validate.IsUUID(teacherID) {
		return apperr.BadRequest("teacher_id tidak valid")
	}
	if uc.platform == nil {
		return nil
	}
	user, err := uc.platform.GetUser(ctx, teacherID)
	if err != nil {
		if errors.Is(err, integration.ErrUnavailable) {
			return nil
		}
		if errors.Is(err, integration.ErrNotFound) {
			return apperr.PermissionDenied("teacher tidak memegang role teacher di sekolah itu")
		}
		return apperr.PermissionDenied("teacher tidak memegang role teacher di sekolah itu")
	}
	for _, role := range user.Roles {
		if strings.EqualFold(strings.TrimSpace(role), "teacher") {
			return nil
		}
	}
	return apperr.PermissionDenied("teacher tidak memegang role teacher di sekolah itu")
}

// GetAcademicContext resolves the effective school/year/semester context.
func (uc *Usecase) GetAcademicContext(ctx context.Context, schoolID, yearID, semesterID string) (*AcademicContext, error) {
	sc, orgID, err := caller(ctx, "")
	if err != nil {
		return nil, err
	}
	var school string
	if strings.TrimSpace(schoolID) != "" {
		if !validate.IsUUID(schoolID) {
			return nil, apperr.BadRequest("school_id tidak valid")
		}
		if !sc.CanAccessSchool(schoolID) {
			return nil, apperr.NotFound("sekolah tidak ditemukan/out-of-scope")
		}
		school = schoolID
	} else if sc.Wildcard {
		school = uc.settings.DefaultSchoolID
		if school == "" {
			return nil, apperr.NotFound("sekolah tidak ditemukan/out-of-scope")
		}
	} else if len(sc.Schools) > 0 {
		school = sc.Schools[0]
	} else {
		return nil, apperr.NotFound("sekolah tidak ditemukan/out-of-scope")
	}
	schoolName := uc.settings.DefaultSchoolName
	if schoolName == "" {
		schoolName = "Sekolah"
	}

	var year *AcademicYear
	if strings.TrimSpace(yearID) != "" {
		if !validate.IsUUID(yearID) {
			return nil, apperr.BadRequest("academic_year_id tidak valid")
		}
		y, err := uc.repo.GetYear(ctx, orgID, yearID)
		if err != nil {
			if errors.Is(err, repoerr.ErrNotFound) {
				return nil, apperr.NotFound("tahun ajaran tidak ditemukan/out-of-scope")
			}
			return nil, err
		}
		if y.SchoolID != school {
			return nil, apperr.NotFound("tahun ajaran tidak ditemukan/out-of-scope")
		}
		year = y
	} else {
		years, err := uc.repo.ListYears(ctx, orgID, school)
		if err != nil {
			return nil, err
		}
		if len(years) > 0 {
			sort.SliceStable(years, func(i, j int) bool {
				if years[i].IsActive != years[j].IsActive {
					return years[i].IsActive
				}
				if years[i].StartDate != years[j].StartDate {
					return years[i].StartDate > years[j].StartDate
				}
				return years[i].Name > years[j].Name
			})
			year = years[0]
		}
	}

	loc := uc.location()
	localNow := uc.now().In(loc)
	today := localNow.Format("2006-01-02")

	var semester *Semester
	if year != nil {
		if strings.TrimSpace(semesterID) != "" {
			if !validate.IsUUID(semesterID) {
				return nil, apperr.BadRequest("semester_id tidak valid")
			}
			sem, err := uc.repo.GetSemester(ctx, orgID, semesterID)
			if err != nil {
				if errors.Is(err, repoerr.ErrNotFound) {
					return nil, apperr.NotFound("semester tidak ditemukan/out-of-scope")
				}
				return nil, err
			}
			if sem.AcademicYearID != year.ID {
				return nil, apperr.NotFound("semester tidak ditemukan/out-of-scope")
			}
			semester = sem
		} else {
			sems, err := uc.repo.ListSemesters(ctx, orgID, year.ID)
			if err != nil {
				return nil, err
			}
			if len(sems) > 0 {
				sort.SliceStable(sems, func(i, j int) bool {
					fi := inRange(today, sems[i].StartDate, sems[i].EndDate)
					fj := inRange(today, sems[j].StartDate, sems[j].EndDate)
					if fi != fj {
						return fi
					}
					if sems[i].IsActive != sems[j].IsActive {
						return sems[i].IsActive
					}
					si, sj := sems[i].StartDate, sems[j].StartDate
					if si == "" {
						si = "9999-12-31"
					}
					if sj == "" {
						sj = "9999-12-31"
					}
					if si != sj {
						return si < sj
					}
					return sems[i].Name < sems[j].Name
				})
				semester = sems[0]
			}
		}
	} else if strings.TrimSpace(semesterID) != "" {
		return nil, apperr.BadRequest("semester_id butuh academic_year_id yang valid")
	}

	out := &AcademicContext{
		SchoolID:   school,
		SchoolName: schoolName,
		Timezone:   loc.String(),
		Today:      today,
		LocalTime:  localNow.Format(time.RFC3339),
		NowMinutes: localNow.Hour()*60 + localNow.Minute(),
		Weekday:    (int(localNow.Weekday()) + 6) % 7,
	}
	if year != nil {
		out.AcademicYearID = year.ID
		out.AcademicYearName = year.Name
		out.AcademicYearStart = year.StartDate
		out.AcademicYearEnd = year.EndDate
		out.AcademicYearIsActive = year.IsActive
	}
	if semester != nil {
		out.SemesterID = semester.ID
		out.SemesterName = semester.Name
		out.SemesterStart = semester.StartDate
		out.SemesterEnd = semester.EndDate
		out.SemesterIsActive = semester.IsActive
	}
	return out, nil
}

func inRange(day, start, end string) bool {
	return start != "" && end != "" && day >= start && day <= end
}

// ListCurricula returns the curriculum catalogue, seeding it when empty.
func (uc *Usecase) ListCurricula(ctx context.Context) ([]*Curriculum, error) {
	_, _, err := caller(ctx, rbac.ClassRead)
	if err != nil {
		return nil, err
	}
	if err := uc.repo.SeedCurricula(ctx, CurriculumSeed); err != nil {
		return nil, err
	}
	return uc.repo.ListCurricula(ctx)
}

// ListYears lists academic years visible to the caller.
func (uc *Usecase) ListYears(ctx context.Context, in ListYearsInput) ([]*AcademicYear, error) {
	sc, orgID, err := caller(ctx, rbac.ClassRead)
	if err != nil {
		return nil, err
	}
	requested := strings.TrimSpace(in.SchoolID)
	if requested != "" && !sc.CanAccessSchool(requested) {
		return []*AcademicYear{}, nil
	}
	rows, err := uc.repo.ListYears(ctx, orgID, requested)
	if err != nil {
		return nil, err
	}
	out := make([]*AcademicYear, 0, len(rows))
	for _, y := range rows {
		if !sc.CanAccessSchool(y.SchoolID) {
			continue
		}
		out = append(out, y)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

// CreateYear creates a simple academic year.
func (uc *Usecase) CreateYear(ctx context.Context, in CreateYearInput) (*AcademicYear, error) {
	sc, orgID, err := caller(ctx, rbac.ClassManage)
	if err != nil {
		return nil, err
	}
	school, err := uc.resolveSchool(sc, in.SchoolID)
	if err != nil {
		return nil, err
	}
	name, ok := validate.RequiredText(in.Name, 100)
	if !ok {
		return nil, apperr.BadRequest("nama tahun ajaran wajib diisi")
	}
	exists, err := uc.repo.YearNameExists(ctx, orgID, school, name)
	if err != nil {
		return nil, err
	}
	if exists {
		return nil, apperr.Conflict("tahun ajaran '" + name + "' sudah ada di sekolah ini")
	}
	now := uc.now().UTC()
	year := &AcademicYear{
		ID:        uuid.NewString(),
		OrgID:     orgID,
		SchoolID:  school,
		Name:      name,
		IsActive:  in.IsActive,
		CreatedAt: now,
		UpdatedAt: now,
	}
	if in.IsActive {
		if err := uc.repo.DeactivateYears(ctx, orgID, school); err != nil {
			return nil, err
		}
	}
	if err := uc.repo.CreateYear(ctx, year); err != nil {
		return nil, mapRepoErr(err)
	}
	return year, nil
}

func parseDateStrict(value, field string) (time.Time, error) {
	t, err := time.Parse("2006-01-02", strings.TrimSpace(value))
	if err != nil {
		return time.Time{}, apperr.BadRequest(field + " harus format YYYY-MM-DD")
	}
	return t, nil
}

// CreatePeriod creates an academic year period with semesters and shifted years.
func (uc *Usecase) CreatePeriod(ctx context.Context, in CreatePeriodInput) ([]*AcademicYear, error) {
	sc, orgID, err := caller(ctx, rbac.ClassManage)
	if err != nil {
		return nil, err
	}
	start, err := parseDateStrict(in.StartDate, "start_date")
	if err != nil {
		return nil, err
	}
	end, err := parseDateStrict(in.EndDate, "end_date")
	if err != nil {
		return nil, err
	}
	count := int(in.AutoYears)
	if count == 0 {
		count = 1
	}
	periods, err := ShiftedPeriods(start, end, count, uc.periodRules())
	if err != nil {
		return nil, apperr.BadRequest(err.Error())
	}
	if err := uc.repo.SeedCurricula(ctx, CurriculumSeed); err != nil {
		return nil, err
	}
	code := strings.TrimSpace(in.CurriculumCode)
	active, err := uc.repo.CurriculumActive(ctx, code)
	if err != nil {
		return nil, err
	}
	if !active {
		return nil, apperr.BadRequest("kurikulum '" + code + "' tidak ditemukan/nonaktif")
	}
	school, err := uc.resolveSchool(sc, in.SchoolID)
	if err != nil {
		return nil, err
	}
	now := uc.now().UTC()
	years := make([]*AcademicYear, 0, len(periods))
	semesters := make([]*Semester, 0, len(periods)*2)
	for i, p := range periods {
		name := p.Name
		exists, err := uc.repo.YearNameExists(ctx, orgID, school, name)
		if err != nil {
			return nil, err
		}
		if exists {
			return nil, apperr.Conflict("tahun ajaran '" + name + "' sudah ada di sekolah ini")
		}
		clash, err := uc.repo.OverlappingYear(ctx, orgID, school, p.Start.Format("2006-01-02"), p.End.Format("2006-01-02"), "")
		if err != nil {
			return nil, err
		}
		if clash != nil {
			return nil, apperr.Conflict("periode " + name + " tumpang-tindih dengan '" + clash.Name + "'")
		}
		yearActive := in.MakeActive && i == 0
		year := &AcademicYear{
			ID:             uuid.NewString(),
			OrgID:          orgID,
			SchoolID:       school,
			Name:           name,
			IsActive:       yearActive,
			StartDate:      p.Start.Format("2006-01-02"),
			EndDate:        p.End.Format("2006-01-02"),
			CurriculumCode: code,
			CreatedAt:      now,
			UpdatedAt:      now,
		}
		years = append(years, year)
		for j, b := range SemesterBounds(p.Start, p.End) {
			semesters = append(semesters, &Semester{
				ID:             uuid.NewString(),
				OrgID:          orgID,
				AcademicYearID: year.ID,
				Name:           b.Name,
				IsActive:       yearActive && j == 0,
				StartDate:      b.Start.Format("2006-01-02"),
				EndDate:        b.End.Format("2006-01-02"),
				CreatedAt:      now,
				UpdatedAt:      now,
			})
		}
	}
	if err := uc.repo.CreatePeriod(ctx, orgID, school, years, semesters, in.MakeActive); err != nil {
		return nil, mapRepoErr(err)
	}
	return years, nil
}

// UpdatePeriod updates a year's dates/curriculum with impact protection.
func (uc *Usecase) UpdatePeriod(ctx context.Context, in UpdatePeriodInput) (*AcademicYear, error) {
	sc, orgID, err := caller(ctx, rbac.ClassManage)
	if err != nil {
		return nil, err
	}
	if !validate.IsUUID(in.ID) {
		return nil, apperr.BadRequest("academic_year_id tidak valid")
	}
	start, err := parseDateStrict(in.StartDate, "start_date")
	if err != nil {
		return nil, err
	}
	end, err := parseDateStrict(in.EndDate, "end_date")
	if err != nil {
		return nil, err
	}
	if _, err := ShiftedPeriods(start, end, 1, uc.periodRules()); err != nil {
		return nil, apperr.BadRequest(err.Error())
	}
	year, err := uc.repo.GetYear(ctx, orgID, in.ID)
	if err != nil {
		if errors.Is(err, repoerr.ErrNotFound) {
			return nil, apperr.NotFound("tahun ajaran tidak ditemukan/out-of-scope")
		}
		return nil, err
	}
	if !sc.CanAccessSchool(year.SchoolID) {
		return nil, apperr.NotFound("tahun ajaran tidak ditemukan/out-of-scope")
	}
	var newCode *string
	if in.CurriculumCode != nil && strings.TrimSpace(*in.CurriculumCode) != "" {
		code := strings.TrimSpace(*in.CurriculumCode)
		active, err := uc.repo.CurriculumActive(ctx, code)
		if err != nil {
			return nil, err
		}
		if !active {
			return nil, apperr.BadRequest("kurikulum '" + code + "' tidak ditemukan/nonaktif")
		}
		newCode = &code
	}
	startStr, endStr := start.Format("2006-01-02"), end.Format("2006-01-02")
	clash, err := uc.repo.OverlappingYear(ctx, orgID, year.SchoolID, startStr, endStr, year.ID)
	if err != nil {
		return nil, err
	}
	if clash != nil {
		return nil, apperr.Conflict("periode baru tumpang-tindih dengan '" + clash.Name + "'")
	}
	_, classCount, err := uc.repo.PeriodImpact(ctx, orgID, year.ID)
	if err != nil {
		return nil, err
	}
	today := uc.now().In(uc.location()).Format("2006-01-02")
	inPeriod := inRange(today, year.StartDate, year.EndDate)
	disruptive := year.IsActive || classCount > 0 || inPeriod
	if disruptive && !in.Force {
		msg := "ganti periode berisiko: tahun '" + year.Name + "' "
		if year.IsActive {
			msg += "aktif, "
		}
		msg += "berisi 0 enrollment & " + itoa(classCount) + " kelas"
		if inPeriod {
			msg += ", dan hari ini di dalam periodenya"
		}
		msg += " — centang konfirmasi paksa bila memang disengaja"
		return nil, apperr.PreconditionFailed(msg)
	}
	year.StartDate = startStr
	year.EndDate = endStr
	if newCode != nil {
		year.CurriculumCode = *newCode
	}
	year.UpdatedAt = uc.now().UTC()
	bounds := SemesterBounds(start, end)
	semesters := make([]*Semester, 0, len(bounds))
	for _, b := range bounds {
		semesters = append(semesters, &Semester{
			OrgID:          orgID,
			AcademicYearID: year.ID,
			Name:           b.Name,
			StartDate:      b.Start.Format("2006-01-02"),
			EndDate:        b.End.Format("2006-01-02"),
			UpdatedAt:      uc.now().UTC(),
		})
	}
	if err := uc.repo.UpdateYearPeriod(ctx, year, semesters); err != nil {
		return nil, mapRepoErr(err)
	}
	return year, nil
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

// SetActiveYear activates one year per school, deactivating others.
func (uc *Usecase) SetActiveYear(ctx context.Context, id string, force bool) (bool, error) {
	sc, orgID, err := caller(ctx, rbac.ClassManage)
	if err != nil {
		return false, err
	}
	if !validate.IsUUID(id) {
		return false, apperr.BadRequest("academic_year_id tidak valid")
	}
	year, err := uc.repo.GetYear(ctx, orgID, id)
	if err != nil {
		if errors.Is(err, repoerr.ErrNotFound) {
			return false, apperr.NotFound("tahun ajaran tidak ditemukan")
		}
		return false, err
	}
	if !sc.CanAccessSchool(year.SchoolID) {
		return false, apperr.PermissionDenied("di luar scope")
	}
	current, err := uc.repo.ActiveYearForSchool(ctx, orgID, year.SchoolID)
	if err != nil && !errors.Is(err, repoerr.ErrNotFound) {
		return false, err
	}
	if current != nil && current.ID != year.ID && !force {
		enr, _, err := uc.repo.PeriodImpact(ctx, orgID, current.ID)
		if err != nil {
			return false, err
		}
		if enr > 0 {
			return false, apperr.PreconditionFailed("tahun aktif '" + current.Name + "' masih berisi " + itoa(enr) + " enrollment aktif — aktifkan tahun baru hanya bila transisi memang disengaja (centang konfirmasi paksa)")
		}
	}
	if err := uc.repo.DeactivateYears(ctx, orgID, year.SchoolID); err != nil {
		return false, err
	}
	if err := uc.repo.ActivateYear(ctx, orgID, year.SchoolID, year.ID); err != nil {
		return false, mapRepoErr(err)
	}
	return true, nil
}

// ListSemesters lists semesters of an academic year.
func (uc *Usecase) ListSemesters(ctx context.Context, yearID string) ([]*Semester, error) {
	sc, orgID, err := caller(ctx, rbac.ClassRead)
	if err != nil {
		return nil, err
	}
	if !validate.IsUUID(yearID) {
		return nil, apperr.BadRequest("academic_year_id tidak valid")
	}
	year, err := uc.repo.GetYear(ctx, orgID, yearID)
	if err != nil {
		if errors.Is(err, repoerr.ErrNotFound) {
			return nil, apperr.NotFound("tahun ajaran tidak ditemukan")
		}
		return nil, err
	}
	if !sc.CanAccessSchool(year.SchoolID) {
		return nil, apperr.NotFound("tahun ajaran tidak ditemukan/out-of-scope")
	}
	rows, err := uc.repo.ListSemesters(ctx, orgID, yearID)
	if err != nil {
		return nil, err
	}
	sort.SliceStable(rows, func(i, j int) bool {
		si, sj := rows[i].StartDate, rows[j].StartDate
		if si == "" && sj != "" {
			return false
		}
		if si != "" && sj == "" {
			return true
		}
		if si != sj {
			return si < sj
		}
		return rows[i].Name < rows[j].Name
	})
	return rows, nil
}

// CreateSemester creates a semester in an academic year.
func (uc *Usecase) CreateSemester(ctx context.Context, in CreateSemesterInput) (*Semester, error) {
	sc, orgID, err := caller(ctx, rbac.ClassManage)
	if err != nil {
		return nil, err
	}
	if !validate.IsUUID(in.AcademicYearID) {
		return nil, apperr.BadRequest("academic_year_id tidak valid")
	}
	name, ok := validate.RequiredText(in.Name, 100)
	if !ok {
		return nil, apperr.BadRequest("nama semester wajib diisi")
	}
	year, err := uc.repo.GetYear(ctx, orgID, in.AcademicYearID)
	if err != nil {
		if errors.Is(err, repoerr.ErrNotFound) {
			return nil, apperr.NotFound("tahun ajaran tidak ditemukan")
		}
		return nil, err
	}
	if !sc.CanAccessSchool(year.SchoolID) {
		return nil, apperr.PermissionDenied("di luar scope")
	}
	dup, err := uc.repo.SemesterDuplicate(ctx, orgID, year.ID, strings.ToLower(name))
	if err != nil {
		return nil, err
	}
	if dup {
		return nil, apperr.Conflict("semester '" + name + "' sudah ada di tahun ajaran ini")
	}
	now := uc.now().UTC()
	sem := &Semester{
		ID:             uuid.NewString(),
		OrgID:          orgID,
		AcademicYearID: year.ID,
		Name:           name,
		IsActive:       in.IsActive,
		CreatedAt:      now,
		UpdatedAt:      now,
	}
	if in.IsActive {
		if err := uc.repo.DeactivateSemesters(ctx, orgID, year.ID); err != nil {
			return nil, err
		}
	}
	if err := uc.repo.CreateSemester(ctx, sem, in.IsActive); err != nil {
		return nil, mapRepoErr(err)
	}
	return sem, nil
}

// ListSubjects lists organization subjects.
func (uc *Usecase) ListSubjects(ctx context.Context) ([]*Subject, error) {
	_, orgID, err := caller(ctx, rbac.SubjectRead)
	if err != nil {
		return nil, err
	}
	rows, err := uc.repo.ListSubjects(ctx, orgID)
	if err != nil {
		return nil, err
	}
	sort.SliceStable(rows, func(i, j int) bool { return rows[i].Name < rows[j].Name })
	return rows, nil
}

// CreateSubject creates a subject.
func (uc *Usecase) CreateSubject(ctx context.Context, in CreateSubjectInput) (*Subject, error) {
	_, orgID, err := caller(ctx, rbac.SubjectManage)
	if err != nil {
		return nil, err
	}
	code, ok := validate.RequiredText(in.Code, 50)
	if !ok {
		return nil, apperr.BadRequest("kode mapel wajib diisi")
	}
	name, ok := validate.RequiredText(in.Name, 200)
	if !ok {
		return nil, apperr.BadRequest("nama mapel wajib diisi")
	}
	now := uc.now().UTC()
	subj := &Subject{
		ID:        uuid.NewString(),
		OrgID:     orgID,
		Code:      code,
		Name:      name,
		IsActive:  true,
		CreatedAt: now,
		UpdatedAt: now,
	}
	if err := uc.repo.CreateSubject(ctx, subj); err != nil {
		return nil, mapRepoErr(err)
	}
	return subj, nil
}

// UpdateSubject updates subject name/status.
func (uc *Usecase) UpdateSubject(ctx context.Context, in UpdateSubjectInput) (bool, error) {
	_, orgID, err := caller(ctx, rbac.SubjectManage)
	if err != nil {
		return false, err
	}
	if !validate.IsUUID(in.ID) {
		return false, apperr.BadRequest("id mapel tidak valid")
	}
	subj, err := uc.repo.GetSubject(ctx, orgID, in.ID)
	if err != nil {
		if errors.Is(err, repoerr.ErrNotFound) {
			return false, apperr.NotFound("mapel tidak ditemukan")
		}
		return false, err
	}
	if in.Name == nil && in.IsActive == nil {
		return true, nil
	}
	if in.Name != nil {
		name, ok := validate.RequiredText(*in.Name, 200)
		if !ok {
			return false, apperr.BadRequest("nama mapel kosong")
		}
		subj.Name = name
	}
	if in.IsActive != nil {
		subj.IsActive = *in.IsActive
	}
	subj.UpdatedAt = uc.now().UTC()
	if err := uc.repo.UpdateSubject(ctx, subj); err != nil {
		return false, mapRepoErr(err)
	}
	return true, nil
}

// ListClasses lists classes visible to the caller.
func (uc *Usecase) ListClasses(ctx context.Context, in ListClassesInput) ([]*Class, error) {
	sc, orgID, err := caller(ctx, rbac.ClassRead)
	if err != nil {
		return nil, err
	}
	requested := strings.TrimSpace(in.SchoolID)
	if requested != "" && !sc.CanAccessSchool(requested) {
		return []*Class{}, nil
	}
	rows, err := uc.repo.ListClasses(ctx, orgID, in.AcademicYearID, requested)
	if err != nil {
		return nil, err
	}
	out := make([]*Class, 0, len(rows))
	for _, c := range rows {
		if !sc.CanAccessSchool(c.SchoolID) {
			continue
		}
		out = append(out, c)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

// GetClass returns class detail.
func (uc *Usecase) GetClass(ctx context.Context, id string) (*ClassDetail, error) {
	sc, orgID, err := caller(ctx, rbac.ClassRead)
	if err != nil {
		return nil, err
	}
	if !validate.IsUUID(id) {
		return nil, apperr.BadRequest("class_id tidak valid")
	}
	class, err := uc.repo.GetClass(ctx, orgID, id)
	if err != nil {
		if errors.Is(err, repoerr.ErrNotFound) {
			return nil, apperr.NotFound("kelas tidak ditemukan")
		}
		return nil, err
	}
	if !sc.CanAccessSchool(class.SchoolID) {
		return nil, apperr.NotFound("kelas tidak ditemukan")
	}
	detail := &ClassDetail{Class: *class}
	if class.HomeroomTeacherID != "" && uc.platform != nil {
		if user, err := uc.platform.GetUser(ctx, class.HomeroomTeacherID); err == nil && user != nil {
			detail.HomeroomTeacherName = user.FullName
		}
	}
	return detail, nil
}

// CreateClass creates a class.
func (uc *Usecase) CreateClass(ctx context.Context, in CreateClassInput) (*Class, error) {
	sc, orgID, err := caller(ctx, rbac.ClassManage)
	if err != nil {
		return nil, err
	}
	school, err := uc.resolveSchool(sc, in.SchoolID)
	if err != nil {
		return nil, err
	}
	name, ok := validate.RequiredText(in.Name, 100)
	if !ok {
		return nil, apperr.BadRequest("nama kelas wajib diisi")
	}
	if !validate.IsUUID(in.AcademicYearID) {
		return nil, apperr.BadRequest("academic_year_id tidak valid")
	}
	year, err := uc.repo.GetYear(ctx, orgID, in.AcademicYearID)
	if err != nil {
		if errors.Is(err, repoerr.ErrNotFound) {
			return nil, apperr.BadRequest("tahun ajaran tidak ditemukan")
		}
		return nil, err
	}
	if year.SchoolID != school {
		return nil, apperr.BadRequest("tahun ajaran tidak sesuai dengan sekolah")
	}
	capacity := int(in.Capacity)
	if capacity == 0 {
		capacity = uc.cfg.ClassDefaultCapacity
	}
	if capacity < uc.cfg.ClassCapacityMin || capacity > uc.cfg.ClassCapacityMax {
		return nil, apperr.BadRequest("kapasitas " + itoa(uc.cfg.ClassCapacityMin) + "–" + itoa(uc.cfg.ClassCapacityMax))
	}
	dup, err := uc.repo.ClassNameExists(ctx, orgID, school, year.ID, name, "")
	if err != nil {
		return nil, err
	}
	if dup {
		return nil, apperr.Conflict("nama kelas sudah dipakai di tahun ajaran ini")
	}
	now := uc.now().UTC()
	class := &Class{
		ID:                uuid.NewString(),
		OrgID:             orgID,
		SchoolID:          school,
		AcademicYearID:    year.ID,
		Name:              name,
		GradeLevelID:      strings.TrimSpace(in.GradeLevelID),
		HomeroomTeacherID: strings.TrimSpace(in.HomeroomTeacherID),
		Capacity:          capacity,
		CreatedAt:         now,
		UpdatedAt:         now,
	}
	if err := uc.repo.CreateClass(ctx, class); err != nil {
		return nil, mapRepoErr(err)
	}
	return class, nil
}

// UpdateClass updates mutable class fields.
func (uc *Usecase) UpdateClass(ctx context.Context, in UpdateClassInput) (bool, error) {
	sc, orgID, err := caller(ctx, rbac.ClassManage)
	if err != nil {
		return false, err
	}
	if !validate.IsUUID(in.ID) {
		return false, apperr.BadRequest("class_id tidak valid")
	}
	if in.Name == nil && in.Capacity == nil && in.HomeroomTeacherID == nil {
		return true, nil
	}
	class, err := uc.repo.GetClass(ctx, orgID, in.ID)
	if err != nil {
		if errors.Is(err, repoerr.ErrNotFound) {
			return false, apperr.NotFound("kelas tidak ditemukan/out-of-scope")
		}
		return false, err
	}
	if !sc.CanAccessSchool(class.SchoolID) {
		return false, apperr.NotFound("kelas tidak ditemukan/out-of-scope")
	}
	if in.Name != nil {
		name, ok := validate.RequiredText(*in.Name, 100)
		if !ok {
			return false, apperr.BadRequest("nama kelas kosong")
		}
		dup, err := uc.repo.ClassNameExists(ctx, orgID, class.SchoolID, class.AcademicYearID, name, class.ID)
		if err != nil {
			return false, err
		}
		if dup {
			return false, apperr.Conflict("nama kelas sudah dipakai di tahun ajaran ini")
		}
		class.Name = name
	}
	if in.Capacity != nil {
		cap := int(*in.Capacity)
		if cap < uc.cfg.ClassCapacityMin || cap > uc.cfg.ClassCapacityMax {
			return false, apperr.BadRequest("kapasitas " + itoa(uc.cfg.ClassCapacityMin) + "–" + itoa(uc.cfg.ClassCapacityMax))
		}
		class.Capacity = cap
	}
	if in.HomeroomTeacherID != nil {
		class.HomeroomTeacherID = strings.TrimSpace(*in.HomeroomTeacherID)
	}
	class.UpdatedAt = uc.now().UTC()
	if err := uc.repo.UpdateClass(ctx, class); err != nil {
		return false, mapRepoErr(err)
	}
	return true, nil
}

// DeleteClass deletes a class and dependent rows.
func (uc *Usecase) DeleteClass(ctx context.Context, id string) (bool, error) {
	sc, orgID, err := caller(ctx, rbac.ClassManage)
	if err != nil {
		return false, err
	}
	if !validate.IsUUID(id) {
		return false, apperr.BadRequest("class_id tidak valid")
	}
	class, err := uc.repo.GetClass(ctx, orgID, id)
	if err != nil {
		if errors.Is(err, repoerr.ErrNotFound) {
			return false, apperr.NotFound("kelas tidak ditemukan")
		}
		return false, err
	}
	if !sc.CanAccessSchool(class.SchoolID) {
		return false, apperr.NotFound("kelas tidak ditemukan")
	}
	if err := uc.repo.DeleteClass(ctx, orgID, id); err != nil {
		return false, mapRepoErr(err)
	}
	return true, nil
}

// CopyClassStructure copies classes and class subjects between years.
func (uc *Usecase) CopyClassStructure(ctx context.Context, in CopyClassesInput) (int, error) {
	sc, orgID, err := caller(ctx, rbac.ClassManage)
	if err != nil {
		return 0, err
	}
	school := strings.TrimSpace(in.SchoolID)
	if school == "" || !validate.IsUUID(school) {
		return 0, apperr.BadRequest("school_id tidak valid")
	}
	if !sc.CanAccessSchool(school) {
		return 0, apperr.PermissionDenied("sekolah di luar scope")
	}
	if !validate.IsUUID(in.FromAcademicYearID) || !validate.IsUUID(in.ToAcademicYearID) {
		return 0, apperr.BadRequest("academic_year_id tidak valid")
	}
	fromYear, err := uc.repo.GetYear(ctx, orgID, in.FromAcademicYearID)
	if err != nil {
		if errors.Is(err, repoerr.ErrNotFound) {
			return 0, apperr.NotFound("tahun ajaran asal tidak ditemukan")
		}
		return 0, err
	}
	toYear, err := uc.repo.GetYear(ctx, orgID, in.ToAcademicYearID)
	if err != nil {
		if errors.Is(err, repoerr.ErrNotFound) {
			return 0, apperr.NotFound("tahun ajaran tujuan tidak ditemukan")
		}
		return 0, err
	}
	if fromYear.SchoolID != school || toYear.SchoolID != school {
		return 0, apperr.BadRequest("tahun ajaran tidak sesuai dengan sekolah")
	}
	source, err := uc.repo.ListClasses(ctx, orgID, fromYear.ID, school)
	if err != nil {
		return 0, err
	}
	target, err := uc.repo.ListClasses(ctx, orgID, toYear.ID, school)
	if err != nil {
		return 0, err
	}
	targetByName := map[string]string{}
	for _, c := range target {
		targetByName[strings.ToLower(c.Name)] = c.ID
	}
	copied := 0
	now := uc.now().UTC()
	for _, c := range source {
		key := strings.ToLower(c.Name)
		newID, exists := targetByName[key]
		if !exists {
			newID = uuid.NewString()
			clone := &Class{
				ID:                newID,
				OrgID:             orgID,
				SchoolID:          school,
				AcademicYearID:    toYear.ID,
				Name:              c.Name,
				GradeLevelID:      c.GradeLevelID,
				MajorID:           c.MajorID,
				HomeroomTeacherID: c.HomeroomTeacherID,
				Capacity:          c.Capacity,
				CreatedAt:         now,
				UpdatedAt:         now,
			}
			if err := uc.repo.CreateClass(ctx, clone); err != nil {
				return copied, mapRepoErr(err)
			}
			targetByName[key] = newID
			copied++
		}
		subs, err := uc.repo.ListClassSubjects(ctx, orgID, c.ID)
		if err != nil {
			return copied, err
		}
		for _, cs := range subs {
			existing, err := uc.repo.GetClassSubject(ctx, orgID, newID, cs.SubjectID)
			if err != nil && !errors.Is(err, repoerr.ErrNotFound) {
				return copied, err
			}
			if existing != nil {
				continue
			}
			clone := &ClassSubject{
				ID:           uuid.NewString(),
				OrgID:        orgID,
				SchoolID:     school,
				ClassID:      newID,
				SubjectID:    cs.SubjectID,
				TeacherID:    cs.TeacherID,
				WeeklyHours:  cs.WeeklyHours,
				PassingGrade: cs.PassingGrade,
				CreatedAt:    now,
				UpdatedAt:    now,
			}
			if err := uc.repo.UpsertClassSubject(ctx, clone); err != nil {
				return copied, mapRepoErr(err)
			}
		}
	}
	return copied, nil
}

// UpsertClassSubject creates or updates a class-subject link.
func (uc *Usecase) UpsertClassSubject(ctx context.Context, in UpsertClassSubjectInput) (*ClassSubject, error) {
	sc, orgID, err := caller(ctx, rbac.SubjectManage)
	if err != nil {
		return nil, err
	}
	if !validate.IsUUID(in.ClassID) || !validate.IsUUID(in.SubjectID) {
		return nil, apperr.BadRequest("class_id atau subject_id tidak valid")
	}
	class, err := uc.repo.GetClass(ctx, orgID, in.ClassID)
	if err != nil {
		if errors.Is(err, repoerr.ErrNotFound) {
			return nil, apperr.NotFound("kelas tidak ditemukan/out-of-scope")
		}
		return nil, err
	}
	if !sc.CanAccessSchool(class.SchoolID) {
		return nil, apperr.PermissionDenied("kelas di luar scope")
	}
	subj, err := uc.repo.GetSubject(ctx, orgID, in.SubjectID)
	if err != nil {
		if errors.Is(err, repoerr.ErrNotFound) {
			return nil, apperr.NotFound("subject tidak ditemukan/out-of-scope")
		}
		return nil, err
	}
	teacherID := strings.TrimSpace(in.TeacherID)
	if teacherID != "" {
		if err := uc.requireTeacher(ctx, teacherID); err != nil {
			return nil, err
		}
	}
	weekly := int(in.WeeklyHours)
	if weekly == 0 {
		weekly = uc.cfg.WeeklyHoursDefault
	}
	if weekly < uc.cfg.WeeklyHoursMin || weekly > uc.cfg.WeeklyHoursMax {
		return nil, apperr.BadRequest("JP " + itoa(uc.cfg.WeeklyHoursMin) + "–" + itoa(uc.cfg.WeeklyHoursMax))
	}
	var passing float64
	if in.PassingGrade != nil {
		passing = *in.PassingGrade
	} else if uc.thresholds != nil {
		passing = uc.thresholds.DefaultPassingGrade(ctx, orgID)
	} else {
		passing = uc.cfg.DefaultPassingGrade
	}
	if passing < uc.cfg.PassingGradeMin || passing > uc.cfg.PassingGradeMax {
		return nil, apperr.BadRequest("KKM " + itoa(int(uc.cfg.PassingGradeMin)) + "–" + itoa(int(uc.cfg.PassingGradeMax)))
	}
	now := uc.now().UTC()
	existing, err := uc.repo.GetClassSubject(ctx, orgID, class.ID, subj.ID)
	if err != nil && !errors.Is(err, repoerr.ErrNotFound) {
		return nil, err
	}
	cs := &ClassSubject{
		ID:           uuid.NewString(),
		OrgID:        orgID,
		SchoolID:     class.SchoolID,
		ClassID:      class.ID,
		SubjectID:    subj.ID,
		TeacherID:    teacherID,
		WeeklyHours:  weekly,
		PassingGrade: passing,
		CreatedAt:    now,
		UpdatedAt:    now,
	}
	if existing != nil {
		cs.ID = existing.ID
		cs.CreatedAt = existing.CreatedAt
	}
	if err := uc.repo.UpsertClassSubject(ctx, cs); err != nil {
		return nil, mapRepoErr(err)
	}
	return cs, nil
}

// UpdateClassSubject updates specific fields of a class-subject link.
func (uc *Usecase) UpdateClassSubject(ctx context.Context, in UpdateClassSubjectInput) (bool, error) {
	sc, orgID, err := caller(ctx, rbac.SubjectManage)
	if err != nil {
		return false, err
	}
	if !validate.IsUUID(in.ClassID) || !validate.IsUUID(in.SubjectID) {
		return false, apperr.BadRequest("class_id atau subject_id tidak valid")
	}
	if in.TeacherID == nil && in.WeeklyHours == nil && in.PassingGrade == nil {
		return true, nil
	}
	if in.WeeklyHours != nil {
		wh := int(*in.WeeklyHours)
		if wh < uc.cfg.WeeklyHoursMin || wh > uc.cfg.WeeklyHoursMax {
			return false, apperr.BadRequest("JP " + itoa(uc.cfg.WeeklyHoursMin) + "–" + itoa(uc.cfg.WeeklyHoursMax))
		}
	}
	if in.PassingGrade != nil {
		if *in.PassingGrade < uc.cfg.PassingGradeMin || *in.PassingGrade > uc.cfg.PassingGradeMax {
			return false, apperr.BadRequest("KKM " + itoa(int(uc.cfg.PassingGradeMin)) + "–" + itoa(int(uc.cfg.PassingGradeMax)))
		}
	}
	cs, err := uc.repo.GetClassSubject(ctx, orgID, in.ClassID, in.SubjectID)
	if err != nil {
		if errors.Is(err, repoerr.ErrNotFound) {
			return false, apperr.NotFound("pasangan kelas-mapel tidak ditemukan")
		}
		return false, err
	}
	if !sc.CanAccessSchool(cs.SchoolID) {
		return false, apperr.NotFound("pasangan kelas-mapel tidak ditemukan")
	}
	if in.TeacherID != nil {
		teacherID := strings.TrimSpace(*in.TeacherID)
		if teacherID != "" {
			if err := uc.requireTeacher(ctx, teacherID); err != nil {
				return false, err
			}
		}
		cs.TeacherID = teacherID
	}
	if in.WeeklyHours != nil {
		cs.WeeklyHours = int(*in.WeeklyHours)
	}
	if in.PassingGrade != nil {
		cs.PassingGrade = *in.PassingGrade
	}
	cs.UpdatedAt = uc.now().UTC()
	if err := uc.repo.UpdateClassSubject(ctx, cs); err != nil {
		return false, mapRepoErr(err)
	}
	return true, nil
}

// ListTimetableSlots lists slots visible to the caller.
func (uc *Usecase) ListTimetableSlots(ctx context.Context, in ListSlotsInput) ([]*TimetableSlot, error) {
	sc, orgID, err := caller(ctx, rbac.ClassRead)
	if err != nil {
		return nil, err
	}
	requested := strings.TrimSpace(in.SchoolID)
	if requested != "" && !sc.CanAccessSchool(requested) {
		return []*TimetableSlot{}, nil
	}
	rows, err := uc.repo.ListTimetableSlots(ctx, orgID, in)
	if err != nil {
		return nil, err
	}
	out := make([]*TimetableSlot, 0, len(rows))
	for _, slot := range rows {
		if !sc.CanAccessSchool(slot.SchoolID) {
			continue
		}
		out = append(out, slot)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].DayOfWeek != out[j].DayOfWeek {
			return out[i].DayOfWeek < out[j].DayOfWeek
		}
		return out[i].StartTime < out[j].StartTime
	})
	return out, nil
}

func normalizeTime(value, field string) (string, int, error) {
	v := strings.TrimSpace(value)
	for _, layout := range []string{"15:04", "15:04:05"} {
		if t, err := time.Parse(layout, v); err == nil {
			return t.Format("15:04"), t.Hour()*60 + t.Minute(), nil
		}
	}
	return "", 0, apperr.BadRequest(field + " harus format HH:MM")
}

// CreateTimetableSlot validates conflicts and creates a slot.
func (uc *Usecase) CreateTimetableSlot(ctx context.Context, in CreateSlotInput) (*CreateSlotResult, error) {
	sc, orgID, err := caller(ctx, rbac.ClassManage)
	if err != nil {
		return nil, err
	}
	day := int(in.DayOfWeek)
	if day < uc.cfg.TimetableDayMin || day > uc.cfg.TimetableDayMax {
		return nil, apperr.BadRequest("hari tidak valid")
	}
	if !validate.IsUUID(in.ClassID) {
		return nil, apperr.BadRequest("class_id tidak valid")
	}
	start, startMin, err := normalizeTime(in.StartTime, "start_time")
	if err != nil {
		return nil, err
	}
	end, endMin, err := normalizeTime(in.EndTime, "end_time")
	if err != nil {
		return nil, err
	}
	if endMin <= startMin {
		return nil, apperr.BadRequest("jam selesai harus setelah jam mulai")
	}
	class, err := uc.repo.GetClass(ctx, orgID, in.ClassID)
	if err != nil {
		if errors.Is(err, repoerr.ErrNotFound) {
			return nil, apperr.NotFound("kelas tidak ditemukan/out-of-scope")
		}
		return nil, err
	}
	if !sc.CanAccessSchool(class.SchoolID) {
		return nil, apperr.NotFound("kelas tidak ditemukan/out-of-scope")
	}
	subjectID := strings.TrimSpace(in.SubjectID)
	if subjectID != "" {
		if !validate.IsUUID(subjectID) {
			return nil, apperr.BadRequest("subject_id tidak valid")
		}
		if _, err := uc.repo.GetSubject(ctx, orgID, subjectID); err != nil {
			if errors.Is(err, repoerr.ErrNotFound) {
				return nil, apperr.NotFound("subject tidak ditemukan/out-of-scope")
			}
			return nil, err
		}
	}
	semesterID := strings.TrimSpace(in.SemesterID)
	if semesterID != "" {
		if !validate.IsUUID(semesterID) {
			return nil, apperr.BadRequest("semester_id tidak valid")
		}
		sem, err := uc.repo.GetSemester(ctx, orgID, semesterID)
		if err != nil {
			if errors.Is(err, repoerr.ErrNotFound) {
				return nil, apperr.BadRequest("semester tidak sesuai dengan tahun ajaran kelas")
			}
			return nil, err
		}
		if sem.AcademicYearID != class.AcademicYearID {
			return nil, apperr.BadRequest("semester tidak sesuai dengan tahun ajaran kelas")
		}
	}
	teacherID := strings.TrimSpace(in.TeacherID)
	if teacherID != "" {
		if err := uc.requireTeacher(ctx, teacherID); err != nil {
			return nil, err
		}
	}
	room := strings.TrimSpace(in.Room)
	conflict, err := uc.repo.TimetableConflict(ctx, orgID, int32(day), class.ID, teacherID, room, start, end)
	if err != nil {
		return nil, err
	}
	if conflict != "" {
		label := conflict
		if label != "kelas" && label != "guru" && label != "ruang" {
			label = "jadwal"
		}
		return nil, apperr.Conflict("jadwal bentrok (" + label + ") — waktu bertabrakan di hari yang sama")
	}
	jpWarn := false
	if teacherID != "" {
		count, err := uc.repo.TeacherTimetableCount(ctx, orgID, teacherID)
		if err == nil {
			jpWarn = count >= uc.cfg.TeacherWeeklyJPWarning
		}
	}
	now := uc.now().UTC()
	slot := &TimetableSlot{
		ID:         uuid.NewString(),
		OrgID:      orgID,
		SchoolID:   class.SchoolID,
		ClassID:    class.ID,
		SubjectID:  subjectID,
		TeacherID:  teacherID,
		DayOfWeek:  day,
		StartTime:  start,
		EndTime:    end,
		Room:       room,
		SemesterID: semesterID,
		CreatedAt:  now,
		UpdatedAt:  now,
	}
	if err := uc.repo.CreateTimetableSlot(ctx, slot); err != nil {
		return nil, mapRepoErr(err)
	}
	return &CreateSlotResult{Slot: slot, TeacherJPWarning: jpWarn}, nil
}

// DeleteTimetableSlot removes a slot.
func (uc *Usecase) DeleteTimetableSlot(ctx context.Context, id string) (bool, error) {
	sc, orgID, err := caller(ctx, rbac.ClassManage)
	if err != nil {
		return false, err
	}
	if !validate.IsUUID(id) {
		return false, apperr.BadRequest("slot_id tidak valid")
	}
	slot, err := uc.repo.GetTimetableSlot(ctx, orgID, id)
	if err != nil {
		if errors.Is(err, repoerr.ErrNotFound) {
			return true, nil
		}
		return false, err
	}
	if !sc.CanAccessSchool(slot.SchoolID) {
		return false, apperr.NotFound("jadwal tidak ditemukan/out-of-scope")
	}
	if _, err := uc.repo.DeleteTimetableSlot(ctx, orgID, id); err != nil {
		return false, mapRepoErr(err)
	}
	return true, nil
}
