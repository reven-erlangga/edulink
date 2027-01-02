// Unit test: pembersihan cookie sesi (bug login→logout→login).
// Jalankan: node --test tests/frontend/unit/   (atau: pnpm test:unit)
import { test } from 'node:test';
import assert from 'node:assert/strict';
import {
  ALL_SESSION_COOKIES,
  AT_COOKIE,
  RT_COOKIE,
  SD_COOKIE,
  AUTH_SRC_COOKIE,
  AUTH_SURFACE_COOKIE,
  HYDRA_EXP_COOKIE,
  IDT_COOKIE,
  clearSessionCookies,
  applyNoStore,
  sessionCookieOptions,
  sessionCookieDomain,
  isProductionRuntime,
  SESSION_COOKIE_OPTIONS,
} from '../../../frontend/client/src/lib/session-cookies.ts';

test('daftar cookie sesi mencakup legacy + Hydra + PKCE semua surface', () => {
  for (const name of [AT_COOKIE, RT_COOKIE, SD_COOKIE, AUTH_SRC_COOKIE, AUTH_SURFACE_COOKIE, HYDRA_EXP_COOKIE, IDT_COOKIE]) {
    assert.ok(ALL_SESSION_COOKIES.includes(name), `${name} harus masuk daftar bersih logout`);
  }
  // Cookie PKCE/state/returnTo yang tertinggal dari alur SSO lama tidak boleh bertahan.
  for (const surface of ['client', 'teacher', 'education']) {
    assert.ok(ALL_SESSION_COOKIES.includes(`edulink_pkce_${surface}`), `pkce ${surface}`);
    assert.ok(ALL_SESSION_COOKIES.includes(`edulink_oauth_state_${surface}`), `state ${surface}`);
    assert.ok(ALL_SESSION_COOKIES.includes(`edulink_return_to_${surface}`), `returnTo ${surface}`);
  }
  assert.equal(new Set(ALL_SESSION_COOKIES).size, ALL_SESSION_COOKIES.length, 'tidak ada duplikat');
});

test('clearSessionCookies menghapus SETIAP cookie sesi dengan path /', () => {
  const deleted = [];
  const jar = { delete: (name, opts) => deleted.push([name, opts]) };
  clearSessionCookies(jar);
  assert.deepEqual(
    deleted.map(([n]) => n),
    [...ALL_SESSION_COOKIES],
  );
  assert.ok(deleted.every(([, opts]) => opts.path === '/'), 'identitas cookie (path) harus sama dengan saat di-set');
});

test('applyNoStore menandai respons auth tidak boleh di-cache', () => {
  const res = applyNoStore(new Response(null, { status: 303, headers: { location: '/auth/login' } }));
  assert.match(res.headers.get('cache-control') ?? '', /no-store/);
  assert.match(res.headers.get('vary') ?? '', /Cookie/);
});

test('opsi cookie auth terpusat: httpOnly, SameSite=Lax, path / dan secure di production', () => {
  const dev = sessionCookieOptions(60, { secure: false });
  assert.equal(dev.httpOnly, true);
  assert.equal(dev.sameSite, 'lax');
  assert.equal(dev.path, '/');
  assert.equal(dev.secure, false);
  assert.equal(dev.maxAge, 60);

  const prod = sessionCookieOptions(60, { secure: true });
  assert.equal(prod.secure, true, 'cookie secure wajib aktif di production');

  const original = process.env.NODE_ENV;
  try {
    process.env.NODE_ENV = 'production';
    assert.equal(isProductionRuntime(), true);
    assert.equal(sessionCookieOptions(3600).secure, true);
    assert.equal(SESSION_COOKIE_OPTIONS.secure, true);
    process.env.NODE_ENV = 'development';
    assert.equal(sessionCookieOptions(3600).secure, false);
    assert.equal(SESSION_COOKIE_OPTIONS.secure, false);
  } finally {
    if (original === undefined) delete process.env.NODE_ENV;
    else process.env.NODE_ENV = original;
  }
  assert.equal(isProductionRuntime({ NODE_ENV: 'production' }), true);
  assert.equal(isProductionRuntime({ NODE_ENV: 'development' }), false);
});

test('applyNoStore menambahkan Pragma dan Expires tanpa cache', () => {
  const res = applyNoStore(new Response('ok'));
  assert.match(res.headers.get('cache-control') ?? '', /no-store/);
  assert.equal(res.headers.get('pragma'), 'no-cache');
  assert.equal(res.headers.get('expires'), '0');
  assert.match(res.headers.get('vary') ?? '', /Cookie/);
});

test('domain cookie lintas-subdomain hanya dari env (default host-only)', () => {
  const original = process.env.AUTH_COOKIE_DOMAIN;
  try {
    delete process.env.AUTH_COOKIE_DOMAIN;
    delete process.env.PUBLIC_COOKIE_DOMAIN;
    assert.equal(sessionCookieDomain(), undefined, 'tanpa env cookie tetap host-only (dev)');
    assert.equal(sessionCookieOptions(60).domain, undefined);

    process.env.AUTH_COOKIE_DOMAIN = '.edulink.id';
    assert.equal(sessionCookieDomain(), '.edulink.id');
    assert.equal(sessionCookieOptions(60).domain, '.edulink.id');

    // Penghapusan cookie memakai domain yang sama agar ikut terhapus.
    const deleted = [];
    clearSessionCookies({ delete: (name, opts) => deleted.push([name, opts]) });
    assert.ok(deleted.every(([, opts]) => opts.domain === '.edulink.id' && opts.path === '/'));
  } finally {
    if (original === undefined) delete process.env.AUTH_COOKIE_DOMAIN;
    else process.env.AUTH_COOKIE_DOMAIN = original;
    delete process.env.PUBLIC_COOKIE_DOMAIN;
  }
});
