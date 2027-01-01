// Package service exposes the staff feature over HTTP/JSON and gRPC.
package service

import (
	"context"
	"net/http"

	"github.com/go-kratos/kratos/v2/log"
	kgrpc "github.com/go-kratos/kratos/v2/transport/grpc"
	khttp "github.com/go-kratos/kratos/v2/transport/http"
	"google.golang.org/grpc"

	platformv1 "github.com/edulink/platform/gen/platform/v1"
	"github.com/edulink/platform/internal/feature/staff/biz"
	"github.com/edulink/platform/internal/shared/grpcx"
	"github.com/edulink/platform/internal/shared/httpx"
	"github.com/edulink/platform/internal/shared/protoconv"
)

// Service implements StaffService over HTTP and gRPC.
type Service struct {
	uc  *biz.Usecase
	log *log.Helper
}

// New builds the staff service.
func New(uc *biz.Usecase, logger log.Logger) *Service {
	if logger == nil {
		logger = log.DefaultLogger
	}
	return &Service{uc: uc, log: log.NewHelper(logger)}
}

// RegisterHTTP mounts staff routes on the versioned API router.
func (s *Service) RegisterHTTP(r *khttp.Router) {
	r.POST("/staff", s.httpCreate)
	r.GET("/staff", s.httpList)
	r.GET("/staff/by-user/{user_id}", s.httpGetByUser)
	r.GET("/staff/{id}", s.httpGet)
	r.PUT("/staff/{id}", s.httpUpdate)
	r.DELETE("/staff/{id}", s.httpDelete)
}

// RegisterGRPC registers the StaffService descriptor on a Kratos gRPC server.
func (s *Service) RegisterGRPC(srv *kgrpc.Server) {
	desc := &grpc.ServiceDesc{
		ServiceName: "edulink.platform.v1.StaffService",
		HandlerType: (*StaffServiceServer)(nil),
		Methods: []grpc.MethodDesc{
			grpcx.Method("CreateStaff", "/edulink.platform.v1.StaffService/CreateStaff",
				func(ctx context.Context, req *platformv1.CreateStaffRequest) (*platformv1.CreateStaffResponse, error) {
					return s.CreateStaff(ctx, req)
				}),
			grpcx.Method("GetStaff", "/edulink.platform.v1.StaffService/GetStaff",
				func(ctx context.Context, req *platformv1.GetStaffRequest) (*platformv1.GetStaffResponse, error) {
					return s.GetStaff(ctx, req)
				}),
			grpcx.Method("GetStaffByUser", "/edulink.platform.v1.StaffService/GetStaffByUser",
				func(ctx context.Context, req *platformv1.GetStaffByUserRequest) (*platformv1.GetStaffByUserResponse, error) {
					return s.GetStaffByUser(ctx, req)
				}),
			grpcx.Method("ListStaff", "/edulink.platform.v1.StaffService/ListStaff",
				func(ctx context.Context, req *platformv1.ListStaffRequest) (*platformv1.ListStaffResponse, error) {
					return s.ListStaff(ctx, req)
				}),
			grpcx.Method("UpdateStaff", "/edulink.platform.v1.StaffService/UpdateStaff",
				func(ctx context.Context, req *platformv1.UpdateStaffRequest) (*platformv1.UpdateStaffResponse, error) {
					return s.UpdateStaff(ctx, req)
				}),
			grpcx.Method("DeleteStaff", "/edulink.platform.v1.StaffService/DeleteStaff",
				func(ctx context.Context, req *platformv1.DeleteStaffRequest) (*platformv1.DeleteStaffResponse, error) {
					return s.DeleteStaff(ctx, req)
				}),
		},
		Streams:  []grpc.StreamDesc{},
		Metadata: "platform/v1/platform.proto",
	}
	srv.RegisterService(desc, s)
}

// CreateStaff creates a staff profile.
func (s *Service) CreateStaff(ctx context.Context, req *platformv1.CreateStaffRequest) (*platformv1.CreateStaffResponse, error) {
	staff, err := s.uc.Create(ctx, biz.CreateInput{
		UserID:           req.GetUserId(),
		NIP:              req.GetNip(),
		Position:         req.GetPosition(),
		Department:       req.GetDepartment(),
		Phone:            req.GetPhone(),
		Address:          req.GetAddress(),
		EmploymentStatus: req.GetEmploymentStatus(),
		JoinedAt:         req.GetJoinedAt(),
	})
	if err != nil {
		return nil, err
	}
	return &platformv1.CreateStaffResponse{Staff: ToProtoStaff(staff)}, nil
}

// GetStaff returns staff by id.
func (s *Service) GetStaff(ctx context.Context, req *platformv1.GetStaffRequest) (*platformv1.GetStaffResponse, error) {
	staff, err := s.uc.Get(ctx, req.GetId())
	if err != nil {
		return nil, err
	}
	return &platformv1.GetStaffResponse{Staff: ToProtoStaff(staff)}, nil
}

// GetStaffByUser returns staff linked to a user.
func (s *Service) GetStaffByUser(ctx context.Context, req *platformv1.GetStaffByUserRequest) (*platformv1.GetStaffByUserResponse, error) {
	staff, err := s.uc.GetByUserID(ctx, req.GetUserId())
	if err != nil {
		return nil, err
	}
	return &platformv1.GetStaffByUserResponse{Staff: ToProtoStaff(staff)}, nil
}

// ListStaff returns filtered staff.
func (s *Service) ListStaff(ctx context.Context, req *platformv1.ListStaffRequest) (*platformv1.ListStaffResponse, error) {
	out, err := s.uc.List(ctx, biz.ListInput{
		Search:   req.GetSearch(),
		Page:     int(req.GetPage()),
		PageSize: int(req.GetPageSize()),
	})
	if err != nil {
		return nil, err
	}
	resp := &platformv1.ListStaffResponse{
		Items:    make([]*platformv1.Staff, 0, len(out.Items)),
		Page:     int32(out.Page),
		PageSize: int32(out.PageSize),
		Total:    out.Total,
	}
	for _, item := range out.Items {
		resp.Items = append(resp.Items, ToProtoStaff(item))
	}
	return resp, nil
}

// UpdateStaff replaces mutable staff fields.
func (s *Service) UpdateStaff(ctx context.Context, req *platformv1.UpdateStaffRequest) (*platformv1.UpdateStaffResponse, error) {
	staff, err := s.uc.Update(ctx, biz.UpdateInput{
		ID:               req.GetId(),
		NIP:              req.GetNip(),
		Position:         req.GetPosition(),
		Department:       req.GetDepartment(),
		Phone:            req.GetPhone(),
		Address:          req.GetAddress(),
		EmploymentStatus: req.GetEmploymentStatus(),
		JoinedAt:         req.GetJoinedAt(),
		IsActive:         req.GetIsActive(),
	})
	if err != nil {
		return nil, err
	}
	return &platformv1.UpdateStaffResponse{Staff: ToProtoStaff(staff)}, nil
}

// DeleteStaff removes a staff profile.
func (s *Service) DeleteStaff(ctx context.Context, req *platformv1.DeleteStaffRequest) (*platformv1.DeleteStaffResponse, error) {
	if err := s.uc.Delete(ctx, req.GetId()); err != nil {
		return nil, err
	}
	return &platformv1.DeleteStaffResponse{Id: req.GetId()}, nil
}

func (s *Service) httpCreate(ctx khttp.Context) error {
	var req platformv1.CreateStaffRequest
	if err := httpx.DecodeProto(ctx.Request(), &req); err != nil {
		return httpx.ToKratosError(s.log, err)
	}
	resp, err := s.CreateStaff(ctx.Request().Context(), &req)
	if err != nil {
		return httpx.ToKratosError(s.log, err)
	}
	return httpx.WriteProto(ctx, http.StatusCreated, resp)
}

func (s *Service) httpList(ctx khttp.Context) error {
	req := &platformv1.ListStaffRequest{
		Page:     httpx.QueryInt(ctx, "page"),
		PageSize: httpx.QueryInt(ctx, "page_size"),
		Search:   ctx.Query().Get("search"),
	}
	resp, err := s.ListStaff(ctx.Request().Context(), req)
	if err != nil {
		return httpx.ToKratosError(s.log, err)
	}
	return httpx.WriteProto(ctx, http.StatusOK, resp)
}

func (s *Service) httpGet(ctx khttp.Context) error {
	resp, err := s.GetStaff(ctx.Request().Context(), &platformv1.GetStaffRequest{Id: ctx.Vars().Get("id")})
	if err != nil {
		return httpx.ToKratosError(s.log, err)
	}
	return httpx.WriteProto(ctx, http.StatusOK, resp)
}

func (s *Service) httpGetByUser(ctx khttp.Context) error {
	resp, err := s.GetStaffByUser(ctx.Request().Context(), &platformv1.GetStaffByUserRequest{UserId: ctx.Vars().Get("user_id")})
	if err != nil {
		return httpx.ToKratosError(s.log, err)
	}
	return httpx.WriteProto(ctx, http.StatusOK, resp)
}

func (s *Service) httpUpdate(ctx khttp.Context) error {
	var req platformv1.UpdateStaffRequest
	if err := httpx.DecodeProto(ctx.Request(), &req); err != nil {
		return httpx.ToKratosError(s.log, err)
	}
	req.Id = ctx.Vars().Get("id")
	resp, err := s.UpdateStaff(ctx.Request().Context(), &req)
	if err != nil {
		return httpx.ToKratosError(s.log, err)
	}
	return httpx.WriteProto(ctx, http.StatusOK, resp)
}

func (s *Service) httpDelete(ctx khttp.Context) error {
	resp, err := s.DeleteStaff(ctx.Request().Context(), &platformv1.DeleteStaffRequest{Id: ctx.Vars().Get("id")})
	if err != nil {
		return httpx.ToKratosError(s.log, err)
	}
	return httpx.WriteProto(ctx, http.StatusOK, resp)
}

func ToProtoStaff(staff *biz.Staff) *platformv1.Staff {
	if staff == nil {
		return nil
	}
	return &platformv1.Staff{
		Id:               staff.ID,
		UserId:           staff.UserID,
		Nip:              staff.NIP,
		Position:         staff.Position,
		Department:       staff.Department,
		Phone:            staff.Phone,
		Address:          staff.Address,
		EmploymentStatus: staff.EmploymentStatus,
		JoinedAt:         staff.JoinedAt,
		IsActive:         staff.IsActive,
		CreatedAt:        protoconv.Timestamp(staff.CreatedAt),
		UpdatedAt:        protoconv.Timestamp(staff.UpdatedAt),
	}
}

// StaffServiceServer is the gRPC service interface matching platform.proto.
type StaffServiceServer interface {
	CreateStaff(context.Context, *platformv1.CreateStaffRequest) (*platformv1.CreateStaffResponse, error)
	GetStaff(context.Context, *platformv1.GetStaffRequest) (*platformv1.GetStaffResponse, error)
	GetStaffByUser(context.Context, *platformv1.GetStaffByUserRequest) (*platformv1.GetStaffByUserResponse, error)
	ListStaff(context.Context, *platformv1.ListStaffRequest) (*platformv1.ListStaffResponse, error)
	UpdateStaff(context.Context, *platformv1.UpdateStaffRequest) (*platformv1.UpdateStaffResponse, error)
	DeleteStaff(context.Context, *platformv1.DeleteStaffRequest) (*platformv1.DeleteStaffResponse, error)
}
