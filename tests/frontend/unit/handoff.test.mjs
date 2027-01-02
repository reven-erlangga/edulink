// Unit test: one-time handoff code store di BFF
// (docs/auth-bff-spa-unification.md). Code sekali pakai, hangus bila salah
// surface/kedaluwarsa, hanya hash-nya yang disimpan server-side.
// Jalankan: node --test tests/frontend/unit/
import { test } from 'node:test';
import assert from 'node:assert/strict';

const { issueHandoff, exchangeHandoff, HANDOFF_TTL_MS } = await import(
  '../../../frontend/client/src/lib/handoff.ts'
);

test('issue + exchange: code ditukar sekali menjadi access token', () => {
  const code = issueHandoff('teacher', 'AT-1', 900);
  assert.ok(code.length >= 32);
  assert.ok(!code.includes('AT-1'), 'code tidak boleh memuat access token');
  const exchanged = exchangeHandoff(code, 'teacher');
  assert.deepEqual(exchanged, { accessToken: 'AT-1', expiresIn: 900 });
  assert.equal(exchangeHandoff(code, 'teacher'), null, 'penukaran kedua harus gagal (sekali pakai)');
});

test('exchange dengan surface salah menghanguskan code', () => {
  const code = issueHandoff('education', 'AT-2', 900);
  assert.equal(exchangeHandoff(code, 'teacher'), null, 'surface tidak cocok ditolak');
  assert.equal(exchangeHandoff(code, 'education'), null, 'code sudah hangus setelah upaya salah surface');
});

test('code tidak dikenal dan code kosong ditolak', () => {
  assert.equal(exchangeHandoff('tidak-pernah-diterbitkan', 'teacher'), null);
  assert.equal(exchangeHandoff('', 'teacher'), null);
  assert.equal(exchangeHandoff('   ', 'client'), null);
});

test('code kedaluwarsa (TTL 60 detik) ditolak', () => {
  const realNow = Date.now;
  let now = realNow();
  Date.now = () => now;
  try {
    const code = issueHandoff('teacher', 'AT-3', 900);
    now += HANDOFF_TTL_MS + 1;
    assert.equal(exchangeHandoff(code, 'teacher'), null);
  } finally {
    Date.now = realNow;
  }
});

test('code berbeda menghasilkan record berbeda (tidak tertukar)', () => {
  const a = issueHandoff('teacher', 'AT-A', 900);
  const b = issueHandoff('teacher', 'AT-B', 300);
  assert.notEqual(a, b);
  assert.equal(exchangeHandoff(b, 'teacher')?.accessToken, 'AT-B');
  assert.equal(exchangeHandoff(a, 'teacher')?.accessToken, 'AT-A');
});
