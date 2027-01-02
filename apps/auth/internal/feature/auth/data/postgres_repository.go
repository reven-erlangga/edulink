package data

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/edulink/auth/internal/feature/auth/biz"
)

// PostgresUserRepository is the service-owned identity store (users, reset
// tokens, sessions, invitations, activation codes, audit).
type PostgresUserRepository struct {
	pool *pgxpool.Pool
}

// NewPostgresUserRepository opens and pings a PostgreSQL pool.
func NewPostgresUserRepository(ctx context.Context, dsn string) (*PostgresUserRepository, error) {
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		return nil, fmt.Errorf("create postgres pool: %w", err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("ping auth database: %w", err)
	}
	return &PostgresUserRepository{pool: pool}, nil
}

const userColumns = `
	id::text, organization_id::text, tenant, email, full_name,
	COALESCE(phone,''), COALESCE(photo_url,''), password_hash, roles, schools, classes,
	is_active, token_version, failed_attempts, locked_until, last_login_at, email_verified_at, created_at, updated_at`

type rowScanner interface {
	Scan(dest ...any) error
}

func scanUser(row rowScanner) (*biz.User, error) {
	var u biz.User
	if err := row.Scan(
		&u.ID, &u.OrganizationID, &u.Tenant, &u.Email, &u.FullName,
		&u.Phone, &u.PhotoURL, &u.PasswordHash, &u.Roles, &u.Schools, &u.Classes,
		&u.IsActive, &u.TokenVersion, &u.FailedAttempts, &u.LockedUntil, &u.LastLoginAt, &u.EmailVerifiedAt, &u.CreatedAt, &u.UpdatedAt,
	); err != nil {
		return nil, err
	}
	if u.Roles == nil {
		u.Roles = []string{}
	}
	if u.Schools == nil {
		u.Schools = []string{}
	}
	if u.Classes == nil {
		u.Classes = []string{}
	}
	return &u, nil
}

func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}

// FindByIdentifier queries a user by tenant and case-insensitive email.
func (r *PostgresUserRepository) FindByIdentifier(ctx context.Context, tenant, identifier string) (*biz.User, error) {
	const query = `SELECT ` + userColumns + `
		FROM auth_users
		WHERE lower(tenant) = lower($1) AND lower(email) = lower($2)
		LIMIT 1`
	u, err := scanUser(r.pool.QueryRow(ctx, query, tenant, biz.NormalizeEmail(identifier)))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("query auth user: %w", err)
	}
	return u, nil
}

// FindByID returns a user by id.
func (r *PostgresUserRepository) FindByID(ctx context.Context, id string) (*biz.User, error) {
	const query = `SELECT ` + userColumns + ` FROM auth_users WHERE id = $1::uuid LIMIT 1`
	u, err := scanUser(r.pool.QueryRow(ctx, query, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, biz.ErrUserNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("query auth user by id: %w", err)
	}
	return u, nil
}

// FindByEmail returns a user by tenant and case-insensitive email.
func (r *PostgresUserRepository) FindByEmail(ctx context.Context, tenant, email string) (*biz.User, error) {
	const query = `SELECT ` + userColumns + `
		FROM auth_users WHERE lower(tenant) = lower($1) AND lower(email) = lower($2) LIMIT 1`
	u, err := scanUser(r.pool.QueryRow(ctx, query, tenant, biz.NormalizeEmail(email)))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, biz.ErrUserNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("query auth user by email: %w", err)
	}
	return u, nil
}

// CreateUser inserts a new user.
func (r *PostgresUserRepository) CreateUser(ctx context.Context, user *biz.User) error {
	now := user.CreatedAt
	if now.IsZero() {
		now = time.Now().UTC()
	}
	updated := user.UpdatedAt
	if updated.IsZero() {
		updated = now
	}
	const query = `
		INSERT INTO auth_users
			(id, organization_id, tenant, email, full_name, phone, photo_url, password_hash,
			 roles, schools, classes, is_active, token_version, failed_attempts, locked_until,
			 last_login_at, created_at, updated_at)
		VALUES ($1::uuid, $2::uuid, $3, $4, $5, NULLIF($6,''), NULLIF($7,''), $8,
		        $9, $10, $11, $12, $13, $14, $15, $16, $17, $18)`
	_, err := r.pool.Exec(ctx, query,
		user.ID, user.OrganizationID, user.Tenant, biz.NormalizeEmail(user.Email), user.FullName,
		user.Phone, user.PhotoURL, user.PasswordHash, nonNil(user.Roles), nonNil(user.Schools),
		nonNil(user.Classes), user.IsActive, user.TokenVersion, user.FailedAttempts, user.LockedUntil,
		user.LastLoginAt, now, updated,
	)
	if isUniqueViolation(err) {
		return biz.ErrEmailTaken
	}
	if err != nil {
		return fmt.Errorf("insert auth user: %w", err)
	}
	return nil
}

// UpdateUser updates mutable identity fields. Authorization scope changes bump
// token_version so previously issued tokens become stale.
func (r *PostgresUserRepository) UpdateUser(ctx context.Context, user *biz.User) error {
	const query = `
		UPDATE auth_users
		SET email = $2, full_name = $3, phone = NULLIF($4,''), photo_url = NULLIF($5,''),
		    roles = $6, schools = $7, classes = $8, is_active = $9, updated_at = $10,
		    token_version = CASE
		        WHEN roles IS DISTINCT FROM $6 OR schools IS DISTINCT FROM $7 OR classes IS DISTINCT FROM $8
		        THEN token_version + 1 ELSE token_version END
		WHERE id = $1::uuid
		RETURNING token_version`
	err := r.pool.QueryRow(ctx, query,
		user.ID, biz.NormalizeEmail(user.Email), user.FullName, user.Phone, user.PhotoURL,
		nonNil(user.Roles), nonNil(user.Schools), nonNil(user.Classes), user.IsActive, user.UpdatedAt,
	).Scan(&user.TokenVersion)
	if isUniqueViolation(err) {
		return biz.ErrEmailTaken
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return biz.ErrUserNotFound
	}
	if err != nil {
		return fmt.Errorf("update auth user: %w", err)
	}
	return nil
}

// UpdatePassword updates password hash and clears lockout state.
func (r *PostgresUserRepository) UpdatePassword(ctx context.Context, userID, passwordHash string, now time.Time) error {
	tag, err := r.pool.Exec(ctx, `
		UPDATE auth_users
		SET password_hash = $2, failed_attempts = 0, locked_until = NULL, updated_at = $3
		WHERE id = $1::uuid`, userID, passwordHash, now)
	if err != nil {
		return fmt.Errorf("update auth password: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return biz.ErrUserNotFound
	}
	return nil
}

// UpdateRoles updates role/school/class snapshots and bumps token_version when
// the authorization scope actually changes.
func (r *PostgresUserRepository) UpdateRoles(ctx context.Context, userID string, roles, schools, classes []string, now time.Time) error {
	tag, err := r.pool.Exec(ctx, `
		UPDATE auth_users
		SET roles = $2, schools = $3, classes = $4, updated_at = $5,
		    token_version = CASE
		        WHEN roles IS DISTINCT FROM $2 OR schools IS DISTINCT FROM $3 OR classes IS DISTINCT FROM $4
		        THEN token_version + 1 ELSE token_version END
		WHERE id = $1::uuid`, userID, nonNil(roles), nonNil(schools), nonNil(classes), now)
	if err != nil {
		return fmt.Errorf("update auth roles: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return biz.ErrUserNotFound
	}
	return nil
}

// SetActive toggles is_active.
func (r *PostgresUserRepository) SetActive(ctx context.Context, userID string, active bool, now time.Time) error {
	tag, err := r.pool.Exec(ctx, `
		UPDATE auth_users
		SET is_active = $2, updated_at = $3, token_version = token_version + 1
		WHERE id = $1::uuid`, userID, active, now)
	if err != nil {
		return fmt.Errorf("update auth active: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return biz.ErrUserNotFound
	}
	return nil
}

// RecordFailedLogin atomically increments failed attempts and applies lockout.
func (r *PostgresUserRepository) RecordFailedLogin(ctx context.Context, userID string, now time.Time, maxAttempts int, lockDuration time.Duration) (int, *time.Time, error) {
	var (
		failed int
		locked *time.Time
	)
	err := r.pool.QueryRow(ctx, `
		UPDATE auth_users
		SET failed_attempts = failed_attempts + 1,
		    locked_until = CASE WHEN failed_attempts + 1 >= $2 THEN $3::timestamptz ELSE locked_until END,
		    updated_at = $4
		WHERE id = $1::uuid
		RETURNING failed_attempts, locked_until`,
		userID, maxAttempts, now.Add(lockDuration), now,
	).Scan(&failed, &locked)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, nil, biz.ErrUserNotFound
	}
	if err != nil {
		return 0, nil, fmt.Errorf("record failed login: %w", err)
	}
	return failed, locked, nil
}

// ResetLoginState clears lockout state and updates last_login_at.
func (r *PostgresUserRepository) ResetLoginState(ctx context.Context, userID string, now time.Time) error {
	tag, err := r.pool.Exec(ctx, `
		UPDATE auth_users
		SET failed_attempts = 0, locked_until = NULL, last_login_at = $2, updated_at = $2
		WHERE id = $1::uuid`, userID, now)
	if err != nil {
		return fmt.Errorf("reset auth login state: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return biz.ErrUserNotFound
	}
	return nil
}

// ListUsers lists users in a tenant with optional search.
func (r *PostgresUserRepository) ListUsers(ctx context.Context, tenant, search string, limit, offset int) ([]biz.User, error) {
	const query = `SELECT ` + userColumns + `
		FROM auth_users
		WHERE lower(tenant) = lower($1)
		  AND ($2 = '' OR email ILIKE '%' || $2 || '%' OR full_name ILIKE '%' || $2 || '%')
		ORDER BY created_at DESC, email ASC
		LIMIT $3 OFFSET $4`
	rows, err := r.pool.Query(ctx, query, tenant, search, limit, offset)
	if err != nil {
		return nil, fmt.Errorf("list auth users: %w", err)
	}
	defer rows.Close()
	out := make([]biz.User, 0)
	for rows.Next() {
		u, err := scanUser(rows)
		if err != nil {
			return nil, fmt.Errorf("scan auth user: %w", err)
		}
		out = append(out, *u)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate auth users: %w", err)
	}
	return out, nil
}

// IssueResetToken atomically checks the per-user cooldown and stores a hashed
// token. Locking the user row serializes concurrent reset requests.
func (r *PostgresUserRepository) IssueResetToken(ctx context.Context, userID, tokenHash string, now, expiresAt time.Time, cooldown time.Duration) (bool, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return false, fmt.Errorf("begin password reset transaction: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var lockedID string
	err = tx.QueryRow(ctx, `SELECT id::text FROM auth_users WHERE id = $1::uuid FOR UPDATE`, userID).Scan(&lockedID)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("lock auth user for password reset: %w", err)
	}

	var recent bool
	if err := tx.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM auth_password_reset_tokens
			WHERE user_id = $1::uuid AND created_at > $2
		)`, userID, now.Add(-cooldown)).Scan(&recent); err != nil {
		return false, fmt.Errorf("check password reset cooldown: %w", err)
	}
	if recent {
		return false, nil
	}

	if _, err := tx.Exec(ctx, `
		INSERT INTO auth_password_reset_tokens (user_id, token_hash, expires_at, created_at)
		VALUES ($1::uuid, $2, $3, $4)`, userID, tokenHash, expiresAt, now); err != nil {
		return false, fmt.Errorf("insert password reset token: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return false, fmt.Errorf("commit password reset token: %w", err)
	}
	return true, nil
}

// PeekResetToken returns the token owner without consuming the token, so the
// usecase can resolve organization policy and validate the new password
// before the atomic consume.
func (r *PostgresUserRepository) PeekResetToken(ctx context.Context, tokenHash string, now time.Time) (*biz.User, error) {
	var u biz.User
	err := r.pool.QueryRow(ctx, `
		SELECT u.id::text, u.organization_id::text, u.tenant, u.email, u.full_name,
		       COALESCE(u.phone,''), COALESCE(u.photo_url,''), u.password_hash,
		       u.roles, u.schools, u.classes, u.is_active, u.token_version, u.failed_attempts,
		       u.locked_until, u.last_login_at, u.email_verified_at, u.created_at, u.updated_at
		FROM auth_password_reset_tokens t
		JOIN auth_users u ON u.id = t.user_id
		WHERE t.token_hash = $1 AND t.consumed_at IS NULL AND t.expires_at > $2 AND u.is_active
		LIMIT 1`, tokenHash, now).Scan(
		&u.ID, &u.OrganizationID, &u.Tenant, &u.Email, &u.FullName,
		&u.Phone, &u.PhotoURL, &u.PasswordHash,
		&u.Roles, &u.Schools, &u.Classes, &u.IsActive, &u.TokenVersion, &u.FailedAttempts,
		&u.LockedUntil, &u.LastLoginAt, &u.EmailVerifiedAt, &u.CreatedAt, &u.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, biz.ErrResetTokenInvalid
	}
	if err != nil {
		return nil, fmt.Errorf("query password reset token owner: %w", err)
	}
	if u.Roles == nil {
		u.Roles = []string{}
	}
	if u.Schools == nil {
		u.Schools = []string{}
	}
	if u.Classes == nil {
		u.Classes = []string{}
	}
	return &u, nil
}

// ConsumeResetToken atomically validates a single-use token, updates the
// password hash, and consumes all outstanding tokens for the user.
func (r *PostgresUserRepository) ConsumeResetToken(ctx context.Context, tokenHash string, now time.Time, passwordHash string) (*biz.User, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("begin consume password reset transaction: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var (
		consumedAt *time.Time
		expiresAt  time.Time
		u          biz.User
	)
	err = tx.QueryRow(ctx, `
		SELECT t.consumed_at, t.expires_at,
		       u.id::text, u.organization_id::text, u.tenant, u.email, u.full_name,
		       COALESCE(u.phone,''), COALESCE(u.photo_url,''), u.password_hash,
		       u.roles, u.schools, u.classes, u.is_active, u.token_version, u.failed_attempts,
		       u.locked_until, u.last_login_at, u.email_verified_at, u.created_at, u.updated_at
		FROM auth_password_reset_tokens t
		JOIN auth_users u ON u.id = t.user_id
		WHERE t.token_hash = $1
		FOR UPDATE OF t, u`, tokenHash).Scan(
		&consumedAt, &expiresAt,
		&u.ID, &u.OrganizationID, &u.Tenant, &u.Email, &u.FullName,
		&u.Phone, &u.PhotoURL, &u.PasswordHash,
		&u.Roles, &u.Schools, &u.Classes, &u.IsActive, &u.TokenVersion, &u.FailedAttempts,
		&u.LockedUntil, &u.LastLoginAt, &u.EmailVerifiedAt, &u.CreatedAt, &u.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, biz.ErrResetTokenInvalid
	}
	if err != nil {
		return nil, fmt.Errorf("query password reset token: %w", err)
	}
	if consumedAt != nil || !expiresAt.After(now) || !u.IsActive {
		return nil, biz.ErrResetTokenInvalid
	}

	if _, err := tx.Exec(ctx, `
		UPDATE auth_users
		SET password_hash = $1, failed_attempts = 0, locked_until = NULL, updated_at = $2,
		    token_version = token_version + 1
		WHERE id = $3::uuid`, passwordHash, now, u.ID); err != nil {
		return nil, fmt.Errorf("update password hash: %w", err)
	}
	if _, err := tx.Exec(ctx, `
		UPDATE auth_password_reset_tokens
		SET consumed_at = $1
		WHERE user_id = $2::uuid AND consumed_at IS NULL`, now, u.ID); err != nil {
		return nil, fmt.Errorf("consume password reset tokens: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("commit password reset: %w", err)
	}
	u.PasswordHash = passwordHash
	u.TokenVersion++
	return &u, nil
}

// --- Sessions ---------------------------------------------------------------

const sessionColumns = `
	id::text, user_id::text, COALESCE(organization_id::text,''), tenant,
	COALESCE(device,''), COALESCE(ip,''), COALESCE(user_agent,''),
	COALESCE(source,'legacy'), COALESCE(hydra_session_id,''),
	created_at, last_seen_at, expires_at, revoked_at`

func scanSession(row rowScanner) (*biz.Session, error) {
	var s biz.Session
	if err := row.Scan(
		&s.ID, &s.UserID, &s.OrganizationID, &s.Tenant,
		&s.Device, &s.IP, &s.UserAgent,
		&s.Source, &s.HydraSessionID,
		&s.CreatedAt, &s.LastSeenAt, &s.ExpiresAt, &s.RevokedAt,
	); err != nil {
		return nil, err
	}
	return &s, nil
}

// CreateSession inserts a login session.
func (r *PostgresUserRepository) CreateSession(ctx context.Context, session *biz.Session) error {
	source := strings.TrimSpace(session.Source)
	if source == "" {
		source = biz.SessionSourceLegacy
	}
	_, err := r.pool.Exec(ctx, `
		INSERT INTO auth_sessions
			(id, user_id, organization_id, tenant, device, ip, user_agent,
			 source, hydra_session_id, created_at, last_seen_at, expires_at, revoked_at)
		VALUES ($1::uuid, $2::uuid, NULLIF($3,'')::uuid, $4, NULLIF($5,''), NULLIF($6,''),
		        NULLIF($7,''), $8, NULLIF($9,''), $10, $11, $12, $13)`,
		session.ID, session.UserID, session.OrganizationID, session.Tenant,
		session.Device, session.IP, session.UserAgent,
		source, session.HydraSessionID,
		session.CreatedAt, session.LastSeenAt, session.ExpiresAt, session.RevokedAt,
	)
	if err != nil {
		return fmt.Errorf("insert auth session: %w", err)
	}
	return nil
}

// GetSession returns a session by id.
func (r *PostgresUserRepository) GetSession(ctx context.Context, id string) (*biz.Session, error) {
	s, err := scanSession(r.pool.QueryRow(ctx, `SELECT `+sessionColumns+` FROM auth_sessions WHERE id = $1::uuid`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, biz.ErrSessionNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get auth session: %w", err)
	}
	return s, nil
}

// ListSessions lists sessions for a user.
func (r *PostgresUserRepository) ListSessions(ctx context.Context, userID string) ([]biz.Session, error) {
	rows, err := r.pool.Query(ctx, `SELECT `+sessionColumns+`
		FROM auth_sessions WHERE user_id = $1::uuid ORDER BY created_at DESC`, userID)
	if err != nil {
		return nil, fmt.Errorf("list auth sessions: %w", err)
	}
	defer rows.Close()
	out := make([]biz.Session, 0)
	for rows.Next() {
		s, err := scanSession(rows)
		if err != nil {
			return nil, fmt.Errorf("scan auth session: %w", err)
		}
		out = append(out, *s)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate auth sessions: %w", err)
	}
	return out, nil
}

// RevokeSession revokes one session owned by userID.
func (r *PostgresUserRepository) RevokeSession(ctx context.Context, userID, sessionID string, now time.Time) (bool, error) {
	tag, err := r.pool.Exec(ctx, `
		UPDATE auth_sessions SET revoked_at = $1
		WHERE id = $2::uuid AND user_id = $3::uuid AND revoked_at IS NULL`,
		now, sessionID, userID)
	if err != nil {
		return false, fmt.Errorf("revoke auth session: %w", err)
	}
	return tag.RowsAffected() > 0, nil
}

// RevokeAllSessions revokes all sessions for a user except keepSessionID.
func (r *PostgresUserRepository) RevokeAllSessions(ctx context.Context, userID, keepSessionID string, now time.Time) (int, error) {
	tag, err := r.pool.Exec(ctx, `
		UPDATE auth_sessions SET revoked_at = $1
		WHERE user_id = $2::uuid AND revoked_at IS NULL
		  AND ($3 = '' OR id <> $3::uuid)`,
		now, userID, keepSessionID)
	if err != nil {
		return 0, fmt.Errorf("revoke all auth sessions: %w", err)
	}
	return int(tag.RowsAffected()), nil
}

// TouchSession updates last_seen_at.
func (r *PostgresUserRepository) TouchSession(ctx context.Context, id string, now time.Time) error {
	_, err := r.pool.Exec(ctx, `UPDATE auth_sessions SET last_seen_at = $1 WHERE id = $2::uuid`, now, id)
	if err != nil {
		return fmt.Errorf("touch auth session: %w", err)
	}
	return nil
}

// --- Invitations ------------------------------------------------------------

const invitationColumns = `
	id::text, organization_id::text, tenant, COALESCE(school_id::text,''),
	full_name, email, COALESCE(phone,''), role, token_hash, status, expires_at,
	COALESCE(invited_by::text,''), COALESCE(created_user_id::text,''),
	created_at, used_at, cancelled_at`

func scanInvitation(row rowScanner) (*biz.Invitation, error) {
	var inv biz.Invitation
	if err := row.Scan(
		&inv.ID, &inv.OrganizationID, &inv.Tenant, &inv.SchoolID,
		&inv.FullName, &inv.Email, &inv.Phone, &inv.Role, &inv.TokenHash, &inv.Status,
		&inv.ExpiresAt, &inv.InvitedBy, &inv.CreatedUserID, &inv.CreatedAt,
		&inv.UsedAt, &inv.CancelledAt,
	); err != nil {
		return nil, err
	}
	return &inv, nil
}

// CreateInvitation inserts a new invitation.
func (r *PostgresUserRepository) CreateInvitation(ctx context.Context, inv *biz.Invitation) error {
	_, err := r.pool.Exec(ctx, `
		INSERT INTO auth_invitations
			(id, organization_id, tenant, school_id, full_name, email, phone, role,
			 token_hash, status, expires_at, invited_by, created_user_id, created_at)
		VALUES ($1::uuid, $2::uuid, $3, NULLIF($4,'')::uuid, $5, $6, NULLIF($7,''), $8,
		        $9, $10, $11, NULLIF($12,'')::uuid, NULLIF($13,'')::uuid, $14)`,
		inv.ID, inv.OrganizationID, inv.Tenant, inv.SchoolID, inv.FullName,
		biz.NormalizeEmail(inv.Email), inv.Phone, inv.Role,
		inv.TokenHash, inv.Status, inv.ExpiresAt, inv.InvitedBy, inv.CreatedUserID, inv.CreatedAt,
	)
	if isUniqueViolation(err) {
		return biz.ErrInvitationInvalid
	}
	if err != nil {
		return fmt.Errorf("insert invitation: %w", err)
	}
	return nil
}

// ListInvitations lists invitations for an organization.
func (r *PostgresUserRepository) ListInvitations(ctx context.Context, organizationID, status string) ([]biz.Invitation, error) {
	rows, err := r.pool.Query(ctx, `SELECT `+invitationColumns+`
		FROM auth_invitations
		WHERE organization_id = $1::uuid AND ($2 = '' OR status = $2)
		ORDER BY created_at DESC LIMIT 200`, organizationID, status)
	if err != nil {
		return nil, fmt.Errorf("list invitations: %w", err)
	}
	defer rows.Close()
	out := make([]biz.Invitation, 0)
	for rows.Next() {
		inv, err := scanInvitation(rows)
		if err != nil {
			return nil, fmt.Errorf("scan invitation: %w", err)
		}
		inv.TokenHash = ""
		out = append(out, *inv)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate invitations: %w", err)
	}
	return out, nil
}

// FindInvitationByID returns an invitation by id.
func (r *PostgresUserRepository) FindInvitationByID(ctx context.Context, id string) (*biz.Invitation, error) {
	inv, err := scanInvitation(r.pool.QueryRow(ctx, `SELECT `+invitationColumns+` FROM auth_invitations WHERE id = $1::uuid`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, biz.ErrInvitationNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("find invitation: %w", err)
	}
	return inv, nil
}

// FindInvitationByTokenHash returns an invitation by token hash.
func (r *PostgresUserRepository) FindInvitationByTokenHash(ctx context.Context, tokenHash string) (*biz.Invitation, error) {
	inv, err := scanInvitation(r.pool.QueryRow(ctx, `SELECT `+invitationColumns+` FROM auth_invitations WHERE token_hash = $1 LIMIT 1`, tokenHash))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, biz.ErrInvitationNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("find invitation by token: %w", err)
	}
	return inv, nil
}

// UpdateInvitationToken rotates an invitation token and expiry.
func (r *PostgresUserRepository) UpdateInvitationToken(ctx context.Context, id, tokenHash string, expiresAt, now time.Time) error {
	tag, err := r.pool.Exec(ctx, `
		UPDATE auth_invitations
		SET token_hash = $2, expires_at = $3, status = 'pending',
		    used_at = NULL, cancelled_at = NULL, updated_at = $4
		WHERE id = $1::uuid`, id, tokenHash, expiresAt, now)
	if err != nil {
		return fmt.Errorf("update invitation token: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return biz.ErrInvitationNotFound
	}
	return nil
}

// CancelInvitation marks an invitation cancelled.
func (r *PostgresUserRepository) CancelInvitation(ctx context.Context, id string, now time.Time) error {
	tag, err := r.pool.Exec(ctx, `
		UPDATE auth_invitations SET status = 'cancelled', cancelled_at = $2, updated_at = $2
		WHERE id = $1::uuid`, id, now)
	if err != nil {
		return fmt.Errorf("cancel invitation: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return biz.ErrInvitationNotFound
	}
	return nil
}

// AcceptInvitation atomically validates the invitation, creates the user, and
// marks the invitation used.
func (r *PostgresUserRepository) AcceptInvitation(ctx context.Context, tokenHash string, now time.Time, user *biz.User, passwordHash string) (*biz.User, *biz.Invitation, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, nil, fmt.Errorf("begin accept invitation transaction: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	inv, err := scanInvitation(tx.QueryRow(ctx, `SELECT `+invitationColumns+`
		FROM auth_invitations WHERE token_hash = $1 FOR UPDATE`, tokenHash))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil, biz.ErrInvitationNotFound
	}
	if err != nil {
		return nil, nil, fmt.Errorf("lock invitation: %w", err)
	}
	if inv.Status != "pending" {
		return nil, nil, biz.ErrInvitationNotPending
	}
	if !inv.ExpiresAt.After(now) {
		return nil, nil, biz.ErrInvitationExpired
	}
	var exists bool
	if err := tx.QueryRow(ctx, `
		SELECT EXISTS (SELECT 1 FROM auth_users WHERE lower(tenant) = lower($1) AND lower(email) = lower($2))`,
		user.Tenant, biz.NormalizeEmail(user.Email)).Scan(&exists); err != nil {
		return nil, nil, fmt.Errorf("check invitation email: %w", err)
	}
	if exists {
		return nil, nil, biz.ErrEmailTaken
	}
	_, err = tx.Exec(ctx, `
		INSERT INTO auth_users
			(id, organization_id, tenant, email, full_name, phone, photo_url, password_hash,
			 roles, schools, classes, is_active, failed_attempts, locked_until, last_login_at,
			 created_at, updated_at)
		VALUES ($1::uuid, $2::uuid, $3, $4, $5, NULLIF($6,''), NULLIF($7,''), $8,
		        $9, $10, $11, $12, $13, $14, $15, $16, $17)`,
		user.ID, user.OrganizationID, user.Tenant, biz.NormalizeEmail(user.Email), user.FullName,
		user.Phone, user.PhotoURL, passwordHash, nonNil(user.Roles), nonNil(user.Schools),
		nonNil(user.Classes), user.IsActive, user.FailedAttempts, user.LockedUntil, user.LastLoginAt,
		user.CreatedAt, user.UpdatedAt,
	)
	if isUniqueViolation(err) {
		return nil, nil, biz.ErrEmailTaken
	}
	if err != nil {
		return nil, nil, fmt.Errorf("insert invited user: %w", err)
	}
	if _, err := tx.Exec(ctx, `
		UPDATE auth_invitations
		SET status = 'used', used_at = $2, created_user_id = $3::uuid, updated_at = $2
		WHERE id = $1::uuid`, inv.ID, now, user.ID); err != nil {
		return nil, nil, fmt.Errorf("mark invitation used: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, nil, fmt.Errorf("commit accept invitation: %w", err)
	}
	used := now
	inv.Status = "used"
	inv.UsedAt = &used
	inv.CreatedUserID = user.ID
	user.PasswordHash = passwordHash
	return user, inv, nil
}

// --- Activation codes -------------------------------------------------------

const activationColumns = `
	id::text, organization_id::text, tenant, COALESCE(school_id::text,''),
	code, role, COALESCE(target_id,''), COALESCE(full_name,''), COALESCE(email,''), status,
	expires_at, COALESCE(user_id::text,''), created_at, used_at`

func scanActivation(row rowScanner) (*biz.ActivationCode, error) {
	var c biz.ActivationCode
	if err := row.Scan(
		&c.ID, &c.OrganizationID, &c.Tenant, &c.SchoolID,
		&c.Code, &c.Role, &c.TargetID, &c.FullName, &c.Email, &c.Status,
		&c.ExpiresAt, &c.UserID, &c.CreatedAt, &c.UsedAt,
	); err != nil {
		return nil, err
	}
	return &c, nil
}

// IssueActivationCode inserts a new activation code.
func (r *PostgresUserRepository) IssueActivationCode(ctx context.Context, code *biz.ActivationCode) error {
	_, err := r.pool.Exec(ctx, `
		INSERT INTO auth_activation_codes
			(id, organization_id, tenant, school_id, code, role, target_id, full_name,
			 email, status, expires_at, created_at)
		VALUES ($1::uuid, $2::uuid, $3, NULLIF($4,'')::uuid, upper($5), $6, NULLIF($7,''),
		        $8, NULLIF($9,''), $10, $11, $12)`,
		code.ID, code.OrganizationID, code.Tenant, code.SchoolID, code.Code, code.Role,
		code.TargetID, code.FullName, code.Email, code.Status, code.ExpiresAt, code.CreatedAt,
	)
	if isUniqueViolation(err) {
		return biz.ErrActivationInvalid
	}
	if err != nil {
		return fmt.Errorf("insert activation code: %w", err)
	}
	return nil
}

// FindActivationCode returns a code by canonical uppercase value.
func (r *PostgresUserRepository) FindActivationCode(ctx context.Context, code string) (*biz.ActivationCode, error) {
	c, err := scanActivation(r.pool.QueryRow(ctx, `SELECT `+activationColumns+`
		FROM auth_activation_codes WHERE upper(code) = upper($1) LIMIT 1`, strings.TrimSpace(code)))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, biz.ErrActivationInvalid
	}
	if err != nil {
		return nil, fmt.Errorf("find activation code: %w", err)
	}
	return c, nil
}

// ConsumeActivationCode atomically validates the code, creates the user, and
// marks the code used.
func (r *PostgresUserRepository) ConsumeActivationCode(ctx context.Context, code string, now time.Time, user *biz.User, passwordHash string) (*biz.User, *biz.ActivationCode, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, nil, fmt.Errorf("begin activation transaction: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	item, err := scanActivation(tx.QueryRow(ctx, `SELECT `+activationColumns+`
		FROM auth_activation_codes WHERE upper(code) = upper($1) FOR UPDATE`, strings.TrimSpace(code)))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil, biz.ErrActivationInvalid
	}
	if err != nil {
		return nil, nil, fmt.Errorf("lock activation code: %w", err)
	}
	if item.Status != "unused" {
		return nil, nil, biz.ErrActivationUsed
	}
	if item.ExpiresAt != nil && !item.ExpiresAt.After(now) {
		return nil, nil, biz.ErrActivationExpired
	}
	var exists bool
	if err := tx.QueryRow(ctx, `
		SELECT EXISTS (SELECT 1 FROM auth_users WHERE lower(tenant) = lower($1) AND lower(email) = lower($2))`,
		user.Tenant, biz.NormalizeEmail(user.Email)).Scan(&exists); err != nil {
		return nil, nil, fmt.Errorf("check activation email: %w", err)
	}
	if exists {
		return nil, nil, biz.ErrEmailTaken
	}
	_, err = tx.Exec(ctx, `
		INSERT INTO auth_users
			(id, organization_id, tenant, email, full_name, phone, photo_url, password_hash,
			 roles, schools, classes, is_active, failed_attempts, locked_until, last_login_at,
			 created_at, updated_at)
		VALUES ($1::uuid, $2::uuid, $3, $4, $5, NULLIF($6,''), NULLIF($7,''), $8,
		        $9, $10, $11, $12, $13, $14, $15, $16, $17)`,
		user.ID, user.OrganizationID, user.Tenant, biz.NormalizeEmail(user.Email), user.FullName,
		user.Phone, user.PhotoURL, passwordHash, nonNil(user.Roles), nonNil(user.Schools),
		nonNil(user.Classes), user.IsActive, user.FailedAttempts, user.LockedUntil, user.LastLoginAt,
		user.CreatedAt, user.UpdatedAt,
	)
	if isUniqueViolation(err) {
		return nil, nil, biz.ErrEmailTaken
	}
	if err != nil {
		return nil, nil, fmt.Errorf("insert activated user: %w", err)
	}
	if _, err := tx.Exec(ctx, `
		UPDATE auth_activation_codes
		SET status = 'used', used_at = $2, user_id = $3::uuid
		WHERE id = $1::uuid`, item.ID, now, user.ID); err != nil {
		return nil, nil, fmt.Errorf("mark activation used: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, nil, fmt.Errorf("commit activation: %w", err)
	}
	used := now
	item.Status = "used"
	item.UsedAt = &used
	item.UserID = user.ID
	user.PasswordHash = passwordHash
	return user, item, nil
}

// --- Audit ------------------------------------------------------------------

// WriteAudit inserts an auth audit event.
func (r *PostgresUserRepository) WriteAudit(ctx context.Context, event *biz.AuditEvent) error {
	encode := func(m map[string]any) string {
		if m == nil {
			return ""
		}
		raw, err := json.Marshal(m)
		if err != nil {
			return ""
		}
		return string(raw)
	}
	_, err := r.pool.Exec(ctx, `
		INSERT INTO auth_audit_logs
			(id, action, actor_user_id, target_user_id, organization_id, tenant,
			 school_id, ip, user_agent, before, after, meta, created_at)
		VALUES ($1::uuid, $2, NULLIF($3,'')::uuid, NULLIF($4,'')::uuid,
		        NULLIF($5,'')::uuid, NULLIF($6,''), NULLIF($7,'')::uuid,
		        NULLIF($8,''), NULLIF($9,''), NULLIF($10,'')::jsonb,
		        NULLIF($11,'')::jsonb, NULLIF($12,'')::jsonb, $13)`,
		event.ID, event.Action, event.ActorUserID, event.TargetUserID,
		event.OrganizationID, event.Tenant, event.SchoolID, event.IP, event.UserAgent,
		encode(event.Before), encode(event.After), encode(event.Meta), event.CreatedAt,
	)
	if err != nil {
		return fmt.Errorf("insert auth audit: %w", err)
	}
	return nil
}

// Close closes the underlying pool.
func (r *PostgresUserRepository) Close() {
	r.pool.Close()
}

// --- MFA / email verification (PostgreSQL) ---

func (r *PostgresUserRepository) GetUserMfa(ctx context.Context, userID string) (*biz.UserMfa, error) {
	var rec biz.UserMfa
	err := r.pool.QueryRow(ctx, `
		SELECT user_id::text, secret, status, enrolled_at, created_at, updated_at
		FROM auth_user_mfa WHERE user_id = $1::uuid`, userID).Scan(
		&rec.UserID, &rec.Secret, &rec.Status, &rec.EnrolledAt, &rec.CreatedAt, &rec.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("query user mfa: %w", err)
	}
	return &rec, nil
}

func (r *PostgresUserRepository) UpsertUserMfa(ctx context.Context, rec *biz.UserMfa) error {
	_, err := r.pool.Exec(ctx, `
		INSERT INTO auth_user_mfa (user_id, secret, status, enrolled_at, created_at, updated_at)
		VALUES ($1::uuid, $2, $3, $4, $5, $6)
		ON CONFLICT (user_id) DO UPDATE
		SET secret = EXCLUDED.secret, status = EXCLUDED.status,
		    enrolled_at = EXCLUDED.enrolled_at, updated_at = EXCLUDED.updated_at`,
		rec.UserID, rec.Secret, rec.Status, rec.EnrolledAt, rec.CreatedAt, rec.UpdatedAt,
	)
	if err != nil {
		return fmt.Errorf("upsert user mfa: %w", err)
	}
	return nil
}

func (r *PostgresUserRepository) DeleteUserMfa(ctx context.Context, userID string) error {
	_, err := r.pool.Exec(ctx, `DELETE FROM auth_user_mfa WHERE user_id = $1::uuid`, userID)
	if err != nil {
		return fmt.Errorf("delete user mfa: %w", err)
	}
	return nil
}

func (r *PostgresUserRepository) CreateMfaChallenge(ctx context.Context, challenge *biz.MfaLoginChallenge) error {
	_, err := r.pool.Exec(ctx, `
		INSERT INTO auth_mfa_login_challenges
			(id, token_hash, user_id, role, purpose, tenant, ip, user_agent, device, attempts, expires_at, created_at)
		VALUES ($1::uuid, $2, $3::uuid, $4, $5, $6, $7, $8, $9, $10, $11, $12)`,
		challenge.ID, challenge.TokenHash, challenge.UserID, challenge.Role, challenge.Purpose,
		challenge.Tenant, challenge.IP, challenge.UserAgent, challenge.Device, challenge.Attempts,
		challenge.ExpiresAt, challenge.CreatedAt,
	)
	if err != nil {
		return fmt.Errorf("insert mfa challenge: %w", err)
	}
	return nil
}

func (r *PostgresUserRepository) GetMfaChallengeByTokenHash(ctx context.Context, tokenHash string) (*biz.MfaLoginChallenge, error) {
	var c biz.MfaLoginChallenge
	err := r.pool.QueryRow(ctx, `
		SELECT id::text, token_hash, user_id::text, role, purpose, tenant, ip, user_agent, device,
		       attempts, expires_at, consumed_at, created_at
		FROM auth_mfa_login_challenges WHERE token_hash = $1`, tokenHash).Scan(
		&c.ID, &c.TokenHash, &c.UserID, &c.Role, &c.Purpose, &c.Tenant, &c.IP, &c.UserAgent, &c.Device,
		&c.Attempts, &c.ExpiresAt, &c.ConsumedAt, &c.CreatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("query mfa challenge: %w", err)
	}
	return &c, nil
}

func (r *PostgresUserRepository) ConsumeMfaChallenge(ctx context.Context, tokenHash string, now time.Time) error {
	_, err := r.pool.Exec(ctx, `
		UPDATE auth_mfa_login_challenges SET consumed_at = $2
		WHERE token_hash = $1 AND consumed_at IS NULL`, tokenHash, now)
	if err != nil {
		return fmt.Errorf("consume mfa challenge: %w", err)
	}
	return nil
}

func (r *PostgresUserRepository) RecordMfaChallengeAttempt(ctx context.Context, tokenHash string, _ time.Time) (int, error) {
	var attempts int
	err := r.pool.QueryRow(ctx, `
		UPDATE auth_mfa_login_challenges SET attempts = attempts + 1
		WHERE token_hash = $1 AND consumed_at IS NULL
		RETURNING attempts`, tokenHash).Scan(&attempts)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, nil
	}
	if err != nil {
		return 0, fmt.Errorf("record mfa challenge attempt: %w", err)
	}
	return attempts, nil
}

func (r *PostgresUserRepository) IssueEmailVerification(ctx context.Context, rec *biz.EmailVerification) error {
	_, err := r.pool.Exec(ctx, `
		INSERT INTO auth_email_verification_tokens (user_id, code_hash, attempts, expires_at, created_at)
		VALUES ($1::uuid, $2, $3, $4, $5)
		ON CONFLICT (user_id) DO UPDATE
		SET code_hash = EXCLUDED.code_hash, attempts = 0, expires_at = EXCLUDED.expires_at,
		    consumed_at = NULL, created_at = EXCLUDED.created_at`,
		rec.UserID, rec.CodeHash, rec.Attempts, rec.ExpiresAt, rec.CreatedAt,
	)
	if err != nil {
		return fmt.Errorf("issue email verification: %w", err)
	}
	return nil
}

func (r *PostgresUserRepository) GetEmailVerification(ctx context.Context, userID string) (*biz.EmailVerification, error) {
	var rec biz.EmailVerification
	err := r.pool.QueryRow(ctx, `
		SELECT user_id::text, code_hash, attempts, expires_at, consumed_at, created_at
		FROM auth_email_verification_tokens WHERE user_id = $1::uuid`, userID).Scan(
		&rec.UserID, &rec.CodeHash, &rec.Attempts, &rec.ExpiresAt, &rec.ConsumedAt, &rec.CreatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("query email verification: %w", err)
	}
	return &rec, nil
}

func (r *PostgresUserRepository) ConsumeEmailVerification(ctx context.Context, userID string, now time.Time) error {
	_, err := r.pool.Exec(ctx, `
		UPDATE auth_email_verification_tokens SET consumed_at = $2
		WHERE user_id = $1::uuid AND consumed_at IS NULL`, userID, now)
	if err != nil {
		return fmt.Errorf("consume email verification: %w", err)
	}
	return nil
}

func (r *PostgresUserRepository) RecordEmailVerificationAttempt(ctx context.Context, userID string, _ time.Time) (int, error) {
	var attempts int
	err := r.pool.QueryRow(ctx, `
		UPDATE auth_email_verification_tokens SET attempts = attempts + 1
		WHERE user_id = $1::uuid AND consumed_at IS NULL
		RETURNING attempts`, userID).Scan(&attempts)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, nil
	}
	if err != nil {
		return 0, fmt.Errorf("record email verification attempt: %w", err)
	}
	return attempts, nil
}

func (r *PostgresUserRepository) SetEmailVerified(ctx context.Context, userID string, now time.Time) error {
	tag, err := r.pool.Exec(ctx, `
		UPDATE auth_users SET email_verified_at = $2, updated_at = $2
		WHERE id = $1::uuid`, userID, now)
	if err != nil {
		return fmt.Errorf("set email verified: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return biz.ErrUserNotFound
	}
	return nil
}
