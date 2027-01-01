// Package biz contains the profile feature usecases for the currently
// authenticated user.
package biz

import (
	parentsbiz "github.com/edulink/platform/internal/feature/parents/biz"
	staffbiz "github.com/edulink/platform/internal/feature/staff/biz"
	studentsbiz "github.com/edulink/platform/internal/feature/students/biz"
	usersbiz "github.com/edulink/platform/internal/feature/users/biz"
)

// Profile aggregates the authenticated user with its optional 1:1 staff,
// student, and parent profiles.
type Profile struct {
	User    *usersbiz.User
	Staff   *staffbiz.Staff
	Student *studentsbiz.Student
	Parent  *parentsbiz.Parent
}

// UpdateProfileInput carries patch-style profile updates. Empty strings leave
// the corresponding user field unchanged.
type UpdateProfileInput struct {
	FullName string
	Phone    string
	PhotoURL string
}
