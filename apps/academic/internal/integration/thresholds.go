package integration

import (
	"context"
	"strconv"
	"strings"

	"github.com/edulink/academic/internal/conf"
)

// Weights are report-card category weights resolved from config/platform.
type Weights struct {
	Daily   float64
	Midterm float64
	Final   float64
}

// Thresholds resolves business thresholds from platform settings with config
// fallback. Usecases only consume these resolved values.
type Thresholds interface {
	DefaultPassingGrade(ctx context.Context, orgID string) float64
	Weights(ctx context.Context, orgID string) Weights
	CompletenessMin(ctx context.Context, orgID string) float64
	MaxRemedialPerSubject(ctx context.Context, orgID string) int
	MaterialMaxUploadMB(ctx context.Context, orgID string) int64
	VideoSegmentSeconds(ctx context.Context, orgID string) int
}

// Resolver implements Thresholds over config defaults and platform settings.
type Resolver struct {
	cfg      conf.AcademicConfig
	platform PlatformClient
}

// NewResolver builds a threshold resolver.
func NewResolver(cfg conf.AcademicConfig, platform PlatformClient) *Resolver {
	if platform == nil {
		platform = unavailablePlatform{}
	}
	return &Resolver{cfg: cfg, platform: platform}
}

func (r *Resolver) raw(ctx context.Context, key string) (any, bool) {
	v, ok, err := r.platform.GetSetting(ctx, key)
	if err != nil || !ok {
		return nil, false
	}
	return v, true
}

func toFloat(v any) (float64, bool) {
	switch x := v.(type) {
	case float64:
		return x, true
	case float32:
		return float64(x), true
	case int:
		return float64(x), true
	case int64:
		return float64(x), true
	case string:
		f, err := strconv.ParseFloat(strings.TrimSpace(x), 64)
		return f, err == nil
	default:
		return 0, false
	}
}

func toInt(v any) (int, bool) {
	switch x := v.(type) {
	case float64:
		return int(x), true
	case int:
		return x, true
	case int64:
		return int(x), true
	case string:
		n, err := strconv.Atoi(strings.TrimSpace(x))
		return n, err == nil
	default:
		return 0, false
	}
}

// DefaultPassingGrade resolves assessment.default_passing_grade.
func (r *Resolver) DefaultPassingGrade(ctx context.Context, orgID string) float64 {
	if v, ok := r.raw(ctx, "assessment.default_passing_grade"); ok {
		if f, ok := toFloat(v); ok {
			return f
		}
	}
	return r.cfg.DefaultPassingGrade
}

// Weights resolves assessment.weight_{daily,midterm,final}.
func (r *Resolver) Weights(ctx context.Context, orgID string) Weights {
	out := Weights{Daily: r.cfg.WeightDaily, Midterm: r.cfg.WeightMidterm, Final: r.cfg.WeightFinal}
	if v, ok := r.raw(ctx, "assessment.weight_daily"); ok {
		if f, ok := toFloat(v); ok {
			out.Daily = f
		}
	}
	if v, ok := r.raw(ctx, "assessment.weight_midterm"); ok {
		if f, ok := toFloat(v); ok {
			out.Midterm = f
		}
	}
	if v, ok := r.raw(ctx, "assessment.weight_final"); ok {
		if f, ok := toFloat(v); ok {
			out.Final = f
		}
	}
	return out
}

// CompletenessMin resolves assessment.completeness_min.
func (r *Resolver) CompletenessMin(ctx context.Context, orgID string) float64 {
	if v, ok := r.raw(ctx, "assessment.completeness_min"); ok {
		if f, ok := toFloat(v); ok {
			return f
		}
	}
	return r.cfg.CompletenessMin
}

// MaxRemedialPerSubject resolves assessment.max_remedial_per_subject.
func (r *Resolver) MaxRemedialPerSubject(ctx context.Context, orgID string) int {
	if v, ok := r.raw(ctx, "assessment.max_remedial_per_subject"); ok {
		if n, ok := toInt(v); ok {
			return n
		}
	}
	return r.cfg.MaxRemedialPerSubject
}

// MaterialMaxUploadMB resolves storage.material_max_upload_mb.
func (r *Resolver) MaterialMaxUploadMB(ctx context.Context, orgID string) int64 {
	if v, ok := r.raw(ctx, "storage.material_max_upload_mb"); ok {
		if n, ok := toInt(v); ok && n > 0 {
			return int64(n)
		}
	}
	return r.cfg.MaterialMaxUploadMB
}

// VideoSegmentSeconds resolves the video HLS segment length.
func (r *Resolver) VideoSegmentSeconds(ctx context.Context, orgID string) int {
	return r.cfg.VideoSegmentSeconds
}
