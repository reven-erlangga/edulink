package data

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/edulink/academic/internal/feature/assessments/biz"
	"github.com/edulink/academic/internal/shared/pgxerr"
	"github.com/edulink/academic/internal/shared/repoerr"
)

// PostgresRepository persists assessment, grade, and report-card data.
type PostgresRepository struct {
	pool *pgxpool.Pool
}

// NewPostgresRepository wraps a shared PostgreSQL pool.
func NewPostgresRepository(pool *pgxpool.Pool) *PostgresRepository {
	return &PostgresRepository{pool: pool}
}

func (r *PostgresRepository) GetYear(ctx context.Context, orgID, id string) (*biz.AcademicYearRef, error) {
	var y biz.AcademicYearRef
	err := r.pool.QueryRow(ctx, `SELECT id::text, org_id::text, school_id::text, name, is_active,
		COALESCE(to_char(start_date,'YYYY-MM-DD'),''), COALESCE(to_char(end_date,'YYYY-MM-DD'),'')
		FROM year WHERE id=$1::uuid AND org_id=$2::uuid`, id, orgID).
		Scan(&y.ID, &y.OrgID, &y.SchoolID, &y.Name, &y.IsActive, &y.StartDate, &y.EndDate)
	if err != nil {
		return nil, fmt.Errorf("get year: %w", pgxerr.Map(err))
	}
	return &y, nil
}

func (r *PostgresRepository) GetClass(ctx context.Context, orgID, id string) (*biz.ClassRef, error) {
	var c biz.ClassRef
	err := r.pool.QueryRow(ctx, `SELECT id::text, org_id::text, school_id::text, year_id::text, name
		FROM cls WHERE id=$1::uuid AND org_id=$2::uuid`, id, orgID).
		Scan(&c.ID, &c.OrgID, &c.SchoolID, &c.AcademicYearID, &c.Name)
	if err != nil {
		return nil, fmt.Errorf("get class: %w", pgxerr.Map(err))
	}
	return &c, nil
}

func (r *PostgresRepository) SubjectExists(ctx context.Context, orgID, id string) (bool, error) {
	var exists bool
	err := r.pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM subj WHERE id=$1::uuid AND org_id=$2::uuid)`, id, orgID).Scan(&exists)
	return exists, pgxerr.Map(err)
}

// StudentClassIDs derives class membership from recorded grades because this
// service does not own enrollment data.
func (r *PostgresRepository) StudentClassIDs(ctx context.Context, orgID, studentID, academicYearID string) ([]string, error) {
	rows, err := r.pool.Query(ctx, `SELECT DISTINCT c.id::text
		FROM grade g JOIN exam a ON a.id=g.exam_id AND a.org_id=g.org_id
		JOIN cls c ON c.id=a.class_id AND c.org_id=g.org_id
		WHERE g.org_id=$1::uuid AND g.student_id=$2::uuid AND ($3='' OR c.year_id::text=$3)
		ORDER BY 1`, orgID, studentID, academicYearID)
	if err != nil {
		return nil, pgxerr.Map(err)
	}
	defer rows.Close()
	out := make([]string, 0)
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

func (r *PostgresRepository) SubjectCountForStudent(ctx context.Context, orgID, studentID, academicYearID string) (int, error) {
	var n int
	err := r.pool.QueryRow(ctx, `WITH sc AS (
			SELECT DISTINCT c.id
			FROM grade g JOIN exam a ON a.id=g.exam_id AND a.org_id=g.org_id
			JOIN cls c ON c.id=a.class_id AND c.org_id=g.org_id
			WHERE g.org_id=$1::uuid AND g.student_id=$2::uuid AND c.year_id=$3::uuid
		)
		SELECT count(DISTINCT t.subject_id) FROM teach t JOIN sc ON sc.id=t.class_id WHERE t.org_id=$1::uuid`,
		orgID, studentID, academicYearID).Scan(&n)
	return n, pgxerr.Map(err)
}

func (r *PostgresRepository) PeerAverages(ctx context.Context, orgID, classID string) ([]biz.PeerAverage, error) {
	rows, err := r.pool.Query(ctx, `SELECT g.student_id::text, AVG(g.score)
		FROM grade g JOIN exam a ON a.id=g.exam_id AND a.org_id=g.org_id
		WHERE g.org_id=$1::uuid AND a.class_id=$2::uuid
		GROUP BY g.student_id ORDER BY 1`, orgID, classID)
	if err != nil {
		return nil, pgxerr.Map(err)
	}
	defer rows.Close()
	out := make([]biz.PeerAverage, 0)
	for rows.Next() {
		var p biz.PeerAverage
		if err := rows.Scan(&p.StudentID, &p.Average); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func (r *PostgresRepository) ExportClasses(ctx context.Context, orgID, schoolID string) ([]biz.ExportClass, error) {
	rows, err := r.pool.Query(ctx, `SELECT id::text, name FROM cls WHERE org_id=$1::uuid AND school_id=$2::uuid ORDER BY name, id`, orgID, schoolID)
	if err != nil {
		return nil, pgxerr.Map(err)
	}
	defer rows.Close()
	out := make([]biz.ExportClass, 0)
	for rows.Next() {
		var c biz.ExportClass
		if err := rows.Scan(&c.ID, &c.Name); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

const examCols = `id::text, org_id::text, school_id::text, class_id::text, COALESCE(subject_id::text,''),
	year_id::text, title, assessment_type, category, max_score,
	COALESCE(to_char(assessment_date,'YYYY-MM-DD'),''), COALESCE(parent_assessment_id::text,''),
	COALESCE(created_by::text,''), created_at, updated_at`

func scanExam(row pgx.Row) (*biz.Assessment, error) {
	a := &biz.Assessment{}
	if err := row.Scan(&a.ID, &a.OrgID, &a.SchoolID, &a.ClassID, &a.SubjectID,
		&a.AcademicYearID, &a.Title, &a.AssessmentType, &a.Category, &a.MaxScore,
		&a.AssessmentDate, &a.ParentAssessmentID, &a.CreatedBy, &a.CreatedAt, &a.UpdatedAt); err != nil {
		return nil, pgxerr.Map(err)
	}
	return a, nil
}

func (r *PostgresRepository) ListAssessments(ctx context.Context, orgID string, in biz.ListAssessmentsInput) ([]*biz.Assessment, error) {
	rows, err := r.pool.Query(ctx, `SELECT `+examCols+` FROM exam
		WHERE org_id=$1::uuid AND ($2='' OR class_id::text=$2) AND ($3='' OR year_id::text=$3)
		ORDER BY created_at DESC, id LIMIT 100`, orgID, in.ClassID, in.AcademicYearID)
	if err != nil {
		return nil, pgxerr.Map(err)
	}
	defer rows.Close()
	out := make([]*biz.Assessment, 0)
	for rows.Next() {
		a, err := scanExam(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

func (r *PostgresRepository) GetAssessment(ctx context.Context, orgID, id string) (*biz.Assessment, error) {
	a, err := scanExam(r.pool.QueryRow(ctx, `SELECT `+examCols+` FROM exam WHERE id=$1::uuid AND org_id=$2::uuid`, id, orgID))
	if err != nil {
		return nil, fmt.Errorf("get assessment: %w", err)
	}
	return a, nil
}

func (r *PostgresRepository) RemedialExists(ctx context.Context, orgID, assessmentID string) (bool, error) {
	var exists bool
	err := r.pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM exam WHERE org_id=$1::uuid AND parent_assessment_id=$2::uuid)`, orgID, assessmentID).Scan(&exists)
	return exists, pgxerr.Map(err)
}

func (r *PostgresRepository) CountSubjectRemedials(ctx context.Context, orgID, classID, subjectID string) (int, error) {
	var n int
	err := r.pool.QueryRow(ctx, `SELECT count(*) FROM exam WHERE org_id=$1::uuid AND category='remedial' AND class_id=$2::uuid AND subject_id=$3::uuid`, orgID, classID, subjectID).Scan(&n)
	return n, pgxerr.Map(err)
}

func (r *PostgresRepository) CreateAssessment(ctx context.Context, a *biz.Assessment) error {
	_, err := r.pool.Exec(ctx, `INSERT INTO exam
		(id, org_id, school_id, class_id, subject_id, year_id, title, assessment_type, category, max_score,
		 assessment_date, parent_assessment_id, created_by, created_at, updated_at)
		VALUES ($1::uuid,$2::uuid,$3::uuid,$4::uuid,NULLIF($5,'')::uuid,$6::uuid,$7,$8,$9,$10,
		 NULLIF($11,'')::date,NULLIF($12,'')::uuid,NULLIF($13,'')::uuid,$14,$15)`,
		a.ID, a.OrgID, a.SchoolID, a.ClassID, a.SubjectID, a.AcademicYearID, a.Title, a.AssessmentType,
		a.Category, a.MaxScore, a.AssessmentDate, a.ParentAssessmentID, a.CreatedBy, a.CreatedAt, a.UpdatedAt)
	if err != nil {
		return fmt.Errorf("create assessment: %w", pgxerr.Map(err))
	}
	return nil
}

func (r *PostgresRepository) ListGrades(ctx context.Context, orgID, assessmentID string) ([]*biz.Grade, error) {
	rows, err := r.pool.Query(ctx, `SELECT id::text, org_id::text, exam_id::text, student_id::text, score,
		comment, COALESCE(graded_by::text,''), created_at, updated_at
		FROM grade WHERE org_id=$1::uuid AND exam_id=$2::uuid ORDER BY student_id`, orgID, assessmentID)
	if err != nil {
		return nil, pgxerr.Map(err)
	}
	defer rows.Close()
	out := make([]*biz.Grade, 0)
	for rows.Next() {
		g := &biz.Grade{}
		if err := rows.Scan(&g.ID, &g.OrgID, &g.AssessmentID, &g.StudentID, &g.Score, &g.Comment, &g.GradedBy, &g.CreatedAt, &g.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, g)
	}
	return out, rows.Err()
}

func (r *PostgresRepository) UpsertGrade(ctx context.Context, g *biz.Grade) error {
	_, err := r.pool.Exec(ctx, `INSERT INTO grade
		(id, org_id, exam_id, student_id, score, comment, graded_by, created_at, updated_at)
		VALUES ($1::uuid,$2::uuid,$3::uuid,$4::uuid,$5,$6,NULLIF($7,'')::uuid,$8,$9)
		ON CONFLICT (exam_id, student_id) DO UPDATE SET
			score=EXCLUDED.score, comment=EXCLUDED.comment, graded_by=EXCLUDED.graded_by, updated_at=EXCLUDED.updated_at`,
		g.ID, g.OrgID, g.AssessmentID, g.StudentID, g.Score, g.Comment, g.GradedBy, g.CreatedAt, g.UpdatedAt)
	return pgxerr.Map(err)
}

func (r *PostgresRepository) StudentGradeRows(ctx context.Context, orgID, studentID string) ([]biz.GradeRow, error) {
	rows, err := r.pool.Query(ctx, `SELECT COALESCE(a.subject_id::text,''), COALESCE(s.name,'Mapel'), a.category, g.score
		FROM grade g JOIN exam a ON a.id=g.exam_id AND a.org_id=g.org_id
		LEFT JOIN subj s ON s.id=a.subject_id AND s.org_id=g.org_id
		WHERE g.org_id=$1::uuid AND g.student_id=$2::uuid
		ORDER BY a.created_at, g.created_at`, orgID, studentID)
	if err != nil {
		return nil, pgxerr.Map(err)
	}
	defer rows.Close()
	out := make([]biz.GradeRow, 0)
	for rows.Next() {
		var row biz.GradeRow
		if err := rows.Scan(&row.SubjectID, &row.SubjectName, &row.Category, &row.Score); err != nil {
			return nil, err
		}
		if row.Category == "" {
			row.Category = "daily"
		}
		out = append(out, row)
	}
	return out, rows.Err()
}

func (r *PostgresRepository) StudentGradeAverages(ctx context.Context, orgID, studentID string) ([]biz.GradeAverage, error) {
	rows, err := r.pool.Query(ctx, `SELECT COALESCE(s.name, a.title) AS label, AVG(g.score) AS value
		FROM grade g JOIN exam a ON a.id=g.exam_id AND a.org_id=g.org_id
		LEFT JOIN subj s ON s.id=a.subject_id AND s.org_id=g.org_id
		WHERE g.org_id=$1::uuid AND g.student_id=$2::uuid
		GROUP BY COALESCE(s.name, a.title)
		ORDER BY max(g.updated_at) DESC, label LIMIT 6`, orgID, studentID)
	if err != nil {
		return nil, pgxerr.Map(err)
	}
	defer rows.Close()
	out := make([]biz.GradeAverage, 0)
	for rows.Next() {
		var row biz.GradeAverage
		if err := rows.Scan(&row.Label, &row.Value); err != nil {
			return nil, err
		}
		out = append(out, row)
	}
	return out, rows.Err()
}

const cardCols = `id::text, org_id::text, school_id::text, student_id::text, year_id::text, status,
	final_average, payload_json::text, COALESCE(to_char(published_at AT TIME ZONE 'UTC','YYYY-MM-DD"T"HH24:MI:SS"Z"'),''),
	COALESCE(published_by::text,''), created_at, updated_at`

func scanCard(row pgx.Row) (*biz.ReportCard, error) {
	rc := &biz.ReportCard{}
	if err := row.Scan(&rc.ID, &rc.OrgID, &rc.SchoolID, &rc.StudentID, &rc.AcademicYearID,
		&rc.Status, &rc.FinalAverage, &rc.PayloadJSON, &rc.PublishedAt, &rc.PublishedBy,
		&rc.CreatedAt, &rc.UpdatedAt); err != nil {
		return nil, pgxerr.Map(err)
	}
	return rc, nil
}

func (r *PostgresRepository) ListReportCards(ctx context.Context, orgID, studentID, academicYearID string) ([]*biz.ReportCard, error) {
	rows, err := r.pool.Query(ctx, `SELECT `+cardCols+` FROM card
		WHERE org_id=$1::uuid AND ($2='' OR student_id::text=$2) AND ($3='' OR year_id::text=$3)
		ORDER BY created_at DESC, id`, orgID, studentID, academicYearID)
	if err != nil {
		return nil, pgxerr.Map(err)
	}
	defer rows.Close()
	out := make([]*biz.ReportCard, 0)
	for rows.Next() {
		rc, err := scanCard(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, rc)
	}
	return out, rows.Err()
}

func (r *PostgresRepository) GetReportCard(ctx context.Context, orgID, id string) (*biz.ReportCard, error) {
	rc, err := scanCard(r.pool.QueryRow(ctx, `SELECT `+cardCols+` FROM card WHERE id=$1::uuid AND org_id=$2::uuid`, id, orgID))
	if err != nil {
		return nil, fmt.Errorf("get report card: %w", err)
	}
	return rc, nil
}

func (r *PostgresRepository) CreateReportCard(ctx context.Context, rc *biz.ReportCard) error {
	payload := strings.TrimSpace(rc.PayloadJSON)
	if payload == "" {
		payload = "{}"
	}
	_, err := r.pool.Exec(ctx, `INSERT INTO card
		(id, org_id, school_id, student_id, year_id, status, final_average, payload_json,
		 published_at, published_by, created_at, updated_at)
		VALUES ($1::uuid,$2::uuid,$3::uuid,$4::uuid,$5::uuid,$6,$7,$8::jsonb,
		 NULLIF($9,'')::timestamptz,NULLIF($10,'')::uuid,$11,$12)`,
		rc.ID, rc.OrgID, rc.SchoolID, rc.StudentID, rc.AcademicYearID, rc.Status, rc.FinalAverage, payload,
		rc.PublishedAt, rc.PublishedBy, rc.CreatedAt, rc.UpdatedAt)
	if err != nil {
		return fmt.Errorf("create report card: %w", pgxerr.Map(err))
	}
	return nil
}

func (r *PostgresRepository) PublishReportCard(ctx context.Context, orgID, id, userID, publishedAt, updatedAt string) (*biz.ReportCard, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	tag, err := tx.Exec(ctx, `UPDATE card SET status='published', published_at=NULLIF($3,'')::timestamptz,
		published_by=NULLIF($4,'')::uuid, updated_at=COALESCE(NULLIF($5,'')::timestamptz, now())
		WHERE id=$1::uuid AND org_id=$2::uuid`, id, orgID, publishedAt, userID, updatedAt)
	if err != nil {
		return nil, pgxerr.Map(err)
	}
	if tag.RowsAffected() == 0 {
		return nil, repoerr.ErrNotFound
	}
	rc, err := scanCard(tx.QueryRow(ctx, `SELECT `+cardCols+` FROM card WHERE id=$1::uuid AND org_id=$2::uuid`, id, orgID))
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return rc, nil
}

var _ = time.Now
