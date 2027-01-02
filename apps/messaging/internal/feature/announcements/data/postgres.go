package data

import (
	"context"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/edulink/messaging/internal/feature/announcements/biz"
)

type PostgresRepository struct {
	pool *pgxpool.Pool
}

func NewPostgresRepository(pool *pgxpool.Pool) *PostgresRepository {
	return &PostgresRepository{pool: pool}
}

func (r *PostgresRepository) List(ctx context.Context, orgID string, limit int) ([]*biz.Announcement, error) {
	rows, err := r.pool.Query(ctx, `SELECT id::text, org_id::text, school_id::text, class_id::text,
		author_id::text, title, body, audience, is_pinned, published_at, created_at
		FROM ann WHERE org_id=$1::uuid ORDER BY is_pinned DESC, published_at DESC, id DESC LIMIT $2`, orgID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]*biz.Announcement, 0)
	for rows.Next() {
		a := &biz.Announcement{}
		var schoolID, classID pgtype.Text
		if err := rows.Scan(&a.ID, &a.OrgID, &schoolID, &classID, &a.AuthorID, &a.Title, &a.Body, &a.Audience, &a.IsPinned, &a.PublishedAt, &a.CreatedAt); err != nil {
			return nil, err
		}
		if schoolID.Valid {
			v := schoolID.String
			a.SchoolID = &v
		}
		if classID.Valid {
			v := classID.String
			a.ClassID = &v
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

func (r *PostgresRepository) Insert(ctx context.Context, a *biz.Announcement) error {
	_, err := r.pool.Exec(ctx, `INSERT INTO ann
		(id, org_id, school_id, class_id, author_id, title, body, audience, is_pinned, published_at, created_at)
		VALUES ($1::uuid,$2::uuid,NULLIF($3::text,'')::uuid,NULLIF($4::text,'')::uuid,$5::uuid,$6,$7,$8,$9,$10,$11)`,
		a.ID, a.OrgID, a.SchoolID, a.ClassID, a.AuthorID,
		a.Title, a.Body, a.Audience, a.IsPinned, a.PublishedAt, a.CreatedAt)
	return err
}

func (r *PostgresRepository) Ping(ctx context.Context) error { return r.pool.Ping(ctx) }
