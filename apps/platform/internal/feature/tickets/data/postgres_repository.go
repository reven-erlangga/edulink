package data

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/edulink/platform/internal/feature/tickets/biz"
	"github.com/edulink/platform/internal/shared/pgxerr"
	"github.com/edulink/platform/internal/shared/repoerr"
)

// PostgresRepository persists support tickets in PostgreSQL.
type PostgresRepository struct {
	pool *pgxpool.Pool
}

// NewPostgresRepository wraps a shared PostgreSQL pool.
func NewPostgresRepository(pool *pgxpool.Pool) *PostgresRepository {
	return &PostgresRepository{pool: pool}
}

const ticketColumns = `id::text, ticket_number, subject, description, category, priority, status,
	COALESCE(created_by::text,''), COALESCE(assigned_to::text,''),
	resolved_at, closed_at, last_message_at, created_at, updated_at`

func (r *PostgresRepository) Create(ctx context.Context, ticket *biz.Ticket) error {
	const query = `
		INSERT INTO tickets (id, ticket_number, subject, description, category, priority, status,
			created_by, assigned_to, resolved_at, closed_at, last_message_at, created_at, updated_at)
		VALUES ($1::uuid, $2, $3, $4, $5, $6, $7,
			NULLIF($8,'')::uuid, NULLIF($9,'')::uuid, $10, $11, $12, $13, $14)`
	_, err := r.pool.Exec(ctx, query,
		ticket.ID, ticket.TicketNumber, ticket.Subject, ticket.Description, ticket.Category,
		ticket.Priority, ticket.Status, ticket.CreatedBy, ticket.AssignedTo,
		ticket.ResolvedAt, ticket.ClosedAt, ticket.LastMessageAt, ticket.CreatedAt, ticket.UpdatedAt,
	)
	if err != nil {
		return fmt.Errorf("insert ticket: %w", pgxerr.Map(err))
	}
	return nil
}

func (r *PostgresRepository) GetByID(ctx context.Context, id string) (*biz.Ticket, error) {
	ticket, err := scanTicket(r.pool.QueryRow(ctx, `SELECT `+ticketColumns+` FROM tickets WHERE id = $1::uuid`, id))
	if err != nil {
		return nil, fmt.Errorf("get ticket by id: %w", pgxerr.Map(err))
	}
	return ticket, nil
}

func (r *PostgresRepository) List(ctx context.Context, filter biz.ListFilter) ([]*biz.Ticket, int64, error) {
	const where = `($1 = '' OR ticket_number ILIKE '%' || $1 || '%' OR subject ILIKE '%' || $1 || '%'
			OR description ILIKE '%' || $1 || '%')
		AND ($2 = '' OR status = $2)
		AND ($3 = '' OR category = $3)
		AND ($4 = '' OR priority = $4)`
	var total int64
	if err := r.pool.QueryRow(ctx, `SELECT count(*) FROM tickets WHERE `+where,
		filter.Search, filter.Status, filter.Category, filter.Priority).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count tickets: %w", pgxerr.Map(err))
	}
	query := `SELECT ` + ticketColumns + ` FROM tickets WHERE ` + where +
		` ORDER BY created_at DESC, id ASC LIMIT $5 OFFSET $6`
	rows, err := r.pool.Query(ctx, query,
		filter.Search, filter.Status, filter.Category, filter.Priority,
		filter.PageSize, (filter.Page-1)*filter.PageSize)
	if err != nil {
		return nil, 0, fmt.Errorf("list tickets: %w", pgxerr.Map(err))
	}
	defer rows.Close()
	items := make([]*biz.Ticket, 0)
	for rows.Next() {
		ticket, scanErr := scanTicket(rows)
		if scanErr != nil {
			return nil, 0, fmt.Errorf("scan ticket: %w", scanErr)
		}
		items = append(items, ticket)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("iterate tickets: %w", err)
	}
	return items, total, nil
}

func (r *PostgresRepository) Update(ctx context.Context, ticket *biz.Ticket) error {
	const query = `
		UPDATE tickets SET subject = $2, description = $3, category = $4, priority = $5,
			status = $6, assigned_to = NULLIF($7,'')::uuid, resolved_at = $8, closed_at = $9,
			updated_at = $10
		WHERE id = $1::uuid`
	tag, err := r.pool.Exec(ctx, query,
		ticket.ID, ticket.Subject, ticket.Description, ticket.Category, ticket.Priority,
		ticket.Status, ticket.AssignedTo, ticket.ResolvedAt, ticket.ClosedAt, ticket.UpdatedAt,
	)
	if err != nil {
		return fmt.Errorf("update ticket: %w", pgxerr.Map(err))
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("update ticket: %w", repoerr.ErrNotFound)
	}
	return nil
}

func (r *PostgresRepository) Delete(ctx context.Context, id string) error {
	tag, err := r.pool.Exec(ctx, `DELETE FROM tickets WHERE id = $1::uuid`, id)
	if err != nil {
		return fmt.Errorf("delete ticket: %w", pgxerr.Map(err))
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("delete ticket: %w", repoerr.ErrNotFound)
	}
	return nil
}

type scanner interface {
	Scan(dest ...any) error
}

func scanTicket(row scanner) (*biz.Ticket, error) {
	var ticket biz.Ticket
	if err := row.Scan(
		&ticket.ID, &ticket.TicketNumber, &ticket.Subject, &ticket.Description,
		&ticket.Category, &ticket.Priority, &ticket.Status, &ticket.CreatedBy,
		&ticket.AssignedTo, &ticket.ResolvedAt, &ticket.ClosedAt, &ticket.LastMessageAt,
		&ticket.CreatedAt, &ticket.UpdatedAt,
	); err != nil {
		return nil, err
	}
	return &ticket, nil
}
