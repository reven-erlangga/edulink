/**
 * Tipe data untuk chart. Sengaja datar & serializable supaya bisa dikirim
 * dari Astro → island tanpa serializer.
 */

/** Satu batang: nilai utama + nilai sekunder (untuk stacked bar). */
export interface BarDatum {
  label: string;
  value: number;
  /** Nilai kedua untuk stacked (mis. "terkumpul" vs "belum terkumpul") */
  value2?: number;
  /** Tooltip tambahan */
  hint?: string;
}

/** Satu titik data untuk line/area chart. */
export interface LinePoint {
  label: string;
  value: number;
}

export interface LineSeries {
  name: string;
  /** Token warna Tailwind, mis. 'brand-500' */
  tone?: ChartTone;
  points: number[];
  /** Isi area di bawah garis */
  filled?: boolean;
}

/** Irisan donut. */
export interface DonutSlice {
  label: string;
  value: number;
  tone?: ChartTone;
  /** Persentase manual untuk label di luar (opsional) */
  displayValue?: string;
}

export type ChartTone =
  | 'brand'
  | 'success'
  | 'warning'
  | 'danger'
  | 'info'
  | 'accent'
  | 'violet'
  | 'neutral';

/** Format angka Bahasa Indonesia: 1.234 / 1,5 */
export function formatNumber(n: number): string {
  return new Intl.NumberFormat('id-ID').format(n);}