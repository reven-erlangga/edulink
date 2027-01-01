package biz

import "context"

type Repository interface {
	List(ctx context.Context, orgID string, limit int) ([]*Announcement, error)
	Insert(ctx context.Context, ann *Announcement) error
	Ping(ctx context.Context) error
}

type NotificationWriter interface {
	CreateBatch(ctx context.Context, orgID string, schoolID *string, recipientIDs []string, title, body, category, link string) (int, error)
}
