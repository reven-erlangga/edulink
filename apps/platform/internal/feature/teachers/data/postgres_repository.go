package data

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/edulink/platform/internal/feature/teachers/biz"
	"github.com/edulink/platform/internal/shared/pgxerr"
	"github.com/edulink/platform/internal/shared/repoerr"
)

// PostgresRepository persists teacher profiles in PostgreSQL.
type PostgresRepository struct {
	pool *pgxpool.Pool
}

// NewPostgresRepository wraps a shared PostgreSQL pool.
func NewPostgresRepository(pool *pgxpool.Pool) *PostgresRepository {
	return &PostgresRepository{pool: pool}
}

const teacherColumns = `id::text, user_id::text, COALESCE(nip,''), is_active, created_at, updated_at`

func (r *PostgresRepository) Create(ctx context.Context, teacher *biz.Teacher) error {
	_, err := r.pool.Exec(ctx,
		`INSERT INTO teachers (id, user_id, nip, is_active, created_at, updated_at)
		 VALUES ($1::uuid, $2::uuid, NULLIF($3,''), $4, $5, $6)`,
		teacher.ID, teacher.UserID, teacher.NIP, teacher.IsActive, teacher.CreatedAt, teacher.UpdatedAt,
	)
	if err != nil {
		return fmt.Errorf("insert teacher: %w", pgxerr.Map(err))
	}
	return nil
}

func (r *PostgresRepository) GetByID(ctx context.Context, id string) (*biz.Teacher, error) {
	teacher, err := scanTeacher(r.pool.QueryRow(ctx,
		`SELECT `+teacherColumns+` FROM teachers WHERE id = $1::uuid`, id,
	))
	if err != nil {
		return nil, fmt.Errorf("get teacher by id: %w", pgxerr.Map(err))
	}
	return teacher, nil
}

func (r *PostgresRepository) GetByUserID(ctx context.Context, userID string) (*biz.Teacher, error) {
	teacher, err := scanTeacher(r.pool.QueryRow(ctx,
		`SELECT `+teacherColumns+` FROM teachers WHERE user_id = $1::uuid`, userID,
	))
	if err != nil {
		return nil, fmt.Errorf("get teacher by user: %w", pgxerr.Map(err))
	}
	return teacher, nil
}

func (r *PostgresRepository) List(ctx context.Context, filter biz.ListFilter) ([]*biz.Teacher, int64, error) {
	const where = `($1 = '' OR COALESCE(nip,'') ILIKE '%' || $1 || '%' OR id::text ILIKE '%' || $1 || '%' OR user_id::text ILIKE '%' || $1 || '%')`
	var total int64
	if err := r.pool.QueryRow(ctx, `SELECT count(*) FROM teachers WHERE `+where, filter.Search).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count teachers: %w", pgxerr.Map(err))
	}
	rows, err := r.pool.Query(ctx,
		`SELECT `+teacherColumns+` FROM teachers WHERE `+where+
			` ORDER BY created_at DESC, id ASC LIMIT $2 OFFSET $3`,
		filter.Search, filter.PageSize, (filter.Page-1)*filter.PageSize,
	)
	if err != nil {
		return nil, 0, fmt.Errorf("list teachers: %w", pgxerr.Map(err))
	}
	defer rows.Close()
	items := make([]*biz.Teacher, 0)
	for rows.Next() {
		teacher, scanErr := scanTeacher(rows)
		if scanErr != nil {
			return nil, 0, fmt.Errorf("scan teacher: %w", scanErr)
		}
		items = append(items, teacher)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("iterate teachers: %w", err)
	}
	return items, total, nil
}

func (r *PostgresRepository) Update(ctx context.Context, teacher *biz.Teacher) error {
	tag, err := r.pool.Exec(ctx,
		`UPDATE teachers SET nip = NULLIF($2,''), is_active = $3, updated_at = $4 WHERE id = $1::uuid`,
		teacher.ID, teacher.NIP, teacher.IsActive, teacher.UpdatedAt,
	)
	if err != nil {
		return fmt.Errorf("update teacher: %w", pgxerr.Map(err))
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("update teacher: %w", repoerr.ErrNotFound)
	}
	return nil
}

func (r *PostgresRepository) Delete(ctx context.Context, id string) error {
	tag, err := r.pool.Exec(ctx, `DELETE FROM teachers WHERE id = $1::uuid`, id)
	if err != nil {
		return fmt.Errorf("delete teacher: %w", pgxerr.Map(err))
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("delete teacher: %w", repoerr.ErrNotFound)
	}
	return nil
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanTeacher(row rowScanner) (*biz.Teacher, error) {
	var teacher biz.Teacher
	if err := row.Scan(
		&teacher.ID, &teacher.UserID, &teacher.NIP, &teacher.IsActive,
		&teacher.CreatedAt, &teacher.UpdatedAt,
	); err != nil {
		return nil, err
	}
	return &teacher, nil
}
