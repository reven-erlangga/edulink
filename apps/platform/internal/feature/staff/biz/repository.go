package biz

import "context"

// Repository persists staff profiles. user_id is unique, enforcing the 1:1
// relation with users.
type Repository interface {
	Create(ctx context.Context, staff *Staff) error
	GetByID(ctx context.Context, id string) (*Staff, error)
	GetByUserID(ctx context.Context, userID string) (*Staff, error)
	List(ctx context.Context, filter ListFilter) ([]*Staff, int64, error)
	Update(ctx context.Context, staff *Staff) error
	Delete(ctx context.Context, id string) error
}
