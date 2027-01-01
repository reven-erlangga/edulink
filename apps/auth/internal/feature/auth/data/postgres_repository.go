package data

import (
	"context"
	"errors"
	"fmt"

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

// Close closes the underlying pool.
func (r *PostgresUserRepository) Close() {
	r.pool.Close()
}
