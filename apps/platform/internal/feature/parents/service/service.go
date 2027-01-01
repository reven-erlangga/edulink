// Package service exposes the parents feature over HTTP/JSON and gRPC.
package service

import (
	"context"
	"net/http"

	"github.com/go-kratos/kratos/v2/log"
	kgrpc "github.com/go-kratos/kratos/v2/transport/grpc"
	khttp "github.com/go-kratos/kratos/v2/transport/http"
	"google.golang.org/grpc"

	platformv1 "github.com/edulink/platform/gen/platform/v1"
	"github.com/edulink/platform/internal/feature/parents/biz"
	"github.com/edulink/platform/internal/shared/grpcx"
	"github.com/edulink/platform/internal/shared/httpx"
	"github.com/edulink/platform/internal/shared/protoconv"
)

// Service implements ParentService over HTTP and gRPC.
type Service struct {
	uc  *biz.Usecase
	log *log.Helper
}

// New builds the parents service.
func New(uc *biz.Usecase, logger log.Logger) *Service {
	if logger == nil {
		logger = log.DefaultLogger
	}
	return &Service{uc: uc, log: log.NewHelper(logger)}
}

// RegisterHTTP mounts parent routes on the versioned API router.
func (s *Service) RegisterHTTP(r *khttp.Router) {
	r.POST("/parents", s.httpCreate)
	r.GET("/parents", s.httpList)
	r.GET("/parents/by-user/{user_id}", s.httpGetByUser)
	r.GET("/parents/{id}", s.httpGet)
	r.PUT("/parents/{id}", s.httpUpdate)
	r.DELETE("/parents/{id}", s.httpDelete)
}

// RegisterGRPC registers the ParentService descriptor on a Kratos gRPC server.
func (s *Service) RegisterGRPC(srv *kgrpc.Server) {
	desc := &grpc.ServiceDesc{
		ServiceName: "edulink.platform.v1.ParentService",
		HandlerType: (*ParentServiceServer)(nil),
		Methods: []grpc.MethodDesc{
			grpcx.Method("CreateParent", "/edulink.platform.v1.ParentService/CreateParent",
				func(ctx context.Context, req *platformv1.CreateParentRequest) (*platformv1.CreateParentResponse, error) {
					return s.CreateParent(ctx, req)
				}),
			grpcx.Method("GetParent", "/edulink.platform.v1.ParentService/GetParent",
				func(ctx context.Context, req *platformv1.GetParentRequest) (*platformv1.GetParentResponse, error) {
					return s.GetParent(ctx, req)
				}),
			grpcx.Method("GetParentByUser", "/edulink.platform.v1.ParentService/GetParentByUser",
				func(ctx context.Context, req *platformv1.GetParentByUserRequest) (*platformv1.GetParentByUserResponse, error) {
					return s.GetParentByUser(ctx, req)
				}),
			grpcx.Method("ListParents", "/edulink.platform.v1.ParentService/ListParents",
				func(ctx context.Context, req *platformv1.ListParentsRequest) (*platformv1.ListParentsResponse, error) {
					return s.ListParents(ctx, req)
				}),
			grpcx.Method("UpdateParent", "/edulink.platform.v1.ParentService/UpdateParent",
				func(ctx context.Context, req *platformv1.UpdateParentRequest) (*platformv1.UpdateParentResponse, error) {
					return s.UpdateParent(ctx, req)
				}),
			grpcx.Method("DeleteParent", "/edulink.platform.v1.ParentService/DeleteParent",
				func(ctx context.Context, req *platformv1.DeleteParentRequest) (*platformv1.DeleteParentResponse, error) {
					return s.DeleteParent(ctx, req)
				}),
		},
		Streams:  []grpc.StreamDesc{},
		Metadata: "platform/v1/platform.proto",
	}
	srv.RegisterService(desc, s)
}

// CreateParent creates a parent profile.
func (s *Service) CreateParent(ctx context.Context, req *platformv1.CreateParentRequest) (*platformv1.CreateParentResponse, error) {
	parent, err := s.uc.Create(ctx, biz.CreateInput{
		UserID:       req.GetUserId(),
		Relationship: req.GetRelationship(),
		Occupation:   req.GetOccupation(),
		Phone:        req.GetPhone(),
		Address:      req.GetAddress(),
	})
	if err != nil {
		return nil, err
	}
	return &platformv1.CreateParentResponse{Parent: ToProtoParent(parent)}, nil
}

// GetParent returns a parent by id.
func (s *Service) GetParent(ctx context.Context, req *platformv1.GetParentRequest) (*platformv1.GetParentResponse, error) {
	parent, err := s.uc.Get(ctx, req.GetId())
	if err != nil {
		return nil, err
	}
	return &platformv1.GetParentResponse{Parent: ToProtoParent(parent)}, nil
}

// GetParentByUser returns the parent linked to a user.
func (s *Service) GetParentByUser(ctx context.Context, req *platformv1.GetParentByUserRequest) (*platformv1.GetParentByUserResponse, error) {
	parent, err := s.uc.GetByUserID(ctx, req.GetUserId())
	if err != nil {
		return nil, err
	}
	return &platformv1.GetParentByUserResponse{Parent: ToProtoParent(parent)}, nil
}

// ListParents returns filtered parents.
func (s *Service) ListParents(ctx context.Context, req *platformv1.ListParentsRequest) (*platformv1.ListParentsResponse, error) {
	out, err := s.uc.List(ctx, biz.ListInput{
		Search:   req.GetSearch(),
		Page:     int(req.GetPage()),
		PageSize: int(req.GetPageSize()),
	})
	if err != nil {
		return nil, err
	}
	resp := &platformv1.ListParentsResponse{
		Items:    make([]*platformv1.Parent, 0, len(out.Items)),
		Page:     int32(out.Page),
		PageSize: int32(out.PageSize),
		Total:    out.Total,
	}
	for _, item := range out.Items {
		resp.Items = append(resp.Items, ToProtoParent(item))
	}
	return resp, nil
}

// UpdateParent replaces mutable parent fields.
func (s *Service) UpdateParent(ctx context.Context, req *platformv1.UpdateParentRequest) (*platformv1.UpdateParentResponse, error) {
	parent, err := s.uc.Update(ctx, biz.UpdateInput{
		ID:           req.GetId(),
		Relationship: req.GetRelationship(),
		Occupation:   req.GetOccupation(),
		Phone:        req.GetPhone(),
		Address:      req.GetAddress(),
		IsActive:     req.GetIsActive(),
	})
	if err != nil {
		return nil, err
	}
	return &platformv1.UpdateParentResponse{Parent: ToProtoParent(parent)}, nil
}

// DeleteParent removes a parent profile.
func (s *Service) DeleteParent(ctx context.Context, req *platformv1.DeleteParentRequest) (*platformv1.DeleteParentResponse, error) {
	if err := s.uc.Delete(ctx, req.GetId()); err != nil {
		return nil, err
	}
	return &platformv1.DeleteParentResponse{Id: req.GetId()}, nil
}

func (s *Service) httpCreate(ctx khttp.Context) error {
	var req platformv1.CreateParentRequest
	if err := httpx.DecodeProto(ctx.Request(), &req); err != nil {
		return httpx.ToKratosError(s.log, err)
	}
	resp, err := s.CreateParent(ctx.Request().Context(), &req)
	if err != nil {
		return httpx.ToKratosError(s.log, err)
	}
	return httpx.WriteProto(ctx, http.StatusCreated, resp)
}

func (s *Service) httpList(ctx khttp.Context) error {
	req := &platformv1.ListParentsRequest{
		Page:     httpx.QueryInt(ctx, "page"),
		PageSize: httpx.QueryInt(ctx, "page_size"),
		Search:   ctx.Query().Get("search"),
	}
	resp, err := s.ListParents(ctx.Request().Context(), req)
	if err != nil {
		return httpx.ToKratosError(s.log, err)
	}
	return httpx.WriteProto(ctx, http.StatusOK, resp)
}

func (s *Service) httpGet(ctx khttp.Context) error {
	resp, err := s.GetParent(ctx.Request().Context(), &platformv1.GetParentRequest{Id: ctx.Vars().Get("id")})
	if err != nil {
		return httpx.ToKratosError(s.log, err)
	}
	return httpx.WriteProto(ctx, http.StatusOK, resp)
}

func (s *Service) httpGetByUser(ctx khttp.Context) error {
	resp, err := s.GetParentByUser(ctx.Request().Context(), &platformv1.GetParentByUserRequest{UserId: ctx.Vars().Get("user_id")})
	if err != nil {
		return httpx.ToKratosError(s.log, err)
	}
	return httpx.WriteProto(ctx, http.StatusOK, resp)
}

func (s *Service) httpUpdate(ctx khttp.Context) error {
	var req platformv1.UpdateParentRequest
	if err := httpx.DecodeProto(ctx.Request(), &req); err != nil {
		return httpx.ToKratosError(s.log, err)
	}
	req.Id = ctx.Vars().Get("id")
	resp, err := s.UpdateParent(ctx.Request().Context(), &req)
	if err != nil {
		return httpx.ToKratosError(s.log, err)
	}
	return httpx.WriteProto(ctx, http.StatusOK, resp)
}

func (s *Service) httpDelete(ctx khttp.Context) error {
	resp, err := s.DeleteParent(ctx.Request().Context(), &platformv1.DeleteParentRequest{Id: ctx.Vars().Get("id")})
	if err != nil {
		return httpx.ToKratosError(s.log, err)
	}
	return httpx.WriteProto(ctx, http.StatusOK, resp)
}

// ToProtoParent maps a domain parent to its protobuf representation.
func ToProtoParent(parent *biz.Parent) *platformv1.Parent {
	if parent == nil {
		return nil
	}
	return &platformv1.Parent{
		Id:           parent.ID,
		UserId:       parent.UserID,
		Relationship: parent.Relationship,
		Occupation:   parent.Occupation,
		Phone:        parent.Phone,
		Address:      parent.Address,
		IsActive:     parent.IsActive,
		CreatedAt:    protoconv.Timestamp(parent.CreatedAt),
		UpdatedAt:    protoconv.Timestamp(parent.UpdatedAt),
	}
}

// ParentServiceServer is the gRPC service interface matching platform.proto.
type ParentServiceServer interface {
	CreateParent(context.Context, *platformv1.CreateParentRequest) (*platformv1.CreateParentResponse, error)
	GetParent(context.Context, *platformv1.GetParentRequest) (*platformv1.GetParentResponse, error)
	GetParentByUser(context.Context, *platformv1.GetParentByUserRequest) (*platformv1.GetParentByUserResponse, error)
	ListParents(context.Context, *platformv1.ListParentsRequest) (*platformv1.ListParentsResponse, error)
	UpdateParent(context.Context, *platformv1.UpdateParentRequest) (*platformv1.UpdateParentResponse, error)
	DeleteParent(context.Context, *platformv1.DeleteParentRequest) (*platformv1.DeleteParentResponse, error)
}
