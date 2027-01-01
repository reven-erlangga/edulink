package data

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/edulink/platform/internal/feature/students/biz"
	"github.com/edulink/platform/internal/shared/pgxerr"
	"github.com/edulink/platform/internal/shared/repoerr"
)

// PostgresRepository persists student profiles in PostgreSQL.
type PostgresRepository struct {
	pool *pgxpool.Pool
}

// NewPostgresRepository wraps a shared PostgreSQL pool.
func NewPostgresRepository(pool *pgxpool.Pool) *PostgresRepository {
	return &PostgresRepository{pool: pool}
}

const studentColumns = `id::text, user_id::text, nis, COALESCE(nisn,''), COALESCE(gender,''),
	COALESCE(to_char(birth_date,'YYYY-MM-DD'),''), COALESCE(birth_place,''), COALESCE(address,''),
	COALESCE(religion,''), COALESCE(entry_year,''), COALESCE(preferred_name,''), is_active, created_at, updated_at`

func (r *PostgresRepository) Create(ctx context.Context, student *biz.Student) error {
	const query = `
		INSERT INTO students (id, user_id, nis, nisn, gender, birth_date, birth_place, address, religion, entry_year, preferred_name, is_active, created_at, updated_at)
		VALUES ($1::uuid, $2::uuid, $3, NULLIF($4,''), NULLIF($5,''), NULLIF($6,'')::date, NULLIF($7,''),
		        NULLIF($8,''), NULLIF($9,''), NULLIF($10,''), NULLIF($11,''), $12, $13, $14)`
	_, err := r.pool.Exec(ctx, query,
		student.ID, student.UserID, student.NIS, student.NISN, student.Gender, student.BirthDate,
		student.BirthPlace, student.Address, student.Religion, student.EntryYear, student.PreferredName,
		student.IsActive, student.CreatedAt, student.UpdatedAt,
	)
	if err != nil {
		return fmt.Errorf("insert student: %w", pgxerr.Map(err))
	}
	return nil
}

func (r *PostgresRepository) GetByID(ctx context.Context, id string) (*biz.Student, error) {
	student, err := scanStudent(r.pool.QueryRow(ctx, `SELECT `+studentColumns+` FROM students WHERE id = $1::uuid`, id))
	if err != nil {
		return nil, fmt.Errorf("get student by id: %w", pgxerr.Map(err))
	}
	return student, nil
}

func (r *PostgresRepository) GetByUserID(ctx context.Context, userID string) (*biz.Student, error) {
	student, err := scanStudent(r.pool.QueryRow(ctx, `SELECT `+studentColumns+` FROM students WHERE user_id = $1::uuid`, userID))
	if err != nil {
		return nil, fmt.Errorf("get student by user: %w", pgxerr.Map(err))
	}
	return student, nil
}

func (r *PostgresRepository) List(ctx context.Context, filter biz.ListFilter) ([]*biz.Student, int64, error) {
	const where = `($1 = '' OR nis ILIKE '%' || $1 || '%' OR COALESCE(nisn,'') ILIKE '%' || $1 || '%'
		OR COALESCE(preferred_name,'') ILIKE '%' || $1 || '%')`
	var total int64
	if err := r.pool.QueryRow(ctx, `SELECT count(*) FROM students WHERE `+where, filter.Search).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count students: %w", pgxerr.Map(err))
	}
	query := `SELECT ` + studentColumns + ` FROM students WHERE ` + where +
		` ORDER BY created_at DESC, id ASC LIMIT $2 OFFSET $3`
	rows, err := r.pool.Query(ctx, query, filter.Search, filter.PageSize, (filter.Page-1)*filter.PageSize)
	if err != nil {
		return nil, 0, fmt.Errorf("list students: %w", pgxerr.Map(err))
	}
	defer rows.Close()
	items := make([]*biz.Student, 0)
	for rows.Next() {
		student, scanErr := scanStudent(rows)
		if scanErr != nil {
			return nil, 0, fmt.Errorf("scan student: %w", scanErr)
		}
		items = append(items, student)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("iterate students: %w", err)
	}
	return items, total, nil
}

func (r *PostgresRepository) Update(ctx context.Context, student *biz.Student) error {
	const query = `
		UPDATE students SET nis = $2, nisn = NULLIF($3,''), gender = NULLIF($4,''),
			birth_date = NULLIF($5,'')::date, birth_place = NULLIF($6,''), address = NULLIF($7,''),
			religion = NULLIF($8,''), entry_year = NULLIF($9,''), preferred_name = NULLIF($10,''),
			is_active = $11, updated_at = $12
		WHERE id = $1::uuid`
	tag, err := r.pool.Exec(ctx, query,
		student.ID, student.NIS, student.NISN, student.Gender, student.BirthDate, student.BirthPlace,
		student.Address, student.Religion, student.EntryYear, student.PreferredName,
		student.IsActive, student.UpdatedAt,
	)
	if err != nil {
		return fmt.Errorf("update student: %w", pgxerr.Map(err))
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("update student: %w", repoerr.ErrNotFound)
	}
	return nil
}

func (r *PostgresRepository) Delete(ctx context.Context, id string) error {
	tag, err := r.pool.Exec(ctx, `DELETE FROM students WHERE id = $1::uuid`, id)
	if err != nil {
		return fmt.Errorf("delete student: %w", pgxerr.Map(err))
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("delete student: %w", repoerr.ErrNotFound)
	}
	return nil
}

type scanner interface {
	Scan(dest ...any) error
}

func scanStudent(row scanner) (*biz.Student, error) {
	var student biz.Student
	if err := row.Scan(
		&student.ID, &student.UserID, &student.NIS, &student.NISN, &student.Gender,
		&student.BirthDate, &student.BirthPlace, &student.Address, &student.Religion,
		&student.EntryYear, &student.PreferredName, &student.IsActive,
		&student.CreatedAt, &student.UpdatedAt,
	); err != nil {
		return nil, err
	}
	return &student, nil
}
