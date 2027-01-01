package biz

import "time"

type Notification struct {
	ID        string
	OrgID     string
	SchoolID  *string
	UserID    string
	Title     string
	Body      string
	Category  string
	Link      *string
	IsRead    bool
	ReadAt    *time.Time
	CreatedAt time.Time
}
