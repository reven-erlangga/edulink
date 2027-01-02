// Package server wires Kratos HTTP and gRPC servers, auth enforcement, and
// health endpoints.
package server

import (
	"net/http"

	"github.com/go-kratos/kratos/v2/log"
	"github.com/go-kratos/kratos/v2/middleware/logging"
	"github.com/go-kratos/kratos/v2/middleware/recovery"
	khttp "github.com/go-kratos/kratos/v2/transport/http"

	"github.com/edulink/platform/internal/conf"
	"github.com/edulink/platform/internal/shared/authctx"
	"github.com/edulink/platform/internal/shared/httpx"
)

// SignalCompletedPath is the service-to-service activation completion signal
// endpoint. It may alternatively authenticate with X-Internal-Secret because
// the caller (tenant backend finishing a student/parent activation) acts
// without a user JWT.
const SignalCompletedPath = "/api/v1/activation-codes/signal-completed"

// AuthPolicyPath is the service-to-service auth policy endpoint consumed by
// the auth service. Like SignalCompletedPath it may authenticate with
// X-Internal-Secret because the caller acts without a user JWT.
const AuthPolicyPath = "/api/v1/internal/auth-policy"

// AuthFilter enforces a valid Bearer JWT and injects the identity into the
// request context for protected HTTP routes.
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
			if secret != "" && (r.URL.Path == SignalCompletedPath || r.URL.Path == AuthPolicyPath) &&
				r.Header.Get("X-Internal-Secret") == secret {
				next.ServeHTTP(w, r)
				return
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

// NewHTTPServer builds the Kratos HTTP server. /healthz is public; every route
// registered under /api/v1 requires a valid Bearer JWT.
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
