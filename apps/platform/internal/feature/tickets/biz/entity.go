// Package biz contains the support tickets feature entity, repository
// contract, and usecases.
package biz

import "time"

// Ticket is a platform support ticket.
type Ticket struct {
	ID            string
	TicketNumber  string
	Subject       string
	Description   string
	Category      string // technical | billing | feature_request | account
	Priority      string // low | normal | high | urgent
	Status        string // open | in_progress | resolved | closed
	CreatedBy     string
	AssignedTo    string
	ResolvedAt    *time.Time
	ClosedAt      *time.Time
	LastMessageAt *time.Time
	CreatedAt     time.Time
	UpdatedAt     time.Time
}

// ListFilter narrows and paginates ticket listing.
type ListFilter struct {
	Search   string
	Status   string
	Category string
	Priority string
	Page     int
	PageSize int
}
