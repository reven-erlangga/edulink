// Package server wires Kratos HTTP transport, JWT auth, and routes.
package server

import (
	"crypto/subtle"
	"net/http"
	"strings"

	"github.com/go-kratos/kratos/v2/log"
	"github.com/go-kratos/kratos/v2/middleware/logging"
	"github.com/go-kratos/kratos/v2/middleware/recovery"
	khttp "github.com/go-kratos/kratos/v2/transport/http"

	"github.com/edulink/messaging/internal/conf"
	"github.com/edulink/messaging/internal/shared/authctx"
	"github.com/edulink/messaging/internal/shared/httpx"
)

// NotificationsPath is the only route that may alternatively authenticate
// with X-Internal-Secret (plus X-Org-Id/X-School-Id), because academic events
// originate from student/parent requests that cannot create notifications.
const NotificationsPath = "/api/v1/notifications"

// systemUserID is the synthetic subject for internal-secret creations.
const systemUserID = "00000000-0000-4000-8000-000000000000"

func AuthFilter(verifier *authctx.Verifier, logger log.Logger, internalSecret ...string) khttp.FilterFunc {
	if logger == nil {
		logger = log.DefaultLogger
	}
	helper := log.NewHelper(logger)
	secret := ""
	if len(internalSecret) > 0 {
		secret = internalSecret[0]
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if secret != "" && r.Method == http.MethodPost && r.URL.Path == NotificationsPath &&
				subtle.ConstantTimeCompare([]byte(r.Header.Get("X-Internal-Secret")), []byte(secret)) == 1 {
				orgID := strings.TrimSpace(r.Header.Get("X-Org-Id"))
				if authctx.IsUUID(orgID) {
					identity := authctx.Identity{
						UserID: systemUserID, OrganizationID: orgID,
						Role: "system", Roles: []string{"system"},
					}
					if schoolID := strings.TrimSpace(r.Header.Get("X-School-Id")); authctx.IsUUID(schoolID) {
						identity.Schools = []string{schoolID}
					}
					next.ServeHTTP(w, r.WithContext(authctx.WithIdentity(r.Context(), identity)))
					return
				}
			}
			token, err := authctx.ParseBearer(r.Header.Get("Authorization"))
			var identity authctx.Identity
			if err == nil {
				identity, err = verifier.Verify(token)
			}
			if err != nil {
				khttp.DefaultErrorEncoder(w, r, httpx.ToKratosError(helper, err))
				return
			}
			next.ServeHTTP(w, r.WithContext(authctx.WithIdentity(r.Context(), identity)))
		})
	}
}

func NewHTTPServer(cfg *conf.Config, verifier *authctx.Verifier, logger log.Logger, register func(r *khttp.Router), opts ...khttp.ServerOption) *khttp.Server {
	if logger == nil {
		logger = log.DefaultLogger
	}
	base := []khttp.ServerOption{
		khttp.Address(cfg.Server.HTTPAddr),
		khttp.Timeout(cfg.Server.Timeout.Duration),
		khttp.Middleware(
			recovery.Recovery(),
			logging.Server(logger),
		),
	}
	base = append(base, opts...)
	srv := khttp.NewServer(base...)
	root := srv.Route("/")
	root.GET("/healthz", health)
	api := srv.Route("/api/v1", AuthFilter(verifier, logger, cfg.Auth.InternalSecret))
	register(api)
	return srv
}

func health(ctx khttp.Context) error {
	return ctx.JSON(http.StatusOK, map[string]string{"status": "ok"})
}
