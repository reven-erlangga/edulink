/**
 * Post-login completion shared by password login, MFA verification, and
 * pending-enrollment completion: sets the session cookies with the surface
 * that issued the token, then lands the user — admins on the client
 * profile, teacher/education surfaces on their SPA via a one-time handoff
 * code in the URL fragment (docs/auth-bff-spa-unification.md).
 */
import { issueHandoff } from './handoff';
import { surfaceAppUrl, type Surface } from './hydra';
import {
  applyLoginCookies,
  applyNoStore,
  type LoginCookieJar,
  type LoginCookiePayload,
} from './session-cookies';

export interface LoginSuccessPayload extends LoginCookiePayload {
  role?: string;
  roles?: string[];
}

export function loginSurfaceFor(payload: LoginSuccessPayload): Surface {
  const roles = payload.roles ?? (payload.role ? [payload.role] : []);
  if (roles.includes('teacher')) return 'teacher';
  if (roles.includes('student') || roles.includes('parent')) return 'education';
  return 'client';
}

type RedirectFn = (url: string, status?: 300 | 301 | 302 | 303 | 304 | 307 | 308) => Response;

export function completeLoginSuccess(input: {
  cookies: LoginCookieJar;
  payload: LoginSuccessPayload;
  subdomain: string;
  request: Request;
  redirect: RedirectFn;
}): Response {
  const surface = loginSurfaceFor(input.payload);
  applyLoginCookies(input.cookies, input.payload, input.subdomain, surface);
  if (surface === 'teacher' || surface === 'education') {
    const code = issueHandoff(surface, input.payload.access_token, input.payload.expires_in ?? 900);
    const target = `${surfaceAppUrl(surface, new URL(input.request.url))}/auth/callback#handoff=${code}`;
    return applyNoStore(input.redirect(target, 303));
  }
  return applyNoStore(input.redirect('/settings/profile', 303));
}
