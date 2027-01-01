package data

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/edulink/platform/internal/feature/guardians/biz"
	"github.com/edulink/platform/internal/shared/pgxerr"
	"github.com/edulink/platform/internal/shared/repoerr"
)

// PostgresRepository persists guardian links in PostgreSQL.
type PostgresRepository struct {
	pool *pgxpool.Pool
}

// NewPostgresRepository wraps a shared PostgreSQL pool.
func NewPostgresRepository(pool *pgxpool.Pool) *PostgresRepository {
	return &PostgresRepository{pool: pool}
}

func (r *PostgresRepository) Link(ctx context.Context, link *biz.GuardianLink) error {
	_, err := r.pool.Exec(ctx,
		`INSERT INTO student_guardians (student_id, guardian_id, is_primary, created_at)
		 VALUES ($1::uuid, $2::uuid, $3, $4)`,
		link.StudentID, link.GuardianID, link.IsPrimary, link.CreatedAt,
	)
	if err != nil {
		return fmt.Errorf("link guardian: %w", pgxerr.Map(err))
	}
	return nil
}

func (r *PostgresRepository) Unlink(ctx context.Context, studentID, guardianID string) error {
	tag, err := r.pool.Exec(ctx,
		`DELETE FROM student_guardians WHERE student_id = $1::uuid AND guardian_id = $2::uuid`,
		studentID, guardianID,
	)
	if err != nil {
		return fmt.Errorf("unlink guardian: %w", pgxerr.Map(err))
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("unlink guardian: %w", repoerr.ErrNotFound)
	}
	return nil
}

func (r *PostgresRepository) ListByStudent(ctx context.Context, studentID string) ([]*biz.GuardianLink, error) {
	rows, err := r.pool.Query(ctx,
		`SELECT student_id::text, guardian_id::text, is_primary, created_at
		 FROM student_guardians WHERE student_id = $1::uuid ORDER BY guardian_id`,
		studentID,
	)
	if err != nil {
		return nil, fmt.Errorf("list student guardians: %w", pgxerr.Map(err))
	}
	defer rows.Close()
	return scanGuardianLinks(rows)
}

func (r *PostgresRepository) ListByGuardian(ctx context.Context, guardianID string) ([]*biz.GuardianLink, error) {
	rows, err := r.pool.Query(ctx,
		`SELECT student_id::text, guardian_id::text, is_primary, created_at
		 FROM student_guardians WHERE guardian_id = $1::uuid ORDER BY student_id`,
		guardianID,
	)
	if err != nil {
		return nil, fmt.Errorf("list guardian students: %w", pgxerr.Map(err))
	}
	defer rows.Close()
	return scanGuardianLinks(rows)
}

func scanGuardianLinks(rows interface {
	Next() bool
	Scan(dest ...any) error
	Err() error
}) ([]*biz.GuardianLink, error) {
	items := make([]*biz.GuardianLink, 0)
	for rows.Next() {
		var link biz.GuardianLink
		if err := rows.Scan(&link.StudentID, &link.GuardianID, &link.IsPrimary, &link.CreatedAt); err != nil {
			return nil, fmt.Errorf("scan guardian link: %w", err)
		}
		items = append(items, &link)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate guardian links: %w", err)
	}
	return items, nil
}
