package data

import (
	"context"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/edulink/platform/internal/feature/tickets/biz"
	"github.com/edulink/platform/internal/shared/repoerr"
)

// MemoryRepository is an in-memory ticket repository for tests and dev.
type MemoryRepository struct {
	mu    sync.RWMutex
	items map[string]*biz.Ticket
}

// NewMemoryRepository builds an in-memory ticket repository.
func NewMemoryRepository() *MemoryRepository {
	return &MemoryRepository{items: map[string]*biz.Ticket{}}
}

func (r *MemoryRepository) Create(_ context.Context, ticket *biz.Ticket) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, existing := range r.items {
		if existing.ID == ticket.ID || existing.TicketNumber == ticket.TicketNumber {
			return repoerr.ErrConflict
		}
	}
	r.items[ticket.ID] = cloneTicket(ticket)
	return nil
}

func (r *MemoryRepository) GetByID(_ context.Context, id string) (*biz.Ticket, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	ticket, ok := r.items[id]
	if !ok {
		return nil, repoerr.ErrNotFound
	}
	return cloneTicket(ticket), nil
}

func (r *MemoryRepository) List(_ context.Context, filter biz.ListFilter) ([]*biz.Ticket, int64, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	search := strings.ToLower(strings.TrimSpace(filter.Search))
	matched := make([]*biz.Ticket, 0, len(r.items))
	for _, ticket := range r.items {
		if filter.Status != "" && ticket.Status != filter.Status {
			continue
		}
		if filter.Category != "" && ticket.Category != filter.Category {
			continue
		}
		if filter.Priority != "" && ticket.Priority != filter.Priority {
			continue
		}
		if search != "" &&
			!strings.Contains(strings.ToLower(ticket.TicketNumber), search) &&
			!strings.Contains(strings.ToLower(ticket.Subject), search) &&
			!strings.Contains(strings.ToLower(ticket.Description), search) {
			continue
		}
		matched = append(matched, cloneTicket(ticket))
	}
	sort.Slice(matched, func(i, j int) bool {
		if matched[i].CreatedAt.Equal(matched[j].CreatedAt) {
			return matched[i].ID < matched[j].ID
		}
		return matched[i].CreatedAt.After(matched[j].CreatedAt)
	})
	total := int64(len(matched))
	start := (filter.Page - 1) * filter.PageSize
	if start >= len(matched) {
		return []*biz.Ticket{}, total, nil
	}
	end := start + filter.PageSize
	if end > len(matched) {
		end = len(matched)
	}
	return matched[start:end], total, nil
}

func (r *MemoryRepository) Update(_ context.Context, ticket *biz.Ticket) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.items[ticket.ID]; !ok {
		return repoerr.ErrNotFound
	}
	for id, existing := range r.items {
		if id != ticket.ID && existing.TicketNumber == ticket.TicketNumber {
			return repoerr.ErrConflict
		}
	}
	r.items[ticket.ID] = cloneTicket(ticket)
	return nil
}

func (r *MemoryRepository) Delete(_ context.Context, id string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.items[id]; !ok {
		return repoerr.ErrNotFound
	}
	delete(r.items, id)
	return nil
}

func cloneTicket(ticket *biz.Ticket) *biz.Ticket {
	clone := *ticket
	clone.ResolvedAt = cloneTimePtr(ticket.ResolvedAt)
	clone.ClosedAt = cloneTimePtr(ticket.ClosedAt)
	clone.LastMessageAt = cloneTimePtr(ticket.LastMessageAt)
	return &clone
}

func cloneTimePtr(t *time.Time) *time.Time {
	if t == nil {
		return nil
	}
	v := *t
	return &v
}
