package biz

// MetricsRecorder receives counter events for auth security signals. The
// implementation must be safe for concurrent use. The default is a no-op so
// tests and embedded deployments remain unchanged.
type MetricsRecorder interface {
	LoginFailed(reason string)
	Lockout()
	RateLimited(scope string)
}

type noopMetrics struct{}

func (noopMetrics) LoginFailed(string) {}
func (noopMetrics) Lockout()           {}
func (noopMetrics) RateLimited(string) {}
