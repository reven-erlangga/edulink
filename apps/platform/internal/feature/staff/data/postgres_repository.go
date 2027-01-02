package data

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/edulink/platform/internal/feature/staff/biz"
	"github.com/edulink/platform/internal/shared/pgxerr"
	"github.com/edulink/platform/internal/shared/repoerr"
)

// PostgresRepository persists staff profiles in PostgreSQL.
type PostgresRepository struct {
	pool *pgxpool.Pool
}

// NewPostgresRepository wraps a shared PostgreSQL pool.
func NewPostgresRepository(pool *pgxpool.Pool) *PostgresRepository {
	return &PostgresRepository{pool: pool}
}

const staffColumns = `id::text, user_id::text, COALESCE(nip,''), COALESCE(position,''),
	COALESCE(department,''), COALESCE(phone,''), COALESCE(address,''), employment_status,
	COALESCE(to_char(joined_at,'YYYY-MM-DD'),''), is_active, created_at, updated_at`

func (r *PostgresRepository) Create(ctx context.Context, staff *biz.Staff) error {
	const query = `
		INSERT INTO staff (id, user_id, nip, position, department, phone, address, employment_status, joined_at, is_active, created_at, updated_at)
		VALUES ($1::uuid, $2::uuid, NULLIF($3,''), NULLIF($4,''), NULLIF($5,''), NULLIF($6,''), NULLIF($7,''), $8,
		        NULLIF($9,'')::date, $10, $11, $12)`
	_, err := r.pool.Exec(ctx, query,
		staff.ID, staff.UserID, staff.NIP, staff.Position, staff.Department, staff.Phone, staff.Address,
		staff.EmploymentStatus, staff.JoinedAt, staff.IsActive, staff.CreatedAt, staff.UpdatedAt,
	)
	if err != nil {
		return fmt.Errorf("insert staff: %w", pgxerr.Map(err))
	}
	return nil
}

func (r *PostgresRepository) GetByID(ctx context.Context, id string) (*biz.Staff, error) {
	staff, err := scanStaff(r.pool.QueryRow(ctx, `SELECT `+staffColumns+` FROM staff WHERE id = $1::uuid`, id))
	if err != nil {
		return nil, fmt.Errorf("get staff by id: %w", pgxerr.Map(err))
	}
	return staff, nil
}

func (r *PostgresRepository) GetByUserID(ctx context.Context, userID string) (*biz.Staff, error) {
	staff, err := scanStaff(r.pool.QueryRow(ctx, `SELECT `+staffColumns+` FROM staff WHERE user_id = $1::uuid`, userID))
	if err != nil {
		return nil, fmt.Errorf("get staff by user: %w", pgxerr.Map(err))
	}
	return staff, nil
}

func (r *PostgresRepository) List(ctx context.Context, filter biz.ListFilter) ([]*biz.Staff, int64, error) {
	const where = `($1 = '' OR COALESCE(nip,'') ILIKE '%' || $1 || '%'
		OR COALESCE(position,'') ILIKE '%' || $1 || '%' OR COALESCE(department,'') ILIKE '%' || $1 || '%')`
	var total int64
	if err := r.pool.QueryRow(ctx, `SELECT count(*) FROM staff WHERE `+where, filter.Search).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count staff: %w", pgxerr.Map(err))
	}
	query := `SELECT ` + staffColumns + ` FROM staff WHERE ` + where +
		` ORDER BY created_at DESC, id ASC LIMIT $2 OFFSET $3`
	rows, err := r.pool.Query(ctx, query, filter.Search, filter.PageSize, (filter.Page-1)*filter.PageSize)
	if err != nil {
		return nil, 0, fmt.Errorf("list staff: %w", pgxerr.Map(err))
	}
	defer rows.Close()
	items := make([]*biz.Staff, 0)
	for rows.Next() {
		staff, scanErr := scanStaff(rows)
		if scanErr != nil {
			return nil, 0, fmt.Errorf("scan staff: %w", scanErr)
		}
		items = append(items, staff)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("iterate staff: %w", err)
	}
	return items, total, nil
}

func (r *PostgresRepository) Update(ctx context.Context, staff *biz.Staff) error {
	const query = `
		UPDATE staff SET nip = NULLIF($2,''), position = NULLIF($3,''), department = NULLIF($4,''),
			phone = NULLIF($5,''), address = NULLIF($6,''), employment_status = $7,
			joined_at = NULLIF($8,'')::date, is_active = $9, updated_at = $10
		WHERE id = $1::uuid`
	tag, err := r.pool.Exec(ctx, query,
		staff.ID, staff.NIP, staff.Position, staff.Department, staff.Phone, staff.Address,
		staff.EmploymentStatus, staff.JoinedAt, staff.IsActive, staff.UpdatedAt,
	)
	if err != nil {
		return fmt.Errorf("update staff: %w", pgxerr.Map(err))
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("update staff: %w", repoerr.ErrNotFound)
	}
	return nil
}

func (r *PostgresRepository) Delete(ctx context.Context, id string) error {
	tag, err := r.pool.Exec(ctx, `DELETE FROM staff WHERE id = $1::uuid`, id)
	if err != nil {
		return fmt.Errorf("delete staff: %w", pgxerr.Map(err))
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("delete staff: %w", repoerr.ErrNotFound)
	}
	return nil
}

type scanner interface {
	Scan(dest ...any) error
}

func scanStaff(row scanner) (*biz.Staff, error) {
	var staff biz.Staff
	if err := row.Scan(
		&staff.ID, &staff.UserID, &staff.NIP, &staff.Position, &staff.Department,
		&staff.Phone, &staff.Address, &staff.EmploymentStatus, &staff.JoinedAt,
		&staff.IsActive, &staff.CreatedAt, &staff.UpdatedAt,
	); err != nil {
		return nil, err
	}
	return &staff, nil
}
