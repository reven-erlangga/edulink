package biz

import "context"

// Repository persists student ↔ guardian links.
type Repository interface {
	Link(ctx context.Context, link *GuardianLink) error
	Unlink(ctx context.Context, studentID, guardianID string) error
	ListByStudent(ctx context.Context, studentID string) ([]*GuardianLink, error)
	ListByGuardian(ctx context.Context, guardianID string) ([]*GuardianLink, error)
}
