package biz

import "context"

// Repository persists activation codes.
type Repository interface {
	Create(ctx context.Context, code *ActivationCode) error
	GetByID(ctx context.Context, id string) (*ActivationCode, error)
	GetByCode(ctx context.Context, code string) (*ActivationCode, error)
	List(ctx context.Context, status string) ([]*ActivationCode, error)
	Update(ctx context.Context, code *ActivationCode) error
}
