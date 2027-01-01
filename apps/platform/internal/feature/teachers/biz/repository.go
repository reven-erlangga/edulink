package biz

import "context"

// Repository persists teacher profiles. user_id is unique (1:1 with users) and
// nip is unique when present.
type Repository interface {
	Create(ctx context.Context, teacher *Teacher) error
	GetByID(ctx context.Context, id string) (*Teacher, error)
	GetByUserID(ctx context.Context, userID string) (*Teacher, error)
	List(ctx context.Context, filter ListFilter) ([]*Teacher, int64, error)
	Update(ctx context.Context, teacher *Teacher) error
	Delete(ctx context.Context, id string) error
}
