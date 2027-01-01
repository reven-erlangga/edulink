package biz

import (
	"context"
	"time"
)

type Repository interface {
	List(ctx context.Context, orgID, userID string, unreadOnly bool, limit int) ([]*Notification, error)
	CountUnread(ctx context.Context, orgID, userID string) (int, error)
	MarkRead(ctx context.Context, orgID, userID, id string, now time.Time) error
	MarkAllRead(ctx context.Context, orgID, userID string, now time.Time) error
	Create(ctx context.Context, notifications []*Notification) error
	Ping(ctx context.Context) error
}
