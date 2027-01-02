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
