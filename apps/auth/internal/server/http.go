// Package server wires Kratos transport middleware and routes.
package server

import (
	"github.com/go-kratos/kratos/v2/log"
	"github.com/go-kratos/kratos/v2/middleware/logging"
	"github.com/go-kratos/kratos/v2/middleware/recovery"
	khttp "github.com/go-kratos/kratos/v2/transport/http"

	"github.com/edulink/auth/internal/conf"
	"github.com/edulink/auth/internal/feature/auth/service"
)

// NewHTTPServer builds a Kratos HTTP server with standard middleware.
// Additional options are useful in tests (custom listener, etc.).
func NewHTTPServer(cfg *conf.Config, svc *service.HTTPService, logger log.Logger, opts ...khttp.ServerOption) *khttp.Server {
	base := []khttp.ServerOption{
		khttp.Address(cfg.Server.HTTPAddr),
		khttp.Timeout(cfg.Server.Timeout.Duration),
		khttp.Middleware(
			recovery.Recovery(),
			logging.Server(logger),
		),
		khttp.Filter(NewSecurityFilter(cfg.Security.AllowedOrigins)),
		khttp.MethodNotAllowedHandler(NewMethodNotAllowedHandler()),
	}
	base = append(base, opts...)
	srv := khttp.NewServer(base...)
	router := srv.Route("/")
	svc.Register(router)
	return srv
}
