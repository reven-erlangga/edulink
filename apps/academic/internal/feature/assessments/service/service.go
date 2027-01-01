// Package service exposes the assessments feature over Kratos HTTP/JSON and
// gRPC transports using the generated academic protobuf contract.
package service

import (
	"context"
	"net/http"

	"github.com/go-kratos/kratos/v2/log"
	kgrpc "github.com/go-kratos/kratos/v2/transport/grpc"
	khttp "github.com/go-kratos/kratos/v2/transport/http"
	"google.golang.org/grpc"

	academicv1 "github.com/edulink/academic/gen/academic/v1"
	"github.com/edulink/academic/internal/feature/assessments/biz"
	"github.com/edulink/academic/internal/shared/grpcx"
	"github.com/edulink/academic/internal/shared/httpx"
)

// Service implements AssessmentsService over HTTP and gRPC.
type Service struct {
	uc  *biz.Usecase
	log *log.Helper
}

// New builds the assessments service.
func New(uc *biz.Usecase, logger log.Logger) *Service {
	if logger == nil {
		logger = log.DefaultLogger
	}
	return &Service{uc: uc, log: log.NewHelper(logger)}
}

// RegisterHTTP mounts assessment and report-card routes.
func (s *Service) RegisterHTTP(r *khttp.Router) {
	r.GET("/assessments", s.httpListAssessments)
	r.POST("/assessments", s.httpCreateAssessment)
	r.POST("/assessments/{assessment_id}/remedial", s.httpCreateRemedial)
	r.GET("/assessments/{assessment_id}/grades", s.httpListGrades)
	r.POST("/assessments/{assessment_id}/grades", s.httpRecordGrades)
	r.PUT("/assessments/{assessment_id}/grades/{student_id}", s.httpRecordGrade)
	r.GET("/report-cards", s.httpListReportCards)
	r.POST("/report-cards/generate", s.httpGenerateReportCard)
	r.POST("/report-cards/{report_card_id}/publish", s.httpPublishReportCard)
	r.POST("/report-cards/{report_card_id}/pdf", s.httpGenerateReportCardPDF)
	r.GET("/students/{student_id}/analytics", s.httpStudentAnalytics)
	r.GET("/schools/{school_id}/export", s.httpExportSchoolData)
}

// RegisterGRPC registers the AssessmentsService descriptor.
func (s *Service) RegisterGRPC(srv *kgrpc.Server) {
	const svc = "/edulink.academic.v1.AssessmentsService/"
	desc := &grpc.ServiceDesc{
		ServiceName: "edulink.academic.v1.AssessmentsService",
		HandlerType: (*AssessmentsServiceServer)(nil),
		Methods: []grpc.MethodDesc{
			grpcx.Method("ListAssessments", svc+"ListAssessments", s.ListAssessments),
			grpcx.Method("CreateAssessment", svc+"CreateAssessment", s.CreateAssessment),
			grpcx.Method("CreateRemedial", svc+"CreateRemedial", s.CreateRemedial),
			grpcx.Method("ListGrades", svc+"ListGrades", s.ListGrades),
			grpcx.Method("RecordGrades", svc+"RecordGrades", s.RecordGrades),
			grpcx.Method("RecordGrade", svc+"RecordGrade", s.RecordGrade),
			grpcx.Method("ListReportCards", svc+"ListReportCards", s.ListReportCards),
			grpcx.Method("GenerateReportCard", svc+"GenerateReportCard", s.GenerateReportCard),
			grpcx.Method("PublishReportCard", svc+"PublishReportCard", s.PublishReportCard),
			grpcx.Method("GenerateReportCardPdf", svc+"GenerateReportCardPdf", s.GenerateReportCardPDF),
			grpcx.Method("StudentAnalytics", svc+"StudentAnalytics", s.StudentAnalytics),
			grpcx.Method("ExportSchoolData", svc+"ExportSchoolData", s.ExportSchoolData),
		},
		Streams:  []grpc.StreamDesc{},
		Metadata: "academic/v1/academic.proto",
	}
	srv.RegisterService(desc, s)
}

// AssessmentsServiceServer mirrors the gRPC service interface for handler typing.
type AssessmentsServiceServer interface {
	ListAssessments(context.Context, *academicv1.ListAssessmentsRequest) (*academicv1.ListAssessmentsResponse, error)
	CreateAssessment(context.Context, *academicv1.CreateAssessmentRequest) (*academicv1.CreateAssessmentResponse, error)
	CreateRemedial(context.Context, *academicv1.CreateRemedialRequest) (*academicv1.CreateRemedialResponse, error)
	ListGrades(context.Context, *academicv1.ListGradesRequest) (*academicv1.ListGradesResponse, error)
	RecordGrades(context.Context, *academicv1.RecordGradesRequest) (*academicv1.RecordGradesResponse, error)
	RecordGrade(context.Context, *academicv1.RecordGradeRequest) (*academicv1.RecordGradeResponse, error)
	ListReportCards(context.Context, *academicv1.ListReportCardsRequest) (*academicv1.ListReportCardsResponse, error)
	GenerateReportCard(context.Context, *academicv1.GenerateReportCardRequest) (*academicv1.GenerateReportCardResponse, error)
	PublishReportCard(context.Context, *academicv1.PublishReportCardRequest) (*academicv1.PublishReportCardResponse, error)
	GenerateReportCardPDF(context.Context, *academicv1.GenerateReportCardPdfRequest) (*academicv1.GenerateReportCardPdfResponse, error)
	StudentAnalytics(context.Context, *academicv1.StudentAnalyticsRequest) (*academicv1.StudentAnalyticsResponse, error)
	ExportSchoolData(context.Context, *academicv1.ExportSchoolDataRequest) (*academicv1.ExportSchoolDataResponse, error)
}

func (s *Service) ListAssessments(ctx context.Context, req *academicv1.ListAssessmentsRequest) (*academicv1.ListAssessmentsResponse, error) {
	rows, err := s.uc.ListAssessments(ctx, biz.ListAssessmentsInput{
		ClassID:        req.GetClassId(),
		AcademicYearID: req.GetAcademicYearId(),
	})
	if err != nil {
		return nil, err
	}
	out := make([]*academicv1.Assessment, 0, len(rows))
	for _, row := range rows {
		out = append(out, toProtoAssessment(row))
	}
	return &academicv1.ListAssessmentsResponse{Items: out}, nil
}

func (s *Service) CreateAssessment(ctx context.Context, req *academicv1.CreateAssessmentRequest) (*academicv1.CreateAssessmentResponse, error) {
	row, err := s.uc.CreateAssessment(ctx, biz.CreateAssessmentInput{
		ClassID:        req.GetClassId(),
		SubjectID:      req.GetSubjectId(),
		Title:          req.GetTitle(),
		AssessmentType: req.GetAssessmentType(),
		AssessmentDate: req.GetAssessmentDate(),
		Category:       req.GetCategory(),
		MaxScore:       req.GetMaxScore(),
	})
	if err != nil {
		return nil, err
	}
	return &academicv1.CreateAssessmentResponse{Item: toProtoAssessment(row)}, nil
}

func (s *Service) CreateRemedial(ctx context.Context, req *academicv1.CreateRemedialRequest) (*academicv1.CreateRemedialResponse, error) {
	row, err := s.uc.CreateRemedial(ctx, biz.CreateRemedialInput{
		AssessmentID: req.GetAssessmentId(),
		Title:        req.Title,
	})
	if err != nil {
		return nil, err
	}
	return &academicv1.CreateRemedialResponse{Item: toProtoAssessment(row)}, nil
}

func (s *Service) ListGrades(ctx context.Context, req *academicv1.ListGradesRequest) (*academicv1.ListGradesResponse, error) {
	rows, err := s.uc.ListGrades(ctx, req.GetAssessmentId())
	if err != nil {
		return nil, err
	}
	out := make([]*academicv1.Grade, 0, len(rows))
	for _, row := range rows {
		out = append(out, toProtoGrade(row))
	}
	return &academicv1.ListGradesResponse{Items: out}, nil
}

func (s *Service) RecordGrades(ctx context.Context, req *academicv1.RecordGradesRequest) (*academicv1.RecordGradesResponse, error) {
	entries := make([]biz.GradeEntryInput, 0, len(req.GetEntries()))
	for _, entry := range req.GetEntries() {
		entries = append(entries, biz.GradeEntryInput{
			StudentID: entry.GetStudentId(),
			Score:     entry.GetScore(),
			Comment:   entry.GetComment(),
		})
	}
	saved, err := s.uc.RecordGrades(ctx, req.GetAssessmentId(), entries)
	if err != nil {
		return nil, err
	}
	return &academicv1.RecordGradesResponse{Saved: int32(saved)}, nil
}

func (s *Service) RecordGrade(ctx context.Context, req *academicv1.RecordGradeRequest) (*academicv1.RecordGradeResponse, error) {
	ok, err := s.uc.RecordGrade(ctx, biz.RecordGradeInput{
		AssessmentID: req.GetAssessmentId(),
		StudentID:    req.GetStudentId(),
		Score:        req.GetScore(),
		Comment:      req.GetComment(),
	})
	if err != nil {
		return nil, err
	}
	return &academicv1.RecordGradeResponse{Ok: ok}, nil
}

func (s *Service) ListReportCards(ctx context.Context, req *academicv1.ListReportCardsRequest) (*academicv1.ListReportCardsResponse, error) {
	rows, err := s.uc.ListReportCards(ctx, biz.ListReportCardsInput{
		StudentID:      req.GetStudentId(),
		AcademicYearID: req.GetAcademicYearId(),
	})
	if err != nil {
		return nil, err
	}
	out := make([]*academicv1.ReportCard, 0, len(rows))
	for _, row := range rows {
		out = append(out, toProtoReportCard(row))
	}
	return &academicv1.ListReportCardsResponse{Items: out}, nil
}

func (s *Service) GenerateReportCard(ctx context.Context, req *academicv1.GenerateReportCardRequest) (*academicv1.GenerateReportCardResponse, error) {
	row, err := s.uc.GenerateReportCard(ctx, biz.GenerateReportCardInput{
		SchoolID:       req.GetSchoolId(),
		StudentID:      req.GetStudentId(),
		AcademicYearID: req.GetAcademicYearId(),
		PassingGrade:   req.PassingGrade,
	})
	if err != nil {
		return nil, err
	}
	return &academicv1.GenerateReportCardResponse{Item: toProtoReportCard(row)}, nil
}

func (s *Service) PublishReportCard(ctx context.Context, req *academicv1.PublishReportCardRequest) (*academicv1.PublishReportCardResponse, error) {
	row, err := s.uc.PublishReportCard(ctx, req.GetReportCardId())
	if err != nil {
		return nil, err
	}
	return &academicv1.PublishReportCardResponse{Item: toProtoReportCard(row)}, nil
}

func (s *Service) GenerateReportCardPDF(ctx context.Context, req *academicv1.GenerateReportCardPdfRequest) (*academicv1.GenerateReportCardPdfResponse, error) {
	url, err := s.uc.GenerateReportCardPDF(ctx, req.GetReportCardId())
	if err != nil {
		return nil, err
	}
	return &academicv1.GenerateReportCardPdfResponse{Url: url}, nil
}

func (s *Service) StudentAnalytics(ctx context.Context, req *academicv1.StudentAnalyticsRequest) (*academicv1.StudentAnalyticsResponse, error) {
	raw, err := s.uc.StudentAnalytics(ctx, req.GetStudentId())
	if err != nil {
		return nil, err
	}
	return &academicv1.StudentAnalyticsResponse{Json: raw}, nil
}

func (s *Service) ExportSchoolData(ctx context.Context, req *academicv1.ExportSchoolDataRequest) (*academicv1.ExportSchoolDataResponse, error) {
	raw, err := s.uc.ExportSchoolData(ctx, req.GetSchoolId())
	if err != nil {
		return nil, err
	}
	return &academicv1.ExportSchoolDataResponse{Json: raw}, nil
}

func toProtoAssessment(a *biz.Assessment) *academicv1.Assessment {
	if a == nil {
		return nil
	}
	return &academicv1.Assessment{
		Id:                 a.ID,
		ClassId:            a.ClassID,
		SubjectId:          a.SubjectID,
		Title:              a.Title,
		AssessmentType:     a.AssessmentType,
		Category:           a.Category,
		MaxScore:           a.MaxScore,
		AcademicYearId:     a.AcademicYearID,
		AssessmentDate:     a.AssessmentDate,
		ParentAssessmentId: a.ParentAssessmentID,
	}
}

func toProtoGrade(g *biz.Grade) *academicv1.Grade {
	if g == nil {
		return nil
	}
	return &academicv1.Grade{
		Id:           g.ID,
		AssessmentId: g.AssessmentID,
		StudentId:    g.StudentID,
		Score:        g.Score,
		Comment:      g.Comment,
	}
}

func toProtoReportCard(rc *biz.ReportCard) *academicv1.ReportCard {
	if rc == nil {
		return nil
	}
	return &academicv1.ReportCard{
		Id:             rc.ID,
		StudentId:      rc.StudentID,
		AcademicYearId: rc.AcademicYearID,
		Status:         rc.Status,
		FinalAverage:   rc.FinalAverage,
		PayloadJson:    rc.PayloadJSON,
		PublishedAt:    rc.PublishedAt,
	}
}

func (s *Service) httpListAssessments(ctx khttp.Context) error {
	req := &academicv1.ListAssessmentsRequest{
		ClassId:        ctx.Query().Get("class_id"),
		AcademicYearId: ctx.Query().Get("academic_year_id"),
	}
	resp, err := s.ListAssessments(ctx.Request().Context(), req)
	if err != nil {
		return httpx.ToKratosError(s.log, err)
	}
	return httpx.WriteProto(ctx, http.StatusOK, resp)
}

func (s *Service) httpCreateAssessment(ctx khttp.Context) error {
	var req academicv1.CreateAssessmentRequest
	if err := httpx.DecodeProto(ctx.Request(), &req); err != nil {
		return httpx.ToKratosError(s.log, err)
	}
	resp, err := s.CreateAssessment(ctx.Request().Context(), &req)
	if err != nil {
		return httpx.ToKratosError(s.log, err)
	}
	return httpx.WriteProto(ctx, http.StatusCreated, resp)
}

func (s *Service) httpCreateRemedial(ctx khttp.Context) error {
	var req academicv1.CreateRemedialRequest
	if err := httpx.DecodeProto(ctx.Request(), &req); err != nil {
		return httpx.ToKratosError(s.log, err)
	}
	req.AssessmentId = ctx.Vars().Get("assessment_id")
	resp, err := s.CreateRemedial(ctx.Request().Context(), &req)
	if err != nil {
		return httpx.ToKratosError(s.log, err)
	}
	return httpx.WriteProto(ctx, http.StatusCreated, resp)
}

func (s *Service) httpListGrades(ctx khttp.Context) error {
	resp, err := s.ListGrades(ctx.Request().Context(), &academicv1.ListGradesRequest{AssessmentId: ctx.Vars().Get("assessment_id")})
	if err != nil {
		return httpx.ToKratosError(s.log, err)
	}
	return httpx.WriteProto(ctx, http.StatusOK, resp)
}

func (s *Service) httpRecordGrades(ctx khttp.Context) error {
	var req academicv1.RecordGradesRequest
	if err := httpx.DecodeProto(ctx.Request(), &req); err != nil {
		return httpx.ToKratosError(s.log, err)
	}
	req.AssessmentId = ctx.Vars().Get("assessment_id")
	resp, err := s.RecordGrades(ctx.Request().Context(), &req)
	if err != nil {
		return httpx.ToKratosError(s.log, err)
	}
	return httpx.WriteProto(ctx, http.StatusOK, resp)
}

func (s *Service) httpRecordGrade(ctx khttp.Context) error {
	var req academicv1.RecordGradeRequest
	if err := httpx.DecodeProto(ctx.Request(), &req); err != nil {
		return httpx.ToKratosError(s.log, err)
	}
	req.AssessmentId = ctx.Vars().Get("assessment_id")
	req.StudentId = ctx.Vars().Get("student_id")
	resp, err := s.RecordGrade(ctx.Request().Context(), &req)
	if err != nil {
		return httpx.ToKratosError(s.log, err)
	}
	return httpx.WriteProto(ctx, http.StatusOK, resp)
}

func (s *Service) httpListReportCards(ctx khttp.Context) error {
	req := &academicv1.ListReportCardsRequest{
		StudentId:      ctx.Query().Get("student_id"),
		AcademicYearId: ctx.Query().Get("academic_year_id"),
	}
	resp, err := s.ListReportCards(ctx.Request().Context(), req)
	if err != nil {
		return httpx.ToKratosError(s.log, err)
	}
	return httpx.WriteProto(ctx, http.StatusOK, resp)
}

func (s *Service) httpGenerateReportCard(ctx khttp.Context) error {
	var req academicv1.GenerateReportCardRequest
	if err := httpx.DecodeProto(ctx.Request(), &req); err != nil {
		return httpx.ToKratosError(s.log, err)
	}
	resp, err := s.GenerateReportCard(ctx.Request().Context(), &req)
	if err != nil {
		return httpx.ToKratosError(s.log, err)
	}
	return httpx.WriteProto(ctx, http.StatusCreated, resp)
}

func (s *Service) httpPublishReportCard(ctx khttp.Context) error {
	resp, err := s.PublishReportCard(ctx.Request().Context(), &academicv1.PublishReportCardRequest{ReportCardId: ctx.Vars().Get("report_card_id")})
	if err != nil {
		return httpx.ToKratosError(s.log, err)
	}
	return httpx.WriteProto(ctx, http.StatusOK, resp)
}

func (s *Service) httpGenerateReportCardPDF(ctx khttp.Context) error {
	resp, err := s.GenerateReportCardPDF(ctx.Request().Context(), &academicv1.GenerateReportCardPdfRequest{ReportCardId: ctx.Vars().Get("report_card_id")})
	if err != nil {
		return httpx.ToKratosError(s.log, err)
	}
	return httpx.WriteProto(ctx, http.StatusOK, resp)
}

func (s *Service) httpStudentAnalytics(ctx khttp.Context) error {
	resp, err := s.StudentAnalytics(ctx.Request().Context(), &academicv1.StudentAnalyticsRequest{StudentId: ctx.Vars().Get("student_id")})
	if err != nil {
		return httpx.ToKratosError(s.log, err)
	}
	return httpx.WriteProto(ctx, http.StatusOK, resp)
}

func (s *Service) httpExportSchoolData(ctx khttp.Context) error {
	resp, err := s.ExportSchoolData(ctx.Request().Context(), &academicv1.ExportSchoolDataRequest{SchoolId: ctx.Vars().Get("school_id")})
	if err != nil {
		return httpx.ToKratosError(s.log, err)
	}
	return httpx.WriteProto(ctx, http.StatusOK, resp)
}
