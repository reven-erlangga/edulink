package data

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/edulink/auth/internal/feature/auth/biz"
)

// PostgresUserRepository reads auth_users from the service-owned database.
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

// FindByIdentifier queries a user by tenant and case-insensitive email.
func (r *PostgresUserRepository) FindByIdentifier(ctx context.Context, tenant, identifier string) (*biz.User, error) {
	const query = `
		SELECT id::text, organization_id::text, tenant, email, full_name,
		       password_hash, roles, is_active
		FROM auth_users
		WHERE lower(tenant) = lower($1) AND lower(email) = lower($2)
		LIMIT 1`
	var u biz.User
	err := r.pool.QueryRow(ctx, query, tenant, biz.NormalizeEmail(identifier)).Scan(
		&u.ID, &u.OrganizationID, &u.Tenant, &u.Email, &u.FullName,
		&u.PasswordHash, &u.Roles, &u.IsActive,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("query auth user: %w", err)
	}
	return &u, nil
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
		       u.password_hash, u.roles, u.is_active
		FROM auth_password_reset_tokens t
		JOIN auth_users u ON u.id = t.user_id
		WHERE t.token_hash = $1
		FOR UPDATE OF t, u`, tokenHash).Scan(
		&consumedAt, &expiresAt,
		&u.ID, &u.OrganizationID, &u.Tenant, &u.Email, &u.FullName,
		&u.PasswordHash, &u.Roles, &u.IsActive,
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
		SET password_hash = $1, updated_at = $2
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
	return &u, nil
}

// Close closes the underlying pool.
func (r *PostgresUserRepository) Close() {
	r.pool.Close()
}
