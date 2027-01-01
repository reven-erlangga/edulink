package biz

import "context"

// Repository persists parent profiles. user_id is unique, enforcing the 1:1
// relation with users.
type Repository interface {
	Create(ctx context.Context, parent *Parent) error
	GetByID(ctx context.Context, id string) (*Parent, error)
	GetByUserID(ctx context.Context, userID string) (*Parent, error)
	List(ctx context.Context, filter ListFilter) ([]*Parent, int64, error)
	Update(ctx context.Context, parent *Parent) error
	Delete(ctx context.Context, id string) error
}
