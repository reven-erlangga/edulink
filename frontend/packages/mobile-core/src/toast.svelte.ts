/**
 * Toast mobile-native — snackbar bawah yang ringan (non-blocking).
 *
 * Kapan dipakai:
 * - sukses aksi (simpan, kirim, unggah) → auto-dismiss singkat (~2.4 dtk)
 * - error aksi sementara (jaringan/unggah/penyimpanan tidak tersedia) → tampil lebih lama
 * - BUKAN untuk kegagalan muat halaman penuh / error validasi field (pakai state halaman/inline)
 *
 * Timer bisa dijeda saat hover/fokus (pauseToast/resumeToast) — progress bar ikut berhenti.
 */
export type ToastKind = 'success' | 'error' | 'warning' | 'info';

export interface ToastOptions {
  kind?: ToastKind;
  title: string;
  message?: string;
  /** ms; 0 = tetap tampil sampai ditutup/aksi. Default per jenis. */
  duration?: number;
  actionLabel?: string;
  onAction?: () => void;
}

export interface MobileToastItem {
  id: string;
  kind: ToastKind;
  title: string;
  message?: string;
  duration: number;
  /** Sisa waktu aktif (ms) sebelum ditutup otomatis. */
  remaining: number;
  paused: boolean;
  actionLabel?: string;
  onAction?: () => void;
}

const DEFAULT_DURATION: Record<ToastKind, number> = {
  success: 2400,
  info: 3000,
  warning: 3600,
  error: 4800,
};

const MAX_VISIBLE = 2;

/** State publik untuk host (Svelte 5 runes module). */
export const toastState = $state<{ items: MobileToastItem[] }>({ items: [] });

const timers = new Map<string, number>();
const startedAt = new Map<string, number>();
let seq = 0;

function clearTimer(id: string): void {
  const timer = timers.get(id);
  if (timer !== undefined) {
    clearTimeout(timer);
    timers.delete(id);
  }
}

function removeToast(id: string): void {
  clearTimer(id);
  startedAt.delete(id);
  toastState.items = toastState.items.filter((item) => item.id !== id);
}

function armTimer(item: MobileToastItem): void {
  clearTimer(item.id);
  if (item.duration <= 0 || item.paused || item.remaining <= 0 || typeof window === 'undefined') return;
  startedAt.set(item.id, Date.now());
  timers.set(
    item.id,
    window.setTimeout(() => removeToast(item.id), item.remaining),
  );
}

export function dismissToast(id: string): void {
  removeToast(id);
}

/** Jeda hitung mundur + progress bar (mis. saat toast di-hover atau difokus). */
export function pauseToast(id: string): void {
  const item = toastState.items.find((entry) => entry.id === id);
  if (!item || item.paused || item.duration <= 0) return;
  const started = startedAt.get(id);
  if (started !== undefined) {
    item.remaining = Math.max(0, item.remaining - (Date.now() - started));
    startedAt.delete(id);
  }
  clearTimer(id);
  item.paused = true;
}

/** Lanjutkan hitung mundur dari sisa waktu (progress bar ikut lanjut dari posisi semula). */
export function resumeToast(id: string): void {
  const item = toastState.items.find((entry) => entry.id === id);
  if (!item || !item.paused) return;
  item.paused = false;
  if (item.duration <= 0) return;
  if (item.remaining <= 0) {
    removeToast(id);
    return;
  }
  armTimer(item);
}

export function clearToasts(): void {
  for (const id of timers.keys()) clearTimer(id);
  timers.clear();
  startedAt.clear();
  toastState.items = [];
}

export function showToast(input: string | ToastOptions): string {
  const opts: ToastOptions = typeof input === 'string' ? { title: input } : input;
  const kind: ToastKind = opts.kind ?? 'info';
  const title = opts.title.trim();
  if (!title) return '';
  const existing = toastState.items.find(
    (item) => item.kind === kind && item.title === title && (item.message ?? '') === (opts.message ?? ''),
  );
  if (existing) return existing.id;

  const duration = opts.duration ?? (opts.actionLabel ? Math.max(DEFAULT_DURATION[kind], 6000) : DEFAULT_DURATION[kind]);
  const item: MobileToastItem = {
    id: `toast-${Date.now()}-${++seq}`,
    kind,
    title,
    message: opts.message,
    duration,
    remaining: duration,
    paused: false,
    actionLabel: opts.actionLabel,
    onAction: opts.onAction,
  };
  const next = [...toastState.items, item];
  while (next.length > MAX_VISIBLE) {
    const dropped = next.shift();
    if (dropped) {
      clearTimer(dropped.id);
      startedAt.delete(dropped.id);
    }
  }
  toastState.items = next;
  armTimer(item);
  return item.id;
}

type ToastExtra = Omit<ToastOptions, 'kind' | 'title'>;

export const toast = {
  show: showToast,
  success(title: string, options: ToastExtra = {}): string {
    return showToast({ ...options, kind: 'success', title });
  },
  error(title: string, options: ToastExtra = {}): string {
    return showToast({ ...options, kind: 'error', title });
  },
  warning(title: string, options: ToastExtra = {}): string {
    return showToast({ ...options, kind: 'warning', title });
  },
  info(title: string, options: ToastExtra = {}): string {
    return showToast({ ...options, kind: 'info', title });
  },
  pause: pauseToast,
  resume: resumeToast,
  dismiss: dismissToast,
  clear: clearToasts,
};

/** Ambil pesan error yang ramah dari Error/ApiError/string untuk ditampilkan di toast. */
export function toastErrorMessage(error: unknown, fallback: string): string {
  if (error instanceof Error && error.message.trim()) return error.message.trim();
  if (typeof error === 'string' && error.trim()) return error.trim();
  return fallback;
}
