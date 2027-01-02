package data

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/edulink/academic/internal/feature/academics/biz"
	"github.com/edulink/academic/internal/shared/pgxerr"
	"github.com/edulink/academic/internal/shared/repoerr"
)

// PostgresRepository persists academics data in PostgreSQL.
type PostgresRepository struct {
	pool *pgxpool.Pool
}

// NewPostgresRepository wraps a shared PostgreSQL pool.
func NewPostgresRepository(pool *pgxpool.Pool) *PostgresRepository {
	return &PostgresRepository{pool: pool}
}

const yearCols = `id::text, org_id::text, school_id::text, name, is_active,
	COALESCE(to_char(start_date,'YYYY-MM-DD'),''), COALESCE(to_char(end_date,'YYYY-MM-DD'),''),
	COALESCE(curriculum_code,''), created_at, updated_at`

func scanYear(row pgx.Row) (*biz.AcademicYear, error) {
	y := &biz.AcademicYear{}
	if err := row.Scan(&y.ID, &y.OrgID, &y.SchoolID, &y.Name, &y.IsActive,
		&y.StartDate, &y.EndDate, &y.CurriculumCode, &y.CreatedAt, &y.UpdatedAt); err != nil {
		return nil, pgxerr.Map(err)
	}
	return y, nil
}

func (r *PostgresRepository) SeedCurricula(ctx context.Context, rows []biz.Curriculum) error {
	for _, row := range rows {
		_, err := r.pool.Exec(ctx, `
			INSERT INTO curr (code, name, description, is_active)
			VALUES ($1, $2, $3, $4)
			ON CONFLICT (code) DO NOTHING`, row.Code, row.Name, row.Description, row.IsActive)
		if err != nil {
			return fmt.Errorf("seed curricula: %w", pgxerr.Map(err))
		}
	}
	return nil
}

func (r *PostgresRepository) ListCurricula(ctx context.Context) ([]*biz.Curriculum, error) {
	rows, err := r.pool.Query(ctx, `SELECT code, name, description, is_active FROM curr ORDER BY code`)
	if err != nil {
		return nil, fmt.Errorf("list curricula: %w", pgxerr.Map(err))
	}
	defer rows.Close()
	out := make([]*biz.Curriculum, 0)
	for rows.Next() {
		c := &biz.Curriculum{}
		if err := rows.Scan(&c.Code, &c.Name, &c.Description, &c.IsActive); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func (r *PostgresRepository) CurriculumActive(ctx context.Context, code string) (bool, error) {
	var active bool
	err := r.pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM curr WHERE code = $1 AND is_active)`, strings.TrimSpace(code)).Scan(&active)
	if err != nil {
		return false, pgxerr.Map(err)
	}
	return active, nil
}

func (r *PostgresRepository) ListYears(ctx context.Context, orgID, schoolID string) ([]*biz.AcademicYear, error) {
	rows, err := r.pool.Query(ctx, `SELECT `+yearCols+` FROM year
		WHERE org_id = $1::uuid AND ($2 = '' OR school_id::text = $2)
		ORDER BY start_date DESC NULLS LAST, name`, orgID, schoolID)
	if err != nil {
		return nil, fmt.Errorf("list years: %w", pgxerr.Map(err))
	}
	defer rows.Close()
	out := make([]*biz.AcademicYear, 0)
	for rows.Next() {
		y, err := scanYear(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, y)
	}
	return out, rows.Err()
}

func (r *PostgresRepository) GetYear(ctx context.Context, orgID, id string) (*biz.AcademicYear, error) {
	row := r.pool.QueryRow(ctx, `SELECT `+yearCols+` FROM year WHERE id = $1::uuid AND org_id = $2::uuid`, id, orgID)
	y, err := scanYear(row)
	if err != nil {
		return nil, fmt.Errorf("get year: %w", err)
	}
	return y, nil
}

func (r *PostgresRepository) YearNameExists(ctx context.Context, orgID, schoolID, name string) (bool, error) {
	var exists bool
	err := r.pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM year WHERE org_id=$1::uuid AND school_id=$2::uuid AND lower(name)=lower($3))`,
		orgID, schoolID, strings.TrimSpace(name)).Scan(&exists)
	return exists, pgxerr.Map(err)
}

func (r *PostgresRepository) OverlappingYear(ctx context.Context, orgID, schoolID, start, end, excludeID string) (*biz.AcademicYear, error) {
	row := r.pool.QueryRow(ctx, `SELECT `+yearCols+` FROM year
		WHERE org_id=$1::uuid AND school_id=$2::uuid AND ($4='' OR id::text<>$4)
		  AND start_date IS NOT NULL AND end_date IS NOT NULL
		  AND start_date <= $3::date AND end_date >= $5::date
		LIMIT 1`, orgID, schoolID, start, excludeID, end)
	y, err := scanYear(row)
	if err != nil {
		if err == repoerr.ErrNotFound {
			return nil, nil
		}
		return nil, fmt.Errorf("overlapping year: %w", err)
	}
	return y, nil
}

func (r *PostgresRepository) CreateYear(ctx context.Context, year *biz.AcademicYear) error {
	_, err := r.pool.Exec(ctx, `
		INSERT INTO year (id, org_id, school_id, name, is_active, start_date, end_date, curriculum_code, created_at, updated_at)
		VALUES ($1::uuid,$2::uuid,$3::uuid,$4,$5,NULLIF($6,'')::date,NULLIF($7,'')::date,NULLIF($8,''),$9,$10)`,
		year.ID, year.OrgID, year.SchoolID, year.Name, year.IsActive, year.StartDate, year.EndDate, year.CurriculumCode, year.CreatedAt, year.UpdatedAt)
	if err != nil {
		return fmt.Errorf("create year: %w", pgxerr.Map(err))
	}
	return nil
}

func (r *PostgresRepository) CreatePeriod(ctx context.Context, orgID, schoolID string, years []*biz.AcademicYear, semesters []*biz.Semester, deactivate bool) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if deactivate {
		if _, err := tx.Exec(ctx, `UPDATE year SET is_active = FALSE, updated_at = now() WHERE org_id=$1::uuid AND school_id=$2::uuid`, orgID, schoolID); err != nil {
			return pgxerr.Map(err)
		}
		if _, err := tx.Exec(ctx, `UPDATE term SET is_active = FALSE, updated_at = now()
			WHERE org_id=$1::uuid AND year_id IN (SELECT id FROM year WHERE org_id=$1::uuid AND school_id=$2::uuid)`, orgID, schoolID); err != nil {
			return pgxerr.Map(err)
		}
	}
	for _, y := range years {
		if _, err := tx.Exec(ctx, `
			INSERT INTO year (id, org_id, school_id, name, is_active, start_date, end_date, curriculum_code, created_at, updated_at)
			VALUES ($1::uuid,$2::uuid,$3::uuid,$4,$5,NULLIF($6,'')::date,NULLIF($7,'')::date,NULLIF($8,''),$9,$10)`,
			y.ID, y.OrgID, y.SchoolID, y.Name, y.IsActive, y.StartDate, y.EndDate, y.CurriculumCode, y.CreatedAt, y.UpdatedAt); err != nil {
			return fmt.Errorf("insert period year: %w", pgxerr.Map(err))
		}
	}
	for _, s := range semesters {
		if _, err := tx.Exec(ctx, `
			INSERT INTO term (id, org_id, year_id, name, is_active, start_date, end_date, created_at, updated_at)
			VALUES ($1::uuid,$2::uuid,$3::uuid,$4,$5,NULLIF($6,'')::date,NULLIF($7,'')::date,$8,$9)`,
			s.ID, s.OrgID, s.AcademicYearID, s.Name, s.IsActive, s.StartDate, s.EndDate, s.CreatedAt, s.UpdatedAt); err != nil {
			return fmt.Errorf("insert period term: %w", pgxerr.Map(err))
		}
	}
	return tx.Commit(ctx)
}

func (r *PostgresRepository) UpdateYearPeriod(ctx context.Context, year *biz.AcademicYear, semesters []*biz.Semester) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	tag, err := tx.Exec(ctx, `
		UPDATE year SET name=$3, start_date=NULLIF($4,'')::date, end_date=NULLIF($5,'')::date,
			curriculum_code=NULLIF($6,''), updated_at=$7
		WHERE id=$1::uuid AND org_id=$2::uuid`,
		year.ID, year.OrgID, year.Name, year.StartDate, year.EndDate, year.CurriculumCode, year.UpdatedAt)
	if err != nil {
		return pgxerr.Map(err)
	}
	if tag.RowsAffected() == 0 {
		return repoerr.ErrNotFound
	}
	for _, s := range semesters {
		tag, err := tx.Exec(ctx, `
			UPDATE term SET start_date=NULLIF($4,'')::date, end_date=NULLIF($5,'')::date, updated_at=$6
			WHERE org_id=$1::uuid AND year_id=$2::uuid AND lower(name)=lower($3)`,
			year.OrgID, year.ID, s.Name, s.StartDate, s.EndDate, s.UpdatedAt)
		if err != nil {
			return pgxerr.Map(err)
		}
		if tag.RowsAffected() == 0 {
			id := s.ID
			if id == "" {
				id = uuid.NewString()
			}
			if _, err := tx.Exec(ctx, `
				INSERT INTO term (id, org_id, year_id, name, is_active, start_date, end_date, created_at, updated_at)
				VALUES ($1::uuid,$2::uuid,$3::uuid,$4,FALSE,NULLIF($5,'')::date,NULLIF($6,'')::date,COALESCE($7, now()),$8)`,
				id, year.OrgID, year.ID, s.Name, s.StartDate, s.EndDate, s.CreatedAt, s.UpdatedAt); err != nil {
				return pgxerr.Map(err)
			}
		}
	}
	return tx.Commit(ctx)
}

func (r *PostgresRepository) DeactivateYears(ctx context.Context, orgID, schoolID string) error {
	_, err := r.pool.Exec(ctx, `UPDATE year SET is_active = FALSE, updated_at = now() WHERE org_id=$1::uuid AND school_id=$2::uuid`, orgID, schoolID)
	return pgxerr.Map(err)
}

func (r *PostgresRepository) ActivateYear(ctx context.Context, orgID, schoolID, yearID string) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `UPDATE year SET is_active = (id = $3::uuid), updated_at = now() WHERE org_id=$1::uuid AND school_id=$2::uuid`, orgID, schoolID, yearID); err != nil {
		return pgxerr.Map(err)
	}
	var exists bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM year WHERE id=$1::uuid AND org_id=$2::uuid AND school_id=$3::uuid)`, yearID, orgID, schoolID).Scan(&exists); err != nil {
		return pgxerr.Map(err)
	}
	if !exists {
		return repoerr.ErrNotFound
	}
	return tx.Commit(ctx)
}

func (r *PostgresRepository) ActiveYearForSchool(ctx context.Context, orgID, schoolID string) (*biz.AcademicYear, error) {
	row := r.pool.QueryRow(ctx, `SELECT `+yearCols+` FROM year WHERE org_id=$1::uuid AND school_id=$2::uuid AND is_active ORDER BY updated_at DESC LIMIT 1`, orgID, schoolID)
	y, err := scanYear(row)
	if err != nil {
		return nil, fmt.Errorf("active year: %w", err)
	}
	return y, nil
}

func (r *PostgresRepository) PeriodImpact(ctx context.Context, orgID, yearID string) (int, int, error) {
	var count int
	err := r.pool.QueryRow(ctx, `SELECT count(*) FROM cls WHERE org_id=$1::uuid AND year_id=$2::uuid`, orgID, yearID).Scan(&count)
	return 0, count, pgxerr.Map(err)
}

const termCols = `id::text, org_id::text, year_id::text, name, is_active,
	COALESCE(to_char(start_date,'YYYY-MM-DD'),''), COALESCE(to_char(end_date,'YYYY-MM-DD'),''), created_at, updated_at`

func scanTerm(row pgx.Row) (*biz.Semester, error) {
	s := &biz.Semester{}
	if err := row.Scan(&s.ID, &s.OrgID, &s.AcademicYearID, &s.Name, &s.IsActive,
		&s.StartDate, &s.EndDate, &s.CreatedAt, &s.UpdatedAt); err != nil {
		return nil, pgxerr.Map(err)
	}
	return s, nil
}

func (r *PostgresRepository) ListSemesters(ctx context.Context, orgID, yearID string) ([]*biz.Semester, error) {
	rows, err := r.pool.Query(ctx, `SELECT `+termCols+` FROM term WHERE org_id=$1::uuid AND year_id=$2::uuid ORDER BY start_date NULLS LAST, name`, orgID, yearID)
	if err != nil {
		return nil, pgxerr.Map(err)
	}
	defer rows.Close()
	out := make([]*biz.Semester, 0)
	for rows.Next() {
		s, err := scanTerm(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

func (r *PostgresRepository) GetSemester(ctx context.Context, orgID, id string) (*biz.Semester, error) {
	s, err := scanTerm(r.pool.QueryRow(ctx, `SELECT `+termCols+` FROM term WHERE id=$1::uuid AND org_id=$2::uuid`, id, orgID))
	if err != nil {
		return nil, fmt.Errorf("get semester: %w", err)
	}
	return s, nil
}

func (r *PostgresRepository) SemesterDuplicate(ctx context.Context, orgID, yearID, nameLower string) (bool, error) {
	var exists bool
	err := r.pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM term WHERE org_id=$1::uuid AND year_id=$2::uuid AND lower(name)=lower($3))`, orgID, yearID, strings.TrimSpace(nameLower)).Scan(&exists)
	return exists, pgxerr.Map(err)
}

func (r *PostgresRepository) CreateSemester(ctx context.Context, semester *biz.Semester, deactivate bool) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if deactivate {
		if _, err := tx.Exec(ctx, `UPDATE term SET is_active=FALSE, updated_at=now() WHERE org_id=$1::uuid AND year_id=$2::uuid`, semester.OrgID, semester.AcademicYearID); err != nil {
			return pgxerr.Map(err)
		}
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO term (id, org_id, year_id, name, is_active, start_date, end_date, created_at, updated_at)
		VALUES ($1::uuid,$2::uuid,$3::uuid,$4,$5,NULLIF($6,'')::date,NULLIF($7,'')::date,$8,$9)`,
		semester.ID, semester.OrgID, semester.AcademicYearID, semester.Name, semester.IsActive, semester.StartDate, semester.EndDate, semester.CreatedAt, semester.UpdatedAt); err != nil {
		return fmt.Errorf("create semester: %w", pgxerr.Map(err))
	}
	return tx.Commit(ctx)
}

func (r *PostgresRepository) DeactivateSemesters(ctx context.Context, orgID, yearID string) error {
	_, err := r.pool.Exec(ctx, `UPDATE term SET is_active=FALSE, updated_at=now() WHERE org_id=$1::uuid AND year_id=$2::uuid`, orgID, yearID)
	return pgxerr.Map(err)
}

func (r *PostgresRepository) UpdateSemesterBounds(ctx context.Context, orgID, yearID string, bounds []*biz.Semester) error {
	for _, b := range bounds {
		if _, err := r.pool.Exec(ctx, `UPDATE term SET start_date=NULLIF($4,'')::date, end_date=NULLIF($5,'')::date, updated_at=$6
			WHERE org_id=$1::uuid AND year_id=$2::uuid AND lower(name)=lower($3)`, orgID, yearID, b.Name, b.StartDate, b.EndDate, b.UpdatedAt); err != nil {
			return pgxerr.Map(err)
		}
	}
	return nil
}

const subjectCols = `id::text, org_id::text, code, name, is_active, created_at, updated_at`

func scanSubject(row pgx.Row) (*biz.Subject, error) {
	s := &biz.Subject{}
	if err := row.Scan(&s.ID, &s.OrgID, &s.Code, &s.Name, &s.IsActive, &s.CreatedAt, &s.UpdatedAt); err != nil {
		return nil, pgxerr.Map(err)
	}
	return s, nil
}

func (r *PostgresRepository) ListSubjects(ctx context.Context, orgID string) ([]*biz.Subject, error) {
	rows, err := r.pool.Query(ctx, `SELECT `+subjectCols+` FROM subj WHERE org_id=$1::uuid ORDER BY name`, orgID)
	if err != nil {
		return nil, pgxerr.Map(err)
	}
	defer rows.Close()
	out := make([]*biz.Subject, 0)
	for rows.Next() {
		s, err := scanSubject(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

func (r *PostgresRepository) GetSubject(ctx context.Context, orgID, id string) (*biz.Subject, error) {
	s, err := scanSubject(r.pool.QueryRow(ctx, `SELECT `+subjectCols+` FROM subj WHERE id=$1::uuid AND org_id=$2::uuid`, id, orgID))
	if err != nil {
		return nil, fmt.Errorf("get subject: %w", err)
	}
	return s, nil
}

func (r *PostgresRepository) CreateSubject(ctx context.Context, subject *biz.Subject) error {
	_, err := r.pool.Exec(ctx, `INSERT INTO subj (id, org_id, code, name, is_active, created_at, updated_at)
		VALUES ($1::uuid,$2::uuid,$3,$4,$5,$6,$7)`,
		subject.ID, subject.OrgID, subject.Code, subject.Name, subject.IsActive, subject.CreatedAt, subject.UpdatedAt)
	return pgxerr.Map(err)
}

func (r *PostgresRepository) UpdateSubject(ctx context.Context, subject *biz.Subject) error {
	tag, err := r.pool.Exec(ctx, `UPDATE subj SET name=$3, is_active=$4, updated_at=$5 WHERE id=$1::uuid AND org_id=$2::uuid`,
		subject.ID, subject.OrgID, subject.Name, subject.IsActive, subject.UpdatedAt)
	if err != nil {
		return pgxerr.Map(err)
	}
	if tag.RowsAffected() == 0 {
		return repoerr.ErrNotFound
	}
	return nil
}

const classCols = `id::text, org_id::text, school_id::text, year_id::text, name,
	COALESCE(grade_level_id::text,''), COALESCE(major_id::text,''), COALESCE(homeroom_teacher_id::text,''),
	capacity, created_at, updated_at`

func scanClass(row pgx.Row) (*biz.Class, error) {
	c := &biz.Class{}
	if err := row.Scan(&c.ID, &c.OrgID, &c.SchoolID, &c.AcademicYearID, &c.Name,
		&c.GradeLevelID, &c.MajorID, &c.HomeroomTeacherID, &c.Capacity, &c.CreatedAt, &c.UpdatedAt); err != nil {
		return nil, pgxerr.Map(err)
	}
	return c, nil
}

func (r *PostgresRepository) ListClasses(ctx context.Context, orgID, academicYearID, schoolID string) ([]*biz.Class, error) {
	rows, err := r.pool.Query(ctx, `SELECT `+classCols+` FROM cls
		WHERE org_id=$1::uuid AND ($2='' OR year_id::text=$2) AND ($3='' OR school_id::text=$3)
		ORDER BY name, id`, orgID, academicYearID, schoolID)
	if err != nil {
		return nil, pgxerr.Map(err)
	}
	defer rows.Close()
	out := make([]*biz.Class, 0)
	for rows.Next() {
		c, err := scanClass(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func (r *PostgresRepository) GetClass(ctx context.Context, orgID, id string) (*biz.Class, error) {
	c, err := scanClass(r.pool.QueryRow(ctx, `SELECT `+classCols+` FROM cls WHERE id=$1::uuid AND org_id=$2::uuid`, id, orgID))
	if err != nil {
		return nil, fmt.Errorf("get class: %w", err)
	}
	return c, nil
}

func (r *PostgresRepository) ClassNameExists(ctx context.Context, orgID, schoolID, academicYearID, name, excludeID string) (bool, error) {
	var exists bool
	err := r.pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM cls WHERE org_id=$1::uuid AND school_id=$2::uuid AND year_id=$3::uuid
		AND ($4='' OR id::text<>$4) AND lower(name)=lower($5))`,
		orgID, schoolID, academicYearID, excludeID, strings.TrimSpace(name)).Scan(&exists)
	return exists, pgxerr.Map(err)
}

func (r *PostgresRepository) CreateClass(ctx context.Context, class *biz.Class) error {
	_, err := r.pool.Exec(ctx, `INSERT INTO cls
		(id, org_id, school_id, year_id, name, grade_level_id, major_id, homeroom_teacher_id, capacity, created_at, updated_at)
		VALUES ($1::uuid,$2::uuid,$3::uuid,$4::uuid,$5,NULLIF($6,'')::uuid,NULLIF($7,'')::uuid,NULLIF($8,'')::uuid,$9,$10,$11)`,
		class.ID, class.OrgID, class.SchoolID, class.AcademicYearID, class.Name, class.GradeLevelID, class.MajorID,
		class.HomeroomTeacherID, class.Capacity, class.CreatedAt, class.UpdatedAt)
	return pgxerr.Map(err)
}

func (r *PostgresRepository) UpdateClass(ctx context.Context, class *biz.Class) error {
	tag, err := r.pool.Exec(ctx, `UPDATE cls SET name=$3, capacity=$4, homeroom_teacher_id=NULLIF($5,'')::uuid, updated_at=$6
		WHERE id=$1::uuid AND org_id=$2::uuid`,
		class.ID, class.OrgID, class.Name, class.Capacity, class.HomeroomTeacherID, class.UpdatedAt)
	if err != nil {
		return pgxerr.Map(err)
	}
	if tag.RowsAffected() == 0 {
		return repoerr.ErrNotFound
	}
	return nil
}

func (r *PostgresRepository) DeleteClass(ctx context.Context, orgID, classID string) error {
	tag, err := r.pool.Exec(ctx, `DELETE FROM cls WHERE id=$1::uuid AND org_id=$2::uuid`, classID, orgID)
	if err != nil {
		return pgxerr.Map(err)
	}
	if tag.RowsAffected() == 0 {
		return repoerr.ErrNotFound
	}
	return nil
}

func (r *PostgresRepository) CountClassSubjects(ctx context.Context, orgID, classID string) (int, error) {
	var n int
	err := r.pool.QueryRow(ctx, `SELECT count(*) FROM teach WHERE org_id=$1::uuid AND class_id=$2::uuid`, orgID, classID).Scan(&n)
	return n, pgxerr.Map(err)
}

const teachCols = `id::text, org_id::text, school_id::text, class_id::text, subject_id::text,
	COALESCE(teacher_id::text,''), weekly_hours, passing_grade, created_at, updated_at`

func scanTeach(row pgx.Row) (*biz.ClassSubject, error) {
	cs := &biz.ClassSubject{}
	if err := row.Scan(&cs.ID, &cs.OrgID, &cs.SchoolID, &cs.ClassID, &cs.SubjectID,
		&cs.TeacherID, &cs.WeeklyHours, &cs.PassingGrade, &cs.CreatedAt, &cs.UpdatedAt); err != nil {
		return nil, pgxerr.Map(err)
	}
	return cs, nil
}

func (r *PostgresRepository) GetClassSubject(ctx context.Context, orgID, classID, subjectID string) (*biz.ClassSubject, error) {
	cs, err := scanTeach(r.pool.QueryRow(ctx, `SELECT `+teachCols+` FROM teach WHERE org_id=$1::uuid AND class_id=$2::uuid AND subject_id=$3::uuid`, orgID, classID, subjectID))
	if err != nil {
		return nil, fmt.Errorf("get class subject: %w", err)
	}
	return cs, nil
}

func (r *PostgresRepository) UpsertClassSubject(ctx context.Context, cs *biz.ClassSubject) error {
	tag, err := r.pool.Exec(ctx, `UPDATE teach SET school_id=$4::uuid, teacher_id=NULLIF($5,'')::uuid,
		weekly_hours=$6, passing_grade=$7, updated_at=$8
		WHERE org_id=$1::uuid AND class_id=$2::uuid AND subject_id=$3::uuid`,
		cs.OrgID, cs.ClassID, cs.SubjectID, cs.SchoolID, cs.TeacherID, cs.WeeklyHours, cs.PassingGrade, cs.UpdatedAt)
	if err != nil {
		return pgxerr.Map(err)
	}
	if tag.RowsAffected() > 0 {
		return nil
	}
	_, err = r.pool.Exec(ctx, `INSERT INTO teach
		(id, org_id, school_id, class_id, subject_id, teacher_id, weekly_hours, passing_grade, created_at, updated_at)
		VALUES ($1::uuid,$2::uuid,$3::uuid,$4::uuid,$5::uuid,NULLIF($6,'')::uuid,$7,$8,$9,$10)`,
		cs.ID, cs.OrgID, cs.SchoolID, cs.ClassID, cs.SubjectID, cs.TeacherID, cs.WeeklyHours, cs.PassingGrade, cs.CreatedAt, cs.UpdatedAt)
	return pgxerr.Map(err)
}

func (r *PostgresRepository) UpdateClassSubject(ctx context.Context, cs *biz.ClassSubject) error {
	tag, err := r.pool.Exec(ctx, `UPDATE teach SET teacher_id=NULLIF($4,'')::uuid, weekly_hours=$5, passing_grade=$6, updated_at=$7
		WHERE id=$1::uuid AND org_id=$2::uuid AND class_id=$3::uuid`,
		cs.ID, cs.OrgID, cs.ClassID, cs.TeacherID, cs.WeeklyHours, cs.PassingGrade, cs.UpdatedAt)
	if err != nil {
		return pgxerr.Map(err)
	}
	if tag.RowsAffected() == 0 {
		return repoerr.ErrNotFound
	}
	return nil
}

func (r *PostgresRepository) ListClassSubjects(ctx context.Context, orgID, classID string) ([]*biz.ClassSubject, error) {
	rows, err := r.pool.Query(ctx, `SELECT `+teachCols+` FROM teach WHERE org_id=$1::uuid AND class_id=$2::uuid ORDER BY subject_id`, orgID, classID)
	if err != nil {
		return nil, pgxerr.Map(err)
	}
	defer rows.Close()
	out := make([]*biz.ClassSubject, 0)
	for rows.Next() {
		cs, err := scanTeach(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, cs)
	}
	return out, rows.Err()
}

const slotCols = `id::text, org_id::text, school_id::text, class_id::text, COALESCE(subject_id::text,''),
	COALESCE(teacher_id::text,''), day_of_week, start_time, end_time, room, COALESCE(semester_id::text,''),
	created_at, updated_at`

func scanSlot(row pgx.Row) (*biz.TimetableSlot, error) {
	s := &biz.TimetableSlot{}
	if err := row.Scan(&s.ID, &s.OrgID, &s.SchoolID, &s.ClassID, &s.SubjectID,
		&s.TeacherID, &s.DayOfWeek, &s.StartTime, &s.EndTime, &s.Room, &s.SemesterID,
		&s.CreatedAt, &s.UpdatedAt); err != nil {
		return nil, pgxerr.Map(err)
	}
	return s, nil
}

func (r *PostgresRepository) ListTimetableSlots(ctx context.Context, orgID string, in biz.ListSlotsInput) ([]*biz.TimetableSlot, error) {
	rows, err := r.pool.Query(ctx, `SELECT `+slotCols+` FROM slot
		WHERE org_id=$1::uuid AND ($2='' OR class_id::text=$2) AND ($3='' OR school_id::text=$3)
		  AND ($4='' OR semester_id::text=$4) AND ($5='' OR teacher_id::text=$5)
		  AND ($6='' OR class_id IN (SELECT id FROM cls WHERE org_id=$1::uuid AND year_id::text=$6))
		ORDER BY day_of_week, start_time`, orgID, in.ClassID, in.SchoolID, in.SemesterID, in.TeacherID, in.AcademicYearID)
	if err != nil {
		return nil, pgxerr.Map(err)
	}
	defer rows.Close()
	out := make([]*biz.TimetableSlot, 0)
	for rows.Next() {
		s, err := scanSlot(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

func (r *PostgresRepository) GetTimetableSlot(ctx context.Context, orgID, id string) (*biz.TimetableSlot, error) {
	s, err := scanSlot(r.pool.QueryRow(ctx, `SELECT `+slotCols+` FROM slot WHERE id=$1::uuid AND org_id=$2::uuid`, id, orgID))
	if err != nil {
		return nil, fmt.Errorf("get slot: %w", err)
	}
	return s, nil
}

func (r *PostgresRepository) CreateTimetableSlot(ctx context.Context, slot *biz.TimetableSlot) error {
	_, err := r.pool.Exec(ctx, `INSERT INTO slot
		(id, org_id, school_id, class_id, subject_id, teacher_id, day_of_week, start_time, end_time, room, semester_id, created_at, updated_at)
		VALUES ($1::uuid,$2::uuid,$3::uuid,$4::uuid,NULLIF($5,'')::uuid,NULLIF($6,'')::uuid,$7,$8,$9,$10,NULLIF($11,'')::uuid,$12,$13)`,
		slot.ID, slot.OrgID, slot.SchoolID, slot.ClassID, slot.SubjectID, slot.TeacherID, slot.DayOfWeek,
		slot.StartTime, slot.EndTime, slot.Room, slot.SemesterID, slot.CreatedAt, slot.UpdatedAt)
	return pgxerr.Map(err)
}

func (r *PostgresRepository) DeleteTimetableSlot(ctx context.Context, orgID, id string) (bool, error) {
	tag, err := r.pool.Exec(ctx, `DELETE FROM slot WHERE id=$1::uuid AND org_id=$2::uuid`, id, orgID)
	if err != nil {
		return false, pgxerr.Map(err)
	}
	return tag.RowsAffected() > 0, nil
}

func (r *PostgresRepository) TimetableConflict(ctx context.Context, orgID string, day int32, classID, teacherID, room, start, end string) (string, error) {
	row := r.pool.QueryRow(ctx, `SELECT CASE
			WHEN $2<>'' AND class_id::text=$2 THEN 'kelas'
			WHEN $3<>'' AND teacher_id::text=$3 THEN 'guru'
			ELSE 'ruang' END
		FROM slot
		WHERE org_id=$1::uuid AND day_of_week=$4 AND start_time < $7 AND end_time > $6
		  AND (($2<>'' AND class_id::text=$2) OR ($3<>'' AND teacher_id::text=$3) OR ($5<>'' AND lower(room)=lower($5)))
		ORDER BY CASE
			WHEN $2<>'' AND class_id::text=$2 THEN 0
			WHEN $3<>'' AND teacher_id::text=$3 THEN 1
			ELSE 2 END
		LIMIT 1`, orgID, classID, teacherID, day, room, start, end)
	var conflict string
	err := row.Scan(&conflict)
	if err != nil {
		if err == pgx.ErrNoRows {
			return "", nil
		}
		return "", pgxerr.Map(err)
	}
	return conflict, nil
}

func (r *PostgresRepository) TeacherTimetableCount(ctx context.Context, orgID, teacherID string) (int, error) {
	var n int
	err := r.pool.QueryRow(ctx, `SELECT count(*) FROM slot WHERE org_id=$1::uuid AND teacher_id=$2::uuid`, orgID, teacherID).Scan(&n)
	return n, pgxerr.Map(err)
}

var _ = time.Now
