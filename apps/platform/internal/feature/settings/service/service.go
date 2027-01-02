// Package service exposes the settings feature over HTTP/JSON and gRPC.
package service

import (
	"context"
	"net/http"

	"github.com/go-kratos/kratos/v2/log"
	kgrpc "github.com/go-kratos/kratos/v2/transport/grpc"
	khttp "github.com/go-kratos/kratos/v2/transport/http"
	"google.golang.org/grpc"
	"google.golang.org/protobuf/types/known/structpb"

	platformv1 "github.com/edulink/platform/gen/platform/v1"
	"github.com/edulink/platform/internal/feature/settings/biz"
	"github.com/edulink/platform/internal/shared/apperr"
	"github.com/edulink/platform/internal/shared/grpcx"
	"github.com/edulink/platform/internal/shared/httpx"
	"github.com/edulink/platform/internal/shared/protoconv"
)

// Service implements SettingService over HTTP and gRPC.
type Service struct {
	uc  *biz.Usecase
	log *log.Helper
}

// New builds the settings service.
func New(uc *biz.Usecase, logger log.Logger) *Service {
	if logger == nil {
		logger = log.DefaultLogger
	}
	return &Service{uc: uc, log: log.NewHelper(logger)}
}

// RegisterHTTP mounts setting routes on the versioned API router.
func (s *Service) RegisterHTTP(r *khttp.Router) {
	r.POST("/settings", s.httpCreate)
	r.GET("/settings", s.httpList)
	r.GET("/settings/{key}", s.httpGet)
	r.PUT("/settings/{key}", s.httpUpdate)
	r.DELETE("/settings/{key}", s.httpDelete)
}

// RegisterGRPC registers the SettingService descriptor on a Kratos gRPC server.
func (s *Service) RegisterGRPC(srv *kgrpc.Server) {
	desc := &grpc.ServiceDesc{
		ServiceName: "edulink.platform.v1.SettingService",
		HandlerType: (*SettingServiceServer)(nil),
		Methods: []grpc.MethodDesc{
			grpcx.Method("CreateSetting", "/edulink.platform.v1.SettingService/CreateSetting",
				func(ctx context.Context, req *platformv1.CreateSettingRequest) (*platformv1.CreateSettingResponse, error) {
					return s.CreateSetting(ctx, req)
				}),
			grpcx.Method("GetSetting", "/edulink.platform.v1.SettingService/GetSetting",
				func(ctx context.Context, req *platformv1.GetSettingRequest) (*platformv1.GetSettingResponse, error) {
					return s.GetSetting(ctx, req)
				}),
			grpcx.Method("ListSettings", "/edulink.platform.v1.SettingService/ListSettings",
				func(ctx context.Context, req *platformv1.ListSettingsRequest) (*platformv1.ListSettingsResponse, error) {
					return s.ListSettings(ctx, req)
				}),
			grpcx.Method("UpdateSetting", "/edulink.platform.v1.SettingService/UpdateSetting",
				func(ctx context.Context, req *platformv1.UpdateSettingRequest) (*platformv1.UpdateSettingResponse, error) {
					return s.UpdateSetting(ctx, req)
				}),
			grpcx.Method("DeleteSetting", "/edulink.platform.v1.SettingService/DeleteSetting",
				func(ctx context.Context, req *platformv1.DeleteSettingRequest) (*platformv1.DeleteSettingResponse, error) {
					return s.DeleteSetting(ctx, req)
				}),
		},
		Streams:  []grpc.StreamDesc{},
		Metadata: "platform/v1/platform.proto",
	}
	srv.RegisterService(desc, s)
}

// CreateSetting creates a typed setting.
func (s *Service) CreateSetting(ctx context.Context, req *platformv1.CreateSettingRequest) (*platformv1.CreateSettingResponse, error) {
	raw, err := protoconv.ValueToRaw(req.GetValue())
	if err != nil {
		return nil, apperr.Validation("value setting tidak valid")
	}
	setting, err := s.uc.Create(ctx, biz.CreateInput{
		Key:         req.GetKey(),
		Module:      req.GetModule(),
		Name:        req.GetName(),
		Description: req.GetDescription(),
		Value:       raw,
		Type:        typeFromProto(req.GetType()),
	})
	if err != nil {
		return nil, err
	}
	return &platformv1.CreateSettingResponse{Setting: toProtoSetting(setting)}, nil
}

// GetSetting returns a setting by key.
func (s *Service) GetSetting(ctx context.Context, req *platformv1.GetSettingRequest) (*platformv1.GetSettingResponse, error) {
	setting, err := s.uc.Get(ctx, req.GetKey())
	if err != nil {
		return nil, err
	}
	return &platformv1.GetSettingResponse{Setting: toProtoSetting(setting)}, nil
}

// ListSettings returns filtered settings.
func (s *Service) ListSettings(ctx context.Context, req *platformv1.ListSettingsRequest) (*platformv1.ListSettingsResponse, error) {
	out, err := s.uc.List(ctx, biz.ListInput{
		Search:   req.GetSearch(),
		Page:     int(req.GetPage()),
		PageSize: int(req.GetPageSize()),
	})
	if err != nil {
		return nil, err
	}
	resp := &platformv1.ListSettingsResponse{
		Items:    make([]*platformv1.Setting, 0, len(out.Items)),
		Page:     int32(out.Page),
		PageSize: int32(out.PageSize),
		Total:    out.Total,
	}
	for _, item := range out.Items {
		resp.Items = append(resp.Items, toProtoSetting(item))
	}
	return resp, nil
}

// UpdateSetting replaces mutable setting fields.
func (s *Service) UpdateSetting(ctx context.Context, req *platformv1.UpdateSettingRequest) (*platformv1.UpdateSettingResponse, error) {
	raw, err := protoconv.ValueToRaw(req.GetValue())
	if err != nil {
		return nil, apperr.Validation("value setting tidak valid")
	}
	setting, err := s.uc.Update(ctx, biz.UpdateInput{
		Key:         req.GetKey(),
		Module:      req.GetModule(),
		Name:        req.GetName(),
		Description: req.GetDescription(),
		Value:       raw,
		Type:        typeFromProto(req.GetType()),
	})
	if err != nil {
		return nil, err
	}
	return &platformv1.UpdateSettingResponse{Setting: toProtoSetting(setting)}, nil
}

// DeleteSetting removes a setting.
func (s *Service) DeleteSetting(ctx context.Context, req *platformv1.DeleteSettingRequest) (*platformv1.DeleteSettingResponse, error) {
	if err := s.uc.Delete(ctx, req.GetKey()); err != nil {
		return nil, err
	}
	return &platformv1.DeleteSettingResponse{Key: req.GetKey()}, nil
}

func (s *Service) httpCreate(ctx khttp.Context) error {
	var req platformv1.CreateSettingRequest
	if err := httpx.DecodeProto(ctx.Request(), &req); err != nil {
		return httpx.ToKratosError(s.log, err)
	}
	resp, err := s.CreateSetting(ctx.Request().Context(), &req)
	if err != nil {
		return httpx.ToKratosError(s.log, err)
	}
	return httpx.WriteProto(ctx, http.StatusCreated, resp)
}

func (s *Service) httpList(ctx khttp.Context) error {
	req := &platformv1.ListSettingsRequest{
		Page:     httpx.QueryInt(ctx, "page"),
		PageSize: httpx.QueryInt(ctx, "page_size"),
		Search:   ctx.Query().Get("search"),
	}
	resp, err := s.ListSettings(ctx.Request().Context(), req)
	if err != nil {
		return httpx.ToKratosError(s.log, err)
	}
	return httpx.WriteProto(ctx, http.StatusOK, resp)
}

func (s *Service) httpGet(ctx khttp.Context) error {
	resp, err := s.GetSetting(ctx.Request().Context(), &platformv1.GetSettingRequest{Key: ctx.Vars().Get("key")})
	if err != nil {
		return httpx.ToKratosError(s.log, err)
	}
	return httpx.WriteProto(ctx, http.StatusOK, resp)
}

func (s *Service) httpUpdate(ctx khttp.Context) error {
	var req platformv1.UpdateSettingRequest
	if err := httpx.DecodeProto(ctx.Request(), &req); err != nil {
		return httpx.ToKratosError(s.log, err)
	}
	req.Key = ctx.Vars().Get("key")
	resp, err := s.UpdateSetting(ctx.Request().Context(), &req)
	if err != nil {
		return httpx.ToKratosError(s.log, err)
	}
	return httpx.WriteProto(ctx, http.StatusOK, resp)
}

func (s *Service) httpDelete(ctx khttp.Context) error {
	resp, err := s.DeleteSetting(ctx.Request().Context(), &platformv1.DeleteSettingRequest{Key: ctx.Vars().Get("key")})
	if err != nil {
		return httpx.ToKratosError(s.log, err)
	}
	return httpx.WriteProto(ctx, http.StatusOK, resp)
}

func typeFromProto(v platformv1.SettingType) string {
	switch v {
	case platformv1.SettingType_SETTING_TYPE_JSON:
		return biz.TypeJSON
	case platformv1.SettingType_SETTING_TYPE_INT:
		return biz.TypeInt
	case platformv1.SettingType_SETTING_TYPE_BOOL:
		return biz.TypeBool
	case platformv1.SettingType_SETTING_TYPE_TEXT:
		return biz.TypeText
	case platformv1.SettingType_SETTING_TYPE_STRING:
		return biz.TypeString
	case platformv1.SettingType_SETTING_TYPE_FLOAT:
		return biz.TypeFloat
	default:
		return ""
	}
}

func typeToProto(v string) platformv1.SettingType {
	switch v {
	case biz.TypeJSON:
		return platformv1.SettingType_SETTING_TYPE_JSON
	case biz.TypeInt:
		return platformv1.SettingType_SETTING_TYPE_INT
	case biz.TypeBool:
		return platformv1.SettingType_SETTING_TYPE_BOOL
	case biz.TypeText:
		return platformv1.SettingType_SETTING_TYPE_TEXT
	case biz.TypeString:
		return platformv1.SettingType_SETTING_TYPE_STRING
	case biz.TypeFloat:
		return platformv1.SettingType_SETTING_TYPE_FLOAT
	default:
		return platformv1.SettingType_SETTING_TYPE_UNSPECIFIED
	}
}

func toProtoSetting(setting *biz.Setting) *platformv1.Setting {
	if setting == nil {
		return nil
	}
	value, _ := protoconv.RawToValue(setting.Value)
	if value == nil {
		value = structpb.NewNullValue()
	}
	description := make(map[string]string, len(setting.Description))
	for k, v := range setting.Description {
		description[k] = v
	}
	return &platformv1.Setting{
		Id:          setting.ID,
		Key:         setting.Key,
		Module:      setting.Module,
		Name:        setting.Name,
		Description: description,
		Value:       value,
		Type:        typeToProto(setting.Type),
		CreatedAt:   protoconv.Timestamp(setting.CreatedAt),
		UpdatedAt:   protoconv.Timestamp(setting.UpdatedAt),
	}
}

// SettingServiceServer is the gRPC service interface matching platform.proto.
type SettingServiceServer interface {
	CreateSetting(context.Context, *platformv1.CreateSettingRequest) (*platformv1.CreateSettingResponse, error)
	GetSetting(context.Context, *platformv1.GetSettingRequest) (*platformv1.GetSettingResponse, error)
	ListSettings(context.Context, *platformv1.ListSettingsRequest) (*platformv1.ListSettingsResponse, error)
	UpdateSetting(context.Context, *platformv1.UpdateSettingRequest) (*platformv1.UpdateSettingResponse, error)
	DeleteSetting(context.Context, *platformv1.DeleteSettingRequest) (*platformv1.DeleteSettingResponse, error)
}
