package server

import (
	"context"
	"strings"

	"github.com/go-kratos/kratos/v2/log"
	"github.com/go-kratos/kratos/v2/middleware/logging"
	"github.com/go-kratos/kratos/v2/middleware/recovery"
	kgrpc "github.com/go-kratos/kratos/v2/transport/grpc"
	"google.golang.org/grpc"
	"google.golang.org/grpc/metadata"

	"github.com/edulink/platform/internal/conf"
	"github.com/edulink/platform/internal/shared/authctx"
	"github.com/edulink/platform/internal/shared/httpx"
)

const platformServicePrefix = "/edulink.platform.v1."

// AuthInterceptor enforces a valid Bearer JWT from gRPC metadata for every
// edulink.platform.v1 service method and injects the identity into the context.
func AuthInterceptor(verifier *authctx.Verifier) grpc.UnaryServerInterceptor {
	return func(ctx context.Context, req any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (any, error) {
		if !strings.HasPrefix(info.FullMethod, platformServicePrefix) {
			return handler(ctx, req)
		}
		header := ""
		if md, ok := metadata.FromIncomingContext(ctx); ok {
			if values := md.Get("authorization"); len(values) > 0 {
				header = values[0]
			}
		}
		token, err := authctx.ParseBearer(header)
		if err != nil {
			return nil, httpx.ToGRPCError(err)
		}
		identity, err := verifier.Verify(token)
		if err != nil {
			return nil, httpx.ToGRPCError(err)
		}
		return handler(authctx.WithIdentity(ctx, identity), req)
	}
}

// NewGRPCServer builds the Kratos gRPC server with platform service auth.
func NewGRPCServer(cfg *conf.Config, verifier *authctx.Verifier, logger log.Logger, register func(srv *kgrpc.Server), opts ...kgrpc.ServerOption) *kgrpc.Server {
	if logger == nil {
		logger = log.DefaultLogger
	}
	base := []kgrpc.ServerOption{
		kgrpc.Address(cfg.Server.GRPCAddr),
		kgrpc.Timeout(cfg.Server.Timeout.Duration),
		kgrpc.Middleware(
			recovery.Recovery(),
			logging.Server(logger),
		),
		kgrpc.UnaryInterceptor(AuthInterceptor(verifier)),
	}
	base = append(base, opts...)
	srv := kgrpc.NewServer(base...)
	register(srv)
	return srv
}
