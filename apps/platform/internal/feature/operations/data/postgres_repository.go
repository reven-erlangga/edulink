package data

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/edulink/platform/internal/feature/operations/biz"
	"github.com/edulink/platform/internal/shared/pgxerr"
	"github.com/edulink/platform/internal/shared/repoerr"
)

// PostgresRepository persists operations entities in PostgreSQL.
type PostgresRepository struct {
	pool *pgxpool.Pool
}

// NewPostgresRepository wraps a shared PostgreSQL pool.
func NewPostgresRepository(pool *pgxpool.Pool) *PostgresRepository {
	return &PostgresRepository{pool: pool}
}

type scanner interface {
	Scan(dest ...any) error
}

// --- PPDB ---

const ppdbColumns = `id::text, registration_no, full_name, COALESCE(nisn,''), parent_name,
	parent_phone, COALESCE(previous_school,''), COALESCE(target_grade,''), status,
	COALESCE(converted_student_id::text,''), created_at, updated_at`

func (r *PostgresRepository) CreatePpdb(ctx context.Context, app *biz.PpdbApplication) error {
	_, err := r.pool.Exec(ctx,
		`INSERT INTO ppdb_applications (id, registration_no, full_name, nisn, parent_name, parent_phone,
			previous_school, target_grade, status, converted_student_id, created_at, updated_at)
		 VALUES ($1::uuid, $2, $3, NULLIF($4,''), $5, $6, NULLIF($7,''), NULLIF($8,''), $9,
			NULLIF($10,'')::uuid, $11, $12)`,
		app.ID, app.RegistrationNo, app.FullName, app.NISN, app.ParentName, app.ParentPhone,
		app.PreviousSchool, app.TargetGrade, app.Status, app.ConvertedStudentID, app.CreatedAt, app.UpdatedAt,
	)
	if err != nil {
		return fmt.Errorf("insert ppdb application: %w", pgxerr.Map(err))
	}
	return nil
}

func (r *PostgresRepository) GetPpdb(ctx context.Context, id string) (*biz.PpdbApplication, error) {
	app, err := scanPpdb(r.pool.QueryRow(ctx, `SELECT `+ppdbColumns+` FROM ppdb_applications WHERE id = $1::uuid`, id))
	if err != nil {
		return nil, fmt.Errorf("get ppdb application: %w", pgxerr.Map(err))
	}
	return app, nil
}

func (r *PostgresRepository) ListPpdb(ctx context.Context, status string) ([]*biz.PpdbApplication, error) {
	rows, err := r.pool.Query(ctx,
		`SELECT `+ppdbColumns+` FROM ppdb_applications
		 WHERE ($1 = '' OR status = $1) ORDER BY created_at DESC, id ASC`, status)
	if err != nil {
		return nil, fmt.Errorf("list ppdb applications: %w", pgxerr.Map(err))
	}
	defer rows.Close()
	out := make([]*biz.PpdbApplication, 0)
	for rows.Next() {
		app, scanErr := scanPpdb(rows)
		if scanErr != nil {
			return nil, fmt.Errorf("scan ppdb application: %w", scanErr)
		}
		out = append(out, app)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate ppdb applications: %w", err)
	}
	return out, nil
}

func (r *PostgresRepository) UpdatePpdb(ctx context.Context, app *biz.PpdbApplication) error {
	tag, err := r.pool.Exec(ctx,
		`UPDATE ppdb_applications SET status = $2, converted_student_id = NULLIF($3,'')::uuid, updated_at = $4
		 WHERE id = $1::uuid`,
		app.ID, app.Status, app.ConvertedStudentID, app.UpdatedAt,
	)
	if err != nil {
		return fmt.Errorf("update ppdb application: %w", pgxerr.Map(err))
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("update ppdb application: %w", repoerr.ErrNotFound)
	}
	return nil
}

func scanPpdb(row scanner) (*biz.PpdbApplication, error) {
	var app biz.PpdbApplication
	if err := row.Scan(
		&app.ID, &app.RegistrationNo, &app.FullName, &app.NISN, &app.ParentName, &app.ParentPhone,
		&app.PreviousSchool, &app.TargetGrade, &app.Status, &app.ConvertedStudentID,
		&app.CreatedAt, &app.UpdatedAt,
	); err != nil {
		return nil, err
	}
	return &app, nil
}

// --- Staff attendance ---

const attendanceColumns = `id::text, user_id::text, to_char(attendance_date,'YYYY-MM-DD'),
	check_in_at, check_out_at, status, COALESCE(notes,''), created_at, updated_at`

func (r *PostgresRepository) GetStaffAttendance(ctx context.Context, userID, date string) (*biz.StaffAttendance, error) {
	rec, err := scanAttendance(r.pool.QueryRow(ctx,
		`SELECT `+attendanceColumns+` FROM staff_attendances WHERE user_id = $1::uuid AND attendance_date = $2::date`,
		userID, date,
	))
	if err != nil {
		return nil, fmt.Errorf("get staff attendance: %w", pgxerr.Map(err))
	}
	return rec, nil
}

func (r *PostgresRepository) CreateStaffAttendance(ctx context.Context, rec *biz.StaffAttendance) error {
	_, err := r.pool.Exec(ctx,
		`INSERT INTO staff_attendances (id, user_id, attendance_date, check_in_at, check_out_at, status, notes, created_at, updated_at)
		 VALUES ($1::uuid, $2::uuid, $3::date, $4, $5, $6, NULLIF($7,''), $8, $9)`,
		rec.ID, rec.UserID, rec.AttendanceDate, rec.CheckInAt, rec.CheckOutAt, rec.Status,
		rec.Notes, rec.CreatedAt, rec.UpdatedAt,
	)
	if err != nil {
		return fmt.Errorf("insert staff attendance: %w", pgxerr.Map(err))
	}
	return nil
}

func (r *PostgresRepository) UpdateStaffAttendance(ctx context.Context, rec *biz.StaffAttendance) error {
	tag, err := r.pool.Exec(ctx,
		`UPDATE staff_attendances SET check_in_at = $2, check_out_at = $3, status = $4,
			notes = NULLIF($5,''), updated_at = $6 WHERE id = $1::uuid`,
		rec.ID, rec.CheckInAt, rec.CheckOutAt, rec.Status, rec.Notes, rec.UpdatedAt,
	)
	if err != nil {
		return fmt.Errorf("update staff attendance: %w", pgxerr.Map(err))
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("update staff attendance: %w", repoerr.ErrNotFound)
	}
	return nil
}

func (r *PostgresRepository) ListStaffAttendances(ctx context.Context, filter biz.StaffAttendanceFilter) ([]*biz.StaffAttendance, error) {
	rows, err := r.pool.Query(ctx,
		`SELECT `+attendanceColumns+` FROM staff_attendances
		 WHERE ($1 = '' OR attendance_date = NULLIF($1,'')::date)
		   AND ($2 = '' OR user_id = NULLIF($2,'')::uuid)
		 ORDER BY attendance_date DESC, id ASC`,
		filter.Date, filter.UserID,
	)
	if err != nil {
		return nil, fmt.Errorf("list staff attendances: %w", pgxerr.Map(err))
	}
	defer rows.Close()
	out := make([]*biz.StaffAttendance, 0)
	for rows.Next() {
		rec, scanErr := scanAttendance(rows)
		if scanErr != nil {
			return nil, fmt.Errorf("scan staff attendance: %w", scanErr)
		}
		out = append(out, rec)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate staff attendances: %w", err)
	}
	return out, nil
}

func scanAttendance(row scanner) (*biz.StaffAttendance, error) {
	var rec biz.StaffAttendance
	var checkIn, checkOut pgtype.Timestamptz
	if err := row.Scan(
		&rec.ID, &rec.UserID, &rec.AttendanceDate, &checkIn, &checkOut,
		&rec.Status, &rec.Notes, &rec.CreatedAt, &rec.UpdatedAt,
	); err != nil {
		return nil, err
	}
	if checkIn.Valid {
		t := checkIn.Time
		rec.CheckInAt = &t
	}
	if checkOut.Valid {
		t := checkOut.Time
		rec.CheckOutAt = &t
	}
	return &rec, nil
}

// --- Teacher leaves ---

const leaveColumns = `id::text, user_id::text, to_char(start_date,'YYYY-MM-DD'),
	to_char(end_date,'YYYY-MM-DD'), leave_type, COALESCE(reason,''),
	COALESCE(substitute_teacher_id::text,''), status, created_at, updated_at`

func (r *PostgresRepository) CreateLeave(ctx context.Context, leave *biz.TeacherLeave) error {
	_, err := r.pool.Exec(ctx,
		`INSERT INTO teacher_leaves (id, user_id, start_date, end_date, leave_type, reason,
			substitute_teacher_id, status, created_at, updated_at)
		 VALUES ($1::uuid, $2::uuid, $3::date, $4::date, $5, NULLIF($6,''), NULLIF($7,'')::uuid, $8, $9, $10)`,
		leave.ID, leave.UserID, leave.StartDate, leave.EndDate, leave.LeaveType, leave.Reason,
		leave.SubstituteTeacherID, leave.Status, leave.CreatedAt, leave.UpdatedAt,
	)
	if err != nil {
		return fmt.Errorf("insert teacher leave: %w", pgxerr.Map(err))
	}
	return nil
}

func (r *PostgresRepository) GetLeave(ctx context.Context, id string) (*biz.TeacherLeave, error) {
	leave, err := scanLeave(r.pool.QueryRow(ctx, `SELECT `+leaveColumns+` FROM teacher_leaves WHERE id = $1::uuid`, id))
	if err != nil {
		return nil, fmt.Errorf("get teacher leave: %w", pgxerr.Map(err))
	}
	return leave, nil
}

func (r *PostgresRepository) ListLeaves(ctx context.Context, status string) ([]*biz.TeacherLeave, error) {
	rows, err := r.pool.Query(ctx,
		`SELECT `+leaveColumns+` FROM teacher_leaves WHERE ($1 = '' OR status = $1) ORDER BY created_at DESC, id ASC`,
		status,
	)
	if err != nil {
		return nil, fmt.Errorf("list teacher leaves: %w", pgxerr.Map(err))
	}
	defer rows.Close()
	out := make([]*biz.TeacherLeave, 0)
	for rows.Next() {
		leave, scanErr := scanLeave(rows)
		if scanErr != nil {
			return nil, fmt.Errorf("scan teacher leave: %w", scanErr)
		}
		out = append(out, leave)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate teacher leaves: %w", err)
	}
	return out, nil
}

func (r *PostgresRepository) UpdateLeave(ctx context.Context, leave *biz.TeacherLeave) error {
	tag, err := r.pool.Exec(ctx,
		`UPDATE teacher_leaves SET status = $2, updated_at = $3 WHERE id = $1::uuid`,
		leave.ID, leave.Status, leave.UpdatedAt,
	)
	if err != nil {
		return fmt.Errorf("update teacher leave: %w", pgxerr.Map(err))
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("update teacher leave: %w", repoerr.ErrNotFound)
	}
	return nil
}

func scanLeave(row scanner) (*biz.TeacherLeave, error) {
	var leave biz.TeacherLeave
	if err := row.Scan(
		&leave.ID, &leave.UserID, &leave.StartDate, &leave.EndDate, &leave.LeaveType, &leave.Reason,
		&leave.SubstituteTeacherID, &leave.Status, &leave.CreatedAt, &leave.UpdatedAt,
	); err != nil {
		return nil, err
	}
	return &leave, nil
}

// --- Extracurriculars ---

const extraColumns = `id::text, name, COALESCE(coach_user_id::text,''), COALESCE(schedule,''),
	COALESCE(description,''), created_at, updated_at`

func (r *PostgresRepository) CreateExtracurricular(ctx context.Context, item *biz.Extracurricular) error {
	_, err := r.pool.Exec(ctx,
		`INSERT INTO extracurriculars (id, name, coach_user_id, schedule, description, created_at, updated_at)
		 VALUES ($1::uuid, $2, NULLIF($3,'')::uuid, NULLIF($4,''), NULLIF($5,''), $6, $7)`,
		item.ID, item.Name, item.CoachUserID, item.Schedule, item.Description, item.CreatedAt, item.UpdatedAt,
	)
	if err != nil {
		return fmt.Errorf("insert extracurricular: %w", pgxerr.Map(err))
	}
	return nil
}

func (r *PostgresRepository) ListExtracurriculars(ctx context.Context) ([]*biz.Extracurricular, error) {
	rows, err := r.pool.Query(ctx, `SELECT `+extraColumns+` FROM extracurriculars ORDER BY created_at DESC, id ASC`)
	if err != nil {
		return nil, fmt.Errorf("list extracurriculars: %w", pgxerr.Map(err))
	}
	defer rows.Close()
	out := make([]*biz.Extracurricular, 0)
	for rows.Next() {
		var item biz.Extracurricular
		if err := rows.Scan(&item.ID, &item.Name, &item.CoachUserID, &item.Schedule, &item.Description, &item.CreatedAt, &item.UpdatedAt); err != nil {
			return nil, fmt.Errorf("scan extracurricular: %w", err)
		}
		out = append(out, &item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate extracurriculars: %w", err)
	}
	return out, nil
}

// --- Staff tasks ---

const taskColumns = `id::text, title, COALESCE(description,''), task_type, assignee_user_id::text,
	COALESCE(assigned_by::text,''), COALESCE(to_char(due_date,'YYYY-MM-DD'),''), status,
	completed_at, created_at, updated_at`

func (r *PostgresRepository) CreateTask(ctx context.Context, task *biz.StaffTask) error {
	_, err := r.pool.Exec(ctx,
		`INSERT INTO staff_tasks (id, title, description, task_type, assignee_user_id, assigned_by, due_date, status, completed_at, created_at, updated_at)
		 VALUES ($1::uuid, $2, NULLIF($3,''), $4, $5::uuid, NULLIF($6,'')::uuid, NULLIF($7,'')::date, $8, $9, $10, $11)`,
		task.ID, task.Title, task.Description, task.TaskType, task.AssigneeUserID, task.AssignedBy,
		task.DueDate, task.Status, task.CompletedAt, task.CreatedAt, task.UpdatedAt,
	)
	if err != nil {
		return fmt.Errorf("insert staff task: %w", pgxerr.Map(err))
	}
	return nil
}

func (r *PostgresRepository) GetTask(ctx context.Context, id string) (*biz.StaffTask, error) {
	task, err := scanTask(r.pool.QueryRow(ctx, `SELECT `+taskColumns+` FROM staff_tasks WHERE id = $1::uuid`, id))
	if err != nil {
		return nil, fmt.Errorf("get staff task: %w", pgxerr.Map(err))
	}
	return task, nil
}

func (r *PostgresRepository) ListTasks(ctx context.Context, filter biz.TaskFilter) ([]*biz.StaffTask, error) {
	rows, err := r.pool.Query(ctx,
		`SELECT `+taskColumns+` FROM staff_tasks
		 WHERE ($1 = '' OR status = $1)
		   AND ($2 = '' OR assignee_user_id = NULLIF($2,'')::uuid)
		 ORDER BY created_at DESC, id ASC`,
		filter.Status, filter.AssigneeUserID,
	)
	if err != nil {
		return nil, fmt.Errorf("list staff tasks: %w", pgxerr.Map(err))
	}
	defer rows.Close()
	out := make([]*biz.StaffTask, 0)
	for rows.Next() {
		task, scanErr := scanTask(rows)
		if scanErr != nil {
			return nil, fmt.Errorf("scan staff task: %w", scanErr)
		}
		out = append(out, task)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate staff tasks: %w", err)
	}
	return out, nil
}

func (r *PostgresRepository) UpdateTask(ctx context.Context, task *biz.StaffTask) error {
	tag, err := r.pool.Exec(ctx,
		`UPDATE staff_tasks SET status = $2, completed_at = $3, updated_at = $4 WHERE id = $1::uuid`,
		task.ID, task.Status, task.CompletedAt, task.UpdatedAt,
	)
	if err != nil {
		return fmt.Errorf("update staff task: %w", pgxerr.Map(err))
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("update staff task: %w", repoerr.ErrNotFound)
	}
	return nil
}

func (r *PostgresRepository) DeleteTask(ctx context.Context, id string) error {
	tag, err := r.pool.Exec(ctx, `DELETE FROM staff_tasks WHERE id = $1::uuid`, id)
	if err != nil {
		return fmt.Errorf("delete staff task: %w", pgxerr.Map(err))
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("delete staff task: %w", repoerr.ErrNotFound)
	}
	return nil
}

func scanTask(row scanner) (*biz.StaffTask, error) {
	var task biz.StaffTask
	var completed pgtype.Timestamptz
	if err := row.Scan(
		&task.ID, &task.Title, &task.Description, &task.TaskType, &task.AssigneeUserID,
		&task.AssignedBy, &task.DueDate, &task.Status, &completed,
		&task.CreatedAt, &task.UpdatedAt,
	); err != nil {
		return nil, err
	}
	if completed.Valid {
		t := completed.Time
		task.CompletedAt = &t
	}
	return &task, nil
}
