package biz

import "context"

// Repository persists student profiles. user_id, nis, and nisn (when present)
// are unique.
type Repository interface {
	Create(ctx context.Context, student *Student) error
	GetByID(ctx context.Context, id string) (*Student, error)
	GetByUserID(ctx context.Context, userID string) (*Student, error)
	List(ctx context.Context, filter ListFilter) ([]*Student, int64, error)
	Update(ctx context.Context, student *Student) error
	Delete(ctx context.Context, id string) error
}
