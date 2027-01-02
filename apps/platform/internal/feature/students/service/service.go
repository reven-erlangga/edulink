// Package service exposes the students feature over HTTP/JSON and gRPC.
package service

import (
	"context"
	"net/http"

	"github.com/go-kratos/kratos/v2/log"
	kgrpc "github.com/go-kratos/kratos/v2/transport/grpc"
	khttp "github.com/go-kratos/kratos/v2/transport/http"
	"google.golang.org/grpc"

	platformv1 "github.com/edulink/platform/gen/platform/v1"
	"github.com/edulink/platform/internal/feature/students/biz"
	"github.com/edulink/platform/internal/shared/grpcx"
	"github.com/edulink/platform/internal/shared/httpx"
	"github.com/edulink/platform/internal/shared/protoconv"
)

// Service implements StudentService over HTTP and gRPC.
type Service struct {
	uc  *biz.Usecase
	log *log.Helper
}

// New builds the students service.
func New(uc *biz.Usecase, logger log.Logger) *Service {
	if logger == nil {
		logger = log.DefaultLogger
	}
	return &Service{uc: uc, log: log.NewHelper(logger)}
}

// RegisterHTTP mounts student routes on the versioned API router.
func (s *Service) RegisterHTTP(r *khttp.Router) {
	r.POST("/students", s.httpCreate)
	r.GET("/students", s.httpList)
	r.GET("/students/by-user/{user_id}", s.httpGetByUser)
	r.GET("/students/{id}", s.httpGet)
	r.PUT("/students/{id}", s.httpUpdate)
	r.DELETE("/students/{id}", s.httpDelete)
}

// RegisterGRPC registers the StudentService descriptor on a Kratos gRPC server.
func (s *Service) RegisterGRPC(srv *kgrpc.Server) {
	desc := &grpc.ServiceDesc{
		ServiceName: "edulink.platform.v1.StudentService",
		HandlerType: (*StudentServiceServer)(nil),
		Methods: []grpc.MethodDesc{
			grpcx.Method("CreateStudent", "/edulink.platform.v1.StudentService/CreateStudent",
				func(ctx context.Context, req *platformv1.CreateStudentRequest) (*platformv1.CreateStudentResponse, error) {
					return s.CreateStudent(ctx, req)
				}),
			grpcx.Method("GetStudent", "/edulink.platform.v1.StudentService/GetStudent",
				func(ctx context.Context, req *platformv1.GetStudentRequest) (*platformv1.GetStudentResponse, error) {
					return s.GetStudent(ctx, req)
				}),
			grpcx.Method("GetStudentByUser", "/edulink.platform.v1.StudentService/GetStudentByUser",
				func(ctx context.Context, req *platformv1.GetStudentByUserRequest) (*platformv1.GetStudentByUserResponse, error) {
					return s.GetStudentByUser(ctx, req)
				}),
			grpcx.Method("ListStudents", "/edulink.platform.v1.StudentService/ListStudents",
				func(ctx context.Context, req *platformv1.ListStudentsRequest) (*platformv1.ListStudentsResponse, error) {
					return s.ListStudents(ctx, req)
				}),
			grpcx.Method("UpdateStudent", "/edulink.platform.v1.StudentService/UpdateStudent",
				func(ctx context.Context, req *platformv1.UpdateStudentRequest) (*platformv1.UpdateStudentResponse, error) {
					return s.UpdateStudent(ctx, req)
				}),
			grpcx.Method("DeleteStudent", "/edulink.platform.v1.StudentService/DeleteStudent",
				func(ctx context.Context, req *platformv1.DeleteStudentRequest) (*platformv1.DeleteStudentResponse, error) {
					return s.DeleteStudent(ctx, req)
				}),
		},
		Streams:  []grpc.StreamDesc{},
		Metadata: "platform/v1/platform.proto",
	}
	srv.RegisterService(desc, s)
}

// CreateStudent creates a student profile.
func (s *Service) CreateStudent(ctx context.Context, req *platformv1.CreateStudentRequest) (*platformv1.CreateStudentResponse, error) {
	student, err := s.uc.Create(ctx, biz.CreateInput{
		UserID:        req.GetUserId(),
		NIS:           req.GetNis(),
		NISN:          req.GetNisn(),
		Gender:        req.GetGender(),
		BirthDate:     req.GetBirthDate(),
		BirthPlace:    req.GetBirthPlace(),
		Address:       req.GetAddress(),
		Religion:      req.GetReligion(),
		EntryYear:     req.GetEntryYear(),
		PreferredName: req.GetPreferredName(),
	})
	if err != nil {
		return nil, err
	}
	return &platformv1.CreateStudentResponse{Student: ToProtoStudent(student)}, nil
}

// GetStudent returns a student by id.
func (s *Service) GetStudent(ctx context.Context, req *platformv1.GetStudentRequest) (*platformv1.GetStudentResponse, error) {
	student, err := s.uc.Get(ctx, req.GetId())
	if err != nil {
		return nil, err
	}
	return &platformv1.GetStudentResponse{Student: ToProtoStudent(student)}, nil
}

// GetStudentByUser returns the student linked to a user.
func (s *Service) GetStudentByUser(ctx context.Context, req *platformv1.GetStudentByUserRequest) (*platformv1.GetStudentByUserResponse, error) {
	student, err := s.uc.GetByUserID(ctx, req.GetUserId())
	if err != nil {
		return nil, err
	}
	return &platformv1.GetStudentByUserResponse{Student: ToProtoStudent(student)}, nil
}

// ListStudents returns filtered students.
func (s *Service) ListStudents(ctx context.Context, req *platformv1.ListStudentsRequest) (*platformv1.ListStudentsResponse, error) {
	out, err := s.uc.List(ctx, biz.ListInput{
		Search:   req.GetSearch(),
		Page:     int(req.GetPage()),
		PageSize: int(req.GetPageSize()),
	})
	if err != nil {
		return nil, err
	}
	resp := &platformv1.ListStudentsResponse{
		Items:    make([]*platformv1.Student, 0, len(out.Items)),
		Page:     int32(out.Page),
		PageSize: int32(out.PageSize),
		Total:    out.Total,
	}
	for _, item := range out.Items {
		resp.Items = append(resp.Items, ToProtoStudent(item))
	}
	return resp, nil
}

// UpdateStudent replaces mutable student fields.
func (s *Service) UpdateStudent(ctx context.Context, req *platformv1.UpdateStudentRequest) (*platformv1.UpdateStudentResponse, error) {
	student, err := s.uc.Update(ctx, biz.UpdateInput{
		ID:            req.GetId(),
		NIS:           req.GetNis(),
		NISN:          req.GetNisn(),
		Gender:        req.GetGender(),
		BirthDate:     req.GetBirthDate(),
		BirthPlace:    req.GetBirthPlace(),
		Address:       req.GetAddress(),
		Religion:      req.GetReligion(),
		EntryYear:     req.GetEntryYear(),
		PreferredName: req.GetPreferredName(),
		IsActive:      req.GetIsActive(),
	})
	if err != nil {
		return nil, err
	}
	return &platformv1.UpdateStudentResponse{Student: ToProtoStudent(student)}, nil
}

// DeleteStudent removes a student profile.
func (s *Service) DeleteStudent(ctx context.Context, req *platformv1.DeleteStudentRequest) (*platformv1.DeleteStudentResponse, error) {
	if err := s.uc.Delete(ctx, req.GetId()); err != nil {
		return nil, err
	}
	return &platformv1.DeleteStudentResponse{Id: req.GetId()}, nil
}

func (s *Service) httpCreate(ctx khttp.Context) error {
	var req platformv1.CreateStudentRequest
	if err := httpx.DecodeProto(ctx.Request(), &req); err != nil {
		return httpx.ToKratosError(s.log, err)
	}
	resp, err := s.CreateStudent(ctx.Request().Context(), &req)
	if err != nil {
		return httpx.ToKratosError(s.log, err)
	}
	return httpx.WriteProto(ctx, http.StatusCreated, resp)
}

func (s *Service) httpList(ctx khttp.Context) error {
	req := &platformv1.ListStudentsRequest{
		Page:     httpx.QueryInt(ctx, "page"),
		PageSize: httpx.QueryInt(ctx, "page_size"),
		Search:   ctx.Query().Get("search"),
	}
	resp, err := s.ListStudents(ctx.Request().Context(), req)
	if err != nil {
		return httpx.ToKratosError(s.log, err)
	}
	return httpx.WriteProto(ctx, http.StatusOK, resp)
}

func (s *Service) httpGet(ctx khttp.Context) error {
	resp, err := s.GetStudent(ctx.Request().Context(), &platformv1.GetStudentRequest{Id: ctx.Vars().Get("id")})
	if err != nil {
		return httpx.ToKratosError(s.log, err)
	}
	return httpx.WriteProto(ctx, http.StatusOK, resp)
}

func (s *Service) httpGetByUser(ctx khttp.Context) error {
	resp, err := s.GetStudentByUser(ctx.Request().Context(), &platformv1.GetStudentByUserRequest{UserId: ctx.Vars().Get("user_id")})
	if err != nil {
		return httpx.ToKratosError(s.log, err)
	}
	return httpx.WriteProto(ctx, http.StatusOK, resp)
}

func (s *Service) httpUpdate(ctx khttp.Context) error {
	var req platformv1.UpdateStudentRequest
	if err := httpx.DecodeProto(ctx.Request(), &req); err != nil {
		return httpx.ToKratosError(s.log, err)
	}
	req.Id = ctx.Vars().Get("id")
	resp, err := s.UpdateStudent(ctx.Request().Context(), &req)
	if err != nil {
		return httpx.ToKratosError(s.log, err)
	}
	return httpx.WriteProto(ctx, http.StatusOK, resp)
}

func (s *Service) httpDelete(ctx khttp.Context) error {
	resp, err := s.DeleteStudent(ctx.Request().Context(), &platformv1.DeleteStudentRequest{Id: ctx.Vars().Get("id")})
	if err != nil {
		return httpx.ToKratosError(s.log, err)
	}
	return httpx.WriteProto(ctx, http.StatusOK, resp)
}

func ToProtoStudent(student *biz.Student) *platformv1.Student {
	if student == nil {
		return nil
	}
	return &platformv1.Student{
		Id:            student.ID,
		UserId:        student.UserID,
		Nis:           student.NIS,
		Nisn:          student.NISN,
		Gender:        student.Gender,
		BirthDate:     student.BirthDate,
		BirthPlace:    student.BirthPlace,
		Address:       student.Address,
		Religion:      student.Religion,
		EntryYear:     student.EntryYear,
		PreferredName: student.PreferredName,
		IsActive:      student.IsActive,
		CreatedAt:     protoconv.Timestamp(student.CreatedAt),
		UpdatedAt:     protoconv.Timestamp(student.UpdatedAt),
	}
}

// StudentServiceServer is the gRPC service interface matching platform.proto.
type StudentServiceServer interface {
	CreateStudent(context.Context, *platformv1.CreateStudentRequest) (*platformv1.CreateStudentResponse, error)
	GetStudent(context.Context, *platformv1.GetStudentRequest) (*platformv1.GetStudentResponse, error)
	GetStudentByUser(context.Context, *platformv1.GetStudentByUserRequest) (*platformv1.GetStudentByUserResponse, error)
	ListStudents(context.Context, *platformv1.ListStudentsRequest) (*platformv1.ListStudentsResponse, error)
	UpdateStudent(context.Context, *platformv1.UpdateStudentRequest) (*platformv1.UpdateStudentResponse, error)
	DeleteStudent(context.Context, *platformv1.DeleteStudentRequest) (*platformv1.DeleteStudentResponse, error)
}
