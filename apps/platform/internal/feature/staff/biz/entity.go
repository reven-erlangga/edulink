// Package biz contains the staff feature entity, repository contract, and
// usecases.
package biz

import "time"

// Staff is the 1:1 staff profile linked to a user.
type Staff struct {
	ID               string
	UserID           string
	NIP              string
	Position         string
	Department       string
	Phone            string
	Address          string
	EmploymentStatus string
	JoinedAt         string // YYYY-MM-DD or empty
	IsActive         bool
	CreatedAt        time.Time
	UpdatedAt        time.Time
}

// ListFilter narrows and paginates staff listing.
type ListFilter struct {
	Search   string
	Page     int
	PageSize int
}
