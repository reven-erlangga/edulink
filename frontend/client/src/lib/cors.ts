/**
 * Server-only helper CORS untuk endpoint BFF publik/auth yang juga dipanggil
 * dari app guru (4323) dan education (4324) pada host tenant yang sama.
 * Tanpa credentials/cookie; Authorization Bearer dipakai untuk endpoint sesi.
 */
export function publicAuthCors(request: Request): Record<string, string> {
  const origin = request.headers.get('origin');
  if (!origin) return {};
  try {
    const u = new URL(origin);
    const host = u.hostname;
    const allowed =
      host === 'localhost' ||
      host === '127.0.0.1' ||
      host.endsWith('.localhost') ||
      host.endsWith('.edulink.id') ||
      host.endsWith('.edulink.com');
    if (!allowed) return {};
    return {
      'access-control-allow-origin': origin,
      'access-control-allow-methods': 'GET,POST,OPTIONS',
      'access-control-allow-headers': 'content-type,authorization',
      vary: 'Origin',
    };
  } catch {
    return {};
  }
}

export function jsonResponse(
  request: Request,
  body: unknown,
  status = 200,
): Response {
  return new Response(JSON.stringify(body), {
    status,
    headers: {
      'content-type': 'application/json',
      ...publicAuthCors(request),
    },
  });
}
