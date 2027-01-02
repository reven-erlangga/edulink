// Package biz contains the students feature entity, repository contract, and
// usecases.
package biz

import "time"

// Student is the 1:1 student profile linked to a user.
type Student struct {
	ID            string
	UserID        string
	NIS           string
	NISN          string
	Gender        string // L | P | ""
	BirthDate     string // YYYY-MM-DD or empty
	BirthPlace    string
	Address       string
	Religion      string
	EntryYear     string
	PreferredName string
	IsActive      bool
	CreatedAt     time.Time
	UpdatedAt     time.Time
}

// ListFilter narrows and paginates student listing.
type ListFilter struct {
	Search   string
	Page     int
	PageSize int
}
