/**
 * Post-login redirect target shared by password login and MFA verification
 * completion: teachers/students/parents land on their own app, admins on
 * the client profile. Pure URL selection — cookie setting lives in
 * session-cookies.ts `applyLoginCookies`.
 */

const TEACHER_APP_ENV =
  process.env.PUBLIC_TEACHER_APP_URL ??
  (import.meta.env as Record<string, string | undefined>).PUBLIC_TEACHER_APP_URL;
const EDUCATION_APP_ENV =
  process.env.PUBLIC_EDUCATION_APP_URL ??
  (import.meta.env as Record<string, string | undefined>).PUBLIC_EDUCATION_APP_URL;

function surfaceAppUrl(kind: 'teacher' | 'education', request: Request): string {
  const configured = kind === 'teacher' ? TEACHER_APP_ENV : EDUCATION_APP_ENV;
  if (configured) return configured;
  const url = new URL(request.url);
  const port = kind === 'teacher' ? '4323' : '4324';
  return `${url.protocol}//${url.hostname}:${port}/`;
}

export function loginSuccessTarget(
  payload: { role?: string; roles?: string[] },
  request: Request,
): string {
  const roles = payload.roles ?? (payload.role ? [payload.role] : []);
  if (roles.includes('teacher')) return surfaceAppUrl('teacher', request);
  if (roles.includes('student') || roles.includes('parent')) return surfaceAppUrl('education', request);
  return '/settings/profile';
}
