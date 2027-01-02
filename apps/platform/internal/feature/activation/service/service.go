// Package service exposes activation codes over Kratos HTTP/JSON and owns
// the Temporal activities for the activation workflow.
package service

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/go-kratos/kratos/v2/log"
	khttp "github.com/go-kratos/kratos/v2/transport/http"

	"github.com/edulink/platform/internal/feature/activation/biz"
	activationworkflow "github.com/edulink/platform/internal/feature/activation/workflow"
	"github.com/edulink/platform/internal/shared/apperr"
	"github.com/edulink/platform/internal/shared/authctx"
	"github.com/edulink/platform/internal/shared/httpx"
)

// WorkflowStarter starts and signals activation workflows. Implemented by
// the Temporal client wrapper in production and fakes in tests.
type WorkflowStarter interface {
	StartActivation(ctx context.Context, in activationworkflow.Input) error
	SignalCompleted(ctx context.Context, codeID string, completion activationworkflow.Completion) error
	SignalRevoked(ctx context.Context, codeID string) error
}

// MailSender sends transactional email. Implemented by the SMTP mailer.
type MailSender interface {
	Send(ctx context.Context, to, subject, body string) error
}

// Options wires optional Temporal/email dependencies into the service.
type Options struct {
	Workflow          WorkflowStarter
	Mailer            MailSender
	ActivationBaseURL string // public base of the tenant client app, e.g. http://localhost:4321
	DefaultSubdomain  string
}

// Service handles activation code HTTP requests.
type Service struct {
	uc        *biz.Usecase
	log       *log.Helper
	workflow  WorkflowStarter
	mailer    MailSender
	baseURL   string
	subdomain string
}

// New builds the activation service.
func New(uc *biz.Usecase, logger log.Logger) *Service {
	return NewWithOptions(uc, logger, Options{})
}

// NewWithOptions builds the activation service with Temporal/email wiring.
func NewWithOptions(uc *biz.Usecase, logger log.Logger, opts Options) *Service {
	if logger == nil {
		logger = log.DefaultLogger
	}
	base := strings.TrimRight(strings.TrimSpace(opts.ActivationBaseURL), "/")
	if base == "" {
		base = "http://localhost:4321"
	}
	return &Service{
		uc: uc, log: log.NewHelper(logger),
		workflow: opts.Workflow, mailer: opts.Mailer,
		baseURL: base, subdomain: strings.ToLower(strings.TrimSpace(opts.DefaultSubdomain)),
	}
}

// RegisterHTTP mounts activation code routes on the versioned API router.
func (s *Service) RegisterHTTP(r *khttp.Router) {
	r.POST("/activation-codes", s.httpIssue)
	r.GET("/activation-codes", s.httpList)
	r.POST("/activation-codes/activate", s.httpActivate)
	r.POST("/activation-codes/signal-completed", s.httpSignalCompleted)
	r.DELETE("/activation-codes/{id}", s.httpRevoke)
}

type issueRequest struct {
	Role           string `json:"role"`
	StudentID      string `json:"student_id"`
	GuardianID     string `json:"guardian_id"`
	RecipientEmail string `json:"recipient_email"`
	RecipientName  string `json:"recipient_name"`
	Subdomain      string `json:"subdomain"`
	ExpiresInHours int    `json:"expires_in_hours"`
}

type activateRequest struct {
	Code     string `json:"code"`
	Email    string `json:"email"`
	FullName string `json:"full_name"`
}

// codeResponse enriches the persisted code with the copyable activation link
// (admin dapat menyalin link ini untuk dibagikan manual bila email kosong).
type codeResponse struct {
	*biz.ActivationCode
	ActivationURL string `json:"activation_url"`
}

func (s *Service) respond(code *biz.ActivationCode) codeResponse {
	return codeResponse{ActivationCode: code, ActivationURL: s.activationURL(code)}
}

func (s *Service) respondList(codes []*biz.ActivationCode) []codeResponse {
	out := make([]codeResponse, 0, len(codes))
	for _, code := range codes {
		out = append(out, s.respond(code))
	}
	return out
}

func (s *Service) activationURL(code *biz.ActivationCode) string {
	path := "/auth/activate-student"
	if code.Role == "parent" {
		path = "/auth/activate-guardian"
	}
	subdomain := code.Subdomain
	if subdomain == "" {
		subdomain = s.subdomain
	}
	q := url.Values{}
	q.Set("code", code.Code)
	if subdomain != "" {
		q.Set("subdomain", subdomain)
	}
	return s.baseURL + path + "?" + q.Encode()
}

func (s *Service) workflowInput(code *biz.ActivationCode) activationworkflow.Input {
	in := activationworkflow.Input{
		CodeID:         code.ID,
		Code:           code.Code,
		Role:           code.Role,
		StudentID:      code.StudentID,
		GuardianID:     code.GuardianID,
		RecipientEmail: code.RecipientEmail,
		RecipientName:  code.RecipientName,
		Subdomain:      code.Subdomain,
		ActivationURL:  s.activationURL(code),
	}
	if in.Subdomain == "" {
		in.Subdomain = s.subdomain
	}
	if code.ExpiresAt != nil {
		in.ExpiresAt = *code.ExpiresAt
	}
	return in
}

func (s *Service) httpIssue(ctx khttp.Context) error {
	var req issueRequest
	if err := httpx.DecodeJSON(ctx.Request(), &req); err != nil {
		return httpx.ToKratosError(s.log, err)
	}
	identity, ok := authctx.FromContext(ctx.Request().Context())
	if !ok {
		return httpx.ToKratosError(s.log, apperr.Unauthorized(""))
	}
	code, err := s.uc.Issue(ctx.Request().Context(), biz.IssueInput{
		Role:           req.Role,
		StudentID:      req.StudentID,
		GuardianID:     req.GuardianID,
		RecipientEmail: req.RecipientEmail,
		RecipientName:  req.RecipientName,
		Subdomain:      req.Subdomain,
		ExpiresInHours: req.ExpiresInHours,
		CreatedBy:      identity.UserID,
	})
	if err != nil {
		return httpx.ToKratosError(s.log, err)
	}
	if s.workflow != nil {
		if err := s.workflow.StartActivation(ctx.Request().Context(), s.workflowInput(code)); err != nil {
			// Kode tetap terbit; workflow/email dapat diulang manual dari Temporal.
			s.log.Warnf("start activation workflow code_id=%s: %v", code.ID, err)
		}
	}
	return httpx.WriteJSON(ctx, http.StatusCreated, s.respond(code))
}

func (s *Service) httpList(ctx khttp.Context) error {
	items, err := s.uc.List(ctx.Request().Context(), ctx.Query().Get("status"))
	if err != nil {
		return httpx.ToKratosError(s.log, err)
	}
	return httpx.WriteJSON(ctx, http.StatusOK, httpx.ItemsResponse[codeResponse]{Items: s.respondList(items)})
}

func (s *Service) httpActivate(ctx khttp.Context) error {
	var req activateRequest
	if err := httpx.DecodeJSON(ctx.Request(), &req); err != nil {
		return httpx.ToKratosError(s.log, err)
	}
	code, err := s.uc.Activate(ctx.Request().Context(), req.Code)
	if err != nil {
		return httpx.ToKratosError(s.log, err)
	}
	if s.workflow != nil {
		completion := activationworkflow.Completion{
			Email:    strings.TrimSpace(req.Email),
			FullName: strings.TrimSpace(req.FullName),
		}
		if err := s.workflow.SignalCompleted(ctx.Request().Context(), code.ID, completion); err != nil {
			s.log.Warnf("signal activation completed code_id=%s: %v", code.ID, err)
		}
	}
	return httpx.WriteJSON(ctx, http.StatusOK, s.respond(code))
}

type signalCompletedRequest struct {
	Code     string `json:"code"`
	Email    string `json:"email"`
	FullName string `json:"full_name"`
}

// httpSignalCompleted is the service-to-service bridge used by the tenant
// backend after the student/parent finishes activation in the app (the
// account itself is created in the tenant DB by the monolith activation
// mutations). It marks the platform code used (when still active) and
// signals the Temporal workflow so the confirmation email is sent.
// Authenticated by Bearer JWT or the X-Internal-Secret header (see server).
func (s *Service) httpSignalCompleted(ctx khttp.Context) error {
	var req signalCompletedRequest
	if err := httpx.DecodeJSON(ctx.Request(), &req); err != nil {
		return httpx.ToKratosError(s.log, err)
	}
	code, err := s.uc.GetByCode(ctx.Request().Context(), req.Code)
	if err != nil {
		return httpx.ToKratosError(s.log, err)
	}
	if code.Status == biz.StatusActive {
		used, err := s.uc.Activate(ctx.Request().Context(), code.Code)
		if err != nil {
			return httpx.ToKratosError(s.log, err)
		}
		code = used
	}
	signaled := false
	if s.workflow != nil {
		completion := activationworkflow.Completion{
			Email:    strings.TrimSpace(req.Email),
			FullName: strings.TrimSpace(req.FullName),
		}
		if err := s.workflow.SignalCompleted(ctx.Request().Context(), code.ID, completion); err != nil {
			s.log.Warnf("signal activation completed code_id=%s: %v", code.ID, err)
		} else {
			signaled = true
		}
	}
	return httpx.WriteJSON(ctx, http.StatusOK, map[string]any{
		"ok": true, "signaled": signaled, "status": code.Status, "code_id": code.ID,
	})
}

func (s *Service) httpRevoke(ctx khttp.Context) error {
	code, err := s.uc.Revoke(ctx.Request().Context(), ctx.Vars().Get("id"))
	if err != nil {
		return httpx.ToKratosError(s.log, err)
	}
	if s.workflow != nil {
		if err := s.workflow.SignalRevoked(ctx.Request().Context(), code.ID); err != nil {
			s.log.Warnf("signal activation revoked code_id=%s: %v", code.ID, err)
		}
	}
	return httpx.WriteJSON(ctx, http.StatusOK, s.respond(code))
}

// ── Temporal activities ─────────────────────────────────────────────────────

// Activities implements the Temporal activities used by ActivationWorkflow.
// Exported so main/tests can register it with a worker/workflow test env.
type Activities struct {
	uc     *biz.Usecase
	mailer MailSender
	log    *log.Helper
}

// NewActivities builds the activity implementation.
func NewActivities(uc *biz.Usecase, mailer MailSender, logger log.Logger) *Activities {
	if logger == nil {
		logger = log.DefaultLogger
	}
	return &Activities{uc: uc, mailer: mailer, log: log.NewHelper(logger)}
}

// SendActivationEmail emails the activation link to the recipient (if any).
func (a *Activities) SendActivationEmail(ctx context.Context, in activationworkflow.Input) error {
	if in.RecipientEmail == "" {
		return nil
	}
	if a.mailer == nil {
		a.log.Warnf("activation email skipped (mailer not configured) code_id=%s", in.CodeID)
		return nil
	}
	subject, body := BuildActivationEmail(in)
	return a.mailer.Send(ctx, in.RecipientEmail, subject, body)
}

// SendConfirmationEmail emails the completion confirmation to the recipient.
func (a *Activities) SendConfirmationEmail(ctx context.Context, in activationworkflow.Input) error {
	if in.RecipientEmail == "" {
		return nil
	}
	if a.mailer == nil {
		a.log.Warnf("confirmation email skipped (mailer not configured) code_id=%s", in.CodeID)
		return nil
	}
	subject, body := BuildConfirmationEmail(in)
	return a.mailer.Send(ctx, in.RecipientEmail, subject, body)
}

// ExpireActivationCode marks the code expired when the workflow timer fires.
func (a *Activities) ExpireActivationCode(ctx context.Context, in activationworkflow.Input) error {
	return a.uc.Expire(ctx, in.CodeID)
}

// BuildActivationEmail renders the (Bahasa Indonesia) activation email.
func BuildActivationEmail(in activationworkflow.Input) (subject, body string) {
	roleLabel := "siswa"
	if in.Role == "parent" {
		roleLabel = "orang tua/wali"
	}
	name := in.RecipientName
	if name == "" {
		name = "Bapak/Ibu"
	}
	expiry := ""
	if !in.ExpiresAt.IsZero() {
		expiry = "\nKode ini berlaku sampai " + in.ExpiresAt.Format("02/01/2006 15:04") + " WIB.\n"
	}
	subject = "Kode aktivasi akun EduLink Anda"
	body = fmt.Sprintf("Halo %s,\n\nAkun %s Anda telah dibuat oleh admin sekolah.\n"+
		"Silakan selesaikan aktivasi dengan membuka tautan berikut:\n\n%s\n\n"+
		"Kode aktivasi: %s\n%s"+
		"Setelah aktivasi selesai, Anda dapat masuk ke aplikasi EduLink.\n\n"+
		"Terima kasih,\nTim EduLink\n", name, roleLabel, in.ActivationURL, in.Code, expiry)
	return subject, body
}

// BuildConfirmationEmail renders the activation confirmation email.
func BuildConfirmationEmail(in activationworkflow.Input) (subject, body string) {
	name := in.RecipientName
	if name == "" {
		name = "Bapak/Ibu"
	}
	subject = "Akun EduLink Anda berhasil diaktifkan"
	body = fmt.Sprintf("Halo %s,\n\nAktivasi akun EduLink Anda telah berhasil diselesaikan pada %s.\n"+
		"Anda sekarang dapat masuk ke aplikasi EduLink dengan akun yang baru saja dibuat.\n\n"+
		"Terima kasih,\nTim EduLink\n", name, time.Now().UTC().Format("02/01/2006"))
	return subject, body
}
