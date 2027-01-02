package data

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/edulink/platform/internal/feature/schoolsettings/biz"
	"github.com/edulink/platform/internal/shared/pgxerr"
	"github.com/edulink/platform/internal/shared/repoerr"
)

// PostgresRepository persists school settings data in PostgreSQL.
type PostgresRepository struct {
	pool *pgxpool.Pool
}

// NewPostgresRepository wraps a shared PostgreSQL pool.
func NewPostgresRepository(pool *pgxpool.Pool) *PostgresRepository {
	return &PostgresRepository{pool: pool}
}

func nullFloat(v sql.NullFloat64) *float64 {
	if !v.Valid {
		return nil
	}
	f := v.Float64
	return &f
}

func nullInt(v sql.NullInt64) *int {
	if !v.Valid {
		return nil
	}
	n := int(v.Int64)
	return &n
}

func nullText(v sql.NullString) *string {
	if !v.Valid || v.String == "" {
		return nil
	}
	s := v.String
	return &s
}

func (r *PostgresRepository) CreateSchool(ctx context.Context, school *biz.School) error {
	_, err := r.pool.Exec(ctx, `
		INSERT INTO school (id, org_id, name, code, latitude, longitude, geofence_radius_m, created_at, updated_at)
		VALUES ($1::uuid, $2::uuid, $3, NULLIF($4,''), $5, $6, $7, $8, $9)`,
		school.ID, school.OrgID, school.Name, school.Code, school.Latitude, school.Longitude,
		school.RadiusM, school.CreatedAt, school.UpdatedAt)
	if err != nil {
		return fmt.Errorf("create school: %w", pgxerr.Map(err))
	}
	return nil
}

const schoolCols = `id::text, org_id::text, name, COALESCE(code,''), latitude, longitude, geofence_radius_m, created_at, updated_at`

func scanSchool(row interface{ Scan(...any) error }) (*biz.School, error) {
	var (
		school biz.School
		lat    sql.NullFloat64
		lng    sql.NullFloat64
		radius sql.NullInt64
	)
	if err := row.Scan(&school.ID, &school.OrgID, &school.Name, &school.Code, &lat, &lng, &radius,
		&school.CreatedAt, &school.UpdatedAt); err != nil {
		return nil, err
	}
	school.Latitude, school.Longitude, school.RadiusM = nullFloat(lat), nullFloat(lng), nullInt(radius)
	return &school, nil
}

func (r *PostgresRepository) GetSchool(ctx context.Context, orgID, id string) (*biz.School, error) {
	school, err := scanSchool(r.pool.QueryRow(ctx,
		`SELECT `+schoolCols+` FROM school WHERE id=$1::uuid AND org_id=$2::uuid`, id, orgID))
	if err != nil {
		return nil, fmt.Errorf("get school: %w", pgxerr.Map(err))
	}
	return school, nil
}

func (r *PostgresRepository) ListSchools(ctx context.Context, orgID string) ([]*biz.School, error) {
	rows, err := r.pool.Query(ctx,
		`SELECT `+schoolCols+` FROM school WHERE org_id=$1::uuid ORDER BY lower(name), id`, orgID)
	if err != nil {
		return nil, fmt.Errorf("list schools: %w", pgxerr.Map(err))
	}
	defer rows.Close()
	out := make([]*biz.School, 0)
	for rows.Next() {
		school, scanErr := scanSchool(rows)
		if scanErr != nil {
			return nil, fmt.Errorf("scan school: %w", scanErr)
		}
		out = append(out, school)
	}
	return out, rows.Err()
}

func (r *PostgresRepository) UpdateSchoolGeofence(ctx context.Context, orgID, schoolID string, lat, lng *float64, radius *int) error {
	tag, err := r.pool.Exec(ctx, `
		UPDATE school SET latitude=$3, longitude=$4, geofence_radius_m=$5, updated_at=now()
		WHERE id=$1::uuid AND org_id=$2::uuid`, schoolID, orgID, lat, lng, radius)
	if err != nil {
		return fmt.Errorf("update school geofence: %w", pgxerr.Map(err))
	}
	if tag.RowsAffected() == 0 {
		return repoerr.ErrNotFound
	}
	return nil
}

func (r *PostgresRepository) CreateClass(ctx context.Context, class *biz.Class) error {
	_, err := r.pool.Exec(ctx, `
		INSERT INTO class (id, org_id, school_id, name, room_name, latitude, longitude, geofence_radius_m,
			homeroom_teacher_id, created_at, updated_at)
		VALUES ($1::uuid, $2::uuid, $3::uuid, $4, $5, $6, $7, $8, $9::uuid, $10, $11)`,
		class.ID, class.OrgID, class.SchoolID, class.Name, class.RoomName, class.Latitude,
		class.Longitude, class.RadiusM, class.HomeroomTeacherID, class.CreatedAt, class.UpdatedAt)
	if err != nil {
		return fmt.Errorf("create class: %w", pgxerr.Map(err))
	}
	return nil
}

const classCols = `id::text, org_id::text, school_id::text, name, room_name, latitude, longitude,
	geofence_radius_m, homeroom_teacher_id::text, created_at, updated_at`

func scanClass(row interface{ Scan(...any) error }) (*biz.Class, error) {
	var (
		cls     biz.Class
		room    sql.NullString
		lat     sql.NullFloat64
		lng     sql.NullFloat64
		radius  sql.NullInt64
		teacher sql.NullString
	)
	if err := row.Scan(&cls.ID, &cls.OrgID, &cls.SchoolID, &cls.Name, &room, &lat, &lng,
		&radius, &teacher, &cls.CreatedAt, &cls.UpdatedAt); err != nil {
		return nil, err
	}
	cls.RoomName, cls.Latitude, cls.Longitude = nullText(room), nullFloat(lat), nullFloat(lng)
	cls.RadiusM, cls.HomeroomTeacherID = nullInt(radius), nullText(teacher)
	return &cls, nil
}

func (r *PostgresRepository) GetClass(ctx context.Context, orgID, id string) (*biz.Class, error) {
	cls, err := scanClass(r.pool.QueryRow(ctx,
		`SELECT `+classCols+` FROM class WHERE id=$1::uuid AND org_id=$2::uuid`, id, orgID))
	if err != nil {
		return nil, fmt.Errorf("get class: %w", pgxerr.Map(err))
	}
	return cls, nil
}

func (r *PostgresRepository) queryClasses(ctx context.Context, sql string, args ...any) ([]*biz.Class, error) {
	rows, err := r.pool.Query(ctx, sql, args...)
	if err != nil {
		return nil, pgxerr.Map(err)
	}
	defer rows.Close()
	out := make([]*biz.Class, 0)
	for rows.Next() {
		cls, scanErr := scanClass(rows)
		if scanErr != nil {
			return nil, scanErr
		}
		out = append(out, cls)
	}
	return out, rows.Err()
}

func (r *PostgresRepository) ListClassesBySchool(ctx context.Context, orgID, schoolID string) ([]*biz.Class, error) {
	rows, err := r.queryClasses(ctx,
		`SELECT `+classCols+` FROM class WHERE org_id=$1::uuid AND school_id=$2::uuid ORDER BY lower(name), id`,
		orgID, schoolID)
	if err != nil {
		return nil, fmt.Errorf("list classes: %w", err)
	}
	return rows, nil
}

func (r *PostgresRepository) ListClassesByOrg(ctx context.Context, orgID string) ([]*biz.Class, error) {
	rows, err := r.queryClasses(ctx,
		`SELECT `+classCols+` FROM class WHERE org_id=$1::uuid ORDER BY lower(name), id`, orgID)
	if err != nil {
		return nil, fmt.Errorf("list classes: %w", err)
	}
	return rows, nil
}

func (r *PostgresRepository) UpdateClassGeofence(ctx context.Context, orgID, classID string, roomName *string, lat, lng *float64, radius *int) error {
	tag, err := r.pool.Exec(ctx, `
		UPDATE class SET room_name=$3, latitude=$4, longitude=$5, geofence_radius_m=$6, updated_at=now()
		WHERE id=$1::uuid AND org_id=$2::uuid`, classID, orgID, roomName, lat, lng, radius)
	if err != nil {
		return fmt.Errorf("update class geofence: %w", pgxerr.Map(err))
	}
	if tag.RowsAffected() == 0 {
		return repoerr.ErrNotFound
	}
	return nil
}

func (r *PostgresRepository) TeacherAssignedToSchool(ctx context.Context, orgID, schoolID, userID string) (bool, error) {
	var exists bool
	err := r.pool.QueryRow(ctx, `
		SELECT EXISTS(SELECT 1 FROM class WHERE org_id=$1::uuid AND school_id=$2::uuid AND homeroom_teacher_id=$3::uuid)`,
		orgID, schoolID, userID).Scan(&exists)
	if err != nil {
		return false, fmt.Errorf("teacher school assignment: %w", pgxerr.Map(err))
	}
	return exists, nil
}

func (r *PostgresRepository) TeacherAssignedToClass(ctx context.Context, orgID, classID, userID string) (bool, error) {
	var exists bool
	err := r.pool.QueryRow(ctx, `
		SELECT EXISTS(SELECT 1 FROM class WHERE org_id=$1::uuid AND id=$2::uuid AND homeroom_teacher_id=$3::uuid)`,
		orgID, classID, userID).Scan(&exists)
	if err != nil {
		return false, fmt.Errorf("teacher class assignment: %w", pgxerr.Map(err))
	}
	return exists, nil
}

const registryCols = `key, type, value, name, COALESCE(description->>'id',''),
	config_group, sort_order, is_sensitive, scopes, COALESCE(allowed_values, ARRAY[]::text[]),
	min_value, max_value`

func scanRegistry(row interface{ Scan(...any) error }) (*biz.RegistryEntry, error) {
	var (
		entry   biz.RegistryEntry
		def     []byte
		allowed []string
		minVal  sql.NullFloat64
		maxVal  sql.NullFloat64
	)
	if err := row.Scan(&entry.Key, &entry.ValueType, &def, &entry.Label, &entry.Description,
		&entry.Group, &entry.SortOrder, &entry.IsSensitive, &entry.Scopes, &allowed,
		&minVal, &maxVal); err != nil {
		return nil, err
	}
	entry.DefaultValue = append(json.RawMessage(nil), def...)
	if len(allowed) > 0 {
		entry.AllowedValues = allowed
	}
	entry.MinValue, entry.MaxValue = nullFloat(minVal), nullFloat(maxVal)
	return &entry, nil
}

func (r *PostgresRepository) ListRegistry(ctx context.Context) ([]*biz.RegistryEntry, error) {
	rows, err := r.pool.Query(ctx,
		`SELECT `+registryCols+` FROM settings WHERE scope='registry' ORDER BY config_group, sort_order, key`)
	if err != nil {
		return nil, fmt.Errorf("list config registry: %w", pgxerr.Map(err))
	}
	defer rows.Close()
	out := make([]*biz.RegistryEntry, 0)
	for rows.Next() {
		entry, scanErr := scanRegistry(rows)
		if scanErr != nil {
			return nil, fmt.Errorf("scan config registry: %w", scanErr)
		}
		out = append(out, entry)
	}
	return out, rows.Err()
}

func (r *PostgresRepository) GetRegistry(ctx context.Context, key string) (*biz.RegistryEntry, error) {
	entry, err := scanRegistry(r.pool.QueryRow(ctx,
		`SELECT `+registryCols+` FROM settings WHERE scope='registry' AND key=$1`, key))
	if err != nil {
		return nil, fmt.Errorf("get config registry: %w", pgxerr.Map(err))
	}
	return entry, nil
}

const overrideCols = `id::text, key, scope, COALESCE(org_id::text,''), COALESCE(school_id::text,''), value,
	COALESCE(set_by::text,''), COALESCE(set_at, updated_at)`

func scanOverride(row interface{ Scan(...any) error }) (*biz.ConfigOverride, error) {
	var (
		ovr   biz.ConfigOverride
		value []byte
	)
	if err := row.Scan(&ovr.ID, &ovr.Key, &ovr.Scope, &ovr.OrgID, &ovr.SchoolID, &value, &ovr.SetBy, &ovr.SetAt); err != nil {
		return nil, err
	}
	ovr.Value = append(json.RawMessage(nil), value...)
	return &ovr, nil
}

func (r *PostgresRepository) queryOverrides(ctx context.Context, sql string, args ...any) ([]*biz.ConfigOverride, error) {
	rows, err := r.pool.Query(ctx, sql, args...)
	if err != nil {
		return nil, pgxerr.Map(err)
	}
	defer rows.Close()
	out := make([]*biz.ConfigOverride, 0)
	for rows.Next() {
		ovr, scanErr := scanOverride(rows)
		if scanErr != nil {
			return nil, scanErr
		}
		out = append(out, ovr)
	}
	return out, rows.Err()
}

func (r *PostgresRepository) ListOrgOverrides(ctx context.Context, orgID string) ([]*biz.ConfigOverride, error) {
	rows, err := r.queryOverrides(ctx, `SELECT `+overrideCols+` FROM settings
		WHERE org_id=$1::uuid AND scope='organization' ORDER BY key`, orgID)
	if err != nil {
		return nil, fmt.Errorf("list org overrides: %w", err)
	}
	return rows, nil
}

func (r *PostgresRepository) ListSchoolOverrides(ctx context.Context, orgID, schoolID string) ([]*biz.ConfigOverride, error) {
	rows, err := r.queryOverrides(ctx, `SELECT `+overrideCols+` FROM settings
		WHERE org_id=$1::uuid AND school_id=$2::uuid AND scope='school' ORDER BY key`, orgID, schoolID)
	if err != nil {
		return nil, fmt.Errorf("list school overrides: %w", err)
	}
	return rows, nil
}

func (r *PostgresRepository) UpsertOverride(ctx context.Context, ovr *biz.ConfigOverride) error {
	var err error
	if ovr.Scope == "organization" {
		_, err = r.pool.Exec(ctx, `
			INSERT INTO settings (id, key, module, name, description, value, type, scope,
				org_id, school_id, set_by, set_at, created_at, updated_at)
			VALUES ($1::uuid, $2, 'config', $2, '{}'::jsonb, $4::jsonb,
				COALESCE((SELECT type FROM settings WHERE scope='registry' AND key=$2), 'string'),
				'organization', $3::uuid, NULL, NULLIF($5,'')::uuid, $6, $6, $6)
			ON CONFLICT (key, org_id) WHERE scope='organization'
			DO UPDATE SET value=EXCLUDED.value, set_by=EXCLUDED.set_by, set_at=EXCLUDED.set_at, updated_at=EXCLUDED.updated_at`,
			ovr.ID, ovr.Key, ovr.OrgID, string(ovr.Value), ovr.SetBy, ovr.SetAt)
	} else {
		_, err = r.pool.Exec(ctx, `
			INSERT INTO settings (id, key, module, name, description, value, type, scope,
				org_id, school_id, set_by, set_at, created_at, updated_at)
			VALUES ($1::uuid, $2, 'config', $2, '{}'::jsonb, $5::jsonb,
				COALESCE((SELECT type FROM settings WHERE scope='registry' AND key=$2), 'string'),
				'school', $3::uuid, $4::uuid, NULLIF($6,'')::uuid, $7, $7, $7)
			ON CONFLICT (key, school_id) WHERE scope='school'
			DO UPDATE SET value=EXCLUDED.value, set_by=EXCLUDED.set_by, set_at=EXCLUDED.set_at, updated_at=EXCLUDED.updated_at`,
			ovr.ID, ovr.Key, ovr.OrgID, ovr.SchoolID, string(ovr.Value), ovr.SetBy, ovr.SetAt)
	}
	if err != nil {
		return fmt.Errorf("upsert config override: %w", pgxerr.Map(err))
	}
	return nil
}

func (r *PostgresRepository) InsertConsent(ctx context.Context, consent *biz.Consent) error {
	_, err := r.pool.Exec(ctx, `
		INSERT INTO consent (id, org_id, school_id, user_id, student_id, consent_type, policy_version, accepted_at, ip_address)
		VALUES ($1::uuid, $2::uuid, NULLIF($3,'')::uuid, $4::uuid, NULLIF($5,'')::uuid, $6, $7, $8, NULLIF($9,''))`,
		consent.ID, consent.OrgID, consent.SchoolID, consent.UserID, consent.StudentID,
		consent.ConsentType, consent.PolicyVersion, consent.AcceptedAt, consent.IPAddress)
	if err != nil {
		return fmt.Errorf("insert consent: %w", pgxerr.Map(err))
	}
	return nil
}

func (r *PostgresRepository) LatestVoiceConsent(ctx context.Context, orgID, schoolID string) (*biz.Consent, error) {
	var (
		consent biz.Consent
		school  sql.NullString
		student sql.NullString
		ip      sql.NullString
	)
	err := r.pool.QueryRow(ctx, `
		SELECT id::text, org_id::text, school_id::text, user_id::text, student_id::text,
			consent_type, policy_version, accepted_at, ip_address
		FROM consent
		WHERE org_id=$1::uuid AND school_id=$2::uuid AND consent_type=$3
		ORDER BY accepted_at DESC LIMIT 1`, orgID, schoolID, biz.ConsentVoicePolicy).
		Scan(&consent.ID, &consent.OrgID, &school, &consent.UserID, &student,
			&consent.ConsentType, &consent.PolicyVersion, &consent.AcceptedAt, &ip)
	if err != nil {
		return nil, fmt.Errorf("latest voice consent: %w", pgxerr.Map(err))
	}
	if school.Valid {
		consent.SchoolID = school.String
	}
	if student.Valid {
		consent.StudentID = student.String
	}
	if ip.Valid {
		consent.IPAddress = ip.String
	}
	return &consent, nil
}

func (r *PostgresRepository) ListConsentRows(ctx context.Context, orgID, schoolID string, schoolIDs []string) ([]*biz.ConsentRow, error) {
	if schoolID == "" && len(schoolIDs) == 0 {
		return []*biz.ConsentRow{}, nil
	}
	base := `
		SELECT c.id::text,
			COALESCE(c.school_id::text, ''),
			COALESCE(sch.name, ''),
			c.user_id::text,
			COALESCE(u.full_name, ''),
			COALESCE(c.student_id::text, ''),
			COALESCE(su.full_name, ''),
			COALESCE(COALESCE(c.school_id, st.school_id)::text, ''),
			c.consent_type, c.policy_version, c.accepted_at
		FROM consent c
		LEFT JOIN students st ON st.id = c.student_id
		LEFT JOIN users u ON u.id = c.user_id
		LEFT JOIN users su ON su.id = st.user_id
		LEFT JOIN school sch ON sch.id = COALESCE(c.school_id, st.school_id)
		WHERE c.org_id = $1::uuid AND `
	args := []any{orgID}
	var query string
	if schoolID != "" {
		query = base + `(c.school_id = $2::uuid OR (c.school_id IS NULL AND st.school_id = $2::uuid))
			ORDER BY c.accepted_at DESC LIMIT 200`
		args = append(args, schoolID)
	} else {
		query = base + `(c.school_id::text = ANY($2::text[])
			OR (c.school_id IS NULL AND st.school_id::text = ANY($2::text[]))
			OR (c.school_id IS NULL AND c.student_id IS NULL))
			ORDER BY c.accepted_at DESC LIMIT 200`
		args = append(args, schoolIDs)
	}
	rows, err := r.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list consent rows: %w", pgxerr.Map(err))
	}
	defer rows.Close()
	out := make([]*biz.ConsentRow, 0)
	for rows.Next() {
		var row biz.ConsentRow
		if scanErr := rows.Scan(&row.ID, &row.SchoolID, &row.SchoolName, &row.UserID, &row.UserName,
			&row.StudentID, &row.StudentName, &row.ResolvedSchoolID,
			&row.ConsentType, &row.PolicyVersion, &row.AcceptedAt); scanErr != nil {
			return nil, fmt.Errorf("scan consent row: %w", scanErr)
		}
		out = append(out, &row)
	}
	return out, rows.Err()
}
