// Package biz contains the users feature entity, repository contract, and
// usecases.
package biz

import "time"

// User is a profile record stored in the platform users table. Credentials
// and roles are owned by apps/auth (identity boundary); Roles is retained only
// as a deprecated API compatibility field and is not persisted by Postgres.
type User struct {
	ID          string
	Email       string
	FullName    string
	Phone       string
	PhotoURL    string
	Roles       []string
	IsActive    bool
	LastLoginAt *time.Time
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

// ListFilter narrows and paginates user listing.
type ListFilter struct {
	Search   string
	Page     int
	PageSize int
}
