// Package biz contains the settings feature entity, repository contract, and
// usecases.
package biz

import (
	"encoding/json"
	"time"
)

// Supported setting value types.
const (
	TypeJSON   = "json"
	TypeInt    = "int"
	TypeBool   = "bool"
	TypeText   = "text"
	TypeString = "string"
	TypeFloat  = "float"
)

// Setting is a typed key/value configuration entry with localized
// descriptions keyed by language code.
type Setting struct {
	ID          string
	Key         string
	Module      string
	Name        string
	Description map[string]string
	Value       json.RawMessage
	Type        string
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

// ListFilter narrows and paginates setting listing.
type ListFilter struct {
	Search   string
	Page     int
	PageSize int
}
