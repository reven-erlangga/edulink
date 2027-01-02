// Unit test: auth SPA terpadu lewat BFF (docs/auth-bff-spa-unification.md).
// Token tidak lagi disimpan di localStorage: access token hanya di memori,
// refresh/logout selalu lewat BFF dengan cookie httpOnly + CSRF.
// Jalankan: node --test tests/frontend/unit/
import { test } from 'node:test';
import assert from 'node:assert/strict';

// --- Stub browser globals sebelum modul diimpor ---
function memoryStorage(initial = {}) {
  const map = new Map(Object.entries(initial));
  return {
    getItem: (k) => (map.has(k) ? map.get(k) : null),
    setItem: (k, v) => map.set(k, String(v)),
    removeItem: (k) => map.delete(k),
    _map: map,
  };
}
globalThis.window = {
  location: {
    hash: '',
    search: '',
    pathname: '/auth/callback',
    origin: 'http://localhost:4323',
    href: 'http://localhost:4323/auth/callback',
  },
  history: {
    replaceState: (_state, _title, url) => {
      globalThis.window.location.href = String(url);
    },
  },
};
globalThis.localStorage = memoryStorage();
globalThis.sessionStorage = memoryStorage();

let calls = [];
let refreshOk = true;
let handoffOk = true;
globalThis.fetch = async (url, init = {}) => {
  const href = String(url);
  calls.push({ url: href, init });
  const json = (body, ok = true, status = 200) => ({ ok, status, json: async () => body });
  if (href.endsWith('/api/auth/csrf')) return json({ csrfToken: 'csrf-1' });
  if (href.endsWith('/api/auth/handoff')) {
    return handoffOk ? json({ access_token: 'AT', expires_in: 900 }) : json({ reason: 'HANDOFF_INVALID' }, false, 401);
  }
  if (href.endsWith('/api/auth/refresh')) {
    return refreshOk ? json({ access_token: 'AT-REFRESHED', expires_in: 900 }) : json({ reason: 'TOKEN_INVALID' }, false, 401);
  }
  if (href.endsWith('/api/auth/logout')) {
    return json({ logout_url: 'http://localhost:4321/auth/login?loggedOut=1' });
  }
  return json({}, false, 404);
};

const { handleCallback, ensureSession, refreshTokens, logout, clearTokens, getTokens, getAccessToken } =
  await import('../../../frontend/packages/mobile-core/src/auth.ts');

const CONFIG = {
  bffUrl: 'http://localhost:4321',
  surface: 'teacher',
  tenant: 'demo',
};

function resetCalls() {
  calls = [];
}

function callsTo(path) {
  return calls.filter((c) => c.url.endsWith(path));
}

test('handleCallback menukar handoff SEKALI (single-flight) dan hanya menyimpan ke memori', async () => {
  clearTokens();
  resetCalls();
  window.location.hash = '#handoff=code-1&next=/attendance/checkin/9';
  window.location.pathname = '/auth/callback';

  const [a, b] = await Promise.all([handleCallback(CONFIG), handleCallback(CONFIG)]);

  assert.equal(callsTo('/api/auth/handoff').length, 1, 'code handoff hanya boleh ditukar sekali');
  assert.equal(a.accessToken, 'AT');
  assert.equal(b.accessToken, 'AT');
  assert.equal(a.next, '/attendance/checkin/9');
  const init = callsTo('/api/auth/handoff')[0].init;
  assert.equal(init.credentials, 'include', 'penukaran memakai cookie BFF');
  assert.equal(init.headers.authorization, undefined, 'tanpa Bearer dari storage');
  assert.deepEqual(JSON.parse(init.body), { code: 'code-1', surface: 'teacher' });

  assert.equal(getTokens()?.accessToken, 'AT', 'access token ada di memori');
  assert.equal(localStorage.getItem('edulink_tokens'), null, 'token TIDAK boleh di localStorage');
  assert.equal(sessionStorage.getItem('edulink_pkce_verifier'), null, 'tidak ada PKCE di sessionStorage');
});

test('ensureSession: token memori masih valid -> true tanpa jaringan', async () => {
  resetCalls();
  assert.equal(await ensureSession(CONFIG), true);
  assert.equal(calls.length, 0, 'tidak ada panggilan jaringan');
});

test('ensureSession setelah reload: refresh lewat BFF (cookie + CSRF)', async () => {
  clearTokens(); // simulasi reload: memori kosong, cookie BFF tetap ada
  resetCalls();
  refreshOk = true;

  assert.equal(await ensureSession(CONFIG), true);
  assert.equal(getTokens()?.accessToken, 'AT-REFRESHED');

  const refreshCalls = callsTo('/api/auth/refresh');
  assert.equal(refreshCalls.length, 1);
  assert.equal(refreshCalls[0].init.credentials, 'include');
  assert.equal(refreshCalls[0].init.headers['x-csrf-token'], 'csrf-1', 'CSRF double-submit dikirim');
  assert.equal(callsTo('/api/auth/csrf').length, 1, 'token CSRF diambil sekali');
});

test('ensureSession: refresh ditolak -> false dan memori bersih', async () => {
  clearTokens();
  resetCalls();
  refreshOk = false;
  try {
    assert.equal(await ensureSession(CONFIG), false);
    assert.equal(getTokens(), null);
  } finally {
    refreshOk = true;
  }
});

test('refreshTokens konkuren single-flight', async () => {
  clearTokens();
  resetCalls();
  const results = await Promise.all([refreshTokens(CONFIG), refreshTokens(CONFIG), refreshTokens(CONFIG)]);
  assert.equal(callsTo('/api/auth/refresh').length, 1);
  assert.ok(results.every((r) => r.accessToken === 'AT-REFRESHED'));
});

test('getAccessToken memakai memori tanpa jaringan bila masih valid', async () => {
  resetCalls();
  assert.equal(await getAccessToken(CONFIG), 'AT-REFRESHED');
  assert.equal(calls.length, 0);
});

test('handleCallback tanpa handoff di fragment ditolak', async () => {
  clearTokens();
  window.location.hash = '';
  await assert.rejects(() => handleCallback(CONFIG));
});

test('logout lewat BFF: cabut server, bersihkan memori, navigasi ke logout_url', async () => {
  await refreshTokens(CONFIG); // isi memori
  resetCalls();
  window.location.href = 'http://localhost:4323/';
  await logout(CONFIG);
  assert.equal(callsTo('/api/auth/logout').length, 1);
  assert.equal(callsTo('/api/auth/logout')[0].init.credentials, 'include');
  assert.equal(getTokens(), null, 'memori dibersihkan setelah logout');
  assert.equal(window.location.href, 'http://localhost:4321/auth/login?loggedOut=1');
});
