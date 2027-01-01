// Package biz contains the guardian-links feature entity, repository
// contract, and usecases (student ↔ guardian links).
package biz

import "time"

// GuardianLink links a student to a guardian (parent profile).
type GuardianLink struct {
	StudentID  string    `json:"student_id"`
	GuardianID string    `json:"guardian_id"`
	IsPrimary  bool      `json:"is_primary"`
	CreatedAt  time.Time `json:"created_at"`
}
