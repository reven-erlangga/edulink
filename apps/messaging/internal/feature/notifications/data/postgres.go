package data

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/edulink/messaging/internal/feature/notifications/biz"
)

type PostgresRepository struct {
	pool *pgxpool.Pool
}

func NewPostgresRepository(pool *pgxpool.Pool) *PostgresRepository {
	return &PostgresRepository{pool: pool}
}

func (r *PostgresRepository) List(ctx context.Context, orgID, userID string, unreadOnly bool, limit int) ([]*biz.Notification, error) {
	query := `SELECT id::text, org_id::text, school_id::text, user_id::text, title, body, category, link, is_read, read_at, created_at
		FROM notif WHERE org_id=$1::uuid AND user_id=$2::uuid`
	if unreadOnly {
		query += ` AND is_read=false`
	}
	query += ` ORDER BY created_at DESC, id DESC LIMIT $3`
	rows, err := r.pool.Query(ctx, query, orgID, userID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]*biz.Notification, 0)
	for rows.Next() {
		n := &biz.Notification{}
		var schoolID, link pgtype.Text
		if err := rows.Scan(&n.ID, &n.OrgID, &schoolID, &n.UserID, &n.Title, &n.Body, &n.Category, &link, &n.IsRead, &n.ReadAt, &n.CreatedAt); err != nil {
			return nil, err
		}
		if schoolID.Valid {
			v := schoolID.String
			n.SchoolID = &v
		}
		if link.Valid {
			v := link.String
			n.Link = &v
		}
		out = append(out, n)
	}
	return out, rows.Err()
}

func (r *PostgresRepository) CountUnread(ctx context.Context, orgID, userID string) (int, error) {
	var count int
	err := r.pool.QueryRow(ctx, `SELECT count(*) FROM notif WHERE org_id=$1::uuid AND user_id=$2::uuid AND is_read=false`, orgID, userID).Scan(&count)
	return count, err
}

func (r *PostgresRepository) MarkRead(ctx context.Context, orgID, userID, id string, now time.Time) error {
	_, err := r.pool.Exec(ctx, `UPDATE notif SET is_read=true, read_at=$4 WHERE id=$1::uuid AND org_id=$2::uuid AND user_id=$3::uuid`, id, orgID, userID, now)
	return err
}

func (r *PostgresRepository) MarkAllRead(ctx context.Context, orgID, userID string, now time.Time) error {
	_, err := r.pool.Exec(ctx, `UPDATE notif SET is_read=true, read_at=$3 WHERE org_id=$1::uuid AND user_id=$2::uuid AND is_read=false`, orgID, userID, now)
	return err
}

func (r *PostgresRepository) Create(ctx context.Context, notifications []*biz.Notification) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	for _, n := range notifications {
		if _, err := tx.Exec(ctx, `INSERT INTO notif
			(id, org_id, school_id, user_id, title, body, category, link, is_read, created_at)
			VALUES ($1::uuid,$2::uuid,NULLIF($3::text,'')::uuid,$4::uuid,$5,$6,$7,NULLIF($8::text,''),$9,$10)`,
			n.ID, n.OrgID, n.SchoolID, n.UserID, n.Title, n.Body, n.Category, n.Link, n.IsRead, n.CreatedAt); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

func (r *PostgresRepository) Ping(ctx context.Context) error {
	return r.pool.Ping(ctx)
}
