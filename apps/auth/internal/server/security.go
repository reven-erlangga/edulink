package server

import (
	"encoding/json"
	"net/http"
	"net/url"
	"strings"

	khttp "github.com/go-kratos/kratos/v2/transport/http"
)

const noStoreCacheControl = "private, no-store, max-age=0"

// NewSecurityFilter enforces browser-hardening rules for the auth HTTP
// surface: no-store on every API response, Origin/Referer validation on
// state-changing auth requests, and 405 for state-changing auth endpoints
// reached through GET/HEAD.
func NewSecurityFilter(allowedOrigins []string) khttp.FilterFunc {
	origins := normalizeOrigins(allowedOrigins)
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if strings.HasPrefix(r.URL.Path, "/api/") {
				setNoStore(w.Header())
			}
			if isStateChangingAuthPath(r.URL.Path) && (r.Method == http.MethodGet || r.Method == http.MethodHead) {
				writeSecurityError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "metode tidak diizinkan; gunakan POST")
				return
			}
			if isUnsafeMethod(r.Method) && isAuthAPIPath(r.URL.Path) {
				if reason := validateRequestOrigin(r, origins); reason != "" {
					writeSecurityError(w, http.StatusForbidden, reason, "origin atau referer tidak diizinkan")
					return
				}
			}
			next.ServeHTTP(w, r)
		})
	}
}

// NewMethodNotAllowedHandler returns a JSON 405 handler for routes that only
// exist for another method (e.g. PUT/DELETE on POST-only auth routes).
func NewMethodNotAllowedHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		setNoStore(w.Header())
		writeSecurityError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "metode tidak diizinkan")
	})
}

func setNoStore(h http.Header) {
	h.Set("Cache-Control", noStoreCacheControl)
	h.Set("Pragma", "no-cache")
	h.Set("Expires", "0")
	h.Set("Vary", "Cookie")
}

func writeSecurityError(w http.ResponseWriter, status int, reason, message string) {
	setNoStore(w.Header())
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{
		"reason":  reason,
		"message": message,
	})
}

func isUnsafeMethod(method string) bool {
	switch method {
	case http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
		return true
	default:
		return false
	}
}

func isAuthAPIPath(path string) bool {
	return strings.HasPrefix(path, "/api/v1/auth/")
}

// readOnlyAuthPaths are the auth GET endpoints; any other auth path reached
// via GET/HEAD is state-changing or unknown and must not execute.
var readOnlyAuthPaths = map[string]bool{
	"/api/v1/auth/password-policy": true,
	"/api/v1/auth/me":              true,
	"/api/v1/auth/sessions":        true,
	"/api/v1/auth/mfa/status":      true,
	"/api/v1/auth/invitations":     true,
	"/api/v1/auth/users":           true,
	"/api/v1/auth/admin/users":     true,
}

func isStateChangingAuthPath(path string) bool {
	path = strings.TrimSuffix(path, "/")
	if !isAuthAPIPath(path) {
		return false
	}
	return !readOnlyAuthPaths[path]
}

type originPattern struct {
	scheme   string
	hostname string
	port     string
}

func normalizeOrigins(raw []string) []originPattern {
	out := make([]originPattern, 0, len(raw))
	for _, entry := range raw {
		if p, ok := parseOriginPattern(entry); ok {
			out = append(out, p)
		}
	}
	return out
}

func parseOriginPattern(raw string) (originPattern, bool) {
	trimmed := strings.TrimSpace(raw)
	idx := strings.Index(trimmed, "://")
	if idx <= 0 {
		return originPattern{}, false
	}
	scheme := strings.ToLower(trimmed[:idx])
	if scheme != "http" && scheme != "https" {
		return originPattern{}, false
	}
	rest := trimmed[idx+3:]
	if slash := strings.Index(rest, "/"); slash >= 0 {
		rest = rest[:slash]
	}
	rest = strings.ToLower(strings.TrimSpace(rest))
	if rest == "" {
		return originPattern{}, false
	}
	host := rest
	port := ""
	if colon := strings.LastIndex(rest, ":"); colon > 0 && strings.Index(rest, ":") == colon {
		host = rest[:colon]
		port = rest[colon+1:]
	}
	return originPattern{scheme: scheme, hostname: host, port: port}, true
}

func matchOriginPattern(candidate *url.URL, p originPattern) bool {
	scheme := strings.ToLower(candidate.Scheme)
	if scheme != p.scheme {
		return false
	}
	host := strings.ToLower(candidate.Hostname())
	port := candidate.Port()
	// Browser Origin headers omit default ports; compare effective ports.
	if port == "" {
		if scheme == "https" {
			port = "443"
		} else {
			port = "80"
		}
	}
	patternPort := p.port
	if patternPort == "" {
		if p.scheme == "https" {
			patternPort = "443"
		} else {
			patternPort = "80"
		}
	}
	if port != patternPort {
		return false
	}
	if strings.HasPrefix(p.hostname, "*.") {
		suffix := p.hostname[1:] // ".edulink.id"
		return strings.HasSuffix(host, suffix) && len(host) > len(suffix)
	}
	return host == p.hostname
}

func validateRequestOrigin(r *http.Request, allowed []originPattern) string {
	origin := strings.TrimSpace(r.Header.Get("Origin"))
	referer := strings.TrimSpace(r.Header.Get("Referer"))
	if origin != "" {
		if !isAllowedOrigin(origin, r.Host, allowed) {
			return "ORIGIN_INVALID"
		}
	}
	if referer != "" {
		u, err := url.Parse(referer)
		if err != nil || u.Scheme == "" || u.Host == "" {
			return "ORIGIN_INVALID"
		}
		refOrigin := strings.ToLower(u.Scheme) + "://" + u.Host
		if !isAllowedOrigin(refOrigin, r.Host, allowed) {
			return "ORIGIN_INVALID"
		}
	}
	// Neither header is present: allow server-to-server/internal callers.
	// Browser requests always carry Origin or Referer on unsafe methods.
	return ""
}

func isAllowedOrigin(raw, requestHost string, allowed []originPattern) bool {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Scheme == "" || u.Host == "" || u.User != nil {
		return false
	}
	if u.Path != "" && u.Path != "/" {
		return false
	}
	if u.RawQuery != "" || u.Fragment != "" {
		return false
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "http" && scheme != "https" {
		return false
	}
	if strings.EqualFold(u.Host, strings.TrimSpace(requestHost)) {
		return true
	}
	for _, pattern := range allowed {
		if matchOriginPattern(u, pattern) {
			return true
		}
	}
	return false
}
