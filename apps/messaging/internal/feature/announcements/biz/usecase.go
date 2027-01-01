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
	Title        string
	Body         string
	Audience     string
	SchoolID     string
	ClassID      string
	IsPinned     bool
	RecipientIDs []string
}

type Usecase struct {
	repo     Repository
	notifier NotificationWriter
	cfg      Policy
	now      func() time.Time
}

func NewUsecase(repo Repository, notifier NotificationWriter, cfg Policy) *Usecase {
	if cfg.FetchLimit < 1 {
		cfg.FetchLimit = 50
	}
	return &Usecase{repo: repo, notifier: notifier, cfg: cfg, now: time.Now}
}

func (u *Usecase) WithClock(now func() time.Time) *Usecase {
	if now != nil {
		u.now = now
	}
	return u
}

var knownAudiences = map[string]bool{
	"foundation": true, "school_admin": true, "staff": true,
	"student": true, "parent": true, "teacher": true, "all": true,
}

func (u *Usecase) List(ctx context.Context) ([]*Announcement, error) {
	id, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	rows, err := u.repo.List(ctx, id.OrganizationID, u.cfg.FetchLimit)
	if err != nil {
		return nil, err
	}
	out := make([]*Announcement, 0, len(rows))
	for _, ann := range rows {
		if visible(id, ann) {
			out = append(out, ann)
		}
	}
	return out, nil
}

func visible(id authctx.Identity, ann *Announcement) bool {
	if id.HasOrgRole() {
		return true
	}
	aud := strings.ToLower(strings.TrimSpace(ann.Audience))
	allowed := map[string]bool{"all": true}
	if id.HasAnyRole("principal", "admin") {
		for _, a := range []string{"school_admin", "staff", "student", "parent"} {
			allowed[a] = true
		}
	}
	if id.HasRole("teacher") {
		for _, a := range []string{"staff", "teacher", "student", "parent"} {
			allowed[a] = true
		}
	}
	if id.HasAnyRole("finance", "librarian", "staff", "it") {
		allowed["staff"] = true
	}
	if id.HasRole("student") {
		allowed["student"] = true
	}
	if id.HasRole("parent") {
		allowed["parent"] = true
	}
	if !allowed[aud] {
		return false
	}
	if ann.SchoolID != nil && !id.CanAccessSchool(*ann.SchoolID) {
		return false
	}
	if ann.ClassID != nil {
		cid := strings.ToLower(*ann.ClassID)
		if aud == "student" && id.HasRole("student") && !id.HasClass(cid) {
			return false
		}
		if aud == "parent" && id.HasRole("parent") && !id.HasClass(cid) {
			return false
		}
		if (aud == "student" || aud == "parent") && id.HasRole("teacher") && !id.HasClass(cid) {
			return false
		}
	}
	return true
}

func (u *Usecase) Create(ctx context.Context, in CreateInput) (*Announcement, error) {
	id, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	aud := strings.ToLower(strings.TrimSpace(in.Audience))
	if aud == "" {
		aud = "all"
	}
	if !knownAudiences[aud] {
		return nil, apperr.BadRequest("audience tidak dikenal")
	}
	title := strings.TrimSpace(in.Title)
	body := strings.TrimSpace(in.Body)
	if title == "" || body == "" {
		return nil, apperr.BadRequest("judul dan isi wajib diisi")
	}
	if len([]rune(title)) > u.cfg.MaxTitleLen {
		return nil, apperr.Validation("judul pengumuman terlalu panjang")
	}
	if len([]rune(body)) > u.cfg.MaxBodyLen {
		return nil, apperr.Validation("isi pengumuman terlalu panjang")
	}
	targetSchool := strings.ToLower(strings.TrimSpace(in.SchoolID))
	if targetSchool != "" {
		if !authctx.IsUUID(targetSchool) {
			return nil, apperr.Validation("school_id tidak valid")
		}
	}
	targetClass := strings.ToLower(strings.TrimSpace(in.ClassID))
	if targetClass != "" {
		if !authctx.IsUUID(targetClass) {
			return nil, apperr.Validation("class_id tidak valid")
		}
	}
	orgLevel := id.HasOrgRole()
	isPrincipal := !orgLevel && id.HasRole("principal")
	isTeacher := !orgLevel && !isPrincipal && id.HasRole("teacher")

	switch {
	case orgLevel:
		if aud == "foundation" {
			return nil, apperr.Forbidden("audiens foundation hanya dari admin SaaS")
		}
		if targetSchool != "" && !id.CanAccessSchool(targetSchool) {
			return nil, apperr.Forbidden("sekolah di luar cakupan yayasan")
		}
	case isPrincipal:
		if aud != "staff" && aud != "student" && aud != "parent" && aud != "all" {
			return nil, apperr.Forbidden("admin sekolah hanya mengumumkan ke staf/siswa/orang tua")
		}
		if targetSchool != "" {
			if !id.CanAccessSchool(targetSchool) {
				return nil, apperr.Forbidden("sekolah di luar cakupan Anda")
			}
		} else if len(id.Schools) == 1 {
			targetSchool = id.Schools[0]
		} else if aud == "staff" {
			return nil, apperr.BadRequest("sekolah wajib dipilih untuk audiens staff")
		}
	case isTeacher:
		if aud != "student" && aud != "parent" {
			return nil, apperr.Forbidden("guru hanya mengumumkan ke siswa/orang tua kelasnya")
		}
		if targetClass == "" {
			return nil, apperr.BadRequest("kelas wajib dipilih untuk pengumuman guru")
		}
		if !id.HasClass(targetClass) {
			return nil, apperr.Forbidden("kelas bukan kelas yang Anda ajar")
		}
		if targetSchool != "" {
			if !id.CanAccessSchool(targetSchool) {
				return nil, apperr.Forbidden("sekolah di luar cakupan Anda")
			}
		} else if len(id.Schools) == 1 {
			targetSchool = id.Schools[0]
		}
	default:
		return nil, apperr.Forbidden("peran Anda tidak dapat membuat pengumuman")
	}
	if aud == "staff" && targetSchool == "" {
		return nil, apperr.BadRequest("sekolah wajib dipilih untuk audiens staff")
	}

	recipients := make([]string, 0, len(in.RecipientIDs))
	for _, r := range in.RecipientIDs {
		uid := strings.ToLower(strings.TrimSpace(r))
		if !authctx.IsUUID(uid) {
			return nil, apperr.Validation("recipient_ids berisi UUID tidak valid")
		}
		recipients = append(recipients, uid)
	}
	now := u.now().UTC()
	var schoolPtr, classPtr *string
	if targetSchool != "" {
		s := targetSchool
		schoolPtr = &s
	}
	if targetClass != "" {
		c := targetClass
		classPtr = &c
	}
	ann := &Announcement{
		ID:          uuid.NewString(),
		OrgID:       id.OrganizationID,
		SchoolID:    schoolPtr,
		ClassID:     classPtr,
		AuthorID:    id.UserID,
		Title:       title,
		Body:        body,
		Audience:    aud,
		IsPinned:    in.IsPinned,
		PublishedAt: now,
		CreatedAt:   now,
	}
	if err := u.repo.Insert(ctx, ann); err != nil {
		return nil, err
	}
	if len(recipients) > 0 && u.notifier != nil {
		if _, err := u.notifier.CreateBatch(ctx, id.OrganizationID, schoolPtr, recipients, title, body, "announcement", "/announcements"); err != nil {
			return nil, err
		}
	}
	return ann, nil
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
