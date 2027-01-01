// Package grpcx provides small helpers for hand-written gRPC service
// descriptors backed by generated protobuf messages.
package grpcx

import (
	"context"

	"google.golang.org/grpc"

	"github.com/edulink/platform/internal/shared/httpx"
)

// Method builds a unary gRPC method descriptor that maps application errors to
// gRPC status codes.
func Method[Req any, Resp any](name, fullMethod string, fn func(context.Context, *Req) (*Resp, error)) grpc.MethodDesc {
	return grpc.MethodDesc{
		MethodName: name,
		Handler: func(srv any, ctx context.Context, dec func(any) error, interceptor grpc.UnaryServerInterceptor) (any, error) {
			in := new(Req)
			if err := dec(in); err != nil {
				return nil, err
			}
			if interceptor == nil {
				resp, err := fn(ctx, in)
				if err != nil {
					return nil, httpx.ToGRPCError(err)
				}
				return resp, nil
			}
			info := &grpc.UnaryServerInfo{Server: srv, FullMethod: fullMethod}
			handler := func(ctx context.Context, req any) (any, error) {
				resp, err := fn(ctx, req.(*Req))
				if err != nil {
					return nil, httpx.ToGRPCError(err)
				}
				return resp, nil
			}
			return interceptor(ctx, in, info, handler)
		},
	}
}
