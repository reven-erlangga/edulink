// Package service exposes the profile feature over HTTP/JSON and gRPC.
package service

import (
	"context"
	"net/http"

	"github.com/go-kratos/kratos/v2/log"
	kgrpc "github.com/go-kratos/kratos/v2/transport/grpc"
	khttp "github.com/go-kratos/kratos/v2/transport/http"
	"google.golang.org/grpc"

	platformv1 "github.com/edulink/platform/gen/platform/v1"
	parentsservice "github.com/edulink/platform/internal/feature/parents/service"
	"github.com/edulink/platform/internal/feature/profile/biz"
	staffservice "github.com/edulink/platform/internal/feature/staff/service"
	studentsservice "github.com/edulink/platform/internal/feature/students/service"
	usersservice "github.com/edulink/platform/internal/feature/users/service"
	"github.com/edulink/platform/internal/shared/apperr"
	"github.com/edulink/platform/internal/shared/authctx"
	"github.com/edulink/platform/internal/shared/grpcx"
	"github.com/edulink/platform/internal/shared/httpx"
)

// Service implements ProfileService over HTTP and gRPC.
type Service struct {
	uc  *biz.Usecase
	log *log.Helper
}

// New builds the profile service.
func New(uc *biz.Usecase, logger log.Logger) *Service {
	if logger == nil {
		logger = log.DefaultLogger
	}
	return &Service{uc: uc, log: log.NewHelper(logger)}
}

// RegisterHTTP mounts current-user profile routes on the versioned API router.
func (s *Service) RegisterHTTP(r *khttp.Router) {
	r.GET("/me", s.httpGetMe)
	r.PUT("/me", s.httpUpdate)
	r.PATCH("/me", s.httpUpdate)
	r.GET("/profile/me", s.httpGetMe)
	r.PUT("/profile/me", s.httpUpdate)
	r.PATCH("/profile/me", s.httpUpdate)
}

// RegisterGRPC registers the ProfileService descriptor on a Kratos gRPC server.
func (s *Service) RegisterGRPC(srv *kgrpc.Server) {
	desc := &grpc.ServiceDesc{
		ServiceName: "edulink.platform.v1.ProfileService",
		HandlerType: (*ProfileServiceServer)(nil),
		Methods: []grpc.MethodDesc{
			grpcx.Method("GetMe", "/edulink.platform.v1.ProfileService/GetMe",
				func(ctx context.Context, req *platformv1.GetMeRequest) (*platformv1.GetMeResponse, error) {
					return s.GetMe(ctx, req)
				}),
			grpcx.Method("UpdateProfile", "/edulink.platform.v1.ProfileService/UpdateProfile",
				func(ctx context.Context, req *platformv1.UpdateProfileRequest) (*platformv1.UpdateProfileResponse, error) {
					return s.UpdateProfile(ctx, req)
				}),
		},
		Streams:  []grpc.StreamDesc{},
		Metadata: "platform/v1/platform.proto",
	}
	srv.RegisterService(desc, s)
}

// GetMe returns the authenticated caller's profile.
func (s *Service) GetMe(ctx context.Context, _ *platformv1.GetMeRequest) (*platformv1.GetMeResponse, error) {
	userID, err := currentUserID(ctx)
	if err != nil {
		return nil, err
	}
	profile, err := s.uc.GetMe(ctx, userID)
	if err != nil {
		return nil, err
	}
	return &platformv1.GetMeResponse{Profile: toProtoProfile(profile)}, nil
}

// UpdateProfile patches the authenticated caller's profile.
func (s *Service) UpdateProfile(ctx context.Context, req *platformv1.UpdateProfileRequest) (*platformv1.UpdateProfileResponse, error) {
	userID, err := currentUserID(ctx)
	if err != nil {
		return nil, err
	}
	profile, err := s.uc.UpdateProfile(ctx, userID, biz.UpdateProfileInput{
		FullName: req.GetFullName(),
		Phone:    req.GetPhone(),
		PhotoURL: req.GetPhotoUrl(),
	})
	if err != nil {
		return nil, err
	}
	return &platformv1.UpdateProfileResponse{Profile: toProtoProfile(profile)}, nil
}

func (s *Service) httpGetMe(ctx khttp.Context) error {
	resp, err := s.GetMe(ctx.Request().Context(), &platformv1.GetMeRequest{})
	if err != nil {
		return httpx.ToKratosError(s.log, err)
	}
	return httpx.WriteProto(ctx, http.StatusOK, resp)
}

func (s *Service) httpUpdate(ctx khttp.Context) error {
	var req platformv1.UpdateProfileRequest
	if err := httpx.DecodeProto(ctx.Request(), &req); err != nil {
		return httpx.ToKratosError(s.log, err)
	}
	resp, err := s.UpdateProfile(ctx.Request().Context(), &req)
	if err != nil {
		return httpx.ToKratosError(s.log, err)
	}
	return httpx.WriteProto(ctx, http.StatusOK, resp)
}

func currentUserID(ctx context.Context) (string, error) {
	identity, ok := authctx.FromContext(ctx)
	if !ok || identity.UserID == "" {
		return "", apperr.Unauthorized("")
	}
	return identity.UserID, nil
}

func toProtoProfile(profile *biz.Profile) *platformv1.Profile {
	if profile == nil {
		return nil
	}
	return &platformv1.Profile{
		User:    usersservice.ToProtoUser(profile.User),
		Staff:   staffservice.ToProtoStaff(profile.Staff),
		Student: studentsservice.ToProtoStudent(profile.Student),
		Parent:  parentsservice.ToProtoParent(profile.Parent),
	}
}

// ProfileServiceServer is the gRPC service interface matching platform.proto.
type ProfileServiceServer interface {
	GetMe(context.Context, *platformv1.GetMeRequest) (*platformv1.GetMeResponse, error)
	UpdateProfile(context.Context, *platformv1.UpdateProfileRequest) (*platformv1.UpdateProfileResponse, error)
}
