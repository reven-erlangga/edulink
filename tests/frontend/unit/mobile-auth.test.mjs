// Unit test: alur auth SPA guru/siswa (bug "login pertama me-refresh,
// login kedua baru berhasil" di surface Framework7).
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
  location: { search: '?code=code-1&state=state-1', origin: 'http://localhost:4323', href: '' },
};
globalThis.localStorage = memoryStorage();
globalThis.sessionStorage = memoryStorage({
  edulink_pkce_verifier: 'verifier-1',
  edulink_oauth_state: 'state-1',
});

let tokenCalls = 0;
let tokenOk = true;
globalThis.fetch = async () => {
  tokenCalls += 1;
  return {
    ok: tokenOk,
    status: tokenOk ? 200 : 401,
    json: async () => ({ access_token: 'AT', refresh_token: 'RT', id_token: 'ID', expires_in: 900 }),
  };
};

const { handleCallback, ensureSession, getTokens } = await import(
  '../../../frontend/packages/mobile-core/src/auth.ts'
);
const CONFIG = {
  issuer: 'http://localhost:4444',
  clientId: 'edulink-teacher',
  tenant: 'demo',
  redirectUri: 'http://localhost:4323/auth/callback',
};

test('handleCallback konkuren menukar code SEKALI (single-flight)', async () => {
  tokenCalls = 0;
  // Remount halaman callback Framework7 memanggil onMount dua kali;
  // penukaran kedua atas code sekali pakai selalu gagal di Hydra.
  const [a, b] = await Promise.all([handleCallback(CONFIG), handleCallback(CONFIG)]);
  assert.equal(tokenCalls, 1, 'endpoint token hanya boleh dipanggil sekali');
  assert.equal(a.accessToken, 'AT');
  assert.equal(b.accessToken, 'AT');
  assert.ok(getTokens(), 'token tersimpan setelah callback');
});

test('ensureSession: token kedaluwarsa diperbaiki lewat refresh', async () => {
  localStorage.setItem(
    'edulink_tokens',
    JSON.stringify({ accessToken: 'OLD', refreshToken: 'RT', expiresAt: Math.floor(Date.now() / 1000) - 10, tenant: 'demo' }),
  );
  tokenOk = true;
  assert.equal(await ensureSession(CONFIG), true);
  assert.equal(getTokens()?.accessToken, 'AT');
});

test('ensureSession: refresh ditolak -> sesi dibersihkan, pemanggil login ulang', async () => {
  localStorage.setItem(
    'edulink_tokens',
    JSON.stringify({ accessToken: 'OLD', refreshToken: 'RT', expiresAt: Math.floor(Date.now() / 1000) - 10, tenant: 'demo' }),
  );
  tokenOk = false;
  assert.equal(await ensureSession(CONFIG), false);
  assert.equal(getTokens(), null, 'token mati tidak boleh tertinggal (penyebab mount dengan sesi rusak)');
});

test('ensureSession: tanpa token -> false tanpa memanggil jaringan', async () => {
  localStorage.removeItem('edulink_tokens');
  const before = tokenCalls;
  assert.equal(await ensureSession(CONFIG), false);
  assert.equal(tokenCalls, before);
});
