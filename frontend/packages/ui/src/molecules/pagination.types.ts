import type { ClassValue } from 'svelte/elements';

export interface PaginationProps {
  /** Halaman aktif saat ini (1-indexed) */
  page: number;
  /** Jumlah total item data */
  totalItems: number;
  /** Jumlah item per halaman */
  pageSize?: number;
  /** Jumlah nomor tetangga di kiri/kanan halaman aktif (default: 1) */
  siblingCount?: number;
  /** Tampilkan ringkasan teks "Menampilkan X-Y dari Z item" */
  showSummary?: boolean;
  /** Bahasa label ringkasan & tombol (default 'id'). */
  locale?: 'id' | 'en';
  /** Callback saat nomor halaman berganti */
  onPageChange?: (newPage: number) => void;
  class?: ClassValue;
}
