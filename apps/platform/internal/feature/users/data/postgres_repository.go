package data

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/edulink/platform/internal/feature/users/biz"
	"github.com/edulink/platform/internal/shared/pgxerr"
	"github.com/edulink/platform/internal/shared/repoerr"
)

// PostgresRepository persists users in PostgreSQL.
type PostgresRepository struct {
	pool *pgxpool.Pool
}

// NewPostgresRepository wraps a shared PostgreSQL pool.
func NewPostgresRepository(pool *pgxpool.Pool) *PostgresRepository {
	return &PostgresRepository{pool: pool}
}

const userColumns = `id::text, email, full_name, COALESCE(phone,''), COALESCE(photo_url,''),
	COALESCE(password_hash,''), roles, is_active, last_login_at, created_at, updated_at`

func (r *PostgresRepository) Create(ctx context.Context, user *biz.User) error {
	const query = `
		INSERT INTO users (id, email, full_name, phone, photo_url, password_hash, roles, is_active, last_login_at, created_at, updated_at)
		VALUES ($1::uuid, $2, $3, NULLIF($4,''), NULLIF($5,''), NULLIF($6,''), $7, $8, $9, $10, $11)`
	_, err := r.pool.Exec(ctx, query,
		user.ID, user.Email, user.FullName, user.Phone, user.PhotoURL, user.PasswordHash,
		user.Roles, user.IsActive, user.LastLoginAt, user.CreatedAt, user.UpdatedAt,
	)
	if err != nil {
		return fmt.Errorf("insert user: %w", pgxerr.Map(err))
	}
	return nil
}

func (r *PostgresRepository) GetByID(ctx context.Context, id string) (*biz.User, error) {
	query := `SELECT ` + userColumns + ` FROM users WHERE id = $1::uuid`
	row := r.pool.QueryRow(ctx, query, id)
	user, err := scanUser(row)
	if err != nil {
		return nil, fmt.Errorf("get user by id: %w", pgxerr.Map(err))
	}
	return user, nil
}

func (r *PostgresRepository) GetByEmail(ctx context.Context, email string) (*biz.User, error) {
	query := `SELECT ` + userColumns + ` FROM users WHERE lower(email) = lower($1) LIMIT 1`
	user, err := scanUser(r.pool.QueryRow(ctx, query, email))
	if err != nil {
		return nil, fmt.Errorf("get user by email: %w", pgxerr.Map(err))
	}
	return user, nil
}

func (r *PostgresRepository) Exists(ctx context.Context, id string) (bool, error) {
	var exists bool
	if err := r.pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM users WHERE id = $1::uuid)`, id).Scan(&exists); err != nil {
		return false, fmt.Errorf("check user exists: %w", pgxerr.Map(err))
	}
	return exists, nil
}

func (r *PostgresRepository) List(ctx context.Context, filter biz.ListFilter) ([]*biz.User, int64, error) {
	const where = `($1 = '' OR email ILIKE '%' || $1 || '%' OR full_name ILIKE '%' || $1 || '%')`
	var total int64
	if err := r.pool.QueryRow(ctx, `SELECT count(*) FROM users WHERE `+where, filter.Search).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count users: %w", pgxerr.Map(err))
	}
	query := `SELECT ` + userColumns + ` FROM users WHERE ` + where +
		` ORDER BY created_at DESC, id ASC LIMIT $2 OFFSET $3`
	rows, err := r.pool.Query(ctx, query, filter.Search, filter.PageSize, (filter.Page-1)*filter.PageSize)
	if err != nil {
		return nil, 0, fmt.Errorf("list users: %w", pgxerr.Map(err))
	}
	defer rows.Close()
	items := make([]*biz.User, 0)
	for rows.Next() {
		user, scanErr := scanUser(rows)
		if scanErr != nil {
			return nil, 0, fmt.Errorf("scan user: %w", scanErr)
		}
		items = append(items, user)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("iterate users: %w", err)
	}
	return items, total, nil
}

func (r *PostgresRepository) Update(ctx context.Context, user *biz.User) error {
	const query = `
		UPDATE users SET email = $2, full_name = $3, phone = NULLIF($4,''), photo_url = NULLIF($5,''),
			roles = $6, is_active = $7, updated_at = $8
		WHERE id = $1::uuid`
	tag, err := r.pool.Exec(ctx, query,
		user.ID, user.Email, user.FullName, user.Phone, user.PhotoURL,
		user.Roles, user.IsActive, user.UpdatedAt,
	)
	if err != nil {
		return fmt.Errorf("update user: %w", pgxerr.Map(err))
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("update user: %w", repoerr.ErrNotFound)
	}
	return nil
}

func (r *PostgresRepository) Delete(ctx context.Context, id string) error {
	tag, err := r.pool.Exec(ctx, `DELETE FROM users WHERE id = $1::uuid`, id)
	if err != nil {
		return fmt.Errorf("delete user: %w", pgxerr.Map(err))
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("delete user: %w", repoerr.ErrNotFound)
	}
	return nil
}

type scanner interface {
	Scan(dest ...any) error
}

func scanUser(row scanner) (*biz.User, error) {
	var (
		user   biz.User
		lastAt *time.Time
	)
	if err := row.Scan(
		&user.ID, &user.Email, &user.FullName, &user.Phone, &user.PhotoURL,
		&user.PasswordHash, &user.Roles, &user.IsActive, &lastAt, &user.CreatedAt, &user.UpdatedAt,
	); err != nil {
		return nil, err
	}
	user.LastLoginAt = lastAt
	return &user, nil
}
