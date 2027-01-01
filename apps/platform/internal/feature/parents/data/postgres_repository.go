package data

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/edulink/platform/internal/feature/parents/biz"
	"github.com/edulink/platform/internal/shared/pgxerr"
	"github.com/edulink/platform/internal/shared/repoerr"
)

// PostgresRepository persists parent profiles in PostgreSQL.
type PostgresRepository struct {
	pool *pgxpool.Pool
}

// NewPostgresRepository wraps a shared PostgreSQL pool.
func NewPostgresRepository(pool *pgxpool.Pool) *PostgresRepository {
	return &PostgresRepository{pool: pool}
}

const parentColumns = `id::text, user_id::text, relationship, COALESCE(occupation,''),
	COALESCE(phone,''), COALESCE(address,''), is_active, created_at, updated_at`

func (r *PostgresRepository) Create(ctx context.Context, parent *biz.Parent) error {
	const query = `
		INSERT INTO parents (id, user_id, relationship, occupation, phone, address, is_active, created_at, updated_at)
		VALUES ($1::uuid, $2::uuid, $3, NULLIF($4,''), NULLIF($5,''), NULLIF($6,''), $7, $8, $9)`
	_, err := r.pool.Exec(ctx, query,
		parent.ID, parent.UserID, parent.Relationship, parent.Occupation, parent.Phone,
		parent.Address, parent.IsActive, parent.CreatedAt, parent.UpdatedAt,
	)
	if err != nil {
		return fmt.Errorf("insert parent: %w", pgxerr.Map(err))
	}
	return nil
}

func (r *PostgresRepository) GetByID(ctx context.Context, id string) (*biz.Parent, error) {
	parent, err := scanParent(r.pool.QueryRow(ctx, `SELECT `+parentColumns+` FROM parents WHERE id = $1::uuid`, id))
	if err != nil {
		return nil, fmt.Errorf("get parent by id: %w", pgxerr.Map(err))
	}
	return parent, nil
}

func (r *PostgresRepository) GetByUserID(ctx context.Context, userID string) (*biz.Parent, error) {
	parent, err := scanParent(r.pool.QueryRow(ctx, `SELECT `+parentColumns+` FROM parents WHERE user_id = $1::uuid`, userID))
	if err != nil {
		return nil, fmt.Errorf("get parent by user: %w", pgxerr.Map(err))
	}
	return parent, nil
}

func (r *PostgresRepository) List(ctx context.Context, filter biz.ListFilter) ([]*biz.Parent, int64, error) {
	const where = `($1 = '' OR relationship ILIKE '%' || $1 || '%'
		OR COALESCE(occupation,'') ILIKE '%' || $1 || '%' OR COALESCE(phone,'') ILIKE '%' || $1 || '%')`
	var total int64
	if err := r.pool.QueryRow(ctx, `SELECT count(*) FROM parents WHERE `+where, filter.Search).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count parents: %w", pgxerr.Map(err))
	}
	query := `SELECT ` + parentColumns + ` FROM parents WHERE ` + where +
		` ORDER BY created_at DESC, id ASC LIMIT $2 OFFSET $3`
	rows, err := r.pool.Query(ctx, query, filter.Search, filter.PageSize, (filter.Page-1)*filter.PageSize)
	if err != nil {
		return nil, 0, fmt.Errorf("list parents: %w", pgxerr.Map(err))
	}
	defer rows.Close()
	items := make([]*biz.Parent, 0)
	for rows.Next() {
		parent, scanErr := scanParent(rows)
		if scanErr != nil {
			return nil, 0, fmt.Errorf("scan parent: %w", scanErr)
		}
		items = append(items, parent)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("iterate parents: %w", err)
	}
	return items, total, nil
}

func (r *PostgresRepository) Update(ctx context.Context, parent *biz.Parent) error {
	const query = `
		UPDATE parents SET relationship = $2, occupation = NULLIF($3,''), phone = NULLIF($4,''),
			address = NULLIF($5,''), is_active = $6, updated_at = $7
		WHERE id = $1::uuid`
	tag, err := r.pool.Exec(ctx, query,
		parent.ID, parent.Relationship, parent.Occupation, parent.Phone, parent.Address,
		parent.IsActive, parent.UpdatedAt,
	)
	if err != nil {
		return fmt.Errorf("update parent: %w", pgxerr.Map(err))
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("update parent: %w", repoerr.ErrNotFound)
	}
	return nil
}

func (r *PostgresRepository) Delete(ctx context.Context, id string) error {
	tag, err := r.pool.Exec(ctx, `DELETE FROM parents WHERE id = $1::uuid`, id)
	if err != nil {
		return fmt.Errorf("delete parent: %w", pgxerr.Map(err))
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("delete parent: %w", repoerr.ErrNotFound)
	}
	return nil
}

type scanner interface {
	Scan(dest ...any) error
}

func scanParent(row scanner) (*biz.Parent, error) {
	var parent biz.Parent
	if err := row.Scan(
		&parent.ID, &parent.UserID, &parent.Relationship, &parent.Occupation,
		&parent.Phone, &parent.Address, &parent.IsActive, &parent.CreatedAt, &parent.UpdatedAt,
	); err != nil {
		return nil, err
	}
	return &parent, nil
}
