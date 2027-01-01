// Package biz contains the parents feature entity, repository contract, and
// usecases.
package biz

import "time"

// Parent is the 1:1 parent/guardian profile linked to a user.
type Parent struct {
	ID           string
	UserID       string
	Relationship string
	Occupation   string
	Phone        string
	Address      string
	IsActive     bool
	CreatedAt    time.Time
	UpdatedAt    time.Time
}

// ListFilter narrows and paginates parent listing.
type ListFilter struct {
	Search   string
	Page     int
	PageSize int
}
