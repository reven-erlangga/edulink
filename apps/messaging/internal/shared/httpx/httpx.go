package httpx

import (
	"errors"
	"net/http"

	kratoserrors "github.com/go-kratos/kratos/v2/errors"
	"github.com/go-kratos/kratos/v2/log"

	"github.com/edulink/messaging/internal/shared/apperr"
)

func ToKratosError(logger *log.Helper, err error) error {
	var appErr *apperr.Error
	if errors.As(err, &appErr) {
		if appErr.Status >= http.StatusInternalServerError && logger != nil {
			logger.Errorf("messaging request failed code=%s status=%d: %v", appErr.Code, appErr.Status, err)
		}
		return kratoserrors.New(appErr.Status, appErr.Code, appErr.Message)
	}
	if logger != nil {
		logger.Errorf("unexpected messaging error: %v", err)
	}
	return kratoserrors.New(http.StatusInternalServerError, "INTERNAL", "terjadi kesalahan internal")
}
