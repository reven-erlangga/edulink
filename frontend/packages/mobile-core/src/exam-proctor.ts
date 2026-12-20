/**
 * Detektor proctoring browser untuk CBT (plans/32).
 *
 * Sinyal yang terekam (semua dari API browser yang sah untuk halaman sendiri):
 * - visibilitychange → tab_hidden (ganti tab, minimize, app lain, lock screen)
 * - window blur/focus → window_blur / focus_return (alt-tab, jendela lain)
 * - fullscreenchange → fullscreen_exit / fullscreen_enter
 * - copy/cut/paste/contextmenu → upaya menyalin/menempel
 * - pagehide/beforeunload → keluar halaman
 *
 * Catatan jujur: browser tidak bisa MENCEGAH ganti tab/minimize dan tidak bisa
 * melihat layar lain; ini bukti untuk guru, bukan vonis. Event dikirim ke server
 * dan server yang menghitung pelanggaran + memicu auto-submit (debounce di server).
 */
import type { ExamProctorResult, ProctorEventType } from './cbt';

export interface ExamProctorPayload {
  questionId?: string | null;
  clientTs?: string;
  detail?: string;
}

export interface ExamProctorOptions {
  attemptId: string;
  proctoringEnabled: boolean;
  tabSwitchDetection: boolean;
  fullscreenRequired: boolean;
  blockCopyPaste: boolean;
  armDelayMs: number;
  getQuestionId?: () => string | null;
  onEvent?: (type: ProctorEventType) => void;
  onResult?: (result: ExamProctorResult) => void;
  onSendError?: (type: ProctorEventType, error: unknown) => void;
  onFullscreenChange?: (isFullscreen: boolean) => void;
  onReturnVisible?: () => void;
  send: (type: ProctorEventType, payload: ExamProctorPayload) => Promise<ExamProctorResult | null>;
  sendKeepalive?: (type: ProctorEventType, payload: ExamProctorPayload) => Promise<void>;
}

export interface ExamProctorHandle {
  /** Hentikan semua listener & timer (dipanggil saat submit / unmount). */
  stop: () => void;
  /** Apakah detektor sudah melewati masa arm (jeda awal setelah mulai). */
  isArmed: () => boolean;
  isActive: () => boolean;
  /** Minta fullscreen (harus dari user gesture). */
  requestFullscreen: () => Promise<boolean>;
}

export function isExamFullscreen(): boolean {
  if (typeof document === 'undefined') return false;
  return Boolean(document.fullscreenElement);
}

export async function requestExamFullscreen(element?: HTMLElement | null): Promise<boolean> {
  if (typeof document === 'undefined') return false;
  if (document.fullscreenElement) return true;
  const target = element ?? document.documentElement;
  try {
    const fn = target.requestFullscreen as ((opts?: FullscreenOptions) => Promise<void>) | undefined;
    if (!fn) return false;
    await fn.call(target, { navigationUI: 'hide' });
    return true;
  } catch {
    return false;
  }
}

export async function exitExamFullscreen(): Promise<void> {
  if (typeof document === 'undefined') return;
  if (!document.fullscreenElement) return;
  try {
    await document.exitFullscreen();
  } catch {
    /* ignore */
  }
}

export function startExamProctor(options: ExamProctorOptions): ExamProctorHandle {
  if (typeof window === 'undefined' || typeof document === 'undefined' || !options.proctoringEnabled) {
    return {
      stop: () => {},
      isArmed: () => false,
      isActive: () => false,
      requestFullscreen: () => requestExamFullscreen(),
    };
  }

  let active = true;
  let armed = false;
  let armTimer: number | null = null;
  const cleanups: Array<() => void> = [];

  const on = <K extends keyof WindowEventMap>(
    target: Window,
    type: K,
    handler: (ev: WindowEventMap[K]) => void,
  ): void => {
    target.addEventListener(type, handler);
    cleanups.push(() => target.removeEventListener(type, handler));
  };
  const onDoc = <K extends keyof DocumentEventMap>(
    target: Document,
    type: K,
    handler: (ev: DocumentEventMap[K]) => void,
  ): void => {
    target.addEventListener(type, handler);
    cleanups.push(() => target.removeEventListener(type, handler));
  };

  const payload = (detail?: string): ExamProctorPayload => ({
    questionId: options.getQuestionId?.() ?? null,
    clientTs: new Date().toISOString(),
    detail,
  });

  const emit = (type: ProctorEventType, detail?: string): void => {
    if (!active || !armed) return;
    const body = payload(detail);
    options.onEvent?.(type);
    try {
      void options.send(type, body)
        .then((res) => {
          if (active && res) options.onResult?.(res);
        })
        .catch((err) => {
          if (active) options.onSendError?.(type, err);
        });
    } catch (err) {
      options.onSendError?.(type, err);
    }
  };

  const emitKeepalive = (type: ProctorEventType): void => {
    if (!active) return;
    const body = payload();
    options.onEvent?.(type);
    const fn = options.sendKeepalive ?? options.send;
    try {
      void fn(type, body);
    } catch {
      /* best-effort */
    }
  };

  // Arm delay: hindari salah tuduh saat transisi fullscreen / navigasi awal.
  const delay = Math.max(0, Number(options.armDelayMs) || 0);
  armTimer = window.setTimeout(() => {
    if (active) armed = true;
  }, delay);

  // 1. Page Visibility: ganti tab, minimize, pindah aplikasi, layar terkunci.
  onDoc(document, 'visibilitychange', () => {
    if (document.visibilityState === 'hidden') {
      emit('tab_hidden');
    } else {
      emit('tab_visible');
      if (armed) options.onReturnVisible?.();
    }
  });

  // 2. Fokus jendela: alt-tab / jendela lain / address bar.
  on(window, 'blur', () => emit('window_blur'));
  on(window, 'focus', () => emit('focus_return'));

  // 3. Fullscreen: keluar layar penuh.
  onDoc(document, 'fullscreenchange', () => {
    const fs = Boolean(document.fullscreenElement);
    emit(fs ? 'fullscreen_enter' : 'fullscreen_exit');
    options.onFullscreenChange?.(fs);
  });

  // 4. Clipboard: blokir + catat copy/cut/paste bila exam.block_copy_paste.
  onDoc(document, 'copy', (ev) => {
    if (!active) return;
    if (options.blockCopyPaste) {
      ev.preventDefault();
      try {
        ev.clipboardData?.setData('text/plain', '');
      } catch {
        /* ignore */
      }
      emit('copy');
    }
  });
  onDoc(document, 'cut', (ev) => {
    if (!active) return;
    if (options.blockCopyPaste) {
      ev.preventDefault();
      emit('cut');
    }
  });
  onDoc(document, 'paste', (ev) => {
    if (!active) return;
    if (options.blockCopyPaste) {
      ev.preventDefault();
      emit('paste');
    }
  });

  // 5. Klik kanan & shortcut cetak (log saja, tidak dihitung).
  onDoc(document, 'contextmenu', (ev) => {
    if (!active) return;
    ev.preventDefault();
    emit('context_menu');
  });
  onDoc(document, 'keydown', (ev) => {
    if (!active) return;
    const key = (ev.key || '').toLowerCase();
    if (key === 'printscreen') {
      emit('print_attempt', 'printscreen');
      return;
    }
    if ((ev.ctrlKey || ev.metaKey) && key === 'p') {
      ev.preventDefault();
      emit('print_attempt', 'ctrl+p');
    }
  });

  // 6. Keluar / tutup halaman: peringatan + event terakhir keepalive.
  on(window, 'beforeunload', (ev) => {
    if (!active) return;
    ev.preventDefault();
    ev.returnValue = '';
  });
  on(window, 'pagehide', () => {
    emitKeepalive('pagehide');
  });

  return {
    stop: () => {
      active = false;
      armed = false;
      if (armTimer !== null) {
        window.clearTimeout(armTimer);
        armTimer = null;
      }
      while (cleanups.length) {
        try { cleanups.pop()?.(); } catch { /* ignore */ }
      }
    },
    isArmed: () => armed,
    isActive: () => active,
    requestFullscreen: () => requestExamFullscreen(),
  };
}

/** Label singkat event untuk UI (dipetakan ke i18n di halaman ujian). */
export function proctorEventKey(type: string): string {
  switch (type) {
    case 'tab_hidden': return 'tab_hidden';
    case 'window_blur': return 'window_blur';
    case 'fullscreen_exit': return 'fullscreen_exit';
    case 'copy':
    case 'cut':
    case 'paste': return type;
    case 'pagehide': return 'pagehide';
    case 'print_attempt': return 'print_attempt';
    case 'context_menu': return 'context_menu';
    default: return 'other';
  }
}
