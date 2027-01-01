package biz

import "time"

type Announcement struct {
	ID          string
	OrgID       string
	SchoolID    *string
	ClassID     *string
	AuthorID    string
	Title       string
	Body        string
	Audience    string
	IsPinned    bool
	PublishedAt time.Time
	CreatedAt   time.Time
}
