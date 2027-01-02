// Package service exposes the users feature over Kratos HTTP/JSON and gRPC
// transports using the generated platform protobuf contract.
package service

import (
	"context"
	"net/http"

	"github.com/go-kratos/kratos/v2/log"
	kgrpc "github.com/go-kratos/kratos/v2/transport/grpc"
	khttp "github.com/go-kratos/kratos/v2/transport/http"
	"google.golang.org/grpc"

	platformv1 "github.com/edulink/platform/gen/platform/v1"
	"github.com/edulink/platform/internal/feature/users/biz"
	"github.com/edulink/platform/internal/shared/grpcx"
	"github.com/edulink/platform/internal/shared/httpx"
	"github.com/edulink/platform/internal/shared/protoconv"
)

// Service implements UserService over HTTP and gRPC.
type Service struct {
	uc  *biz.Usecase
	log *log.Helper
}

// New builds the users service.
func New(uc *biz.Usecase, logger log.Logger) *Service {
	if logger == nil {
		logger = log.DefaultLogger
	}
	return &Service{uc: uc, log: log.NewHelper(logger)}
}

// RegisterHTTP mounts users routes on the versioned API router.
func (s *Service) RegisterHTTP(r *khttp.Router) {
	r.POST("/users", s.httpCreate)
	r.GET("/users", s.httpList)
	r.GET("/users/{id}", s.httpGet)
	r.PUT("/users/{id}", s.httpUpdate)
	r.DELETE("/users/{id}", s.httpDelete)
}

// RegisterGRPC registers the UserService descriptor on a Kratos gRPC server.
func (s *Service) RegisterGRPC(srv *kgrpc.Server) {
	desc := &grpc.ServiceDesc{
		ServiceName: "edulink.platform.v1.UserService",
		HandlerType: (*UserServiceServer)(nil),
		Methods: []grpc.MethodDesc{
			grpcx.Method("CreateUser", "/edulink.platform.v1.UserService/CreateUser",
				func(ctx context.Context, req *platformv1.CreateUserRequest) (*platformv1.CreateUserResponse, error) {
					return s.CreateUser(ctx, req)
				}),
			grpcx.Method("GetUser", "/edulink.platform.v1.UserService/GetUser",
				func(ctx context.Context, req *platformv1.GetUserRequest) (*platformv1.GetUserResponse, error) {
					return s.GetUser(ctx, req)
				}),
			grpcx.Method("ListUsers", "/edulink.platform.v1.UserService/ListUsers",
				func(ctx context.Context, req *platformv1.ListUsersRequest) (*platformv1.ListUsersResponse, error) {
					return s.ListUsers(ctx, req)
				}),
			grpcx.Method("UpdateUser", "/edulink.platform.v1.UserService/UpdateUser",
				func(ctx context.Context, req *platformv1.UpdateUserRequest) (*platformv1.UpdateUserResponse, error) {
					return s.UpdateUser(ctx, req)
				}),
			grpcx.Method("DeleteUser", "/edulink.platform.v1.UserService/DeleteUser",
				func(ctx context.Context, req *platformv1.DeleteUserRequest) (*platformv1.DeleteUserResponse, error) {
					return s.DeleteUser(ctx, req)
				}),
		},
		Streams:  []grpc.StreamDesc{},
		Metadata: "platform/v1/platform.proto",
	}
	srv.RegisterService(desc, s)
}

// CreateUser creates a user.
func (s *Service) CreateUser(ctx context.Context, req *platformv1.CreateUserRequest) (*platformv1.CreateUserResponse, error) {
	user, err := s.uc.Create(ctx, biz.CreateInput{
		Email:    req.GetEmail(),
		FullName: req.GetFullName(),
		Phone:    req.GetPhone(),
		PhotoURL: req.GetPhotoUrl(),
		Roles:    req.GetRoles(),
	})
	if err != nil {
		return nil, err
	}
	return &platformv1.CreateUserResponse{User: ToProtoUser(user)}, nil
}

// GetUser returns a user by id.
func (s *Service) GetUser(ctx context.Context, req *platformv1.GetUserRequest) (*platformv1.GetUserResponse, error) {
	user, err := s.uc.Get(ctx, req.GetId())
	if err != nil {
		return nil, err
	}
	return &platformv1.GetUserResponse{User: ToProtoUser(user)}, nil
}

// ListUsers returns filtered users.
func (s *Service) ListUsers(ctx context.Context, req *platformv1.ListUsersRequest) (*platformv1.ListUsersResponse, error) {
	out, err := s.uc.List(ctx, biz.ListInput{
		Search:   req.GetSearch(),
		Page:     int(req.GetPage()),
		PageSize: int(req.GetPageSize()),
	})
	if err != nil {
		return nil, err
	}
	resp := &platformv1.ListUsersResponse{
		Items:    make([]*platformv1.User, 0, len(out.Items)),
		Page:     int32(out.Page),
		PageSize: int32(out.PageSize),
		Total:    out.Total,
	}
	for _, item := range out.Items {
		resp.Items = append(resp.Items, ToProtoUser(item))
	}
	return resp, nil
}

// UpdateUser replaces mutable user fields.
func (s *Service) UpdateUser(ctx context.Context, req *platformv1.UpdateUserRequest) (*platformv1.UpdateUserResponse, error) {
	user, err := s.uc.Update(ctx, biz.UpdateInput{
		ID:       req.GetId(),
		Email:    req.GetEmail(),
		FullName: req.GetFullName(),
		Phone:    req.GetPhone(),
		PhotoURL: req.GetPhotoUrl(),
		Roles:    req.GetRoles(),
		IsActive: req.GetIsActive(),
	})
	if err != nil {
		return nil, err
	}
	return &platformv1.UpdateUserResponse{User: ToProtoUser(user)}, nil
}

// DeleteUser removes a user.
func (s *Service) DeleteUser(ctx context.Context, req *platformv1.DeleteUserRequest) (*platformv1.DeleteUserResponse, error) {
	if err := s.uc.Delete(ctx, req.GetId()); err != nil {
		return nil, err
	}
	return &platformv1.DeleteUserResponse{Id: req.GetId()}, nil
}

func (s *Service) httpCreate(ctx khttp.Context) error {
	var req platformv1.CreateUserRequest
	if err := httpx.DecodeProto(ctx.Request(), &req); err != nil {
		return httpx.ToKratosError(s.log, err)
	}
	resp, err := s.CreateUser(ctx.Request().Context(), &req)
	if err != nil {
		return httpx.ToKratosError(s.log, err)
	}
	return httpx.WriteProto(ctx, http.StatusCreated, resp)
}

func (s *Service) httpList(ctx khttp.Context) error {
	var req platformv1.ListUsersRequest
	req.Page = httpx.QueryInt(ctx, "page")
	req.PageSize = httpx.QueryInt(ctx, "page_size")
	req.Search = ctx.Query().Get("search")
	resp, err := s.ListUsers(ctx.Request().Context(), &req)
	if err != nil {
		return httpx.ToKratosError(s.log, err)
	}
	return httpx.WriteProto(ctx, http.StatusOK, resp)
}

func (s *Service) httpGet(ctx khttp.Context) error {
	resp, err := s.GetUser(ctx.Request().Context(), &platformv1.GetUserRequest{Id: ctx.Vars().Get("id")})
	if err != nil {
		return httpx.ToKratosError(s.log, err)
	}
	return httpx.WriteProto(ctx, http.StatusOK, resp)
}

func (s *Service) httpUpdate(ctx khttp.Context) error {
	var req platformv1.UpdateUserRequest
	if err := httpx.DecodeProto(ctx.Request(), &req); err != nil {
		return httpx.ToKratosError(s.log, err)
	}
	req.Id = ctx.Vars().Get("id")
	resp, err := s.UpdateUser(ctx.Request().Context(), &req)
	if err != nil {
		return httpx.ToKratosError(s.log, err)
	}
	return httpx.WriteProto(ctx, http.StatusOK, resp)
}

func (s *Service) httpDelete(ctx khttp.Context) error {
	resp, err := s.DeleteUser(ctx.Request().Context(), &platformv1.DeleteUserRequest{Id: ctx.Vars().Get("id")})
	if err != nil {
		return httpx.ToKratosError(s.log, err)
	}
	return httpx.WriteProto(ctx, http.StatusOK, resp)
}

func ToProtoUser(user *biz.User) *platformv1.User {
	if user == nil {
		return nil
	}
	return &platformv1.User{
		Id:          user.ID,
		Email:       user.Email,
		FullName:    user.FullName,
		Phone:       user.Phone,
		PhotoUrl:    user.PhotoURL,
		Roles:       append([]string(nil), user.Roles...),
		IsActive:    user.IsActive,
		LastLoginAt: protoconv.TimestampPtr(user.LastLoginAt),
		CreatedAt:   protoconv.Timestamp(user.CreatedAt),
		UpdatedAt:   protoconv.Timestamp(user.UpdatedAt),
	}
}

// UserServiceServer is the gRPC service interface matching platform.proto.
type UserServiceServer interface {
	CreateUser(context.Context, *platformv1.CreateUserRequest) (*platformv1.CreateUserResponse, error)
	GetUser(context.Context, *platformv1.GetUserRequest) (*platformv1.GetUserResponse, error)
	ListUsers(context.Context, *platformv1.ListUsersRequest) (*platformv1.ListUsersResponse, error)
	UpdateUser(context.Context, *platformv1.UpdateUserRequest) (*platformv1.UpdateUserResponse, error)
	DeleteUser(context.Context, *platformv1.DeleteUserRequest) (*platformv1.DeleteUserResponse, error)
}
