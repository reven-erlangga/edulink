// Package biz contains the activation-codes feature entity, repository
// contract, and usecases (student/parent account activation codes).
package biz

import "time"

// ActivationCode is a single-use account activation code.
type ActivationCode struct {
	ID             string     `json:"id"`
	Code           string     `json:"code"`
	Role           string     `json:"role"`
	StudentID      string     `json:"student_id,omitempty"`
	GuardianID     string     `json:"guardian_id,omitempty"`
	Status         string     `json:"status"`
	RecipientEmail string     `json:"recipient_email,omitempty"`
	RecipientName  string     `json:"recipient_name,omitempty"`
	Subdomain      string     `json:"subdomain,omitempty"`
	ExpiresAt      *time.Time `json:"expires_at,omitempty"`
	CreatedBy      string     `json:"created_by,omitempty"`
	CreatedAt      time.Time  `json:"created_at"`
	UsedAt         *time.Time `json:"used_at,omitempty"`
}

// Status values for ActivationCode.
const (
	StatusActive  = "active"
	StatusUsed    = "used"
	StatusRevoked = "revoked"
	StatusExpired = "expired"
)
