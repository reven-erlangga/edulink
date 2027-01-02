package data

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/edulink/academic/internal/feature/assignments/biz"
	"github.com/edulink/academic/internal/shared/pgxerr"
	"github.com/edulink/academic/internal/shared/repoerr"
)

// PostgresRepository persists assignments, submissions, materials, and videos.
type PostgresRepository struct {
	pool *pgxpool.Pool
}

// NewPostgresRepository wraps a shared PostgreSQL pool.
func NewPostgresRepository(pool *pgxpool.Pool) *PostgresRepository {
	return &PostgresRepository{pool: pool}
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

// StudentClassIDs derives class membership from recorded grades because this
// service does not own enrollment data.
func (r *PostgresRepository) StudentClassIDs(ctx context.Context, orgID, studentID string) ([]string, error) {
	rows, err := r.pool.Query(ctx, `SELECT DISTINCT c.id::text
		FROM grade g JOIN exam a ON a.id=g.exam_id AND a.org_id=g.org_id
		JOIN cls c ON c.id=a.class_id AND c.org_id=g.org_id
		WHERE g.org_id=$1::uuid AND g.student_id=$2::uuid ORDER BY 1`, orgID, studentID)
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

func (r *PostgresRepository) ClassTeacherAssigned(ctx context.Context, orgID, classID, userID string) (bool, error) {
	var exists bool
	err := r.pool.QueryRow(ctx, `SELECT EXISTS(
		SELECT 1 FROM cls c WHERE c.id=$2::uuid AND c.org_id=$1::uuid AND (
			c.homeroom_teacher_id=$3::uuid
			OR EXISTS (SELECT 1 FROM teach t WHERE t.org_id=$1::uuid AND t.class_id=c.id AND t.teacher_id=$3::uuid)
			OR EXISTS (SELECT 1 FROM slot s WHERE s.org_id=$1::uuid AND s.class_id=c.id AND s.teacher_id=$3::uuid)
		))`, orgID, classID, userID).Scan(&exists)
	if err != nil {
		return false, pgxerr.Map(err)
	}
	return exists, nil
}

func (r *PostgresRepository) ClassRosterStudents(ctx context.Context, orgID, classID string) ([]*biz.RosterStudentRef, error) {
	rows, err := r.pool.Query(ctx, `SELECT student_id::text, COALESCE(user_id::text,'') FROM roll
		WHERE org_id=$1::uuid AND class_id=$2::uuid ORDER BY student_id`, orgID, classID)
	if err != nil {
		return nil, pgxerr.Map(err)
	}
	defer rows.Close()
	out := make([]*biz.RosterStudentRef, 0)
	for rows.Next() {
		ref := &biz.RosterStudentRef{}
		if err := rows.Scan(&ref.StudentID, &ref.UserID); err != nil {
			return nil, err
		}
		out = append(out, ref)
	}
	return out, rows.Err()
}

const taskCols = `id::text, org_id::text, school_id::text, class_id::text, COALESCE(subject_id::text,''),
	COALESCE(teacher_id::text,''), title, description,
	COALESCE(to_char(due_at AT TIME ZONE 'UTC','YYYY-MM-DD"T"HH24:MI:SS"Z"'),''),
	max_score, status, attachment_url, created_at, updated_at`

func scanTask(row pgx.Row) (*biz.Assignment, error) {
	a := &biz.Assignment{}
	if err := row.Scan(&a.ID, &a.OrgID, &a.SchoolID, &a.ClassID, &a.SubjectID, &a.TeacherID,
		&a.Title, &a.Description, &a.DueAt, &a.MaxScore, &a.Status, &a.AttachmentURL,
		&a.CreatedAt, &a.UpdatedAt); err != nil {
		return nil, pgxerr.Map(err)
	}
	return a, nil
}

func (r *PostgresRepository) ListAssignments(ctx context.Context, orgID string, in biz.ListAssignmentsInput) ([]*biz.Assignment, error) {
	limit := int(in.Limit)
	if limit <= 0 {
		limit = 100
	}
	if limit > 500 {
		limit = 500
	}
	offset := int(in.Offset)
	if offset < 0 {
		offset = 0
	}
	rows, err := r.pool.Query(ctx, `SELECT `+taskCols+` FROM task
		WHERE org_id=$1::uuid AND ($2='' OR class_id::text=$2)
		ORDER BY created_at DESC, id LIMIT $3 OFFSET $4`, orgID, in.ClassID, limit, offset)
	if err != nil {
		return nil, pgxerr.Map(err)
	}
	defer rows.Close()
	out := make([]*biz.Assignment, 0)
	for rows.Next() {
		a, err := scanTask(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

func (r *PostgresRepository) GetAssignment(ctx context.Context, orgID, id string) (*biz.Assignment, error) {
	a, err := scanTask(r.pool.QueryRow(ctx, `SELECT `+taskCols+` FROM task WHERE id=$1::uuid AND org_id=$2::uuid`, id, orgID))
	if err != nil {
		return nil, fmt.Errorf("get assignment: %w", err)
	}
	return a, nil
}

func (r *PostgresRepository) CreateAssignment(ctx context.Context, a *biz.Assignment) error {
	_, err := r.pool.Exec(ctx, `INSERT INTO task
		(id, org_id, school_id, class_id, subject_id, teacher_id, title, description, due_at,
		 max_score, status, attachment_url, created_at, updated_at)
		VALUES ($1::uuid,$2::uuid,$3::uuid,$4::uuid,NULLIF($5,'')::uuid,NULLIF($6,'')::uuid,
		 $7,$8,NULLIF($9,'')::timestamptz,$10,$11,$12,$13,$14)`,
		a.ID, a.OrgID, a.SchoolID, a.ClassID, a.SubjectID, a.TeacherID, a.Title, a.Description,
		a.DueAt, a.MaxScore, a.Status, a.AttachmentURL, a.CreatedAt, a.UpdatedAt)
	if err != nil {
		return fmt.Errorf("create assignment: %w", pgxerr.Map(err))
	}
	return nil
}

func (r *PostgresRepository) ListStudentAssignments(ctx context.Context, orgID, studentID string, classIDs []string) ([]*biz.StudentAssignment, error) {
	if len(classIDs) == 0 {
		return []*biz.StudentAssignment{}, nil
	}
	rows, err := r.pool.Query(ctx, `SELECT t.id::text, t.class_id::text, t.title, t.description,
			COALESCE(to_char(t.due_at AT TIME ZONE 'UTC','YYYY-MM-DD"T"HH24:MI:SS"Z"'),''),
			t.max_score, t.status, (w.id IS NOT NULL), w.score, COALESCE(w.feedback,''),
			COALESCE(to_char(w.submitted_at AT TIME ZONE 'UTC','YYYY-MM-DD"T"HH24:MI:SS"Z"'),''), t.created_at
		FROM task t
		LEFT JOIN work w ON w.task_id=t.id AND w.org_id=t.org_id AND w.student_id=$2::uuid
		WHERE t.org_id=$1::uuid AND t.class_id = ANY($3::uuid[])
		ORDER BY t.due_at DESC NULLS LAST, t.created_at DESC, t.id LIMIT 100`, orgID, studentID, classIDs)
	if err != nil {
		return nil, pgxerr.Map(err)
	}
	defer rows.Close()
	out := make([]*biz.StudentAssignment, 0)
	for rows.Next() {
		row := &biz.StudentAssignment{}
		var score sql.NullFloat64
		if err := rows.Scan(&row.ID, &row.ClassID, &row.Title, &row.Description, &row.DueAt,
			&row.MaxScore, &row.Status, &row.Submitted, &score, &row.Feedback, &row.SubmittedAt, &row.CreatedAt); err != nil {
			return nil, err
		}
		if score.Valid {
			v := score.Float64
			row.Score = &v
		}
		out = append(out, row)
	}
	return out, rows.Err()
}

const workCols = `w.id::text, w.org_id::text, w.school_id::text, w.task_id::text, w.student_id::text,
	COALESCE(w.content,''), COALESCE(w.attachment_url,''), w.score, COALESCE(w.feedback,''),
	w.submitted_at, w.graded_at, COALESCE(w.graded_by::text,''), t.due_at, t.max_score, w.created_at, w.updated_at`

type workScanner interface {
	Scan(dest ...any) error
}

func scanWork(row workScanner) (*biz.Submission, error) {
	s := &biz.Submission{}
	var score sql.NullFloat64
	var gradedAt, dueAt sql.NullTime
	if err := row.Scan(&s.ID, &s.OrgID, &s.SchoolID, &s.AssignmentID, &s.StudentID,
		&s.Content, &s.AttachmentURL, &score, &s.Feedback, &s.SubmittedAt, &gradedAt,
		&s.GradedBy, &dueAt, &s.AssignmentMaxScore, &s.CreatedAt, &s.UpdatedAt); err != nil {
		return nil, pgxerr.Map(err)
	}
	if score.Valid {
		v := score.Float64
		s.Score = &v
	}
	if gradedAt.Valid {
		v := gradedAt.Time.UTC()
		s.GradedAt = &v
	}
	if dueAt.Valid {
		v := dueAt.Time.UTC()
		s.DueAt = &v
	}
	return s, nil
}

const workSelect = `SELECT ` + workCols + ` FROM work w JOIN task t ON t.id=w.task_id AND t.org_id=w.org_id`

func (r *PostgresRepository) ListSubmissions(ctx context.Context, orgID, assignmentID, studentID string) ([]*biz.Submission, error) {
	rows, err := r.pool.Query(ctx, workSelect+`
		WHERE w.org_id=$1::uuid AND w.task_id=$2::uuid AND ($3='' OR w.student_id::text=$3)
		ORDER BY w.submitted_at ASC, w.id`, orgID, assignmentID, studentID)
	if err != nil {
		return nil, pgxerr.Map(err)
	}
	defer rows.Close()
	out := make([]*biz.Submission, 0)
	for rows.Next() {
		s, err := scanWork(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

func (r *PostgresRepository) GetSubmission(ctx context.Context, orgID, id string) (*biz.Submission, error) {
	s, err := scanWork(r.pool.QueryRow(ctx, workSelect+` WHERE w.id=$1::uuid AND w.org_id=$2::uuid`, id, orgID))
	if err != nil {
		return nil, fmt.Errorf("get submission: %w", err)
	}
	return s, nil
}

func (r *PostgresRepository) GetSubmissionByAssignmentStudent(ctx context.Context, orgID, assignmentID, studentID string) (*biz.Submission, error) {
	s, err := scanWork(r.pool.QueryRow(ctx, workSelect+` WHERE w.org_id=$1::uuid AND w.task_id=$2::uuid AND w.student_id=$3::uuid`, orgID, assignmentID, studentID))
	if err != nil {
		return nil, fmt.Errorf("get submission by student: %w", err)
	}
	return s, nil
}

func (r *PostgresRepository) CreateSubmission(ctx context.Context, s *biz.Submission) error {
	_, err := r.pool.Exec(ctx, `INSERT INTO work
		(id, org_id, school_id, task_id, student_id, content, attachment_url, score, feedback,
		 submitted_at, graded_at, graded_by, created_at, updated_at)
		VALUES ($1::uuid,$2::uuid,$3::uuid,$4::uuid,$5::uuid,$6,$7,$8,$9,$10,$11,NULLIF($12,'')::uuid,$13,$14)`,
		s.ID, s.OrgID, s.SchoolID, s.AssignmentID, s.StudentID, s.Content, s.AttachmentURL,
		s.Score, s.Feedback, s.SubmittedAt, s.GradedAt, s.GradedBy, s.CreatedAt, s.UpdatedAt)
	if err != nil {
		return fmt.Errorf("create submission: %w", pgxerr.Map(err))
	}
	return nil
}

func (r *PostgresRepository) UpdateSubmission(ctx context.Context, orgID, id, content, attachmentURL string, submittedAt time.Time) error {
	tag, err := r.pool.Exec(ctx, `UPDATE work SET content=$3, attachment_url=$4, submitted_at=$5, updated_at=$5
		WHERE id=$1::uuid AND org_id=$2::uuid`, id, orgID, content, attachmentURL, submittedAt)
	if err != nil {
		return pgxerr.Map(err)
	}
	if tag.RowsAffected() == 0 {
		return repoerr.ErrNotFound
	}
	return nil
}

func (r *PostgresRepository) GradeSubmission(ctx context.Context, orgID, id string, score float64, feedback string, gradedAt time.Time, gradedBy string) (*biz.Submission, error) {
	tag, err := r.pool.Exec(ctx, `UPDATE work SET score=$3, feedback=$4, graded_at=$5,
		graded_by=NULLIF($6,'')::uuid, updated_at=$5 WHERE id=$1::uuid AND org_id=$2::uuid`,
		id, orgID, score, feedback, gradedAt, gradedBy)
	if err != nil {
		return nil, pgxerr.Map(err)
	}
	if tag.RowsAffected() == 0 {
		return nil, repoerr.ErrNotFound
	}
	return r.GetSubmission(ctx, orgID, id)
}

func (r *PostgresRepository) ListMySubmissions(ctx context.Context, orgID, studentID, assignmentID string) ([]*biz.Submission, error) {
	rows, err := r.pool.Query(ctx, workSelect+`
		WHERE w.org_id=$1::uuid AND w.student_id=$2::uuid AND ($3='' OR w.task_id::text=$3)
		ORDER BY w.submitted_at DESC, w.id LIMIT 100`, orgID, studentID, assignmentID)
	if err != nil {
		return nil, pgxerr.Map(err)
	}
	defer rows.Close()
	out := make([]*biz.Submission, 0)
	for rows.Next() {
		s, err := scanWork(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

const matCols = `id::text, org_id::text, school_id::text, class_id::text, COALESCE(subject_id::text,''),
	COALESCE(teacher_id::text,''), title, description, url, COALESCE(video_id::text,''), created_at, updated_at`

func scanMaterial(row pgx.Row) (*biz.Material, error) {
	m := &biz.Material{}
	if err := row.Scan(&m.ID, &m.OrgID, &m.SchoolID, &m.ClassID, &m.SubjectID, &m.TeacherID,
		&m.Title, &m.Description, &m.URL, &m.VideoID, &m.CreatedAt, &m.UpdatedAt); err != nil {
		return nil, pgxerr.Map(err)
	}
	return m, nil
}

func (r *PostgresRepository) ListMaterials(ctx context.Context, orgID, classID string) ([]*biz.Material, error) {
	rows, err := r.pool.Query(ctx, `SELECT `+matCols+` FROM mat
		WHERE org_id=$1::uuid AND ($2='' OR class_id::text=$2)
		ORDER BY created_at DESC, id LIMIT 100`, orgID, classID)
	if err != nil {
		return nil, pgxerr.Map(err)
	}
	defer rows.Close()
	out := make([]*biz.Material, 0)
	for rows.Next() {
		m, err := scanMaterial(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

func (r *PostgresRepository) GetMaterial(ctx context.Context, orgID, id string) (*biz.Material, error) {
	m, err := scanMaterial(r.pool.QueryRow(ctx, `SELECT `+matCols+` FROM mat WHERE id=$1::uuid AND org_id=$2::uuid`, id, orgID))
	if err != nil {
		return nil, fmt.Errorf("get material: %w", pgxerr.Map(err))
	}
	return m, nil
}

func (r *PostgresRepository) ListAttachments(ctx context.Context, orgID string, materialIDs []string) ([]*biz.MaterialAttachment, error) {
	if len(materialIDs) == 0 {
		return []*biz.MaterialAttachment{}, nil
	}
	rows, err := r.pool.Query(ctx, `SELECT id::text, org_id::text, school_id::text, material_id::text,
		key, name, mime, size_bytes, created_at
		FROM file WHERE org_id=$1::uuid AND material_id = ANY($2::uuid[])
		ORDER BY created_at ASC, id`, orgID, materialIDs)
	if err != nil {
		return nil, pgxerr.Map(err)
	}
	defer rows.Close()
	out := make([]*biz.MaterialAttachment, 0)
	for rows.Next() {
		a := &biz.MaterialAttachment{}
		if err := rows.Scan(&a.ID, &a.OrgID, &a.SchoolID, &a.MaterialID, &a.Key, &a.Name, &a.Mime, &a.SizeBytes, &a.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

func (r *PostgresRepository) CreateMaterial(ctx context.Context, material *biz.Material, attachments []*biz.MaterialAttachment) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	_, err = tx.Exec(ctx, `INSERT INTO mat
		(id, org_id, school_id, class_id, subject_id, teacher_id, title, description, url, video_id, created_at, updated_at)
		VALUES ($1::uuid,$2::uuid,$3::uuid,$4::uuid,NULLIF($5,'')::uuid,NULLIF($6,'')::uuid,
		 $7,$8,$9,NULLIF($10,'')::uuid,$11,$12)`,
		material.ID, material.OrgID, material.SchoolID, material.ClassID, material.SubjectID,
		material.TeacherID, material.Title, material.Description, material.URL, material.VideoID,
		material.CreatedAt, material.UpdatedAt)
	if err != nil {
		return fmt.Errorf("create material: %w", pgxerr.Map(err))
	}
	for _, a := range attachments {
		if _, err := tx.Exec(ctx, `INSERT INTO file
			(id, org_id, school_id, material_id, key, name, mime, size_bytes, created_at)
			VALUES ($1::uuid,$2::uuid,$3::uuid,$4::uuid,$5,$6,$7,$8,$9)`,
			a.ID, a.OrgID, a.SchoolID, a.MaterialID, a.Key, a.Name, a.Mime, a.SizeBytes, a.CreatedAt); err != nil {
			return fmt.Errorf("create material attachment: %w", pgxerr.Map(err))
		}
	}
	return tx.Commit(ctx)
}

func (r *PostgresRepository) DeleteMaterial(ctx context.Context, orgID, id string) ([]string, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	rows, err := tx.Query(ctx, `SELECT f.key FROM file f JOIN mat m ON m.id=f.material_id AND m.org_id=f.org_id
		WHERE f.org_id=$1::uuid AND f.material_id=$2::uuid ORDER BY f.created_at, f.id`, orgID, id)
	if err != nil {
		return nil, pgxerr.Map(err)
	}
	keys := make([]string, 0)
	for rows.Next() {
		var key string
		if err := rows.Scan(&key); err != nil {
			rows.Close()
			return nil, err
		}
		keys = append(keys, key)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM mat WHERE id=$1::uuid AND org_id=$2::uuid`, id, orgID); err != nil {
		return nil, pgxerr.Map(err)
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return keys, nil
}

const vidCols = `id::text, org_id::text, school_id::text, class_id::text, COALESCE(subject_id::text,''),
	COALESCE(teacher_id::text,''), title, description, original_filename, source_mime, source_key,
	status, error_message, duration_seconds, width, height, size_bytes, hls_prefix, thumbnail_key,
	renditions::text, segments_count, segment_seconds, processing_ms, created_at, updated_at`

func scanVideo(row pgx.Row) (*biz.LearningVideo, error) {
	v := &biz.LearningVideo{}
	var duration sql.NullFloat64
	var width, height, processing sql.NullInt32
	if err := row.Scan(&v.ID, &v.OrgID, &v.SchoolID, &v.ClassID, &v.SubjectID, &v.TeacherID,
		&v.Title, &v.Description, &v.OriginalFilename, &v.SourceMime, &v.SourceKey,
		&v.Status, &v.ErrorMessage, &duration, &width, &height, &v.SizeBytes, &v.HLSPrefix,
		&v.ThumbnailKey, &v.RenditionsJSON, &v.SegmentsCount, &v.SegmentSeconds, &processing,
		&v.CreatedAt, &v.UpdatedAt); err != nil {
		return nil, pgxerr.Map(err)
	}
	if duration.Valid {
		x := duration.Float64
		v.DurationSeconds = &x
	}
	if width.Valid {
		x := int(width.Int32)
		v.Width = &x
	}
	if height.Valid {
		x := int(height.Int32)
		v.Height = &x
	}
	if processing.Valid {
		x := int(processing.Int32)
		v.ProcessingMs = &x
	}
	return v, nil
}

func (r *PostgresRepository) ListVideos(ctx context.Context, orgID string, in biz.ListVideosInput) ([]*biz.LearningVideo, error) {
	rows, err := r.pool.Query(ctx, `SELECT `+vidCols+` FROM vid
		WHERE org_id=$1::uuid AND ($2='' OR class_id::text=$2)
		  AND ($3='' OR lower(status)=lower($3))
		ORDER BY created_at DESC, id LIMIT 100`, orgID, in.ClassID, strings.TrimSpace(in.Status))
	if err != nil {
		return nil, pgxerr.Map(err)
	}
	defer rows.Close()
	out := make([]*biz.LearningVideo, 0)
	for rows.Next() {
		v, err := scanVideo(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

func (r *PostgresRepository) GetVideo(ctx context.Context, orgID, id string) (*biz.LearningVideo, error) {
	v, err := scanVideo(r.pool.QueryRow(ctx, `SELECT `+vidCols+` FROM vid WHERE id=$1::uuid AND org_id=$2::uuid`, id, orgID))
	if err != nil {
		return nil, fmt.Errorf("get video: %w", pgxerr.Map(err))
	}
	return v, nil
}

func (r *PostgresRepository) UpdateVideo(ctx context.Context, orgID, id, title, description string, updatedAt time.Time) (*biz.LearningVideo, error) {
	tag, err := r.pool.Exec(ctx, `UPDATE vid SET title=$3, description=$4, updated_at=$5
		WHERE id=$1::uuid AND org_id=$2::uuid`, id, orgID, title, description, updatedAt)
	if err != nil {
		return nil, pgxerr.Map(err)
	}
	if tag.RowsAffected() == 0 {
		return nil, repoerr.ErrNotFound
	}
	return r.GetVideo(ctx, orgID, id)
}

func (r *PostgresRepository) DeleteVideo(ctx context.Context, orgID, id string) (bool, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return false, err
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `UPDATE mat SET video_id=NULL, updated_at=now() WHERE org_id=$1::uuid AND video_id=$2::uuid`, orgID, id); err != nil {
		return false, pgxerr.Map(err)
	}
	tag, err := tx.Exec(ctx, `DELETE FROM vid WHERE id=$1::uuid AND org_id=$2::uuid`, id, orgID)
	if err != nil {
		return false, pgxerr.Map(err)
	}
	if err := tx.Commit(ctx); err != nil {
		return false, err
	}
	return tag.RowsAffected() > 0, nil
}

var _ = pgx.ErrNoRows
