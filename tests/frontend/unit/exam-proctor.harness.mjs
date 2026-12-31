// Dijalankan oleh exam-proctor.test.mjs dengan `node --experimental-strip-types`.
// Menguji modul TS asli exam-proctor.ts dengan DOM tiruan (tanpa browser).
import assert from 'node:assert/strict';

class FakeTarget {
  constructor() { this.listeners = new Map(); }
  addEventListener(type, fn) {
    if (!this.listeners.has(type)) this.listeners.set(type, new Set());
    this.listeners.get(type).add(fn);
  }
  removeEventListener(type, fn) {
    this.listeners.get(type)?.delete(fn);
  }
  dispatch(type, init = {}) {
    const ev = {
      type,
      defaultPrevented: false,
      returnValue: undefined,
      preventDefault() { this.defaultPrevented = true; },
      ...init,
    };
    for (const fn of [...(this.listeners.get(type) ?? [])]) fn(ev);
    return ev;
  }
  count(type) { return this.listeners.get(type)?.size ?? 0; }
}

class FakeDocument extends FakeTarget {
  constructor() {
    super();
    this.visibilityState = 'visible';
    this.fullscreenElement = null;
    this.documentElement = { requestFullscreen: async () => {} };
  }
}

const fakeDocument = new FakeDocument();
const fakeWindow = new FakeTarget();
fakeWindow.setTimeout = setTimeout;
fakeWindow.clearTimeout = clearTimeout;
globalThis.window = fakeWindow;
globalThis.document = fakeDocument;

const { startExamProctor } = await import('../../../frontend/packages/mobile-core/src/exam-proctor.ts');
const sleep = (ms) => new Promise((r) => setTimeout(r, ms));

const sent = [];
const kept = [];
let returnVisible = 0;
const fullscreenStates = [];

// 1. Arm delay: event sebelum arm diabaikan.
const p = startExamProctor({
  attemptId: 'att-1',
  proctoringEnabled: true,
  tabSwitchDetection: true,
  fullscreenRequired: true,
  blockCopyPaste: true,
  armDelayMs: 30,
  onReturnVisible: () => { returnVisible += 1; },
  onFullscreenChange: (fs) => { fullscreenStates.push(fs); },
  send: async (type, payload) => { sent.push({ type, payload }); return null; },
  sendKeepalive: async (type, payload) => { kept.push({ type, payload }); },
});

fakeDocument.visibilityState = 'hidden';
fakeDocument.dispatch('visibilitychange');
assert.equal(sent.length, 0, 'event sebelum arm delay harus diabaikan');
assert.equal(p.isArmed(), false);
await sleep(45);
assert.equal(p.isArmed(), true, 'detektor aktif setelah arm delay');

// 2. Ganti tab / minimize / pindah aplikasi → visibilitychange hidden = tab_hidden
fakeDocument.visibilityState = 'hidden';
fakeDocument.dispatch('visibilitychange');
assert.equal(sent.at(-1).type, 'tab_hidden');
assert.equal(sent.at(-1).payload.questionId, null);
assert.ok(sent.at(-1).payload.clientTs, 'clientTs ISO dikirim');

// 3. Kembali ke halaman → tab_visible + onReturnVisible (sinkron status server)
fakeDocument.visibilityState = 'visible';
fakeDocument.dispatch('visibilitychange');
assert.equal(sent.at(-1).type, 'tab_visible');
assert.equal(returnVisible, 1, 'callback kembali terlihat dipanggil');

// 4. Jendela kehilangan fokus (alt-tab / jendela lain) dan kembali fokus
fakeWindow.dispatch('blur');
assert.equal(sent.at(-1).type, 'window_blur');
fakeWindow.dispatch('focus');
assert.equal(sent.at(-1).type, 'focus_return');

// 5. Fullscreen masuk/keluar
fakeDocument.fullscreenElement = {};
fakeDocument.dispatch('fullscreenchange');
assert.equal(sent.at(-1).type, 'fullscreen_enter');
assert.equal(fullscreenStates.at(-1), true);
fakeDocument.fullscreenElement = null;
fakeDocument.dispatch('fullscreenchange');
assert.equal(sent.at(-1).type, 'fullscreen_exit');
assert.equal(fullscreenStates.at(-1), false);

// 6. Copy / cut / paste diblokir + dicatat
let clip = '';
const copyEv = fakeDocument.dispatch('copy', {
  clipboardData: { setData: (_mime, val) => { clip = val; } },
});
assert.equal(copyEv.defaultPrevented, true, 'copy harus dicegah');
assert.equal(clip, '');
assert.equal(sent.at(-1).type, 'copy');
const cutEv = fakeDocument.dispatch('cut');
assert.equal(cutEv.defaultPrevented, true);
assert.equal(sent.at(-1).type, 'cut');
const pasteEv = fakeDocument.dispatch('paste');
assert.equal(pasteEv.defaultPrevented, true);
assert.equal(sent.at(-1).type, 'paste');

// 7. Klik kanan dicegah + dicatat (tidak dihitung server)
const ctxEv = fakeDocument.dispatch('contextmenu');
assert.equal(ctxEv.defaultPrevented, true);
assert.equal(sent.at(-1).type, 'context_menu');

// 8. Shortcut cetak → print_attempt; Ctrl+P dicegah
const printEv = fakeDocument.dispatch('keydown', { key: 'p', ctrlKey: true, metaKey: false });
assert.equal(printEv.defaultPrevented, true);
assert.equal(sent.at(-1).type, 'print_attempt');
fakeDocument.dispatch('keydown', { key: 'PrintScreen', ctrlKey: false, metaKey: false });
assert.equal(sent.at(-1).type, 'print_attempt');

// 9. beforeunload memberi peringatan; pagehide kirim keepalive
const beforeEv = fakeWindow.dispatch('beforeunload');
assert.equal(beforeEv.defaultPrevented, true, 'beforeunload harus memicu konfirmasi');
assert.equal(beforeEv.returnValue, '');
fakeWindow.dispatch('pagehide');
assert.equal(kept.at(-1).type, 'pagehide', 'pagehide dikirim via keepalive');

// 10. stop() melepas semua listener; event setelahnya tidak terkirim
const countBefore = sent.length;
assert.equal(p.isActive(), true);
p.stop();
assert.equal(p.isActive(), false);
assert.equal(fakeDocument.count('visibilitychange'), 0, 'listener visibility dilepas');
assert.equal(fakeWindow.count('blur'), 0, 'listener blur dilepas');
fakeDocument.visibilityState = 'hidden';
fakeDocument.dispatch('visibilitychange');
fakeWindow.dispatch('blur');
assert.equal(sent.length, countBefore, 'tidak ada event setelah stop');

// 11. proctoringEnabled=false → no-op (tidak memasang listener)
const pOff = startExamProctor({
  attemptId: 'att-2', proctoringEnabled: false, tabSwitchDetection: true,
  fullscreenRequired: false, blockCopyPaste: true, armDelayMs: 0,
  send: async () => null,
});
assert.equal(pOff.isActive(), false);
assert.equal(fakeDocument.count('visibilitychange'), 0);
pOff.stop();

// 12. blockCopyPaste=false → copy tidak dicegah
const sent2 = [];
const p2 = startExamProctor({
  attemptId: 'att-3', proctoringEnabled: true, tabSwitchDetection: true,
  fullscreenRequired: false, blockCopyPaste: false, armDelayMs: 0,
  send: async (type, payload) => { sent2.push({ type, payload }); return null; },
});
await sleep(10);
const copyEv2 = fakeDocument.dispatch('copy', { clipboardData: { setData: () => {} } });
assert.equal(copyEv2.defaultPrevented, false, 'copy tidak diblokir saat flag off');
assert.ok(!sent2.some((x) => x.type === 'copy'), 'copy tidak dikirim saat flag off');
p2.stop();

console.log(JSON.stringify({
  ok: true,
  detected: [...new Set(sent.map((x) => x.type))],
  keepalive: [...new Set(kept.map((x) => x.type))],
  listeners_after_stop: fakeDocument.count('visibilitychange'),
}));
