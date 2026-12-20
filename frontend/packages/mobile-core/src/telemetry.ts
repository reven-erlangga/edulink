/**
 * Pelaporan error client tanpa PII → backend /telemetry/client-error.
 * Fire-and-forget (sendBeacon/fetch keepalive), tidak pernah memblokir UI.
 */
const API_BASE = ((import.meta.env.VITE_API_URL as string | undefined) ?? 'http://localhost:8101/graphql').replace(/\/graphql$/, '');

export function reportClientError(message: string, stack?: string): void {
  try {
    const payload = JSON.stringify({
      message: String(message).slice(0, 300),
      stack: String(stack ?? '').slice(0, 1500),
      path: typeof window !== 'undefined' ? window.location.pathname : '',
    });
    const url = `${API_BASE}/telemetry/client-error`;
    if (typeof navigator !== 'undefined' && typeof navigator.sendBeacon === 'function') {
      navigator.sendBeacon(url, new Blob([payload], { type: 'application/json' }));
    } else {
      void fetch(url, { method: 'POST', headers: { 'content-type': 'application/json' }, body: payload, keepalive: true }).catch(() => {});
    }
  } catch {
    /* telemetry tidak boleh mengganggu aplikasi */
  }
}

export function initTelemetry(): void {
  if (typeof window === 'undefined') return;
  window.addEventListener('error', (event) => {
    reportClientError(event.message || 'window.error', event.error?.stack ?? '');
  });
  window.addEventListener('unhandledrejection', (event) => {
    const reason = event.reason;
    reportClientError(reason?.message ?? String(reason ?? 'unhandledrejection'), reason?.stack ?? '');
  });
}
