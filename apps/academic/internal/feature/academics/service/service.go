// Package service exposes the academics feature over Kratos HTTP/JSON and gRPC
// transports using the generated academic protobuf contract.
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
	"github.com/edulink/academic/internal/feature/academics/biz"
	"github.com/edulink/academic/internal/shared/grpcx"
	"github.com/edulink/academic/internal/shared/httpx"
)

// Service implements AcademicsService over HTTP and gRPC.
type Service struct {
	uc  *biz.Usecase
	log *log.Helper
}

// New builds the academics service.
func New(uc *biz.Usecase, logger log.Logger) *Service {
	if logger == nil {
		logger = log.DefaultLogger
	}
	return &Service{uc: uc, log: log.NewHelper(logger)}
}

// RegisterHTTP mounts academics routes on the versioned API router.
func (s *Service) RegisterHTTP(r *khttp.Router) {
	r.GET("/academic/context", s.httpGetAcademicContext)
	r.GET("/curricula", s.httpListCurricula)
	r.GET("/academic-years", s.httpListYears)
	r.POST("/academic-years", s.httpCreateYear)
	r.POST("/academic-years/period", s.httpCreatePeriod)
	r.PUT("/academic-years/{id}/period", s.httpUpdatePeriod)
	r.POST("/academic-years/{id}/activate", s.httpSetActiveYear)
	r.GET("/semesters", s.httpListSemesters)
	r.POST("/semesters", s.httpCreateSemester)
	r.GET("/subjects", s.httpListSubjects)
	r.POST("/subjects", s.httpCreateSubject)
	r.PUT("/subjects/{id}", s.httpUpdateSubject)
	r.GET("/classes", s.httpListClasses)
	r.GET("/classes/{id}", s.httpGetClass)
	r.POST("/classes", s.httpCreateClass)
	r.PUT("/classes/{id}", s.httpUpdateClass)
	r.DELETE("/classes/{id}", s.httpDeleteClass)
	r.POST("/classes/copy", s.httpCopyClassStructure)
	r.POST("/classes/{class_id}/subjects", s.httpUpsertClassSubject)
	r.PUT("/classes/{class_id}/subjects/{subject_id}", s.httpUpdateClassSubject)
	r.GET("/timetable-slots", s.httpListTimetableSlots)
	r.POST("/timetable-slots", s.httpCreateTimetableSlot)
	r.DELETE("/timetable-slots/{id}", s.httpDeleteTimetableSlot)
}

// RegisterGRPC registers the AcademicsService descriptor on a Kratos gRPC server.
func (s *Service) RegisterGRPC(srv *kgrpc.Server) {
	const svc = "/edulink.academic.v1.AcademicsService/"
	desc := &grpc.ServiceDesc{
		ServiceName: "edulink.academic.v1.AcademicsService",
		HandlerType: (*AcademicsServiceServer)(nil),
		Methods: []grpc.MethodDesc{
			grpcx.Method("GetAcademicContext", svc+"GetAcademicContext", s.GetAcademicContext),
			grpcx.Method("ListCurricula", svc+"ListCurricula", s.ListCurricula),
			grpcx.Method("ListAcademicYears", svc+"ListAcademicYears", s.ListAcademicYears),
			grpcx.Method("CreateAcademicYear", svc+"CreateAcademicYear", s.CreateAcademicYear),
			grpcx.Method("CreateAcademicYearPeriod", svc+"CreateAcademicYearPeriod", s.CreateAcademicYearPeriod),
			grpcx.Method("UpdateAcademicYearPeriod", svc+"UpdateAcademicYearPeriod", s.UpdateAcademicYearPeriod),
			grpcx.Method("SetActiveAcademicYear", svc+"SetActiveAcademicYear", s.SetActiveAcademicYear),
			grpcx.Method("ListSemesters", svc+"ListSemesters", s.ListSemesters),
			grpcx.Method("CreateSemester", svc+"CreateSemester", s.CreateSemester),
			grpcx.Method("ListSubjects", svc+"ListSubjects", s.ListSubjects),
			grpcx.Method("CreateSubject", svc+"CreateSubject", s.CreateSubject),
			grpcx.Method("UpdateSubject", svc+"UpdateSubject", s.UpdateSubject),
			grpcx.Method("ListClasses", svc+"ListClasses", s.ListClasses),
			grpcx.Method("GetClass", svc+"GetClass", s.GetClass),
			grpcx.Method("CreateClass", svc+"CreateClass", s.CreateClass),
			grpcx.Method("UpdateClass", svc+"UpdateClass", s.UpdateClass),
			grpcx.Method("DeleteClass", svc+"DeleteClass", s.DeleteClass),
			grpcx.Method("CopyClassStructure", svc+"CopyClassStructure", s.CopyClassStructure),
			grpcx.Method("UpsertClassSubject", svc+"UpsertClassSubject", s.UpsertClassSubject),
			grpcx.Method("UpdateClassSubject", svc+"UpdateClassSubject", s.UpdateClassSubject),
			grpcx.Method("ListTimetableSlots", svc+"ListTimetableSlots", s.ListTimetableSlots),
			grpcx.Method("CreateTimetableSlot", svc+"CreateTimetableSlot", s.CreateTimetableSlot),
			grpcx.Method("DeleteTimetableSlot", svc+"DeleteTimetableSlot", s.DeleteTimetableSlot),
		},
		Streams:  []grpc.StreamDesc{},
		Metadata: "academic/v1/academic.proto",
	}
	srv.RegisterService(desc, s)
}

// AcademicsServiceServer mirrors the gRPC service interface for handler typing.
type AcademicsServiceServer interface {
	GetAcademicContext(context.Context, *academicv1.GetAcademicContextRequest) (*academicv1.GetAcademicContextResponse, error)
	ListCurricula(context.Context, *academicv1.ListCurriculaRequest) (*academicv1.ListCurriculaResponse, error)
	ListAcademicYears(context.Context, *academicv1.ListAcademicYearsRequest) (*academicv1.ListAcademicYearsResponse, error)
	CreateAcademicYear(context.Context, *academicv1.CreateAcademicYearRequest) (*academicv1.CreateAcademicYearResponse, error)
	CreateAcademicYearPeriod(context.Context, *academicv1.CreateAcademicYearPeriodRequest) (*academicv1.CreateAcademicYearPeriodResponse, error)
	UpdateAcademicYearPeriod(context.Context, *academicv1.UpdateAcademicYearPeriodRequest) (*academicv1.UpdateAcademicYearPeriodResponse, error)
	SetActiveAcademicYear(context.Context, *academicv1.SetActiveAcademicYearRequest) (*academicv1.SetActiveAcademicYearResponse, error)
	ListSemesters(context.Context, *academicv1.ListSemestersRequest) (*academicv1.ListSemestersResponse, error)
	CreateSemester(context.Context, *academicv1.CreateSemesterRequest) (*academicv1.CreateSemesterResponse, error)
	ListSubjects(context.Context, *academicv1.ListSubjectsRequest) (*academicv1.ListSubjectsResponse, error)
	CreateSubject(context.Context, *academicv1.CreateSubjectRequest) (*academicv1.CreateSubjectResponse, error)
	UpdateSubject(context.Context, *academicv1.UpdateSubjectRequest) (*academicv1.UpdateSubjectResponse, error)
	ListClasses(context.Context, *academicv1.ListClassesRequest) (*academicv1.ListClassesResponse, error)
	GetClass(context.Context, *academicv1.GetClassRequest) (*academicv1.GetClassResponse, error)
	CreateClass(context.Context, *academicv1.CreateClassRequest) (*academicv1.CreateClassResponse, error)
	UpdateClass(context.Context, *academicv1.UpdateClassRequest) (*academicv1.UpdateClassResponse, error)
	DeleteClass(context.Context, *academicv1.DeleteClassRequest) (*academicv1.DeleteClassResponse, error)
	CopyClassStructure(context.Context, *academicv1.CopyClassStructureRequest) (*academicv1.CopyClassStructureResponse, error)
	UpsertClassSubject(context.Context, *academicv1.UpsertClassSubjectRequest) (*academicv1.UpsertClassSubjectResponse, error)
	UpdateClassSubject(context.Context, *academicv1.UpdateClassSubjectRequest) (*academicv1.UpdateClassSubjectResponse, error)
	ListTimetableSlots(context.Context, *academicv1.ListTimetableSlotsRequest) (*academicv1.ListTimetableSlotsResponse, error)
	CreateTimetableSlot(context.Context, *academicv1.CreateTimetableSlotRequest) (*academicv1.CreateTimetableSlotResponse, error)
	DeleteTimetableSlot(context.Context, *academicv1.DeleteTimetableSlotRequest) (*academicv1.DeleteTimetableSlotResponse, error)
}

func (s *Service) GetAcademicContext(ctx context.Context, req *academicv1.GetAcademicContextRequest) (*academicv1.GetAcademicContextResponse, error) {
	ctxInfo, err := s.uc.GetAcademicContext(ctx, req.GetSchoolId(), req.GetAcademicYearId(), req.GetSemesterId())
	if err != nil {
		return nil, err
	}
	return &academicv1.GetAcademicContextResponse{Context: toProtoContext(ctxInfo)}, nil
}

func (s *Service) ListCurricula(ctx context.Context, _ *academicv1.ListCurriculaRequest) (*academicv1.ListCurriculaResponse, error) {
	rows, err := s.uc.ListCurricula(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]*academicv1.Curriculum, 0, len(rows))
	for _, row := range rows {
		out = append(out, toProtoCurriculum(row))
	}
	return &academicv1.ListCurriculaResponse{Items: out}, nil
}

func (s *Service) ListAcademicYears(ctx context.Context, req *academicv1.ListAcademicYearsRequest) (*academicv1.ListAcademicYearsResponse, error) {
	rows, err := s.uc.ListYears(ctx, biz.ListYearsInput{SchoolID: req.GetSchoolId()})
	if err != nil {
		return nil, err
	}
	out := make([]*academicv1.AcademicYear, 0, len(rows))
	for _, row := range rows {
		out = append(out, toProtoYear(row))
	}
	return &academicv1.ListAcademicYearsResponse{Items: out}, nil
}

func (s *Service) CreateAcademicYear(ctx context.Context, req *academicv1.CreateAcademicYearRequest) (*academicv1.CreateAcademicYearResponse, error) {
	row, err := s.uc.CreateYear(ctx, biz.CreateYearInput{
		SchoolID: req.GetSchoolId(),
		Name:     req.GetName(),
		IsActive: req.GetIsActive(),
	})
	if err != nil {
		return nil, err
	}
	return &academicv1.CreateAcademicYearResponse{Item: toProtoYear(row)}, nil
}

func (s *Service) CreateAcademicYearPeriod(ctx context.Context, req *academicv1.CreateAcademicYearPeriodRequest) (*academicv1.CreateAcademicYearPeriodResponse, error) {
	rows, err := s.uc.CreatePeriod(ctx, biz.CreatePeriodInput{
		StartDate:      req.GetStartDate(),
		EndDate:        req.GetEndDate(),
		CurriculumCode: req.GetCurriculumCode(),
		SchoolID:       req.GetSchoolId(),
		AutoYears:      req.GetAutoYears(),
		MakeActive:     req.GetMakeActive(),
	})
	if err != nil {
		return nil, err
	}
	out := make([]*academicv1.AcademicYear, 0, len(rows))
	for _, row := range rows {
		out = append(out, toProtoYear(row))
	}
	return &academicv1.CreateAcademicYearPeriodResponse{Items: out}, nil
}

func (s *Service) UpdateAcademicYearPeriod(ctx context.Context, req *academicv1.UpdateAcademicYearPeriodRequest) (*academicv1.UpdateAcademicYearPeriodResponse, error) {
	row, err := s.uc.UpdatePeriod(ctx, biz.UpdatePeriodInput{
		ID:             req.GetId(),
		StartDate:      req.GetStartDate(),
		EndDate:        req.GetEndDate(),
		CurriculumCode: req.CurriculumCode,
		Force:          req.GetForce(),
	})
	if err != nil {
		return nil, err
	}
	return &academicv1.UpdateAcademicYearPeriodResponse{Item: toProtoYear(row)}, nil
}

func (s *Service) SetActiveAcademicYear(ctx context.Context, req *academicv1.SetActiveAcademicYearRequest) (*academicv1.SetActiveAcademicYearResponse, error) {
	ok, err := s.uc.SetActiveYear(ctx, req.GetId(), req.GetForce())
	if err != nil {
		return nil, err
	}
	return &academicv1.SetActiveAcademicYearResponse{Ok: ok}, nil
}

func (s *Service) ListSemesters(ctx context.Context, req *academicv1.ListSemestersRequest) (*academicv1.ListSemestersResponse, error) {
	rows, err := s.uc.ListSemesters(ctx, req.GetAcademicYearId())
	if err != nil {
		return nil, err
	}
	out := make([]*academicv1.Semester, 0, len(rows))
	for _, row := range rows {
		out = append(out, toProtoSemester(row))
	}
	return &academicv1.ListSemestersResponse{Items: out}, nil
}

func (s *Service) CreateSemester(ctx context.Context, req *academicv1.CreateSemesterRequest) (*academicv1.CreateSemesterResponse, error) {
	row, err := s.uc.CreateSemester(ctx, biz.CreateSemesterInput{
		AcademicYearID: req.GetAcademicYearId(),
		Name:           req.GetName(),
		IsActive:       req.GetIsActive(),
	})
	if err != nil {
		return nil, err
	}
	return &academicv1.CreateSemesterResponse{Item: toProtoSemester(row)}, nil
}

func (s *Service) ListSubjects(ctx context.Context, _ *academicv1.ListSubjectsRequest) (*academicv1.ListSubjectsResponse, error) {
	rows, err := s.uc.ListSubjects(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]*academicv1.Subject, 0, len(rows))
	for _, row := range rows {
		out = append(out, toProtoSubject(row))
	}
	return &academicv1.ListSubjectsResponse{Items: out}, nil
}

func (s *Service) CreateSubject(ctx context.Context, req *academicv1.CreateSubjectRequest) (*academicv1.CreateSubjectResponse, error) {
	row, err := s.uc.CreateSubject(ctx, biz.CreateSubjectInput{Code: req.GetCode(), Name: req.GetName()})
	if err != nil {
		return nil, err
	}
	return &academicv1.CreateSubjectResponse{Item: toProtoSubject(row)}, nil
}

func (s *Service) UpdateSubject(ctx context.Context, req *academicv1.UpdateSubjectRequest) (*academicv1.UpdateSubjectResponse, error) {
	ok, err := s.uc.UpdateSubject(ctx, biz.UpdateSubjectInput{
		ID:       req.GetId(),
		Name:     req.Name,
		IsActive: req.IsActive,
	})
	if err != nil {
		return nil, err
	}
	return &academicv1.UpdateSubjectResponse{Ok: ok}, nil
}

func (s *Service) ListClasses(ctx context.Context, req *academicv1.ListClassesRequest) (*academicv1.ListClassesResponse, error) {
	rows, err := s.uc.ListClasses(ctx, biz.ListClassesInput{
		AcademicYearID: req.GetAcademicYearId(),
		SchoolID:       req.GetSchoolId(),
	})
	if err != nil {
		return nil, err
	}
	out := make([]*academicv1.Class, 0, len(rows))
	for _, row := range rows {
		out = append(out, toProtoClass(row))
	}
	return &academicv1.ListClassesResponse{Items: out}, nil
}

func (s *Service) GetClass(ctx context.Context, req *academicv1.GetClassRequest) (*academicv1.GetClassResponse, error) {
	row, err := s.uc.GetClass(ctx, req.GetId())
	if err != nil {
		return nil, err
	}
	return &academicv1.GetClassResponse{Detail: toProtoClassDetail(row)}, nil
}

func (s *Service) CreateClass(ctx context.Context, req *academicv1.CreateClassRequest) (*academicv1.CreateClassResponse, error) {
	row, err := s.uc.CreateClass(ctx, biz.CreateClassInput{
		SchoolID:          req.GetSchoolId(),
		Name:              req.GetName(),
		AcademicYearID:    req.GetAcademicYearId(),
		GradeLevelID:      req.GetGradeLevelId(),
		HomeroomTeacherID: req.GetHomeroomTeacherId(),
		Capacity:          req.GetCapacity(),
	})
	if err != nil {
		return nil, err
	}
	return &academicv1.CreateClassResponse{Item: toProtoClass(row)}, nil
}

func (s *Service) UpdateClass(ctx context.Context, req *academicv1.UpdateClassRequest) (*academicv1.UpdateClassResponse, error) {
	ok, err := s.uc.UpdateClass(ctx, biz.UpdateClassInput{
		ID:                req.GetId(),
		Name:              req.Name,
		Capacity:          req.Capacity,
		HomeroomTeacherID: req.HomeroomTeacherId,
	})
	if err != nil {
		return nil, err
	}
	return &academicv1.UpdateClassResponse{Ok: ok}, nil
}

func (s *Service) DeleteClass(ctx context.Context, req *academicv1.DeleteClassRequest) (*academicv1.DeleteClassResponse, error) {
	ok, err := s.uc.DeleteClass(ctx, req.GetId())
	if err != nil {
		return nil, err
	}
	return &academicv1.DeleteClassResponse{Ok: ok}, nil
}

func (s *Service) CopyClassStructure(ctx context.Context, req *academicv1.CopyClassStructureRequest) (*academicv1.CopyClassStructureResponse, error) {
	copied, err := s.uc.CopyClassStructure(ctx, biz.CopyClassesInput{
		SchoolID:           req.GetSchoolId(),
		FromAcademicYearID: req.GetFromAcademicYearId(),
		ToAcademicYearID:   req.GetToAcademicYearId(),
	})
	if err != nil {
		return nil, err
	}
	return &academicv1.CopyClassStructureResponse{Copied: int32(copied)}, nil
}

func (s *Service) UpsertClassSubject(ctx context.Context, req *academicv1.UpsertClassSubjectRequest) (*academicv1.UpsertClassSubjectResponse, error) {
	row, err := s.uc.UpsertClassSubject(ctx, biz.UpsertClassSubjectInput{
		ClassID:      req.GetClassId(),
		SubjectID:    req.GetSubjectId(),
		TeacherID:    req.GetTeacherId(),
		WeeklyHours:  req.GetWeeklyHours(),
		PassingGrade: req.PassingGrade,
	})
	if err != nil {
		return nil, err
	}
	return &academicv1.UpsertClassSubjectResponse{Item: toProtoClassSubject(row)}, nil
}

func (s *Service) UpdateClassSubject(ctx context.Context, req *academicv1.UpdateClassSubjectRequest) (*academicv1.UpdateClassSubjectResponse, error) {
	ok, err := s.uc.UpdateClassSubject(ctx, biz.UpdateClassSubjectInput{
		ClassID:      req.GetClassId(),
		SubjectID:    req.GetSubjectId(),
		TeacherID:    req.TeacherId,
		WeeklyHours:  req.WeeklyHours,
		PassingGrade: req.PassingGrade,
	})
	if err != nil {
		return nil, err
	}
	return &academicv1.UpdateClassSubjectResponse{Ok: ok}, nil
}

func (s *Service) ListTimetableSlots(ctx context.Context, req *academicv1.ListTimetableSlotsRequest) (*academicv1.ListTimetableSlotsResponse, error) {
	rows, err := s.uc.ListTimetableSlots(ctx, biz.ListSlotsInput{
		ClassID:        req.GetClassId(),
		SchoolID:       req.GetSchoolId(),
		AcademicYearID: req.GetAcademicYearId(),
		SemesterID:     req.GetSemesterId(),
		TeacherID:      req.GetTeacherId(),
	})
	if err != nil {
		return nil, err
	}
	out := make([]*academicv1.TimetableSlot, 0, len(rows))
	for _, row := range rows {
		out = append(out, toProtoSlot(row))
	}
	return &academicv1.ListTimetableSlotsResponse{Items: out}, nil
}

func (s *Service) CreateTimetableSlot(ctx context.Context, req *academicv1.CreateTimetableSlotRequest) (*academicv1.CreateTimetableSlotResponse, error) {
	res, err := s.uc.CreateTimetableSlot(ctx, biz.CreateSlotInput{
		ClassID:    req.GetClassId(),
		SubjectID:  req.GetSubjectId(),
		TeacherID:  req.GetTeacherId(),
		DayOfWeek:  req.GetDayOfWeek(),
		StartTime:  req.GetStartTime(),
		EndTime:    req.GetEndTime(),
		Room:       req.GetRoom(),
		SemesterID: req.GetSemesterId(),
	})
	if err != nil {
		return nil, err
	}
	return &academicv1.CreateTimetableSlotResponse{
		Item:             toProtoSlot(res.Slot),
		TeacherJpWarning: res.TeacherJPWarning,
	}, nil
}

func (s *Service) DeleteTimetableSlot(ctx context.Context, req *academicv1.DeleteTimetableSlotRequest) (*academicv1.DeleteTimetableSlotResponse, error) {
	ok, err := s.uc.DeleteTimetableSlot(ctx, req.GetId())
	if err != nil {
		return nil, err
	}
	return &academicv1.DeleteTimetableSlotResponse{Ok: ok}, nil
}

func toProtoCurriculum(c *biz.Curriculum) *academicv1.Curriculum {
	if c == nil {
		return nil
	}
	return &academicv1.Curriculum{Code: c.Code, Name: c.Name, Description: c.Description, IsActive: c.IsActive}
}

func toProtoYear(y *biz.AcademicYear) *academicv1.AcademicYear {
	if y == nil {
		return nil
	}
	return &academicv1.AcademicYear{
		Id:             y.ID,
		SchoolId:       y.SchoolID,
		Name:           y.Name,
		IsActive:       y.IsActive,
		StartDate:      y.StartDate,
		EndDate:        y.EndDate,
		CurriculumCode: y.CurriculumCode,
	}
}

func toProtoSemester(s *biz.Semester) *academicv1.Semester {
	if s == nil {
		return nil
	}
	return &academicv1.Semester{
		Id:             s.ID,
		AcademicYearId: s.AcademicYearID,
		Name:           s.Name,
		IsActive:       s.IsActive,
		StartDate:      s.StartDate,
		EndDate:        s.EndDate,
	}
}

func toProtoSubject(s *biz.Subject) *academicv1.Subject {
	if s == nil {
		return nil
	}
	return &academicv1.Subject{Id: s.ID, Code: s.Code, Name: s.Name, IsActive: s.IsActive}
}

func toProtoClass(c *biz.Class) *academicv1.Class {
	if c == nil {
		return nil
	}
	return &academicv1.Class{
		Id:             c.ID,
		SchoolId:       c.SchoolID,
		AcademicYearId: c.AcademicYearID,
		Name:           c.Name,
		Capacity:       int32(c.Capacity),
	}
}

func toProtoClassDetail(d *biz.ClassDetail) *academicv1.ClassDetail {
	if d == nil {
		return nil
	}
	return &academicv1.ClassDetail{
		Id:                  d.ID,
		Name:                d.Name,
		SchoolId:            d.SchoolID,
		AcademicYearId:      d.AcademicYearID,
		Capacity:            int32(d.Capacity),
		StudentCount:        int32(d.StudentCount),
		HomeroomTeacherId:   d.HomeroomTeacherID,
		HomeroomTeacherName: d.HomeroomTeacherName,
	}
}

func toProtoClassSubject(cs *biz.ClassSubject) *academicv1.ClassSubject {
	if cs == nil {
		return nil
	}
	return &academicv1.ClassSubject{
		Id:           cs.ID,
		ClassId:      cs.ClassID,
		SubjectId:    cs.SubjectID,
		TeacherId:    cs.TeacherID,
		WeeklyHours:  int32(cs.WeeklyHours),
		PassingGrade: cs.PassingGrade,
	}
}

func toProtoSlot(s *biz.TimetableSlot) *academicv1.TimetableSlot {
	if s == nil {
		return nil
	}
	return &academicv1.TimetableSlot{
		Id:         s.ID,
		SchoolId:   s.SchoolID,
		ClassId:    s.ClassID,
		SubjectId:  s.SubjectID,
		TeacherId:  s.TeacherID,
		DayOfWeek:  int32(s.DayOfWeek),
		StartTime:  s.StartTime,
		EndTime:    s.EndTime,
		Room:       s.Room,
		SemesterId: s.SemesterID,
	}
}

func toProtoContext(c *biz.AcademicContext) *academicv1.AcademicContext {
	if c == nil {
		return nil
	}
	return &academicv1.AcademicContext{
		SchoolId:             c.SchoolID,
		SchoolName:           c.SchoolName,
		Timezone:             c.Timezone,
		AcademicYearId:       c.AcademicYearID,
		AcademicYearName:     c.AcademicYearName,
		AcademicYearStart:    c.AcademicYearStart,
		AcademicYearEnd:      c.AcademicYearEnd,
		AcademicYearIsActive: c.AcademicYearIsActive,
		SemesterId:           c.SemesterID,
		SemesterName:         c.SemesterName,
		SemesterStart:        c.SemesterStart,
		SemesterEnd:          c.SemesterEnd,
		SemesterIsActive:     c.SemesterIsActive,
		Today:                c.Today,
		LocalTime:            c.LocalTime,
		NowMinutes:           int32(c.NowMinutes),
		Weekday:              int32(c.Weekday),
	}
}

// HTTP handlers.

func (s *Service) httpGetAcademicContext(ctx khttp.Context) error {
	req := &academicv1.GetAcademicContextRequest{
		SchoolId:       ctx.Query().Get("school_id"),
		AcademicYearId: ctx.Query().Get("academic_year_id"),
		SemesterId:     ctx.Query().Get("semester_id"),
	}
	resp, err := s.GetAcademicContext(ctx.Request().Context(), req)
	if err != nil {
		return httpx.ToKratosError(s.log, err)
	}
	return httpx.WriteProto(ctx, http.StatusOK, resp)
}

func (s *Service) httpListCurricula(ctx khttp.Context) error {
	resp, err := s.ListCurricula(ctx.Request().Context(), &academicv1.ListCurriculaRequest{})
	if err != nil {
		return httpx.ToKratosError(s.log, err)
	}
	return httpx.WriteProto(ctx, http.StatusOK, resp)
}

func (s *Service) httpListYears(ctx khttp.Context) error {
	resp, err := s.ListAcademicYears(ctx.Request().Context(), &academicv1.ListAcademicYearsRequest{SchoolId: ctx.Query().Get("school_id")})
	if err != nil {
		return httpx.ToKratosError(s.log, err)
	}
	return httpx.WriteProto(ctx, http.StatusOK, resp)
}

func (s *Service) httpCreateYear(ctx khttp.Context) error {
	var req academicv1.CreateAcademicYearRequest
	if err := httpx.DecodeProto(ctx.Request(), &req); err != nil {
		return httpx.ToKratosError(s.log, err)
	}
	resp, err := s.CreateAcademicYear(ctx.Request().Context(), &req)
	if err != nil {
		return httpx.ToKratosError(s.log, err)
	}
	return httpx.WriteProto(ctx, http.StatusCreated, resp)
}

func (s *Service) httpCreatePeriod(ctx khttp.Context) error {
	var req academicv1.CreateAcademicYearPeriodRequest
	if err := httpx.DecodeProto(ctx.Request(), &req); err != nil {
		return httpx.ToKratosError(s.log, err)
	}
	resp, err := s.CreateAcademicYearPeriod(ctx.Request().Context(), &req)
	if err != nil {
		return httpx.ToKratosError(s.log, err)
	}
	return httpx.WriteProto(ctx, http.StatusCreated, resp)
}

func (s *Service) httpUpdatePeriod(ctx khttp.Context) error {
	var req academicv1.UpdateAcademicYearPeriodRequest
	if err := httpx.DecodeProto(ctx.Request(), &req); err != nil {
		return httpx.ToKratosError(s.log, err)
	}
	req.Id = ctx.Vars().Get("id")
	resp, err := s.UpdateAcademicYearPeriod(ctx.Request().Context(), &req)
	if err != nil {
		return httpx.ToKratosError(s.log, err)
	}
	return httpx.WriteProto(ctx, http.StatusOK, resp)
}

func (s *Service) httpSetActiveYear(ctx khttp.Context) error {
	var req academicv1.SetActiveAcademicYearRequest
	if err := httpx.DecodeProto(ctx.Request(), &req); err != nil {
		return httpx.ToKratosError(s.log, err)
	}
	req.Id = ctx.Vars().Get("id")
	resp, err := s.SetActiveAcademicYear(ctx.Request().Context(), &req)
	if err != nil {
		return httpx.ToKratosError(s.log, err)
	}
	return httpx.WriteProto(ctx, http.StatusOK, resp)
}

func (s *Service) httpListSemesters(ctx khttp.Context) error {
	resp, err := s.ListSemesters(ctx.Request().Context(), &academicv1.ListSemestersRequest{AcademicYearId: ctx.Query().Get("academic_year_id")})
	if err != nil {
		return httpx.ToKratosError(s.log, err)
	}
	return httpx.WriteProto(ctx, http.StatusOK, resp)
}

func (s *Service) httpCreateSemester(ctx khttp.Context) error {
	var req academicv1.CreateSemesterRequest
	if err := httpx.DecodeProto(ctx.Request(), &req); err != nil {
		return httpx.ToKratosError(s.log, err)
	}
	resp, err := s.CreateSemester(ctx.Request().Context(), &req)
	if err != nil {
		return httpx.ToKratosError(s.log, err)
	}
	return httpx.WriteProto(ctx, http.StatusCreated, resp)
}

func (s *Service) httpListSubjects(ctx khttp.Context) error {
	resp, err := s.ListSubjects(ctx.Request().Context(), &academicv1.ListSubjectsRequest{})
	if err != nil {
		return httpx.ToKratosError(s.log, err)
	}
	return httpx.WriteProto(ctx, http.StatusOK, resp)
}

func (s *Service) httpCreateSubject(ctx khttp.Context) error {
	var req academicv1.CreateSubjectRequest
	if err := httpx.DecodeProto(ctx.Request(), &req); err != nil {
		return httpx.ToKratosError(s.log, err)
	}
	resp, err := s.CreateSubject(ctx.Request().Context(), &req)
	if err != nil {
		return httpx.ToKratosError(s.log, err)
	}
	return httpx.WriteProto(ctx, http.StatusCreated, resp)
}

func (s *Service) httpUpdateSubject(ctx khttp.Context) error {
	var req academicv1.UpdateSubjectRequest
	if err := httpx.DecodeProto(ctx.Request(), &req); err != nil {
		return httpx.ToKratosError(s.log, err)
	}
	req.Id = ctx.Vars().Get("id")
	resp, err := s.UpdateSubject(ctx.Request().Context(), &req)
	if err != nil {
		return httpx.ToKratosError(s.log, err)
	}
	return httpx.WriteProto(ctx, http.StatusOK, resp)
}

func (s *Service) httpListClasses(ctx khttp.Context) error {
	req := &academicv1.ListClassesRequest{
		AcademicYearId: ctx.Query().Get("academic_year_id"),
		SchoolId:       ctx.Query().Get("school_id"),
	}
	resp, err := s.ListClasses(ctx.Request().Context(), req)
	if err != nil {
		return httpx.ToKratosError(s.log, err)
	}
	return httpx.WriteProto(ctx, http.StatusOK, resp)
}

func (s *Service) httpGetClass(ctx khttp.Context) error {
	resp, err := s.GetClass(ctx.Request().Context(), &academicv1.GetClassRequest{Id: ctx.Vars().Get("id")})
	if err != nil {
		return httpx.ToKratosError(s.log, err)
	}
	return httpx.WriteProto(ctx, http.StatusOK, resp)
}

func (s *Service) httpCreateClass(ctx khttp.Context) error {
	var req academicv1.CreateClassRequest
	if err := httpx.DecodeProto(ctx.Request(), &req); err != nil {
		return httpx.ToKratosError(s.log, err)
	}
	resp, err := s.CreateClass(ctx.Request().Context(), &req)
	if err != nil {
		return httpx.ToKratosError(s.log, err)
	}
	return httpx.WriteProto(ctx, http.StatusCreated, resp)
}

func (s *Service) httpUpdateClass(ctx khttp.Context) error {
	var req academicv1.UpdateClassRequest
	if err := httpx.DecodeProto(ctx.Request(), &req); err != nil {
		return httpx.ToKratosError(s.log, err)
	}
	req.Id = ctx.Vars().Get("id")
	resp, err := s.UpdateClass(ctx.Request().Context(), &req)
	if err != nil {
		return httpx.ToKratosError(s.log, err)
	}
	return httpx.WriteProto(ctx, http.StatusOK, resp)
}

func (s *Service) httpDeleteClass(ctx khttp.Context) error {
	resp, err := s.DeleteClass(ctx.Request().Context(), &academicv1.DeleteClassRequest{Id: ctx.Vars().Get("id")})
	if err != nil {
		return httpx.ToKratosError(s.log, err)
	}
	return httpx.WriteProto(ctx, http.StatusOK, resp)
}

func (s *Service) httpCopyClassStructure(ctx khttp.Context) error {
	var req academicv1.CopyClassStructureRequest
	if err := httpx.DecodeProto(ctx.Request(), &req); err != nil {
		return httpx.ToKratosError(s.log, err)
	}
	resp, err := s.CopyClassStructure(ctx.Request().Context(), &req)
	if err != nil {
		return httpx.ToKratosError(s.log, err)
	}
	return httpx.WriteProto(ctx, http.StatusCreated, resp)
}

func (s *Service) httpUpsertClassSubject(ctx khttp.Context) error {
	var req academicv1.UpsertClassSubjectRequest
	if err := httpx.DecodeProto(ctx.Request(), &req); err != nil {
		return httpx.ToKratosError(s.log, err)
	}
	req.ClassId = ctx.Vars().Get("class_id")
	resp, err := s.UpsertClassSubject(ctx.Request().Context(), &req)
	if err != nil {
		return httpx.ToKratosError(s.log, err)
	}
	return httpx.WriteProto(ctx, http.StatusOK, resp)
}

func (s *Service) httpUpdateClassSubject(ctx khttp.Context) error {
	var req academicv1.UpdateClassSubjectRequest
	if err := httpx.DecodeProto(ctx.Request(), &req); err != nil {
		return httpx.ToKratosError(s.log, err)
	}
	req.ClassId = ctx.Vars().Get("class_id")
	req.SubjectId = ctx.Vars().Get("subject_id")
	resp, err := s.UpdateClassSubject(ctx.Request().Context(), &req)
	if err != nil {
		return httpx.ToKratosError(s.log, err)
	}
	return httpx.WriteProto(ctx, http.StatusOK, resp)
}

func (s *Service) httpListTimetableSlots(ctx khttp.Context) error {
	req := &academicv1.ListTimetableSlotsRequest{
		ClassId:        ctx.Query().Get("class_id"),
		SchoolId:       ctx.Query().Get("school_id"),
		AcademicYearId: ctx.Query().Get("academic_year_id"),
		SemesterId:     ctx.Query().Get("semester_id"),
		TeacherId:      ctx.Query().Get("teacher_id"),
	}
	resp, err := s.ListTimetableSlots(ctx.Request().Context(), req)
	if err != nil {
		return httpx.ToKratosError(s.log, err)
	}
	return httpx.WriteProto(ctx, http.StatusOK, resp)
}

func (s *Service) httpCreateTimetableSlot(ctx khttp.Context) error {
	var req academicv1.CreateTimetableSlotRequest
	if err := httpx.DecodeProto(ctx.Request(), &req); err != nil {
		return httpx.ToKratosError(s.log, err)
	}
	resp, err := s.CreateTimetableSlot(ctx.Request().Context(), &req)
	if err != nil {
		return httpx.ToKratosError(s.log, err)
	}
	return httpx.WriteProto(ctx, http.StatusCreated, resp)
}

func (s *Service) httpDeleteTimetableSlot(ctx khttp.Context) error {
	resp, err := s.DeleteTimetableSlot(ctx.Request().Context(), &academicv1.DeleteTimetableSlotRequest{Id: ctx.Vars().Get("id")})
	if err != nil {
		return httpx.ToKratosError(s.log, err)
	}
	return httpx.WriteProto(ctx, http.StatusOK, resp)
}

var _ = time.Now
