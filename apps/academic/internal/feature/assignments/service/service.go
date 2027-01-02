// Package service exposes assignments, submissions, materials, and learning
// video metadata over Kratos HTTP/JSON and gRPC.
package service

import (
	"context"
	"net/http"
	"time"

	"github.com/go-kratos/kratos/v2/log"
	kgrpc "github.com/go-kratos/kratos/v2/transport/grpc"
	khttp "github.com/go-kratos/kratos/v2/transport/http"
	"google.golang.org/grpc"

	academicv1 "github.com/edulink/academic/gen/academic/v1"
	"github.com/edulink/academic/internal/feature/assignments/biz"
	"github.com/edulink/academic/internal/shared/grpcx"
	"github.com/edulink/academic/internal/shared/httpx"
)

// Service implements AssignmentsService over HTTP and gRPC.
type Service struct {
	uc  *biz.Usecase
	log *log.Helper
}

// New builds the assignments service.
func New(uc *biz.Usecase, logger log.Logger) *Service {
	if logger == nil {
		logger = log.DefaultLogger
	}
	return &Service{uc: uc, log: log.NewHelper(logger)}
}

// RegisterHTTP mounts assignment, submission, material, and video routes.
func (s *Service) RegisterHTTP(r *khttp.Router) {
	r.GET("/assignments", s.httpListAssignments)
	r.POST("/assignments", s.httpCreateAssignment)
	r.GET("/students/{student_id}/assignments", s.httpListStudentAssignments)
	r.GET("/assignments/{assignment_id}/submissions", s.httpListAssignmentSubmissions)
	r.GET("/my-submissions", s.httpListMySubmissions)
	r.POST("/assignments/{assignment_id}/submit", s.httpSubmitAssignment)
	r.PUT("/submissions/{submission_id}/grade", s.httpGradeSubmission)
	r.GET("/materials", s.httpListMaterials)
	r.POST("/materials", s.httpCreateMaterial)
	r.DELETE("/materials/{material_id}", s.httpDeleteMaterial)
	r.GET("/learning-videos", s.httpListLearningVideos)
	r.GET("/learning-videos/{id}", s.httpGetLearningVideo)
	r.PUT("/learning-videos/{id}", s.httpUpdateLearningVideo)
	r.DELETE("/learning-videos/{id}", s.httpDeleteLearningVideo)
}

// RegisterGRPC registers the AssignmentsService descriptor.
func (s *Service) RegisterGRPC(srv *kgrpc.Server) {
	const svc = "/edulink.academic.v1.AssignmentsService/"
	desc := &grpc.ServiceDesc{
		ServiceName: "edulink.academic.v1.AssignmentsService",
		HandlerType: (*AssignmentsServiceServer)(nil),
		Methods: []grpc.MethodDesc{
			grpcx.Method("ListAssignments", svc+"ListAssignments", s.ListAssignments),
			grpcx.Method("CreateAssignment", svc+"CreateAssignment", s.CreateAssignment),
			grpcx.Method("ListStudentAssignments", svc+"ListStudentAssignments", s.ListStudentAssignments),
			grpcx.Method("ListAssignmentSubmissions", svc+"ListAssignmentSubmissions", s.ListAssignmentSubmissions),
			grpcx.Method("ListMySubmissions", svc+"ListMySubmissions", s.ListMySubmissions),
			grpcx.Method("SubmitAssignment", svc+"SubmitAssignment", s.SubmitAssignment),
			grpcx.Method("GradeSubmission", svc+"GradeSubmission", s.GradeSubmission),
			grpcx.Method("ListMaterials", svc+"ListMaterials", s.ListMaterials),
			grpcx.Method("CreateMaterial", svc+"CreateMaterial", s.CreateMaterial),
			grpcx.Method("DeleteMaterial", svc+"DeleteMaterial", s.DeleteMaterial),
			grpcx.Method("ListLearningVideos", svc+"ListLearningVideos", s.ListLearningVideos),
			grpcx.Method("GetLearningVideo", svc+"GetLearningVideo", s.GetLearningVideo),
			grpcx.Method("UpdateLearningVideo", svc+"UpdateLearningVideo", s.UpdateLearningVideo),
			grpcx.Method("DeleteLearningVideo", svc+"DeleteLearningVideo", s.DeleteLearningVideo),
		},
		Streams:  []grpc.StreamDesc{},
		Metadata: "academic/v1/academic.proto",
	}
	srv.RegisterService(desc, s)
}

// AssignmentsServiceServer mirrors the gRPC service interface for handler typing.
type AssignmentsServiceServer interface {
	ListAssignments(context.Context, *academicv1.ListAssignmentsRequest) (*academicv1.ListAssignmentsResponse, error)
	CreateAssignment(context.Context, *academicv1.CreateAssignmentRequest) (*academicv1.CreateAssignmentResponse, error)
	ListStudentAssignments(context.Context, *academicv1.ListStudentAssignmentsRequest) (*academicv1.ListStudentAssignmentsResponse, error)
	ListAssignmentSubmissions(context.Context, *academicv1.ListAssignmentSubmissionsRequest) (*academicv1.ListAssignmentSubmissionsResponse, error)
	ListMySubmissions(context.Context, *academicv1.ListMySubmissionsRequest) (*academicv1.ListMySubmissionsResponse, error)
	SubmitAssignment(context.Context, *academicv1.SubmitAssignmentRequest) (*academicv1.SubmitAssignmentResponse, error)
	GradeSubmission(context.Context, *academicv1.GradeSubmissionRequest) (*academicv1.GradeSubmissionResponse, error)
	ListMaterials(context.Context, *academicv1.ListMaterialsRequest) (*academicv1.ListMaterialsResponse, error)
	CreateMaterial(context.Context, *academicv1.CreateMaterialRequest) (*academicv1.CreateMaterialResponse, error)
	DeleteMaterial(context.Context, *academicv1.DeleteMaterialRequest) (*academicv1.DeleteMaterialResponse, error)
	ListLearningVideos(context.Context, *academicv1.ListLearningVideosRequest) (*academicv1.ListLearningVideosResponse, error)
	GetLearningVideo(context.Context, *academicv1.GetLearningVideoRequest) (*academicv1.GetLearningVideoResponse, error)
	UpdateLearningVideo(context.Context, *academicv1.UpdateLearningVideoRequest) (*academicv1.UpdateLearningVideoResponse, error)
	DeleteLearningVideo(context.Context, *academicv1.DeleteLearningVideoRequest) (*academicv1.DeleteLearningVideoResponse, error)
}

func formatTime(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.UTC().Format(time.RFC3339)
}

func formatTimePtr(t *time.Time) string {
	if t == nil || t.IsZero() {
		return ""
	}
	return t.UTC().Format(time.RFC3339)
}

func (s *Service) ListAssignments(ctx context.Context, req *academicv1.ListAssignmentsRequest) (*academicv1.ListAssignmentsResponse, error) {
	rows, err := s.uc.ListAssignments(ctx, biz.ListAssignmentsInput{
		ClassID: req.GetClassId(),
		Limit:   req.GetLimit(),
		Offset:  req.GetOffset(),
	})
	if err != nil {
		return nil, err
	}
	out := make([]*academicv1.Assignment, 0, len(rows))
	for _, row := range rows {
		out = append(out, toProtoAssignment(row))
	}
	return &academicv1.ListAssignmentsResponse{Items: out}, nil
}

func (s *Service) CreateAssignment(ctx context.Context, req *academicv1.CreateAssignmentRequest) (*academicv1.CreateAssignmentResponse, error) {
	row, err := s.uc.CreateAssignment(ctx, biz.CreateAssignmentInput{
		SchoolID:      req.GetSchoolId(),
		ClassID:       req.GetClassId(),
		SubjectID:     req.GetSubjectId(),
		Title:         req.GetTitle(),
		Description:   req.GetDescription(),
		DueAt:         req.GetDueAt(),
		MaxScore:      req.GetMaxScore(),
		AttachmentURL: req.GetAttachmentUrl(),
	})
	if err != nil {
		return nil, err
	}
	return &academicv1.CreateAssignmentResponse{Item: toProtoAssignment(row)}, nil
}

func (s *Service) ListStudentAssignments(ctx context.Context, req *academicv1.ListStudentAssignmentsRequest) (*academicv1.ListStudentAssignmentsResponse, error) {
	rows, err := s.uc.ListStudentAssignments(ctx, req.GetStudentId(), req.GetClassId())
	if err != nil {
		return nil, err
	}
	out := make([]*academicv1.StudentAssignment, 0, len(rows))
	for _, row := range rows {
		out = append(out, toProtoStudentAssignment(row))
	}
	return &academicv1.ListStudentAssignmentsResponse{Items: out}, nil
}

func (s *Service) ListAssignmentSubmissions(ctx context.Context, req *academicv1.ListAssignmentSubmissionsRequest) (*academicv1.ListAssignmentSubmissionsResponse, error) {
	rows, err := s.uc.ListAssignmentSubmissions(ctx, req.GetAssignmentId())
	if err != nil {
		return nil, err
	}
	out := make([]*academicv1.Submission, 0, len(rows))
	for _, row := range rows {
		out = append(out, toProtoSubmission(row))
	}
	return &academicv1.ListAssignmentSubmissionsResponse{Items: out}, nil
}

func (s *Service) ListMySubmissions(ctx context.Context, req *academicv1.ListMySubmissionsRequest) (*academicv1.ListMySubmissionsResponse, error) {
	rows, err := s.uc.ListMySubmissions(ctx, req.GetAssignmentId())
	if err != nil {
		return nil, err
	}
	out := make([]*academicv1.Submission, 0, len(rows))
	for _, row := range rows {
		out = append(out, toProtoSubmission(row))
	}
	return &academicv1.ListMySubmissionsResponse{Items: out}, nil
}

func (s *Service) SubmitAssignment(ctx context.Context, req *academicv1.SubmitAssignmentRequest) (*academicv1.SubmitAssignmentResponse, error) {
	row, err := s.uc.SubmitAssignment(ctx, biz.SubmitAssignmentInput{
		AssignmentID:  req.GetAssignmentId(),
		Content:       req.GetContent(),
		AttachmentURL: req.GetAttachmentUrl(),
	})
	if err != nil {
		return nil, err
	}
	return &academicv1.SubmitAssignmentResponse{Item: toProtoSubmission(row)}, nil
}

func (s *Service) GradeSubmission(ctx context.Context, req *academicv1.GradeSubmissionRequest) (*academicv1.GradeSubmissionResponse, error) {
	row, err := s.uc.GradeSubmission(ctx, biz.GradeSubmissionInput{
		SubmissionID: req.GetSubmissionId(),
		Score:        req.GetScore(),
		Feedback:     req.GetFeedback(),
	})
	if err != nil {
		return nil, err
	}
	return &academicv1.GradeSubmissionResponse{Item: toProtoSubmission(row)}, nil
}

func (s *Service) ListMaterials(ctx context.Context, req *academicv1.ListMaterialsRequest) (*academicv1.ListMaterialsResponse, error) {
	rows, err := s.uc.ListMaterials(ctx, req.GetClassId())
	if err != nil {
		return nil, err
	}
	out := make([]*academicv1.Material, 0, len(rows))
	for _, row := range rows {
		out = append(out, toProtoMaterial(row))
	}
	return &academicv1.ListMaterialsResponse{Items: out}, nil
}

func (s *Service) CreateMaterial(ctx context.Context, req *academicv1.CreateMaterialRequest) (*academicv1.CreateMaterialResponse, error) {
	attachments := make([]biz.MaterialAttachmentInput, 0, len(req.GetAttachments()))
	for _, att := range req.GetAttachments() {
		attachments = append(attachments, biz.MaterialAttachmentInput{
			Key:  att.GetKey(),
			Name: att.GetName(),
			Mime: att.GetMime(),
			Size: att.GetSize(),
		})
	}
	row, err := s.uc.CreateMaterial(ctx, biz.CreateMaterialInput{
		ClassID:     req.GetClassId(),
		SubjectID:   req.GetSubjectId(),
		Title:       req.GetTitle(),
		Description: req.GetDescription(),
		URL:         req.GetUrl(),
		VideoID:     req.GetVideoId(),
		Attachments: attachments,
	})
	if err != nil {
		return nil, err
	}
	return &academicv1.CreateMaterialResponse{Item: toProtoMaterial(row)}, nil
}

func (s *Service) DeleteMaterial(ctx context.Context, req *academicv1.DeleteMaterialRequest) (*academicv1.DeleteMaterialResponse, error) {
	ok, err := s.uc.DeleteMaterial(ctx, req.GetMaterialId())
	if err != nil {
		return nil, err
	}
	return &academicv1.DeleteMaterialResponse{Ok: ok}, nil
}

func (s *Service) ListLearningVideos(ctx context.Context, req *academicv1.ListLearningVideosRequest) (*academicv1.ListLearningVideosResponse, error) {
	rows, err := s.uc.ListLearningVideos(ctx, biz.ListVideosInput{
		ClassID: req.GetClassId(),
		Status:  req.GetStatus(),
	})
	if err != nil {
		return nil, err
	}
	out := make([]*academicv1.LearningVideo, 0, len(rows))
	for _, row := range rows {
		out = append(out, toProtoVideo(row))
	}
	return &academicv1.ListLearningVideosResponse{Items: out}, nil
}

func (s *Service) GetLearningVideo(ctx context.Context, req *academicv1.GetLearningVideoRequest) (*academicv1.GetLearningVideoResponse, error) {
	row, err := s.uc.GetLearningVideo(ctx, req.GetId())
	if err != nil {
		return nil, err
	}
	return &academicv1.GetLearningVideoResponse{Video: toProtoVideo(row)}, nil
}

func (s *Service) UpdateLearningVideo(ctx context.Context, req *academicv1.UpdateLearningVideoRequest) (*academicv1.UpdateLearningVideoResponse, error) {
	row, err := s.uc.UpdateLearningVideo(ctx, biz.UpdateVideoInput{
		ID:          req.GetId(),
		Title:       req.Title,
		Description: req.Description,
	})
	if err != nil {
		return nil, err
	}
	return &academicv1.UpdateLearningVideoResponse{Video: toProtoVideo(row)}, nil
}

func (s *Service) DeleteLearningVideo(ctx context.Context, req *academicv1.DeleteLearningVideoRequest) (*academicv1.DeleteLearningVideoResponse, error) {
	ok, err := s.uc.DeleteLearningVideo(ctx, req.GetId())
	if err != nil {
		return nil, err
	}
	return &academicv1.DeleteLearningVideoResponse{Ok: ok}, nil
}

func toProtoAssignment(a *biz.Assignment) *academicv1.Assignment {
	if a == nil {
		return nil
	}
	return &academicv1.Assignment{
		Id:            a.ID,
		ClassId:       a.ClassID,
		SubjectId:     a.SubjectID,
		Title:         a.Title,
		Description:   a.Description,
		DueAt:         a.DueAt,
		MaxScore:      a.MaxScore,
		Status:        a.Status,
		AttachmentUrl: a.AttachmentURL,
		TeacherId:     a.TeacherID,
		CreatedAt:     formatTime(a.CreatedAt),
	}
}

func toProtoStudentAssignment(a *biz.StudentAssignment) *academicv1.StudentAssignment {
	if a == nil {
		return nil
	}
	return &academicv1.StudentAssignment{
		Id:          a.ID,
		ClassId:     a.ClassID,
		Title:       a.Title,
		Description: a.Description,
		DueAt:       a.DueAt,
		MaxScore:    a.MaxScore,
		Status:      a.Status,
		Submitted:   a.Submitted,
		Score:       a.Score,
		Feedback:    a.Feedback,
		SubmittedAt: a.SubmittedAt,
	}
}

func toProtoSubmission(s *biz.Submission) *academicv1.Submission {
	if s == nil {
		return nil
	}
	return &academicv1.Submission{
		Id:            s.ID,
		AssignmentId:  s.AssignmentID,
		StudentId:     s.StudentID,
		StudentName:   s.StudentName,
		Content:       s.Content,
		AttachmentUrl: s.AttachmentURL,
		Score:         s.Score,
		Feedback:      s.Feedback,
		Late:          biz.IsLate(s),
		SubmittedAt:   formatTime(s.SubmittedAt),
		GradedAt:      formatTimePtr(s.GradedAt),
	}
}

func toProtoMaterial(m *biz.Material) *academicv1.Material {
	if m == nil {
		return nil
	}
	attachments := make([]*academicv1.MaterialAttachment, 0, len(m.Attachments))
	for _, a := range m.Attachments {
		if a == nil {
			continue
		}
		attachments = append(attachments, &academicv1.MaterialAttachment{
			Id:        a.ID,
			Key:       a.Key,
			Name:      a.Name,
			Mime:      a.Mime,
			SizeBytes: a.SizeBytes,
			Url:       a.URL,
		})
	}
	return &academicv1.Material{
		Id:          m.ID,
		ClassId:     m.ClassID,
		SubjectId:   m.SubjectID,
		TeacherId:   m.TeacherID,
		Title:       m.Title,
		Description: m.Description,
		Url:         m.URL,
		CreatedAt:   formatTime(m.CreatedAt),
		VideoId:     m.VideoID,
		Attachments: attachments,
	}
}

func toProtoVideo(v *biz.LearningVideoView) *academicv1.LearningVideo {
	if v == nil {
		return nil
	}
	out := &academicv1.LearningVideo{
		Id:                v.ID,
		ClassId:           v.ClassID,
		SubjectId:         v.SubjectID,
		TeacherId:         v.TeacherID,
		Title:             v.Title,
		Description:       v.Description,
		Status:            v.Status,
		ErrorMessage:      v.ErrorMessage,
		OriginalFilename:  v.OriginalFilename,
		SourceMime:        v.SourceMime,
		SizeBytes:         v.SizeBytes,
		DurationSeconds:   v.DurationSeconds,
		SegmentSeconds:    int32(v.SegmentSeconds),
		SegmentsCount:     int32(v.SegmentsCount),
		ProcessingMs:      int32Ptr(v.ProcessingMs),
		HlsUrl:            v.HLSURL,
		MasterPlaylistUrl: v.MasterPlaylistURL,
		Mp4Url:            v.MP4URL,
		ThumbnailUrl:      v.ThumbnailURL,
		EmbedUrl:          v.EmbedURL,
		WatchUrl:          v.WatchURL,
		EmbedCode:         v.EmbedCode,
		Renditions:        make([]*academicv1.VideoRendition, 0, len(v.Renditions)),
		CreatedAt:         formatTime(v.CreatedAt),
		UpdatedAt:         formatTime(v.UpdatedAt),
	}
	if v.Width != nil {
		x := int32(*v.Width)
		out.Width = &x
	}
	if v.Height != nil {
		x := int32(*v.Height)
		out.Height = &x
	}
	for _, r := range v.Renditions {
		out.Renditions = append(out.Renditions, &academicv1.VideoRendition{
			Name:        r.Name,
			Width:       int32(r.Width),
			Height:      int32(r.Height),
			Bandwidth:   int64(r.Bandwidth),
			PlaylistUrl: r.PlaylistURL,
		})
	}
	return out
}

func int32Ptr(v *int) *int32 {
	if v == nil {
		return nil
	}
	x := int32(*v)
	return &x
}

func (s *Service) httpListAssignments(ctx khttp.Context) error {
	req := &academicv1.ListAssignmentsRequest{
		ClassId: ctx.Query().Get("class_id"),
		Limit:   httpx.QueryInt(ctx, "limit"),
		Offset:  httpx.QueryInt(ctx, "offset"),
	}
	resp, err := s.ListAssignments(ctx.Request().Context(), req)
	if err != nil {
		return httpx.ToKratosError(s.log, err)
	}
	return httpx.WriteProto(ctx, http.StatusOK, resp)
}

func (s *Service) httpCreateAssignment(ctx khttp.Context) error {
	var req academicv1.CreateAssignmentRequest
	if err := httpx.DecodeProto(ctx.Request(), &req); err != nil {
		return httpx.ToKratosError(s.log, err)
	}
	resp, err := s.CreateAssignment(ctx.Request().Context(), &req)
	if err != nil {
		return httpx.ToKratosError(s.log, err)
	}
	return httpx.WriteProto(ctx, http.StatusCreated, resp)
}

func (s *Service) httpListStudentAssignments(ctx khttp.Context) error {
	req := &academicv1.ListStudentAssignmentsRequest{
		StudentId: ctx.Vars().Get("student_id"),
		ClassId:   ctx.Query().Get("class_id"),
	}
	resp, err := s.ListStudentAssignments(ctx.Request().Context(), req)
	if err != nil {
		return httpx.ToKratosError(s.log, err)
	}
	return httpx.WriteProto(ctx, http.StatusOK, resp)
}

func (s *Service) httpListAssignmentSubmissions(ctx khttp.Context) error {
	resp, err := s.ListAssignmentSubmissions(ctx.Request().Context(), &academicv1.ListAssignmentSubmissionsRequest{AssignmentId: ctx.Vars().Get("assignment_id")})
	if err != nil {
		return httpx.ToKratosError(s.log, err)
	}
	return httpx.WriteProto(ctx, http.StatusOK, resp)
}

func (s *Service) httpListMySubmissions(ctx khttp.Context) error {
	resp, err := s.ListMySubmissions(ctx.Request().Context(), &academicv1.ListMySubmissionsRequest{AssignmentId: ctx.Query().Get("assignment_id")})
	if err != nil {
		return httpx.ToKratosError(s.log, err)
	}
	return httpx.WriteProto(ctx, http.StatusOK, resp)
}

func (s *Service) httpSubmitAssignment(ctx khttp.Context) error {
	var req academicv1.SubmitAssignmentRequest
	if err := httpx.DecodeProto(ctx.Request(), &req); err != nil {
		return httpx.ToKratosError(s.log, err)
	}
	req.AssignmentId = ctx.Vars().Get("assignment_id")
	resp, err := s.SubmitAssignment(ctx.Request().Context(), &req)
	if err != nil {
		return httpx.ToKratosError(s.log, err)
	}
	return httpx.WriteProto(ctx, http.StatusCreated, resp)
}

func (s *Service) httpGradeSubmission(ctx khttp.Context) error {
	var req academicv1.GradeSubmissionRequest
	if err := httpx.DecodeProto(ctx.Request(), &req); err != nil {
		return httpx.ToKratosError(s.log, err)
	}
	req.SubmissionId = ctx.Vars().Get("submission_id")
	resp, err := s.GradeSubmission(ctx.Request().Context(), &req)
	if err != nil {
		return httpx.ToKratosError(s.log, err)
	}
	return httpx.WriteProto(ctx, http.StatusOK, resp)
}

func (s *Service) httpListMaterials(ctx khttp.Context) error {
	resp, err := s.ListMaterials(ctx.Request().Context(), &academicv1.ListMaterialsRequest{ClassId: ctx.Query().Get("class_id")})
	if err != nil {
		return httpx.ToKratosError(s.log, err)
	}
	return httpx.WriteProto(ctx, http.StatusOK, resp)
}

func (s *Service) httpCreateMaterial(ctx khttp.Context) error {
	var req academicv1.CreateMaterialRequest
	if err := httpx.DecodeProto(ctx.Request(), &req); err != nil {
		return httpx.ToKratosError(s.log, err)
	}
	resp, err := s.CreateMaterial(ctx.Request().Context(), &req)
	if err != nil {
		return httpx.ToKratosError(s.log, err)
	}
	return httpx.WriteProto(ctx, http.StatusCreated, resp)
}

func (s *Service) httpDeleteMaterial(ctx khttp.Context) error {
	resp, err := s.DeleteMaterial(ctx.Request().Context(), &academicv1.DeleteMaterialRequest{MaterialId: ctx.Vars().Get("material_id")})
	if err != nil {
		return httpx.ToKratosError(s.log, err)
	}
	return httpx.WriteProto(ctx, http.StatusOK, resp)
}

func (s *Service) httpListLearningVideos(ctx khttp.Context) error {
	req := &academicv1.ListLearningVideosRequest{
		ClassId: ctx.Query().Get("class_id"),
		Status:  ctx.Query().Get("status"),
	}
	resp, err := s.ListLearningVideos(ctx.Request().Context(), req)
	if err != nil {
		return httpx.ToKratosError(s.log, err)
	}
	return httpx.WriteProto(ctx, http.StatusOK, resp)
}

func (s *Service) httpGetLearningVideo(ctx khttp.Context) error {
	resp, err := s.GetLearningVideo(ctx.Request().Context(), &academicv1.GetLearningVideoRequest{Id: ctx.Vars().Get("id")})
	if err != nil {
		return httpx.ToKratosError(s.log, err)
	}
	return httpx.WriteProto(ctx, http.StatusOK, resp)
}

func (s *Service) httpUpdateLearningVideo(ctx khttp.Context) error {
	var req academicv1.UpdateLearningVideoRequest
	if err := httpx.DecodeProto(ctx.Request(), &req); err != nil {
		return httpx.ToKratosError(s.log, err)
	}
	req.Id = ctx.Vars().Get("id")
	resp, err := s.UpdateLearningVideo(ctx.Request().Context(), &req)
	if err != nil {
		return httpx.ToKratosError(s.log, err)
	}
	return httpx.WriteProto(ctx, http.StatusOK, resp)
}

func (s *Service) httpDeleteLearningVideo(ctx khttp.Context) error {
	resp, err := s.DeleteLearningVideo(ctx.Request().Context(), &academicv1.DeleteLearningVideoRequest{Id: ctx.Vars().Get("id")})
	if err != nil {
		return httpx.ToKratosError(s.log, err)
	}
	return httpx.WriteProto(ctx, http.StatusOK, resp)
}
