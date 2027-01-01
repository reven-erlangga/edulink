// Package httpx contains shared protobuf JSON encoding helpers and error
// mapping for the Kratos HTTP transport.
package httpx

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"

	kratoserrors "github.com/go-kratos/kratos/v2/errors"
	"github.com/go-kratos/kratos/v2/log"
	khttp "github.com/go-kratos/kratos/v2/transport/http"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"

	"github.com/edulink/platform/internal/shared/apperr"
)

const maxBodyBytes = 1 << 20

// QueryInt reads a non-negative integer query parameter, returning 0 when
// absent or malformed so usecases can apply their own defaults.
func QueryInt(ctx khttp.Context, key string) int32 {
	raw := ctx.Query().Get(key)
	if raw == "" {
		return 0
	}
	var n int64
	for _, r := range raw {
		if r < '0' || r > '9' {
			return 0
		}
		n = n*10 + int64(r-'0')
		if n > 1<<31-1 {
			return 0
		}
	}
	return int32(n)
}

// DecodeProto reads a JSON request body into a protobuf message.
func DecodeProto(r *http.Request, msg proto.Message) error {
	if r.Body == nil {
		return apperr.Validation("body JSON wajib diisi")
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, maxBodyBytes+1))
	if err != nil {
		return apperr.Validation("gagal membaca body request")
	}
	if len(body) > maxBodyBytes {
		return apperr.Validation("body request terlalu besar")
	}
	if len(body) == 0 {
		return apperr.Validation("body JSON wajib diisi")
	}
	if err := (protojson.UnmarshalOptions{DiscardUnknown: false}).Unmarshal(body, msg); err != nil {
		return apperr.Validation("body JSON tidak valid")
	}
	return nil
}

// WriteProto writes a protobuf message as JSON with stable snake_case names.
func WriteProto(ctx khttp.Context, httpStatus int, msg proto.Message) error {
	body, err := (protojson.MarshalOptions{UseProtoNames: true}).Marshal(msg)
	if err != nil {
		return apperr.Internal("")
	}
	ctx.Response().Header().Set("Content-Type", "application/json; charset=utf-8")
	ctx.Response().WriteHeader(httpStatus)
	_, err = ctx.Response().Write(body)
	return err
}

// ItemsResponse is the standard list envelope for HTTP/JSON features.
type ItemsResponse[T any] struct {
	Items []T `json:"items"`
}

// DecodeJSON reads a bounded JSON request body into out.
func DecodeJSON(r *http.Request, out any) error {
	if r == nil || r.Body == nil {
		return apperr.Validation("body JSON wajib diisi")
	}
	dec := json.NewDecoder(io.LimitReader(r.Body, maxBodyBytes+1))
	dec.UseNumber()
	if err := dec.Decode(out); err != nil {
		if errors.Is(err, io.EOF) {
			return apperr.Validation("body JSON wajib diisi")
		}
		return apperr.Validation("body JSON tidak valid")
	}
	return nil
}

// WriteJSON writes payload as a JSON response with the given HTTP status.
func WriteJSON(ctx khttp.Context, status int, payload any) error {
	body, err := json.Marshal(payload)
	if err != nil {
		return apperr.Internal("")
	}
	ctx.Response().Header().Set("Content-Type", "application/json; charset=utf-8")
	ctx.Response().WriteHeader(status)
	_, err = ctx.Response().Write(body)
	return err
}

// ToKratosError maps application errors to Kratos HTTP errors.
func ToKratosError(logger *log.Helper, err error) error {
	var appErr *apperr.Error
	if errors.As(err, &appErr) {
		if appErr.Status >= http.StatusInternalServerError && logger != nil {
			logger.Errorf("platform request failed code=%s status=%d: %v", appErr.Code, appErr.Status, err)
		}
		return kratoserrors.New(appErr.Status, appErr.Code, appErr.Message)
	}
	if logger != nil {
		logger.Errorf("unexpected platform error: %v", err)
	}
	return kratoserrors.New(http.StatusInternalServerError, "INTERNAL", "terjadi kesalahan internal")
}

// ToGRPCError maps application errors to gRPC status errors.
func ToGRPCError(err error) error {
	var appErr *apperr.Error
	if errors.As(err, &appErr) {
		return status.Error(grpcCode(appErr.Status), appErr.Message)
	}
	return status.Error(codes.Internal, "terjadi kesalahan internal")
}

func grpcCode(httpStatus int) codes.Code {
	switch httpStatus {
	case http.StatusBadRequest:
		return codes.InvalidArgument
	case http.StatusUnauthorized:
		return codes.Unauthenticated
	case http.StatusForbidden:
		return codes.PermissionDenied
	case http.StatusNotFound:
		return codes.NotFound
	case http.StatusConflict:
		return codes.AlreadyExists
	default:
		return codes.Internal
	}
}
