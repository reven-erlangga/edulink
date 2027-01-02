// Unit test: single-flight + grace window refresh di BFF middleware.
// Bug: request paralel membawa cookie refresh yang sama -> rotasi ganda ->
// token lama terdeteksi reuse -> sesi dicabut massal.
// Jalankan: node --test tests/frontend/unit/   (atau: pnpm test:frontend)
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { createRefreshFlight } from '../../../frontend/client/src/lib/refresh-flight.ts';

function deferred() {
  let resolve;
  let reject;
  const promise = new Promise((res, rej) => {
    resolve = res;
    reject = rej;
  });
  return { promise, resolve, reject };
}

test('refresh paralel dengan token sama menukar SEKALI (single-flight, legacy + hydra)', async () => {
  for (const mode of ['legacy', 'hydra']) {
    const flight = createRefreshFlight({ graceMs: 10_000 });
    const gate = deferred();
    let calls = 0;
    const runner = async () => {
      calls += 1;
      await gate.promise;
      return { at: 'AT-NEW', rt: 'RT-NEW', expiresIn: 900 };
    };
    const pending = Array.from({ length: 8 }, () => flight.run(mode, 'RT-OLD', runner));
    gate.resolve();
    const results = await Promise.all(pending);
    assert.equal(calls, 1, `${mode}: upstream hanya boleh dipanggil sekali`);
    assert.ok(results.every((r) => r?.rt === 'RT-NEW' && r?.at === 'AT-NEW'), `${mode}: semua pemanggil menerima pasangan baru yang sama`);
  }
});

test('di dalam grace window token lama menerima pasangan hasil rotasi tanpa panggilan upstream baru', async () => {
  let now = 1_000_000;
  const flight = createRefreshFlight({ graceMs: 10_000, now: () => now });
  let calls = 0;
  const runner = async () => {
    calls += 1;
    return { at: `AT-${calls}`, rt: `RT-${calls}` };
  };
  const first = await flight.run('hydra', 'RT-OLD', runner);
  now += 9_999; // masih di dalam grace
  const second = await flight.run('hydra', 'RT-OLD', runner);
  assert.equal(calls, 1, 'grace tidak boleh memanggil upstream lagi');
  assert.deepEqual(second, first);
});

test('setelah grace lewat token lama dipresentasikan lagi ke upstream (reuse tetap terdeteksi)', async () => {
  let now = 1_000_000;
  const flight = createRefreshFlight({ graceMs: 10_000, now: () => now });
  let calls = 0;
  // Simulasi upstream dengan deteksi reuse: RT-OLD hanya valid sekali.
  let oldStillValid = true;
  const runner = async () => {
    calls += 1;
    if (!oldStillValid) return null; // reuse -> ditolak upstream
    oldStillValid = false;
    return { at: 'AT-NEW', rt: 'RT-NEW' };
  };
  const first = await flight.run('legacy', 'RT-OLD', runner);
  assert.equal(first.rt, 'RT-NEW');
  now += 10_001; // grace lewat
  const reuse = await flight.run('legacy', 'RT-OLD', runner);
  assert.equal(calls, 2, 'setelah grace upstream harus dipanggil lagi');
  assert.equal(reuse, null, 'reuse terdeteksi upstream -> null, bukan pasangan baru');
});

test('hasil gagal tidak di-grace-cache: panggilan berikutnya mencoba upstream lagi', async () => {
  const flight = createRefreshFlight({ graceMs: 10_000 });
  let calls = 0;
  const runner = async () => {
    calls += 1;
    return calls === 1 ? null : { at: 'AT-NEW', rt: 'RT-NEW' };
  };
  assert.equal(await flight.run('hydra', 'RT-OLD', runner), null);
  const retry = await flight.run('hydra', 'RT-OLD', runner);
  assert.equal(calls, 2);
  assert.equal(retry.rt, 'RT-NEW');
});

test('respons tanpa rotasi (rt baru === rt lama) tidak di-cache grace', async () => {
  const flight = createRefreshFlight({ graceMs: 10_000 });
  let calls = 0;
  const runner = async () => {
    calls += 1;
    return { at: `AT-${calls}`, rt: 'RT-SAME' };
  };
  const first = await flight.run('legacy', 'RT-SAME', runner);
  const second = await flight.run('legacy', 'RT-SAME', runner);
  assert.equal(calls, 2, 'tanpa rotasi panggilan berikutnya harus bebas menukar lagi');
  assert.notEqual(second.at, first.at);
});

test('token berbeda dan mode berbeda tidak saling berbagi flight', async () => {
  const flight = createRefreshFlight({ graceMs: 10_000 });
  let calls = 0;
  const runner = async () => {
    calls += 1;
    return { at: `AT-${calls}`, rt: `RT-NEW-${calls}` };
  };
  const [a, b, c] = await Promise.all([
    flight.run('hydra', 'RT-A', runner),
    flight.run('hydra', 'RT-B', runner),
    flight.run('legacy', 'RT-A', runner),
  ]);
  assert.equal(calls, 3);
  assert.equal(new Set([a.rt, b.rt, c.rt]).size, 3);
});
