import test from 'node:test';
import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import { fileURLToPath } from 'node:url';
import { dirname, join } from 'node:path';

const here = dirname(fileURLToPath(import.meta.url));

test('Proctor browser: deteksi tab/minimize, blur, fullscreen, copy/paste, pagehide (modul TS asli)', () => {
  const res = spawnSync(
    process.execPath,
    ['--experimental-strip-types', join(here, 'exam-proctor.harness.mjs')],
    { encoding: 'utf8', timeout: 20000 },
  );
  assert.equal(res.status, 0, `harness gagal:\n${res.stdout}\n${res.stderr}`);
  const out = JSON.parse(res.stdout.trim().split('\n').at(-1));
  assert.equal(out.ok, true);
  for (const ev of ['tab_hidden', 'tab_visible', 'window_blur', 'focus_return', 'fullscreen_enter', 'fullscreen_exit', 'copy', 'cut', 'paste', 'context_menu', 'print_attempt']) {
    assert.ok(out.detected.includes(ev), `event ${ev} terdeteksi`);
  }
  assert.ok(out.keepalive.includes('pagehide'), 'pagehide dikirim keepalive');
  assert.equal(out.listeners_after_stop, 0, 'semua listener dilepas saat stop');
});
