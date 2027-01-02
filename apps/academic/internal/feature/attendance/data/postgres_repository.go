package data

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/edulink/academic/internal/feature/attendance/biz"
	"github.com/edulink/academic/internal/shared/pgxerr"
	"github.com/edulink/academic/internal/shared/repoerr"
)

// PostgresRepository persists attendance data in PostgreSQL.
type PostgresRepository struct {
	pool *pgxpool.Pool
}

// NewPostgresRepository wraps a shared PostgreSQL pool.
func NewPostgresRepository(pool *pgxpool.Pool) *PostgresRepository {
	return &PostgresRepository{pool: pool}
}

func strPtr(v sql.NullString) *string {
	if !v.Valid {
		return nil
	}
	s := v.String
	return &s
}
func floatPtr(v sql.NullFloat64) *float64 {
	if !v.Valid {
		return nil
	}
	f := v.Float64
	return &f
}
func intPtr(v sql.NullInt64) *int {
	if !v.Valid {
		return nil
	}
	n := int(v.Int64)
	return &n
}
func timePtr(v sql.NullTime) *time.Time {
	if !v.Valid {
		return nil
	}
	t := v.Time.UTC()
	return &t
}

func (r *PostgresRepository) ReplaceRoster(ctx context.Context, orgID, schoolID, classID string, students []*biz.RosterStudent) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `DELETE FROM roll WHERE org_id=$1::uuid AND class_id=$2::uuid`, orgID, classID); err != nil {
		return pgxerr.Map(err)
	}
	for _, st := range students {
		if _, err := tx.Exec(ctx, `INSERT INTO roll
			(id, org_id, school_id, class_id, student_id, nis, full_name, user_id, created_at, updated_at)
			VALUES ($1::uuid,$2::uuid,$3::uuid,$4::uuid,$5::uuid,$6,$7,NULLIF($8,'')::uuid,$9,$10)`,
			st.ID, orgID, schoolID, classID, st.StudentID, st.NIS, st.FullName, st.UserID, st.UpdatedAt, st.UpdatedAt); err != nil {
			return pgxerr.Map(err)
		}
	}
	return tx.Commit(ctx)
}

func (r *PostgresRepository) ListRoster(ctx context.Context, orgID, classID string) ([]*biz.RosterStudent, error) {
	rows, err := r.pool.Query(ctx, `SELECT id::text, org_id::text, school_id::text, class_id::text,
		student_id::text, nis, full_name, COALESCE(user_id::text,''), updated_at
		FROM roll WHERE org_id=$1::uuid AND class_id=$2::uuid ORDER BY lower(full_name), student_id`, orgID, classID)
	if err != nil {
		return nil, pgxerr.Map(err)
	}
	defer rows.Close()
	out := make([]*biz.RosterStudent, 0)
	for rows.Next() {
		st := &biz.RosterStudent{}
		if err := rows.Scan(&st.ID, &st.OrgID, &st.SchoolID, &st.ClassID, &st.StudentID,
			&st.NIS, &st.FullName, &st.UserID, &st.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, st)
	}
	return out, rows.Err()
}

func (r *PostgresRepository) FindRosterStudent(ctx context.Context, orgID, classID, studentID string) (*biz.RosterStudent, error) {
	st := &biz.RosterStudent{}
	err := r.pool.QueryRow(ctx, `SELECT id::text, org_id::text, school_id::text, class_id::text,
		student_id::text, nis, full_name, COALESCE(user_id::text,''), updated_at
		FROM roll WHERE org_id=$1::uuid AND class_id=$2::uuid AND student_id=$3::uuid`,
		orgID, classID, studentID).Scan(&st.ID, &st.OrgID, &st.SchoolID, &st.ClassID, &st.StudentID,
		&st.NIS, &st.FullName, &st.UserID, &st.UpdatedAt)
	if err != nil {
		return nil, pgxerr.Map(err)
	}
	return st, nil
}

func (r *PostgresRepository) GetClassInfo(ctx context.Context, orgID, classID string) (*biz.ClassInfo, error) {
	var (
		info   biz.ClassInfo
		lat    sql.NullFloat64
		lng    sql.NullFloat64
		radius sql.NullInt64
	)
	err := r.pool.QueryRow(ctx, `SELECT id::text, org_id::text, school_id::text, name,
		COALESCE(room_name,''), latitude, longitude, geofence_radius_m, COALESCE(homeroom_teacher_id::text,'')
		FROM cls WHERE id=$1::uuid AND org_id=$2::uuid`, classID, orgID).
		Scan(&info.ID, &info.OrgID, &info.SchoolID, &info.Name, &info.RoomName, &lat, &lng, &radius, &info.HomeroomTeacherID)
	if err != nil {
		return nil, pgxerr.Map(err)
	}
	info.Latitude, info.Longitude, info.RadiusM = floatPtr(lat), floatPtr(lng), intPtr(radius)
	return &info, nil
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

func (r *PostgresRepository) TeacherClassIDs(ctx context.Context, orgID, userID string) ([]string, error) {
	rows, err := r.pool.Query(ctx, `SELECT DISTINCT class_id::text FROM (
		SELECT id AS class_id FROM cls WHERE org_id=$1::uuid AND homeroom_teacher_id=$2::uuid
		UNION SELECT class_id FROM teach WHERE org_id=$1::uuid AND teacher_id=$2::uuid
		UNION SELECT class_id FROM slot WHERE org_id=$1::uuid AND teacher_id=$2::uuid
	) ORDER BY 1`, orgID, userID)
	if err != nil {
		return nil, pgxerr.Map(err)
	}
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

func (r *PostgresRepository) ClassTeacherUserIDs(ctx context.Context, orgID, classID string) ([]string, error) {
	rows, err := r.pool.Query(ctx, `SELECT DISTINCT user_id::text FROM (
		SELECT homeroom_teacher_id AS user_id FROM cls WHERE id=$2::uuid AND org_id=$1::uuid AND homeroom_teacher_id IS NOT NULL
		UNION SELECT teacher_id FROM teach WHERE org_id=$1::uuid AND class_id=$2::uuid AND teacher_id IS NOT NULL
		UNION SELECT teacher_id FROM slot WHERE org_id=$1::uuid AND class_id=$2::uuid AND teacher_id IS NOT NULL
	) ORDER BY 1`, orgID, classID)
	if err != nil {
		return nil, pgxerr.Map(err)
	}
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

const excuseCols = `id::text, org_id::text, school_id::text, session_id::text, class_id::text, student_id::text,
	status, note, state, COALESCE(submitted_by::text,''), COALESCE(decided_by::text,''), decided_at, created_at, updated_at`

func scanExcuse(row interface{ Scan(...any) error }) (*biz.Excuse, error) {
	e := &biz.Excuse{}
	if err := row.Scan(&e.ID, &e.OrgID, &e.SchoolID, &e.SessionID, &e.ClassID, &e.StudentID,
		&e.Status, &e.Note, &e.State, &e.SubmittedBy, &e.DecidedBy, &e.DecidedAt, &e.CreatedAt, &e.UpdatedAt); err != nil {
		return nil, pgxerr.Map(err)
	}
	return e, nil
}

func (r *PostgresRepository) CreateExcuse(ctx context.Context, e *biz.Excuse) error {
	_, err := r.pool.Exec(ctx, `INSERT INTO exc (id, org_id, school_id, session_id, class_id, student_id,
		status, note, state, submitted_by, decided_by, decided_at, created_at, updated_at)
		VALUES ($1::uuid,$2::uuid,$3::uuid,$4::uuid,$5::uuid,$6::uuid,$7,$8,$9,NULLIF($10,'')::uuid,NULLIF($11,'')::uuid,$12,$13,$14)`,
		e.ID, e.OrgID, e.SchoolID, e.SessionID, e.ClassID, e.StudentID, e.Status, e.Note, e.State,
		e.SubmittedBy, e.DecidedBy, e.DecidedAt, e.CreatedAt, e.UpdatedAt)
	return pgxerr.Map(err)
}

func (r *PostgresRepository) UpdateExcuse(ctx context.Context, e *biz.Excuse) error {
	tag, err := r.pool.Exec(ctx, `UPDATE exc SET status=$3, note=$4, state=$5, submitted_by=NULLIF($6,'')::uuid,
		decided_by=NULLIF($7,'')::uuid, decided_at=$8, updated_at=$9 WHERE id=$1::uuid AND org_id=$2::uuid`,
		e.ID, e.OrgID, e.Status, e.Note, e.State, e.SubmittedBy, e.DecidedBy, e.DecidedAt, e.UpdatedAt)
	if err != nil {
		return pgxerr.Map(err)
	}
	if tag.RowsAffected() == 0 {
		return repoerr.ErrNotFound
	}
	return nil
}

func (r *PostgresRepository) GetExcuse(ctx context.Context, orgID, id string) (*biz.Excuse, error) {
	return scanExcuse(r.pool.QueryRow(ctx, `SELECT `+excuseCols+` FROM exc WHERE id=$1::uuid AND org_id=$2::uuid`, id, orgID))
}

func (r *PostgresRepository) FindPendingExcuse(ctx context.Context, orgID, sessionID, studentID string) (*biz.Excuse, error) {
	return scanExcuse(r.pool.QueryRow(ctx, `SELECT `+excuseCols+` FROM exc
		WHERE org_id=$1::uuid AND session_id=$2::uuid AND student_id=$3::uuid AND state='pending'`, orgID, sessionID, studentID))
}

func (r *PostgresRepository) ListExcuses(ctx context.Context, orgID, classID, state string) ([]*biz.Excuse, error) {
	rows, err := r.pool.Query(ctx, `SELECT `+excuseCols+` FROM exc WHERE org_id=$1::uuid
		AND ($2='' OR class_id=$2::uuid) AND ($3='' OR state=$3) ORDER BY created_at, id`, orgID, classID, state)
	if err != nil {
		return nil, pgxerr.Map(err)
	}
	defer rows.Close()
	out := []*biz.Excuse{}
	for rows.Next() {
		e, err := scanExcuse(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

func (r *PostgresRepository) UpdateClassGeofence(ctx context.Context, orgID, classID, roomName string, lat, lng *float64, radius *int) error {
	tag, err := r.pool.Exec(ctx, `UPDATE cls SET room_name=NULLIF($3,''), latitude=$4, longitude=$5,
		geofence_radius_m=$6, updated_at=now() WHERE id=$1::uuid AND org_id=$2::uuid`,
		classID, orgID, roomName, lat, lng, radius)
	if err != nil {
		return pgxerr.Map(err)
	}
	if tag.RowsAffected() == 0 {
		return repoerr.ErrNotFound
	}
	return nil
}

const slotSelectCols = `id::text, school_id::text, class_id::text, COALESCE(subject_id::text,''),
	COALESCE(teacher_id::text,''), day_of_week, start_time, end_time, room`

func scanSlot(row interface{ Scan(...any) error }) (*biz.SlotInfo, error) {
	slot := &biz.SlotInfo{}
	if err := row.Scan(&slot.ID, &slot.SchoolID, &slot.ClassID, &slot.SubjectID,
		&slot.TeacherID, &slot.DayOfWeek, &slot.StartTime, &slot.EndTime, &slot.Room); err != nil {
		return nil, err
	}
	return slot, nil
}

func (r *PostgresRepository) GetSlot(ctx context.Context, orgID, slotID string) (*biz.SlotInfo, error) {
	slot, err := scanSlot(r.pool.QueryRow(ctx, `SELECT `+slotSelectCols+` FROM slot WHERE id=$1::uuid AND org_id=$2::uuid`, slotID, orgID))
	if err != nil {
		return nil, pgxerr.Map(err)
	}
	return slot, nil
}

func (r *PostgresRepository) ListClassDaySlots(ctx context.Context, orgID, classID string, day int) ([]*biz.SlotInfo, error) {
	rows, err := r.pool.Query(ctx, `SELECT `+slotSelectCols+` FROM slot
		WHERE org_id=$1::uuid AND class_id=$2::uuid AND day_of_week=$3 ORDER BY start_time`, orgID, classID, day)
	if err != nil {
		return nil, pgxerr.Map(err)
	}
	defer rows.Close()
	out := make([]*biz.SlotInfo, 0)
	for rows.Next() {
		slot, err := scanSlot(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, slot)
	}
	return out, rows.Err()
}

func (r *PostgresRepository) GetSubjectName(ctx context.Context, orgID, subjectID string) (string, error) {
	var name string
	err := r.pool.QueryRow(ctx, `SELECT name FROM subj WHERE id=$1::uuid AND org_id=$2::uuid`, subjectID, orgID).Scan(&name)
	if err != nil {
		return "", pgxerr.Map(err)
	}
	return name, nil
}

const sessionCols = `s.id::text, s.org_id::text, s.school_id::text, s.class_id::text,
	COALESCE(s.subject_id::text,''), s.session_date::text, s.status, s.checkin_enabled,
	s.checkin_mode, s.checkin_deadline, s.opened_at, COALESCE(s.opened_by::text,''), s.closed_at,
	COALESCE(s.qr_secret,''), s.qr_rotation_seconds, s.geo_lat, s.geo_lng, s.geo_radius_m,
	COALESCE(s.timetable_slot_id::text,''), s.period_start_at, s.period_end_at, s.submitted_at,
	COALESCE(s.recorded_by::text,''), s.created_at, s.updated_at,
	(SELECT count(*) FROM chk c WHERE c.org_id=s.org_id AND c.session_id=s.id)::int,
	COALESCE(cl.name,''), COALESCE(sub.name,'')`

const sessionFrom = ` FROM ses s
	LEFT JOIN cls cl ON cl.id=s.class_id AND cl.org_id=s.org_id
	LEFT JOIN subj sub ON sub.id=s.subject_id AND sub.org_id=s.org_id`

func scanSession(row interface{ Scan(...any) error }) (*biz.Session, error) {
	s := &biz.Session{}
	var (
		deadline, opened, closed, periodStart, periodEnd, submitted sql.NullTime
		rotation                                                    sql.NullInt64
		geoLat, geoLng                                              sql.NullFloat64
		geoRadius                                                   sql.NullInt64
	)
	if err := row.Scan(&s.ID, &s.OrgID, &s.SchoolID, &s.ClassID, &s.SubjectID, &s.SessionDate,
		&s.Status, &s.CheckinEnabled, &s.CheckinMode, &deadline, &opened, &s.OpenedBy, &closed,
		&s.QRSecret, &rotation, &geoLat, &geoLng, &geoRadius, &s.TimetableSlotID,
		&periodStart, &periodEnd, &submitted, &s.RecordedBy, &s.CreatedAt, &s.UpdatedAt,
		&s.CheckinCount, &s.ClassName, &s.SubjectName); err != nil {
		return nil, err
	}
	s.CheckinDeadline, s.OpenedAt, s.ClosedAt = timePtr(deadline), timePtr(opened), timePtr(closed)
	s.QRRotationSeconds = intPtr(rotation)
	s.GeoLat, s.GeoLng, s.GeoRadiusM = floatPtr(geoLat), floatPtr(geoLng), intPtr(geoRadius)
	s.PeriodStartAt, s.PeriodEndAt, s.SubmittedAt = timePtr(periodStart), timePtr(periodEnd), timePtr(submitted)
	return s, nil
}

func (r *PostgresRepository) FindSessionByIdentity(ctx context.Context, orgID, classID, sessionDate, subjectID, slotID string) (*biz.Session, error) {
	s, err := scanSession(r.pool.QueryRow(ctx, `SELECT `+sessionCols+sessionFrom+`
		WHERE s.org_id=$1::uuid AND s.class_id=$2::uuid AND s.session_date=$3::date
		AND COALESCE(s.subject_id::text,'')=$4 AND COALESCE(s.timetable_slot_id::text,'')=$5
		LIMIT 1`, orgID, classID, sessionDate, subjectID, slotID))
	if err != nil {
		return nil, pgxerr.Map(err)
	}
	return s, nil
}

func (r *PostgresRepository) GetSession(ctx context.Context, orgID, id string) (*biz.Session, error) {
	s, err := scanSession(r.pool.QueryRow(ctx, `SELECT `+sessionCols+sessionFrom+`
		WHERE s.org_id=$1::uuid AND s.id=$2::uuid`, orgID, id))
	if err != nil {
		return nil, pgxerr.Map(err)
	}
	return s, nil
}

func (r *PostgresRepository) ListSessions(ctx context.Context, orgID, classID string) ([]*biz.Session, error) {
	rows, err := r.pool.Query(ctx, `SELECT `+sessionCols+sessionFrom+`
		WHERE s.org_id=$1::uuid AND ($2='' OR s.class_id::text=$2)
		ORDER BY s.session_date DESC, s.created_at DESC LIMIT 100`, orgID, classID)
	if err != nil {
		return nil, pgxerr.Map(err)
	}
	defer rows.Close()
	out := make([]*biz.Session, 0)
	for rows.Next() {
		s, err := scanSession(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

func (r *PostgresRepository) CreateSession(ctx context.Context, session *biz.Session) error {
	_, err := r.pool.Exec(ctx, `INSERT INTO ses
		(id, org_id, school_id, class_id, subject_id, session_date, recorded_by, status,
		 checkin_enabled, checkin_mode, checkin_deadline, opened_at, opened_by, closed_at,
		 qr_secret, qr_rotation_seconds, geo_lat, geo_lng, geo_radius_m, timetable_slot_id,
		 period_start_at, period_end_at, submitted_at, created_at, updated_at)
		VALUES ($1::uuid,$2::uuid,$3::uuid,$4::uuid,NULLIF($5,'')::uuid,$6::date,NULLIF($7,'')::uuid,$8,
		 $9,$10,$11,$12,NULLIF($13,'')::uuid,$14,$15,$16,$17,$18,$19,NULLIF($20,'')::uuid,$21,$22,$23,$24,$25)`,
		session.ID, session.OrgID, session.SchoolID, session.ClassID, session.SubjectID, session.SessionDate,
		session.RecordedBy, session.Status, session.CheckinEnabled, session.CheckinMode,
		session.CheckinDeadline, session.OpenedAt, session.OpenedBy, session.ClosedAt,
		session.QRSecret, session.QRRotationSeconds, session.GeoLat, session.GeoLng, session.GeoRadiusM,
		session.TimetableSlotID, session.PeriodStartAt, session.PeriodEndAt, session.SubmittedAt,
		session.CreatedAt, session.UpdatedAt)
	if err != nil {
		return fmt.Errorf("create session: %w", pgxerr.Map(err))
	}
	return nil
}

func (r *PostgresRepository) UpdateSessionSchedule(ctx context.Context, orgID, sessionID, slotID string, periodStart, periodEnd *time.Time) error {
	_, err := r.pool.Exec(ctx, `UPDATE ses SET timetable_slot_id=NULLIF($3,'')::uuid,
		period_start_at=$4, period_end_at=$5, updated_at=now() WHERE id=$1::uuid AND org_id=$2::uuid`,
		sessionID, orgID, slotID, periodStart, periodEnd)
	return pgxerr.Map(err)
}

func (r *PostgresRepository) UpdateSessionCheckin(ctx context.Context, sessionID string, now time.Time, userID string, deadline time.Time, secret string, rotation int, geoLat, geoLng *float64, geoRadiusM *int, mode string) error {
	_, err := r.pool.Exec(ctx, `UPDATE ses SET opened_at=$2, opened_by=NULLIF($3,'')::uuid, closed_at=NULL,
		checkin_enabled=TRUE, checkin_deadline=$4, qr_secret=$5, qr_rotation_seconds=$6,
		geo_lat=$7, geo_lng=$8, geo_radius_m=$9, checkin_mode=$10, updated_at=$2 WHERE id=$1::uuid`,
		sessionID, now, userID, deadline, secret, rotation, geoLat, geoLng, geoRadiusM, mode)
	return pgxerr.Map(err)
}

func (r *PostgresRepository) MarkSessionSubmitted(ctx context.Context, orgID, sessionID string, now time.Time) error {
	_, err := r.pool.Exec(ctx, `UPDATE ses SET status='submitted', submitted_at=$3,
		closed_at=COALESCE(closed_at,$3), updated_at=$3 WHERE id=$1::uuid AND org_id=$2::uuid`,
		sessionID, orgID, now)
	return pgxerr.Map(err)
}

const recordCols = `id::text, org_id::text, school_id::text, session_id::text, student_id::text,
	status, COALESCE(note,''), source, arrived_at, COALESCE(edited_by::text,''), edited_at, created_at, updated_at`

func scanRecord(row interface{ Scan(...any) error }) (*biz.Record, error) {
	rec := &biz.Record{}
	var arrived, edited sql.NullTime
	if err := row.Scan(&rec.ID, &rec.OrgID, &rec.SchoolID, &rec.SessionID, &rec.StudentID,
		&rec.Status, &rec.Note, &rec.Source, &arrived, &rec.EditedBy, &edited, &rec.CreatedAt, &rec.UpdatedAt); err != nil {
		return nil, err
	}
	rec.ArrivedAt, rec.EditedAt = timePtr(arrived), timePtr(edited)
	return rec, nil
}

func (r *PostgresRepository) ListRecords(ctx context.Context, orgID, sessionID string, allowedStudentIDs []string) ([]*biz.Record, error) {
	if allowedStudentIDs != nil && len(allowedStudentIDs) == 0 {
		return []*biz.Record{}, nil
	}
	query := `SELECT ` + recordCols + ` FROM att WHERE org_id=$1::uuid AND session_id=$2::uuid`
	args := []any{orgID, sessionID}
	if allowedStudentIDs != nil {
		query += ` AND student_id::text = ANY($3::text[])`
		args = append(args, allowedStudentIDs)
	}
	query += ` ORDER BY created_at, id`
	rows, err := r.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, pgxerr.Map(err)
	}
	defer rows.Close()
	out := make([]*biz.Record, 0)
	for rows.Next() {
		rec, err := scanRecord(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, rec)
	}
	return out, rows.Err()
}

func (r *PostgresRepository) GetRecord(ctx context.Context, orgID, recordID string) (*biz.Record, error) {
	rec, err := scanRecord(r.pool.QueryRow(ctx, `SELECT `+recordCols+` FROM att WHERE id=$1::uuid AND org_id=$2::uuid`, recordID, orgID))
	if err != nil {
		return nil, pgxerr.Map(err)
	}
	return rec, nil
}

func (r *PostgresRepository) GetRecordBySessionStudent(ctx context.Context, orgID, sessionID, studentID string) (*biz.Record, error) {
	rec, err := scanRecord(r.pool.QueryRow(ctx, `SELECT `+recordCols+` FROM att
		WHERE org_id=$1::uuid AND session_id=$2::uuid AND student_id=$3::uuid`, orgID, sessionID, studentID))
	if err != nil {
		return nil, pgxerr.Map(err)
	}
	return rec, nil
}

func (r *PostgresRepository) UpsertRecord(ctx context.Context, record *biz.Record) error {
	_, err := r.pool.Exec(ctx, `INSERT INTO att
		(id, org_id, school_id, session_id, student_id, status, note, source, arrived_at,
		 edited_by, edited_at, created_at, updated_at)
		VALUES ($1::uuid,$2::uuid,$3::uuid,$4::uuid,$5::uuid,$6,NULLIF($7,''),$8,$9,
		 NULLIF($10,'')::uuid,$11,$12,$13)
		ON CONFLICT (session_id, student_id) DO UPDATE SET
			status=EXCLUDED.status, note=EXCLUDED.note, source=EXCLUDED.source,
			arrived_at=EXCLUDED.arrived_at, edited_by=EXCLUDED.edited_by,
			edited_at=EXCLUDED.edited_at, updated_at=EXCLUDED.updated_at, school_id=EXCLUDED.school_id`,
		record.ID, record.OrgID, record.SchoolID, record.SessionID, record.StudentID,
		record.Status, record.Note, record.Source, record.ArrivedAt, record.EditedBy,
		record.EditedAt, record.CreatedAt, record.UpdatedAt)
	if err != nil {
		return fmt.Errorf("upsert record: %w", pgxerr.Map(err))
	}
	return nil
}

func (r *PostgresRepository) CreateCheckinIfAbsent(ctx context.Context, checkin *biz.Checkin) (bool, error) {
	tag, err := r.pool.Exec(ctx, `INSERT INTO chk
		(id, org_id, school_id, session_id, student_id, method, status, geo_ok,
		 distance_m, accuracy_m, checked_in_at)
		VALUES ($1::uuid,$2::uuid,$3::uuid,$4::uuid,$5::uuid,$6,$7,$8,$9,$10,$11)
		ON CONFLICT (session_id, student_id) DO NOTHING`,
		checkin.ID, checkin.OrgID, checkin.SchoolID, checkin.SessionID, checkin.StudentID,
		checkin.Method, checkin.Status, checkin.GeoOK, checkin.DistanceM, checkin.AccuracyM, checkin.CheckedInAt)
	if err != nil {
		return false, pgxerr.Map(err)
	}
	return tag.RowsAffected() > 0, nil
}

const checkinCols = `id::text, org_id::text, school_id::text, session_id::text, student_id::text,
	method, status, geo_ok, distance_m, accuracy_m, checked_in_at`

func scanCheckin(row interface{ Scan(...any) error }) (*biz.Checkin, error) {
	c := &biz.Checkin{}
	var dist, acc sql.NullInt64
	if err := row.Scan(&c.ID, &c.OrgID, &c.SchoolID, &c.SessionID, &c.StudentID,
		&c.Method, &c.Status, &c.GeoOK, &dist, &acc, &c.CheckedInAt); err != nil {
		return nil, err
	}
	c.DistanceM, c.AccuracyM = intPtr(dist), intPtr(acc)
	return c, nil
}

func (r *PostgresRepository) GetCheckin(ctx context.Context, orgID, sessionID, studentID string) (*biz.Checkin, error) {
	c, err := scanCheckin(r.pool.QueryRow(ctx, `SELECT `+checkinCols+` FROM chk
		WHERE org_id=$1::uuid AND session_id=$2::uuid AND student_id=$3::uuid`, orgID, sessionID, studentID))
	if err != nil {
		return nil, pgxerr.Map(err)
	}
	return c, nil
}

func (r *PostgresRepository) ListCheckins(ctx context.Context, orgID, sessionID string) ([]*biz.Checkin, error) {
	rows, err := r.pool.Query(ctx, `SELECT `+checkinCols+` FROM chk
		WHERE org_id=$1::uuid AND session_id=$2::uuid ORDER BY checked_in_at`, orgID, sessionID)
	if err != nil {
		return nil, pgxerr.Map(err)
	}
	defer rows.Close()
	out := make([]*biz.Checkin, 0)
	for rows.Next() {
		c, err := scanCheckin(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func (r *PostgresRepository) CreateAttachment(ctx context.Context, att *biz.Attachment) error {
	_, err := r.pool.Exec(ctx, `INSERT INTO afile
		(id, org_id, school_id, record_id, storage_key, file_name, mime_type, size_bytes, uploaded_by, created_at)
		VALUES ($1::uuid,$2::uuid,$3::uuid,$4::uuid,$5,$6,$7,$8,NULLIF($9,'')::uuid,$10)`,
		att.ID, att.OrgID, att.SchoolID, att.RecordID, att.StorageKey, att.FileName, att.MimeType,
		att.SizeBytes, att.UploadedBy, att.CreatedAt)
	if err != nil {
		return fmt.Errorf("create attachment: %w", pgxerr.Map(err))
	}
	return nil
}

const attachmentCols = `id::text, org_id::text, school_id::text, record_id::text, storage_key,
	file_name, mime_type, size_bytes, COALESCE(uploaded_by::text,''), created_at`

func scanAttachment(row interface{ Scan(...any) error }) (*biz.Attachment, error) {
	att := &biz.Attachment{}
	var size sql.NullInt64
	if err := row.Scan(&att.ID, &att.OrgID, &att.SchoolID, &att.RecordID, &att.StorageKey,
		&att.FileName, &att.MimeType, &size, &att.UploadedBy, &att.CreatedAt); err != nil {
		return nil, err
	}
	if size.Valid {
		v := size.Int64
		att.SizeBytes = &v
	}
	return att, nil
}

func (r *PostgresRepository) GetAttachment(ctx context.Context, orgID, id string) (*biz.Attachment, error) {
	att, err := scanAttachment(r.pool.QueryRow(ctx, `SELECT `+attachmentCols+` FROM afile
		WHERE org_id=$1::uuid AND id=$2::uuid AND deleted_at IS NULL`, orgID, id))
	if err != nil {
		return nil, pgxerr.Map(err)
	}
	return att, nil
}

func (r *PostgresRepository) ListAttachments(ctx context.Context, orgID string, recordIDs []string) ([]*biz.Attachment, error) {
	if len(recordIDs) == 0 {
		return []*biz.Attachment{}, nil
	}
	rows, err := r.pool.Query(ctx, `SELECT `+attachmentCols+` FROM afile
		WHERE org_id=$1::uuid AND record_id::text = ANY($2::text[]) AND deleted_at IS NULL
		ORDER BY created_at`, orgID, recordIDs)
	if err != nil {
		return nil, pgxerr.Map(err)
	}
	defer rows.Close()
	out := make([]*biz.Attachment, 0)
	for rows.Next() {
		att, err := scanAttachment(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, att)
	}
	return out, rows.Err()
}

func (r *PostgresRepository) SoftDeleteAttachment(ctx context.Context, orgID, id string, at time.Time) error {
	tag, err := r.pool.Exec(ctx, `UPDATE afile SET deleted_at=$3 WHERE org_id=$1::uuid AND id=$2::uuid AND deleted_at IS NULL`, orgID, id, at)
	if err != nil {
		return pgxerr.Map(err)
	}
	if tag.RowsAffected() == 0 {
		return repoerr.ErrNotFound
	}
	return nil
}

func (r *PostgresRepository) AddHistory(ctx context.Context, h *biz.History) error {
	changes := h.ChangesJSON
	if changes == "" {
		changes = "{}"
	}
	meta := h.MetaJSON
	if meta == "" {
		meta = "{}"
	}
	_, err := r.pool.Exec(ctx, `INSERT INTO ahist
		(id, org_id, school_id, model_type, model_id, action, changes, meta, actor_user_id, created_at)
		VALUES ($1::uuid,$2::uuid,$3::uuid,$4,$5::uuid,$6,$7::jsonb,$8::jsonb,NULLIF($9,'')::uuid,$10)`,
		h.ID, h.OrgID, h.SchoolID, h.ModelType, h.ModelID, h.Action, changes, meta, h.ActorUserID, h.CreatedAt)
	if err != nil {
		return fmt.Errorf("add history: %w", pgxerr.Map(err))
	}
	return nil
}

func (r *PostgresRepository) ListHistories(ctx context.Context, orgID, modelType string, modelIDs []string) ([]*biz.History, error) {
	if len(modelIDs) == 0 {
		return []*biz.History{}, nil
	}
	rows, err := r.pool.Query(ctx, `SELECT id::text, org_id::text, school_id::text, model_type,
		model_id::text, action, changes::text, meta::text, COALESCE(meta->>'reason',''),
		COALESCE(actor_user_id::text,''), created_at
		FROM ahist WHERE org_id=$1::uuid AND model_type=$2 AND model_id::text = ANY($3::text[])
		ORDER BY created_at ASC, id`, orgID, modelType, modelIDs)
	if err != nil {
		return nil, pgxerr.Map(err)
	}
	defer rows.Close()
	out := make([]*biz.History, 0)
	for rows.Next() {
		h := &biz.History{}
		if err := rows.Scan(&h.ID, &h.OrgID, &h.SchoolID, &h.ModelType, &h.ModelID, &h.Action,
			&h.ChangesJSON, &h.MetaJSON, &h.Reason, &h.ActorUserID, &h.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, h)
	}
	return out, rows.Err()
}

func (r *PostgresRepository) GetSyncLog(ctx context.Context, idempotencyKey string) (*biz.SyncLog, error) {
	l := &biz.SyncLog{}
	err := r.pool.QueryRow(ctx, `SELECT id::text, org_id::text, school_id::text, idempotency_key,
		COALESCE(user_id::text,''), status, synced_count, conflict_count, created_at
		FROM sync WHERE idempotency_key=$1`, idempotencyKey).
		Scan(&l.ID, &l.OrgID, &l.SchoolID, &l.IdempotencyKey, &l.UserID, &l.Status,
			&l.SyncedCount, &l.ConflictCount, &l.CreatedAt)
	if err != nil {
		return nil, pgxerr.Map(err)
	}
	return l, nil
}

func (r *PostgresRepository) CreateSyncLog(ctx context.Context, l *biz.SyncLog) error {
	_, err := r.pool.Exec(ctx, `INSERT INTO sync
		(id, org_id, school_id, idempotency_key, user_id, status, synced_count, conflict_count, created_at)
		VALUES ($1::uuid,$2::uuid,$3::uuid,$4,NULLIF($5,'')::uuid,$6,$7,$8,$9)`,
		l.ID, l.OrgID, l.SchoolID, l.IdempotencyKey, l.UserID, l.Status, l.SyncedCount, l.ConflictCount, l.CreatedAt)
	if err != nil {
		return fmt.Errorf("create sync log: %w", pgxerr.Map(err))
	}
	return nil
}

func (r *PostgresRepository) ListStudentAttendanceRows(ctx context.Context, orgID, studentID, fromDate, toDate, sessionID string) ([]*biz.StudentAttendanceRow, error) {
	rows, err := r.pool.Query(ctx, `SELECT s.school_id::text, s.id::text, COALESCE(r.id::text,''),
		s.session_date::text, s.class_id::text, COALESCE(c.name,''), COALESCE(s.subject_id::text,''),
		COALESCE(sub.name,''), COALESCE(ts.start_time,''), COALESCE(ts.end_time,''), COALESCE(ts.room,''),
		s.period_start_at, s.period_end_at, COALESCE(r.status,''), COALESCE(r.note,''),
		COALESCE(r.source,''), r.arrived_at, chk.checked_in_at, COALESCE(chk.method,'')
		FROM ses s
		JOIN roll e ON e.org_id=s.org_id AND e.class_id=s.class_id AND e.student_id=$2::uuid
		LEFT JOIN cls c ON c.id=s.class_id AND c.org_id=s.org_id
		LEFT JOIN subj sub ON sub.id=s.subject_id AND sub.org_id=s.org_id
		LEFT JOIN slot ts ON ts.id=s.timetable_slot_id AND ts.org_id=s.org_id
		LEFT JOIN att r ON r.org_id=s.org_id AND r.session_id=s.id AND r.student_id=$2::uuid
		LEFT JOIN chk chk ON chk.org_id=s.org_id AND chk.session_id=s.id AND chk.student_id=$2::uuid
		WHERE s.org_id=$1::uuid
		  AND ($3='' OR s.session_date >= $3::date)
		  AND ($4='' OR s.session_date <= $4::date)
		  AND ($5='' OR s.id::text=$5)
		ORDER BY s.session_date DESC, COALESCE(ts.start_time,'00:00') ASC LIMIT 200`,
		orgID, studentID, fromDate, toDate, sessionID)
	if err != nil {
		return nil, pgxerr.Map(err)
	}
	defer rows.Close()
	out := make([]*biz.StudentAttendanceRow, 0)
	for rows.Next() {
		row := &biz.StudentAttendanceRow{}
		var periodStart, periodEnd, arrived, checkedIn sql.NullTime
		if err := rows.Scan(&row.SchoolID, &row.SessionID, &row.RecordID, &row.SessionDate,
			&row.ClassID, &row.ClassName, &row.SubjectID, &row.SubjectName, &row.StartTime,
			&row.EndTime, &row.Room, &periodStart, &periodEnd, &row.Status, &row.Note,
			&row.Source, &arrived, &checkedIn, &row.CheckinMethod); err != nil {
			return nil, err
		}
		row.PeriodStartAt, row.PeriodEndAt = timePtr(periodStart), timePtr(periodEnd)
		row.ArrivedAt, row.CheckedInAt = timePtr(arrived), timePtr(checkedIn)
		out = append(out, row)
	}
	return out, rows.Err()
}

func (r *PostgresRepository) RecapRows(ctx context.Context, orgID string, year, month int, classID string, schoolIDs []string) ([]*biz.RecapRow, error) {
	if schoolIDs != nil && len(schoolIDs) == 0 {
		return []*biz.RecapRow{}, nil
	}
	var schoolParam any
	if schoolIDs != nil {
		schoolParam = schoolIDs
	}
	rows, err := r.pool.Query(ctx, `SELECT COALESCE(e.nis,''), COALESCE(e.full_name,'Siswa'), r.status, COUNT(*), r.student_id::text, s.class_id::text
		FROM att r
		JOIN ses s ON s.id=r.session_id AND s.org_id=r.org_id
		JOIN roll e ON e.org_id=s.org_id AND e.class_id=s.class_id AND e.student_id=r.student_id
		WHERE r.org_id=$1::uuid AND EXTRACT(YEAR FROM s.session_date)=$2 AND EXTRACT(MONTH FROM s.session_date)=$3
		  AND ($4='' OR s.class_id::text=$4)
		  AND ($5::text[] IS NULL OR s.school_id::text = ANY($5::text[]))
		GROUP BY e.nis, e.full_name, r.status, r.student_id, s.class_id ORDER BY e.nis`, orgID, year, month, classID, schoolParam)
	if err != nil {
		return nil, pgxerr.Map(err)
	}
	defer rows.Close()
	type key struct{ nis, name, studentID, classID string }
	agg := map[key]*biz.RecapRow{}
	order := make([]key, 0)
	for rows.Next() {
		var nis, name, status, studentID, classID string
		var count int
		if err := rows.Scan(&nis, &name, &status, &count, &studentID, &classID); err != nil {
			return nil, err
		}
		k := key{nis, name, studentID, classID}
		row := agg[k]
		if row == nil {
			row = &biz.RecapRow{StudentID: studentID, ClassID: classID, NIS: nis, Name: name}
			agg[k] = row
			order = append(order, k)
		}
		switch status {
		case "hadir":
			row.Hadir += count
		case "terlambat":
			row.Terlambat += count
		case "sakit":
			row.Sakit += count
		case "izin":
			row.Izin += count
		case "alpa":
			row.Alpa += count
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	out := make([]*biz.RecapRow, 0, len(order))
	for _, k := range order {
		out = append(out, agg[k])
	}
	return out, nil
}

var _ = json.Marshal
