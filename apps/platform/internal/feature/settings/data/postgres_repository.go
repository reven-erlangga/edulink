package data

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/edulink/platform/internal/feature/settings/biz"
	"github.com/edulink/platform/internal/shared/pgxerr"
	"github.com/edulink/platform/internal/shared/repoerr"
)

// PostgresRepository persists settings in PostgreSQL.
type PostgresRepository struct {
	pool *pgxpool.Pool
}

// NewPostgresRepository wraps a shared PostgreSQL pool.
func NewPostgresRepository(pool *pgxpool.Pool) *PostgresRepository {
	return &PostgresRepository{pool: pool}
}

const settingColumns = `id::text, key, module, name, description, value, type::text, created_at, updated_at`

func (r *PostgresRepository) Create(ctx context.Context, setting *biz.Setting) error {
	description, err := marshalDescription(setting.Description)
	if err != nil {
		return fmt.Errorf("marshal setting description: %w", err)
	}
	const query = `
		INSERT INTO settings (id, key, module, name, description, value, type, created_at, updated_at)
		VALUES ($1::uuid, $2, $3, $4, $5::jsonb, $6::jsonb, $7, $8, $9)`
	if _, err := r.pool.Exec(ctx, query,
		setting.ID, setting.Key, setting.Module, setting.Name, description, jsonParam(setting.Value), setting.Type,
		setting.CreatedAt, setting.UpdatedAt,
	); err != nil {
		return fmt.Errorf("insert setting: %w", pgxerr.Map(err))
	}
	return nil
}

func (r *PostgresRepository) GetByKey(ctx context.Context, key string) (*biz.Setting, error) {
	setting, err := scanSetting(r.pool.QueryRow(ctx, `SELECT `+settingColumns+` FROM settings WHERE key = $1 AND scope = 'platform'`, key))
	if err != nil {
		return nil, fmt.Errorf("get setting by key: %w", pgxerr.Map(err))
	}
	return setting, nil
}

func (r *PostgresRepository) List(ctx context.Context, filter biz.ListFilter) ([]*biz.Setting, int64, error) {
	const where = `scope = 'platform' AND ($1 = '' OR key ILIKE '%' || $1 || '%' OR name ILIKE '%' || $1 || '%')`
	var total int64
	if err := r.pool.QueryRow(ctx, `SELECT count(*) FROM settings WHERE `+where, filter.Search).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count settings: %w", pgxerr.Map(err))
	}
	query := `SELECT ` + settingColumns + ` FROM settings WHERE ` + where +
		` ORDER BY created_at DESC, key ASC LIMIT $2 OFFSET $3`
	rows, err := r.pool.Query(ctx, query, filter.Search, filter.PageSize, (filter.Page-1)*filter.PageSize)
	if err != nil {
		return nil, 0, fmt.Errorf("list settings: %w", pgxerr.Map(err))
	}
	defer rows.Close()
	items := make([]*biz.Setting, 0)
	for rows.Next() {
		setting, scanErr := scanSetting(rows)
		if scanErr != nil {
			return nil, 0, fmt.Errorf("scan setting: %w", scanErr)
		}
		items = append(items, setting)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("iterate settings: %w", err)
	}
	return items, total, nil
}

func (r *PostgresRepository) Update(ctx context.Context, setting *biz.Setting) error {
	description, err := marshalDescription(setting.Description)
	if err != nil {
		return fmt.Errorf("marshal setting description: %w", err)
	}
	const query = `
		UPDATE settings SET module = $2, name = $3, description = $4::jsonb, value = $5::jsonb,
			type = $6, updated_at = $7
		WHERE key = $1 AND scope = 'platform'`
	tag, err := r.pool.Exec(ctx, query,
		setting.Key, setting.Module, setting.Name, description, jsonParam(setting.Value), setting.Type, setting.UpdatedAt,
	)
	if err != nil {
		return fmt.Errorf("update setting: %w", pgxerr.Map(err))
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("update setting: %w", repoerr.ErrNotFound)
	}
	return nil
}

func (r *PostgresRepository) Delete(ctx context.Context, key string) error {
	tag, err := r.pool.Exec(ctx, `DELETE FROM settings WHERE key = $1 AND scope = 'platform'`, key)
	if err != nil {
		return fmt.Errorf("delete setting: %w", pgxerr.Map(err))
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("delete setting: %w", repoerr.ErrNotFound)
	}
	return nil
}

func jsonParam(raw json.RawMessage) any {
	if len(bytes.TrimSpace(raw)) == 0 {
		return nil
	}
	return string(raw)
}

func marshalDescription(description map[string]string) (string, error) {
	if description == nil {
		description = map[string]string{}
	}
	raw, err := json.Marshal(description)
	if err != nil {
		return "", err
	}
	return string(raw), nil
}

type scanner interface {
	Scan(dest ...any) error
}

func scanSetting(row scanner) (*biz.Setting, error) {
	var (
		setting     biz.Setting
		description []byte
		value       []byte
	)
	if err := row.Scan(
		&setting.ID, &setting.Key, &setting.Module, &setting.Name, &description, &value, &setting.Type,
		&setting.CreatedAt, &setting.UpdatedAt,
	); err != nil {
		return nil, err
	}
	setting.Description = map[string]string{}
	if len(description) > 0 {
		if err := json.Unmarshal(description, &setting.Description); err != nil {
			return nil, fmt.Errorf("decode setting description: %w", err)
		}
	}
	setting.Value = append(json.RawMessage(nil), value...)
	return &setting, nil
}
