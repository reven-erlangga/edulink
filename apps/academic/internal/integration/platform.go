// Package integration contains external-service adapters (platform HTTP,
// object storage) and configurable threshold resolution.
package integration

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/edulink/academic/internal/shared/authctx"
)

// ErrUnavailable is returned when an optional external dependency is not configured.
var ErrUnavailable = errors.New("integration unavailable")

// ErrNotFound is returned when the platform reports 404.
var ErrNotFound = errors.New("integration not found")

// User is the platform user summary needed by academic features.
type User struct {
	ID       string   `json:"id"`
	Email    string   `json:"email"`
	FullName string   `json:"full_name"`
	Roles    []string `json:"roles"`
}

// Student is the platform student profile summary.
type Student struct {
	ID       string `json:"id"`
	UserID   string `json:"user_id"`
	NIS      string `json:"nis"`
	NISN     string `json:"nisn"`
	IsActive bool   `json:"is_active"`
}

// GeofenceClass is a class geofence entry from platform school settings.
type GeofenceClass struct {
	ClassID   string   `json:"class_id"`
	ClassName string   `json:"class_name"`
	RoomName  string   `json:"room_name"`
	Latitude  *float64 `json:"latitude"`
	Longitude *float64 `json:"longitude"`
	RadiusM   *int     `json:"radius_m"`
}

// SchoolGeofence is the school attendance geofence with class overrides.
type SchoolGeofence struct {
	SchoolID   string          `json:"school_id"`
	SchoolName string          `json:"school_name"`
	Latitude   *float64        `json:"latitude"`
	Longitude  *float64        `json:"longitude"`
	RadiusM    *int            `json:"radius_m"`
	Classes    []GeofenceClass `json:"classes"`
}

// PlatformClient is the interface-backed client for the platform service.
type PlatformClient interface {
	GetUser(ctx context.Context, id string) (*User, error)
	GetStudent(ctx context.Context, id string) (*Student, error)
	GetStudentByUser(ctx context.Context, userID string) (*Student, error)
	GetSetting(ctx context.Context, key string) (any, bool, error)
	GetSchoolGeofence(ctx context.Context, schoolID string) (*SchoolGeofence, error)
	// ListChildren returns student ids linked to the authenticated parent.
	// Platform resolves links from the forwarded caller token
	// (GET /api/v1/my-children), so parentUserID is informational only.
	ListChildren(ctx context.Context, parentUserID string) ([]string, error)
	// ListGuardianUserIDs resolves a student's linked guardian user ids
	// (students/{id}/guardians -> parents/{id}.user_id) for event fan-out.
	ListGuardianUserIDs(ctx context.Context, studentID string) ([]string, error)
}

// HTTPPlatformClient calls the platform service REST API, forwarding the
// caller's Bearer token.
type HTTPPlatformClient struct {
	baseURL string
	client  *http.Client
}

// NewHTTPPlatformClient builds a client. An empty baseURL yields an unavailable
// client that returns ErrUnavailable from every method.
func NewHTTPPlatformClient(baseURL string, timeout time.Duration) PlatformClient {
	baseURL = strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if timeout <= 0 {
		timeout = 3 * time.Second
	}
	if baseURL == "" {
		return unavailablePlatform{}
	}
	return &HTTPPlatformClient{baseURL: baseURL, client: &http.Client{Timeout: timeout}}
}

func (c *HTTPPlatformClient) do(ctx context.Context, path string, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+path, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")
	if identity, ok := authctx.FromContext(ctx); ok && identity.RawToken != "" {
		req.Header.Set("Authorization", "Bearer "+identity.RawToken)
	}
	resp, err := c.client.Do(req)
	if err != nil {
		return fmt.Errorf("platform request %s: %w", path, err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if err != nil {
		return fmt.Errorf("read platform response: %w", err)
	}
	if resp.StatusCode == http.StatusNotFound {
		return ErrNotFound
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("platform %s returned %d", path, resp.StatusCode)
	}
	if out != nil {
		if err := json.Unmarshal(body, out); err != nil {
			return fmt.Errorf("decode platform response: %w", err)
		}
	}
	return nil
}

// GetUser fetches a platform user by id.
func (c *HTTPPlatformClient) GetUser(ctx context.Context, id string) (*User, error) {
	var resp struct {
		User *User `json:"user"`
	}
	if err := c.do(ctx, "/api/v1/users/"+url.PathEscape(id), &resp); err != nil {
		return nil, err
	}
	if resp.User == nil {
		return nil, ErrNotFound
	}
	return resp.User, nil
}

// GetStudent fetches a platform student by id.
func (c *HTTPPlatformClient) GetStudent(ctx context.Context, id string) (*Student, error) {
	var resp struct {
		Student *Student `json:"student"`
	}
	if err := c.do(ctx, "/api/v1/students/"+url.PathEscape(id), &resp); err != nil {
		return nil, err
	}
	if resp.Student == nil {
		return nil, ErrNotFound
	}
	return resp.Student, nil
}

// GetStudentByUser fetches a platform student linked to a user id.
func (c *HTTPPlatformClient) GetStudentByUser(ctx context.Context, userID string) (*Student, error) {
	var resp struct {
		Student *Student `json:"student"`
	}
	if err := c.do(ctx, "/api/v1/students/by-user/"+url.PathEscape(userID), &resp); err != nil {
		return nil, err
	}
	if resp.Student == nil {
		return nil, ErrNotFound
	}
	return resp.Student, nil
}

// GetSetting fetches a platform setting value.
func (c *HTTPPlatformClient) GetSetting(ctx context.Context, key string) (any, bool, error) {
	var resp struct {
		Setting *struct {
			Value any `json:"value"`
		} `json:"setting"`
	}
	if err := c.do(ctx, "/api/v1/settings/"+url.PathEscape(key), &resp); err != nil {
		if errors.Is(err, ErrNotFound) {
			return nil, false, nil
		}
		return nil, false, err
	}
	if resp.Setting == nil {
		return nil, false, nil
	}
	return resp.Setting.Value, true, nil
}

// GetSchoolGeofence fetches the platform school/class attendance geofence.
func (c *HTTPPlatformClient) GetSchoolGeofence(ctx context.Context, schoolID string) (*SchoolGeofence, error) {
	var out SchoolGeofence
	if err := c.do(ctx, "/api/v1/school-settings/geofence/"+url.PathEscape(schoolID), &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// ListChildren returns the authenticated parent's children via platform
// GET /api/v1/my-children (identity comes from the forwarded caller token).
func (c *HTTPPlatformClient) ListChildren(ctx context.Context, _ string) ([]string, error) {
	var resp struct {
		Items []struct {
			StudentID string `json:"student_id"`
		} `json:"items"`
	}
	if err := c.do(ctx, "/api/v1/my-children", &resp); err != nil {
		return nil, err
	}
	out := make([]string, 0, len(resp.Items))
	for _, item := range resp.Items {
		if item.StudentID != "" {
			out = append(out, item.StudentID)
		}
	}
	return out, nil
}

// ListGuardianUserIDs resolves guardian user ids for a student via
// GET /api/v1/students/{id}/guardians then GET /api/v1/parents/{id}.
// Individual parent lookups that fail are skipped (best-effort fan-out).
func (c *HTTPPlatformClient) ListGuardianUserIDs(ctx context.Context, studentID string) ([]string, error) {
	var resp struct {
		Items []struct {
			GuardianID string `json:"guardian_id"`
		} `json:"items"`
	}
	if err := c.do(ctx, "/api/v1/students/"+url.PathEscape(studentID)+"/guardians", &resp); err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	out := []string{}
	for _, link := range resp.Items {
		if link.GuardianID == "" {
			continue
		}
		var presp struct {
			Parent *struct {
				UserIDCamel string `json:"userId"`
				UserIDSnake string `json:"user_id"`
			} `json:"parent"`
		}
		if err := c.do(ctx, "/api/v1/parents/"+url.PathEscape(link.GuardianID), &presp); err != nil || presp.Parent == nil {
			continue
		}
		uid := presp.Parent.UserIDCamel
		if uid == "" {
			uid = presp.Parent.UserIDSnake
		}
		if uid != "" && !seen[uid] {
			seen[uid] = true
			out = append(out, uid)
		}
	}
	return out, nil
}

// GuardianUserIDs is a best-effort wrapper: nil platform or any error yields
// no recipients, so notification fan-out never fails the originating write.
func GuardianUserIDs(ctx context.Context, platform PlatformClient, studentID string) []string {
	if platform == nil {
		return nil
	}
	ids, err := platform.ListGuardianUserIDs(ctx, studentID)
	if err != nil {
		return nil
	}
	return ids
}

type unavailablePlatform struct{}

func (unavailablePlatform) GetUser(context.Context, string) (*User, error) {
	return nil, ErrUnavailable
}
func (unavailablePlatform) GetStudent(context.Context, string) (*Student, error) {
	return nil, ErrUnavailable
}
func (unavailablePlatform) GetStudentByUser(context.Context, string) (*Student, error) {
	return nil, ErrUnavailable
}
func (unavailablePlatform) GetSetting(context.Context, string) (any, bool, error) {
	return nil, false, ErrUnavailable
}
func (unavailablePlatform) GetSchoolGeofence(context.Context, string) (*SchoolGeofence, error) {
	return nil, ErrUnavailable
}
func (unavailablePlatform) ListChildren(context.Context, string) ([]string, error) {
	return nil, ErrUnavailable
}

func (unavailablePlatform) ListGuardianUserIDs(context.Context, string) ([]string, error) {
	return nil, ErrUnavailable
}
