package data

import (
	"context"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/edulink/platform/internal/feature/activation/biz"
	"github.com/edulink/platform/internal/shared/pgxerr"
	"github.com/edulink/platform/internal/shared/repoerr"
)

// PostgresRepository persists activation codes in PostgreSQL.
type PostgresRepository struct {
	pool *pgxpool.Pool
}

// NewPostgresRepository wraps a shared PostgreSQL pool.
func NewPostgresRepository(pool *pgxpool.Pool) *PostgresRepository {
	return &PostgresRepository{pool: pool}
}

const activationColumns = `id::text, code, role, COALESCE(student_id::text,''), COALESCE(guardian_id::text,''),
	status, recipient_email, recipient_name, subdomain, expires_at, COALESCE(created_by::text,''), created_at, used_at`

func (r *PostgresRepository) Create(ctx context.Context, code *biz.ActivationCode) error {
	_, err := r.pool.Exec(ctx,
		`INSERT INTO codes (id, code, role, student_id, guardian_id, status, recipient_email, recipient_name, subdomain, expires_at, created_by, created_at, used_at)
		 VALUES ($1::uuid, $2, $3, NULLIF($4,'')::uuid, NULLIF($5,'')::uuid, $6, $7, $8, $9, $10, NULLIF($11,'')::uuid, $12, $13)`,
		code.ID, code.Code, code.Role, code.StudentID, code.GuardianID, code.Status,
		code.RecipientEmail, code.RecipientName, code.Subdomain,
		code.ExpiresAt, code.CreatedBy, code.CreatedAt, code.UsedAt,
	)
	if err != nil {
		return fmt.Errorf("insert activation code: %w", pgxerr.Map(err))
	}
	return nil
}

func (r *PostgresRepository) GetByID(ctx context.Context, id string) (*biz.ActivationCode, error) {
	code, err := scanActivation(r.pool.QueryRow(ctx,
		`SELECT `+activationColumns+` FROM codes WHERE id = $1::uuid`, id,
	))
	if err != nil {
		return nil, fmt.Errorf("get activation code by id: %w", pgxerr.Map(err))
	}
	return code, nil
}

func (r *PostgresRepository) GetByCode(ctx context.Context, codeValue string) (*biz.ActivationCode, error) {
	code, err := scanActivation(r.pool.QueryRow(ctx,
		`SELECT `+activationColumns+` FROM codes WHERE upper(code) = upper($1)`, codeValue,
	))
	if err != nil {
		return nil, fmt.Errorf("get activation code: %w", pgxerr.Map(err))
	}
	return code, nil
}

func (r *PostgresRepository) List(ctx context.Context, status string) ([]*biz.ActivationCode, error) {
	rows, err := r.pool.Query(ctx,
		`SELECT `+activationColumns+` FROM codes
		 WHERE ($1 = '' OR status = $1) ORDER BY created_at DESC, id ASC`,
		strings.ToLower(strings.TrimSpace(status)),
	)
	if err != nil {
		return nil, fmt.Errorf("list activation codes: %w", pgxerr.Map(err))
	}
	defer rows.Close()
	items := make([]*biz.ActivationCode, 0)
	for rows.Next() {
		code, scanErr := scanActivation(rows)
		if scanErr != nil {
			return nil, fmt.Errorf("scan activation code: %w", scanErr)
		}
		items = append(items, code)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate activation codes: %w", err)
	}
	return items, nil
}

func (r *PostgresRepository) Update(ctx context.Context, code *biz.ActivationCode) error {
	tag, err := r.pool.Exec(ctx,
		`UPDATE codes SET status = $2, used_at = $3 WHERE id = $1::uuid`,
		code.ID, code.Status, code.UsedAt,
	)
	if err != nil {
		return fmt.Errorf("update activation code: %w", pgxerr.Map(err))
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("update activation code: %w", repoerr.ErrNotFound)
	}
	return nil
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanActivation(row rowScanner) (*biz.ActivationCode, error) {
	var code biz.ActivationCode
	var expires, used pgtype.Timestamptz
	if err := row.Scan(
		&code.ID, &code.Code, &code.Role, &code.StudentID, &code.GuardianID,
		&code.Status, &code.RecipientEmail, &code.RecipientName, &code.Subdomain,
		&expires, &code.CreatedBy, &code.CreatedAt, &used,
	); err != nil {
		return nil, err
	}
	if expires.Valid {
		t := expires.Time
		code.ExpiresAt = &t
	}
	if used.Valid {
		t := used.Time
		code.UsedAt = &t
	}
	return &code, nil
}
