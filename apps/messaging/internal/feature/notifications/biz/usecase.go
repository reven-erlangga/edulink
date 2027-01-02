package biz

import (
	"context"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/edulink/messaging/internal/shared/apperr"
	"github.com/edulink/messaging/internal/shared/authctx"
)

type Policy struct {
	MaxTitleLen int
	MaxBodyLen  int
	FetchLimit  int
}

type CreateInput struct {
	UserID   string
	Title    string
	Body     string
	Category string
	Link     string
	SchoolID string
}

type Usecase struct {
	repo Repository
	cfg  Policy
	now  func() time.Time
}

func NewUsecase(repo Repository, cfg Policy) *Usecase {
	if cfg.FetchLimit < 1 {
		cfg.FetchLimit = 50
	}
	return &Usecase{repo: repo, cfg: cfg, now: time.Now}
}

func (u *Usecase) WithClock(now func() time.Time) *Usecase {
	if now != nil {
		u.now = now
	}
	return u
}

func (u *Usecase) List(ctx context.Context, unreadOnly bool) ([]*Notification, error) {
	id, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	return u.repo.List(ctx, id.OrganizationID, id.UserID, unreadOnly, u.cfg.FetchLimit)
}

func (u *Usecase) UnreadCount(ctx context.Context) (int, error) {
	id, err := caller(ctx)
	if err != nil {
		return 0, err
	}
	return u.repo.CountUnread(ctx, id.OrganizationID, id.UserID)
}

func (u *Usecase) MarkRead(ctx context.Context, notificationID string) error {
	id, err := caller(ctx)
	if err != nil {
		return err
	}
	if !authctx.IsUUID(strings.TrimSpace(notificationID)) {
		return apperr.Validation("notification_id tidak valid")
	}
	return u.repo.MarkRead(ctx, id.OrganizationID, id.UserID, notificationID, u.now().UTC())
}

func (u *Usecase) MarkAllRead(ctx context.Context) error {
	id, err := caller(ctx)
	if err != nil {
		return err
	}
	return u.repo.MarkAllRead(ctx, id.OrganizationID, id.UserID, u.now().UTC())
}

func (u *Usecase) Create(ctx context.Context, in CreateInput) (*Notification, error) {
	id, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	if !id.HasAnyRole("owner", "admin", "principal", "teacher", "system") {
		return nil, apperr.PermissionDenied("peran Anda tidak dapat membuat notifikasi")
	}
	userID := strings.TrimSpace(in.UserID)
	if !authctx.IsUUID(userID) {
		return nil, apperr.Validation("user_id tidak valid")
	}
	title := strings.TrimSpace(in.Title)
	body := strings.TrimSpace(in.Body)
	if title == "" || body == "" {
		return nil, apperr.BadRequest("judul dan isi notifikasi wajib diisi")
	}
	if len([]rune(title)) > u.cfg.MaxTitleLen {
		return nil, apperr.Validation("judul notifikasi terlalu panjang")
	}
	if len([]rune(body)) > u.cfg.MaxBodyLen {
		return nil, apperr.Validation("isi notifikasi terlalu panjang")
	}
	category := strings.ToLower(strings.TrimSpace(in.Category))
	if category == "" {
		category = "general"
	}
	if len(category) > 40 {
		return nil, apperr.Validation("kategori terlalu panjang")
	}
	link := strings.TrimSpace(in.Link)
	if len(link) > 400 {
		return nil, apperr.Validation("link terlalu panjang")
	}
	var schoolID *string
	if s := strings.TrimSpace(in.SchoolID); s != "" {
		if !authctx.IsUUID(s) {
			return nil, apperr.Validation("school_id tidak valid")
		}
		if !id.CanAccessSchool(s) {
			return nil, apperr.Forbidden("sekolah di luar cakupan Anda")
		}
		schoolID = &s
	}
	var linkPtr *string
	if link != "" {
		linkPtr = &link
	}
	n := &Notification{
		ID:        uuid.NewString(),
		OrgID:     id.OrganizationID,
		SchoolID:  schoolID,
		UserID:    userID,
		Title:     title,
		Body:      body,
		Category:  category,
		Link:      linkPtr,
		IsRead:    false,
		CreatedAt: u.now().UTC(),
	}
	if err := u.repo.Create(ctx, []*Notification{n}); err != nil {
		return nil, err
	}
	return n, nil
}

// CreateBatch is used by the announcements feature (fan-out to recipients).
func (u *Usecase) CreateBatch(ctx context.Context, orgID string, schoolID *string, recipientIDs []string, title, body, category, link string) (int, error) {
	if orgID == "" {
		return 0, apperr.Unauthorized("organization tidak ditemukan pada token")
	}
	title = strings.TrimSpace(title)
	body = strings.TrimSpace(body)
	if len([]rune(body)) > 500 {
		body = string([]rune(body)[:500])
	}
	if title == "" || body == "" {
		return 0, apperr.BadRequest("judul dan isi notifikasi wajib diisi")
	}
	if category == "" {
		category = "general"
	}
	if len([]rune(title)) > u.cfg.MaxTitleLen {
		title = string([]rune(title)[:u.cfg.MaxTitleLen])
	}
	now := u.now().UTC()
	seen := map[string]bool{}
	rows := make([]*Notification, 0, len(recipientIDs))
	for _, raw := range recipientIDs {
		uid := strings.ToLower(strings.TrimSpace(raw))
		if !authctx.IsUUID(uid) {
			return 0, apperr.Validation("recipient_ids berisi UUID tidak valid")
		}
		if seen[uid] {
			continue
		}
		seen[uid] = true
		var linkPtr *string
		if strings.TrimSpace(link) != "" {
			l := strings.TrimSpace(link)
			linkPtr = &l
		}
		rows = append(rows, &Notification{
			ID:        uuid.NewString(),
			OrgID:     orgID,
			SchoolID:  schoolID,
			UserID:    uid,
			Title:     title,
			Body:      body,
			Category:  category,
			Link:      linkPtr,
			IsRead:    false,
			CreatedAt: now,
		})
	}
	if len(rows) == 0 {
		return 0, nil
	}
	if err := u.repo.Create(ctx, rows); err != nil {
		return 0, err
	}
	return len(rows), nil
}

func (u *Usecase) Health(ctx context.Context) error {
	return u.repo.Ping(ctx)
}

func caller(ctx context.Context) (authctx.Identity, error) {
	id, ok := authctx.FromContext(ctx)
	if !ok {
		return authctx.Identity{}, apperr.Unauthorized("")
	}
	if strings.TrimSpace(id.OrganizationID) == "" {
		return authctx.Identity{}, apperr.Unauthorized("organization tidak ditemukan pada token")
	}
	return id, nil
}
