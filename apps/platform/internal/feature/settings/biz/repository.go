package biz

import "context"

// Repository persists settings. key is unique and is the natural lookup key.
type Repository interface {
	Create(ctx context.Context, setting *Setting) error
	GetByKey(ctx context.Context, key string) (*Setting, error)
	List(ctx context.Context, filter ListFilter) ([]*Setting, int64, error)
	Update(ctx context.Context, setting *Setting) error
	Delete(ctx context.Context, key string) error
}
