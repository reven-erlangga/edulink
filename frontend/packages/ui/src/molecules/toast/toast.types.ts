export type ToastType = 'success' | 'danger' | 'warning' | 'info';

export type ToastPosition =
  | 'top-right'
  | 'top-left'
  | 'top-center'
  | 'bottom-right'
  | 'bottom-left'
  | 'bottom-center';

export interface ToastAction {
  label: string;
  onClick?: () => void;
  /** Tampilkan sebagai tombol primer (selain itu ghost) */
  primary?: boolean;
}

export interface ToastItem {
  id: string;
  type?: ToastType;
  title: string;
  message?: string;
  /** ms sebelum tertutup otomatis; 0 = tetap tampil sampai ditutup */
  duration?: number;
  actions?: ToastAction[];
}
