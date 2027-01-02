import { test } from 'node:test';
import assert from 'node:assert/strict';
import {
  CSRF_COOKIE,
  authApiGuard,
  csrfCookieOptions,
  createCsrfToken,
  ensureCsrfToken,
  isAllowedAuthOrigin,
  validateAuthOrigin,
  validateCsrfPair,
} from '../../../frontend/client/src/lib/session-cookies.ts';

function fakeJar(initial = {}) {
  const store = new Map(Object.entries(initial));
  const setCalls = [];
  return {
    store,
    setCalls,
    get(name) {
      return store.has(name) ? { value: store.get(name) } : undefined;
    },
    set(name, value, opts) {
      store.set(name, value);
      setCalls.push([name, opts]);
    },
  };
}

test('CSRF token: dibuat acak, disimpan di cookie, dan dibandingkan constant-time', () => {
  const jar = fakeJar();
  const token = ensureCsrfToken(jar);
  assert.ok(token.length >= 32, 'token minimal 32 karakter');
  assert.equal(jar.store.get(CSRF_COOKIE), token);
  assert.equal(ensureCsrfToken(jar), token, 'token yang ada dipakai ulang');
  assert.equal(jar.setCalls.length, 1);
  const [, opts] = jar.setCalls[0];
  assert.equal(opts.httpOnly, true);
  assert.equal(opts.sameSite, 'lax');
  assert.equal(opts.path, '/');

  assert.equal(validateCsrfPair(token, token), true);
  assert.equal(validateCsrfPair(token, createCsrfToken()), false, 'token berbeda ditolak');
  assert.equal(validateCsrfPair(token, ''), false);
  assert.equal(validateCsrfPair(undefined, token), false);
  assert.equal(validateCsrfPair('short', 'short'), false, 'token terlalu pendek ditolak');
});

test('cookie CSRF memiliki secure di production', () => {
  const original = process.env.NODE_ENV;
  try {
    process.env.NODE_ENV = 'production';
    assert.equal(csrfCookieOptions().secure, true);
    process.env.NODE_ENV = 'development';
    assert.equal(csrfCookieOptions().secure, false);
  } finally {
    if (original === undefined) delete process.env.NODE_ENV;
    else process.env.NODE_ENV = original;
  }
  assert.equal(csrfCookieOptions({ secure: true }).secure, true);
});

test('Origin/Referer: cross-origin ditolak, same-origin dan origin terdaftar diterima', () => {
  const request = new Request('http://localhost:4321/api/auth/login', {
    method: 'POST',
    headers: { origin: 'http://localhost:4321' },
  });
  assert.equal(validateAuthOrigin(request, { production: false, allowedOrigins: [] }).ok, true);
  assert.equal(isAllowedAuthOrigin('https://evil.example', request, { production: false }), false);

  const evil = new Request('http://localhost:4321/api/auth/login', {
    method: 'POST',
    headers: { origin: 'https://evil.example' },
  });
  assert.deepEqual(validateAuthOrigin(evil, { production: false }), {
    ok: false,
    reason: 'ORIGIN_INVALID',
  });

  const evilReferer = new Request('http://localhost:4321/api/auth/login', {
    method: 'POST',
    headers: { referer: 'https://evil.example/form' },
  });
  assert.equal(validateAuthOrigin(evilReferer, { production: false }).reason, 'ORIGIN_INVALID');

  const nullOrigin = new Request('http://localhost:4321/api/auth/login', {
    method: 'POST',
    headers: { origin: 'null' },
  });
  assert.equal(validateAuthOrigin(nullOrigin, { production: false }).reason, 'ORIGIN_INVALID');

  const crossPortDev = new Request('http://localhost:4321/api/auth/login', {
    method: 'POST',
    headers: { origin: 'http://localhost:4323' },
  });
  assert.equal(validateAuthOrigin(crossPortDev, { production: false, allowedOrigins: [] }).ok, true);
  assert.equal(
    validateAuthOrigin(crossPortDev, { production: true, allowedOrigins: [] }).reason,
    'ORIGIN_INVALID',
    'localhost lintas port ditolak di production',
  );

  const teacherProd = new Request('https://app.edulink.id/api/auth/change-password', {
    method: 'POST',
    headers: { origin: 'https://teacher.edulink.id' },
  });
  assert.equal(
    validateAuthOrigin(teacherProd, {
      production: true,
      allowedOrigins: ['https://teacher.edulink.id'],
    }).ok,
    true,
  );
  assert.equal(
    validateAuthOrigin(teacherProd, {
      production: true,
      allowedOrigins: ['https://*.edulink.id'],
    }).ok,
    true,
  );
});

test('Origin/Referer: header hilang ditolak untuk request form, Bearer API dikecualikan', () => {
  const missing = new Request('http://localhost:4321/api/auth/logout', { method: 'POST' });
  assert.equal(validateAuthOrigin(missing, { production: false }).reason, 'ORIGIN_MISSING');

  const bearer = new Request('http://localhost:4321/api/auth/change-password', {
    method: 'POST',
    headers: { authorization: 'Bearer token-abc' },
  });
  assert.equal(validateAuthOrigin(bearer, { production: false }).ok, true);

  const refererOk = new Request('http://localhost:4321/api/auth/forgot-password', {
    method: 'POST',
    headers: { referer: 'http://localhost:4321/auth/forgot-password' },
  });
  assert.equal(validateAuthOrigin(refererOk, { production: false }).ok, true);
});

function guardContext({ pathname, method = 'POST', headers = {}, body, cookies = {} }) {
  const jar = fakeJar(cookies);
  const init = { method, headers: { ...headers } };
  if (body !== undefined) init.body = body;
  return {
    pathname,
    request: new Request(`http://localhost:4321${pathname}`, init),
    cookies: jar,
  };
}

test('guard auth API: state-changing via GET ditolak 405 dan no-store', async () => {
  for (const pathname of ['/api/auth/logout', '/api/auth/login', '/api/hydra/login']) {
    const res = await authApiGuard(guardContext({ pathname, method: 'GET' }));
    assert.ok(res, `${pathname} GET harus ditolak`);
    assert.equal(res.status, 405);
    assert.equal((await res.json()).reason, 'METHOD_NOT_ALLOWED');
    assert.match(res.headers.get('cache-control') ?? '', /no-store/);
  }
  for (const pathname of ['/api/auth/callback', '/api/auth/hydra/start', '/api/auth/sessions', '/api/auth/password-policy']) {
    const res = await authApiGuard(guardContext({ pathname, method: 'GET' }));
    assert.equal(res, null, `${pathname} GET tetap diizinkan`);
  }
});

test('guard auth API: cross-origin ditolak sebelum CSRF, token CSRF form wajib', async () => {
  const token = createCsrfToken();
  const form = new URLSearchParams({ _csrf: token, identifier: 'owner@demo.sch.id' }).toString();
  const cross = await authApiGuard(
    guardContext({
      pathname: '/api/auth/login',
      headers: { origin: 'https://evil.example', 'content-type': 'application/x-www-form-urlencoded' },
      body: form,
      cookies: { [CSRF_COOKIE]: token },
    }),
  );
  assert.equal(cross?.status, 403);
  assert.equal((await cross.json()).reason, 'ORIGIN_INVALID');

  const noCsrf = await authApiGuard(
    guardContext({
      pathname: '/api/auth/login',
      headers: { origin: 'http://localhost:4321', 'content-type': 'application/x-www-form-urlencoded' },
      body: 'identifier=owner%40demo.sch.id',
      cookies: { [CSRF_COOKIE]: token },
    }),
  );
  assert.equal(noCsrf?.status, 403);
  assert.equal((await noCsrf.json()).reason, 'CSRF_INVALID');

  const okForm = await authApiGuard(
    guardContext({
      pathname: '/api/auth/login',
      headers: { origin: 'http://localhost:4321', 'content-type': 'application/x-www-form-urlencoded' },
      body: form,
      cookies: { [CSRF_COOKIE]: token },
    }),
  );
  assert.equal(okForm, null);
});

test('guard auth API: Bearer dan JSON reset publik dikecualikan dari CSRF', async () => {
  const bearer = await authApiGuard(
    guardContext({
      pathname: '/api/auth/change-password',
      headers: {
        origin: 'http://localhost:4323',
        authorization: 'Bearer abc',
        'content-type': 'application/json',
      },
      body: JSON.stringify({ oldPassword: 'a', newPassword: 'b' }),
    }),
  );
  assert.equal(bearer, null);

  const resetJson = await authApiGuard(
    guardContext({
      pathname: '/api/auth/forgot-password',
      headers: {
        origin: 'http://localhost:4324',
        'content-type': 'application/json',
      },
      body: JSON.stringify({ identifier: 'student@demo.sch.id', tenant: 'demo' }),
    }),
  );
  assert.equal(resetJson, null);
});

test('guard auth API: endpoint BFF SPA (handoff/refresh/csrf) terdaftar dengan benar', async () => {
  // GET pada POST-only endpoints ditolak 405.
  for (const pathname of ['/api/auth/handoff', '/api/auth/refresh']) {
    const res = await authApiGuard(guardContext({ pathname, method: 'GET' }));
    assert.equal(res?.status, 405, `${pathname} GET harus 405`);
  }
  // GET /api/auth/csrf (penerbit token) tetap diizinkan.
  assert.equal(
    await authApiGuard(guardContext({ pathname: '/api/auth/csrf', method: 'GET' })),
    null,
  );

  // Handoff: JSON dikecualikan dari CSRF (code adalah kredensial), Origin tetap dicek.
  const handoff = await authApiGuard(
    guardContext({
      pathname: '/api/auth/handoff',
      headers: { origin: 'http://localhost:4323', 'content-type': 'application/json' },
      body: JSON.stringify({ code: 'x', surface: 'teacher' }),
    }),
  );
  assert.equal(handoff, null);
  const handoffBadOrigin = await authApiGuard(
    guardContext({
      pathname: '/api/auth/handoff',
      headers: { origin: 'https://evil.example', 'content-type': 'application/json' },
      body: JSON.stringify({ code: 'x', surface: 'teacher' }),
    }),
  );
  assert.equal((await handoffBadOrigin.json()).reason, 'ORIGIN_INVALID');

  // Refresh: POST credentialed wajib CSRF; dengan header x-csrf-token lolos.
  const token = createCsrfToken();
  const noCsrf = await authApiGuard(
    guardContext({
      pathname: '/api/auth/refresh',
      headers: { origin: 'http://localhost:4323', 'content-type': 'application/json' },
      body: '{}',
      cookies: { [CSRF_COOKIE]: token },
    }),
  );
  assert.equal(noCsrf?.status, 403);
  assert.equal((await noCsrf.json()).reason, 'CSRF_INVALID');

  const withCsrf = await authApiGuard(
    guardContext({
      pathname: '/api/auth/refresh',
      headers: {
        origin: 'http://localhost:4323',
        'content-type': 'application/json',
        'x-csrf-token': token,
      },
      body: '{}',
      cookies: { [CSRF_COOKIE]: token },
    }),
  );
  assert.equal(withCsrf, null);
});
