// Package biz contains the users feature entity, repository contract, and
// usecases.
package biz

import "time"

// User is an account stored in the platform users table. PasswordHash is kept
// for the auth integration and never serialized by the transport layer.
type User struct {
	ID           string
	Email        string
	FullName     string
	Phone        string
	PhotoURL     string
	PasswordHash string
	Roles        []string
	IsActive     bool
	LastLoginAt  *time.Time
	CreatedAt    time.Time
	UpdatedAt    time.Time
}

// ListFilter narrows and paginates user listing.
type ListFilter struct {
	Search   string
	Page     int
	PageSize int
}
