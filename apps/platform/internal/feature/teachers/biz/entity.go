// Package biz contains the teachers feature entity, repository contract, and
// usecases (1:1 teacher profile linked to a user).
package biz

import "time"

// Teacher is a teacher profile linked 1:1 to a platform user.
type Teacher struct {
	ID        string    `json:"id"`
	UserID    string    `json:"user_id"`
	NIP       string    `json:"nip"`
	IsActive  bool      `json:"is_active"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// ListFilter narrows and paginates teacher listing.
type ListFilter struct {
	Search   string
	Page     int
	PageSize int
}
