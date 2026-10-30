// @ts-check
/**
 * T-02 · Layout primitives
 *
 * Fondasi "dijahit". Semua layout di design system ini dibangun dari 5 primitif
 * ini — tidak ada CSS grid/position custom di komponen lain.
 *
 * Prinsip:
 * - Layout hanya mengatur **space & flow**. Tidak ada warna, border, atau tipografi.
 * - Semua spacing pakai token (`gap-4` dll), bukan angka pixel mentah.
 * - Mobile-first: default = 1 kolom, breakpoint naik = multi kolom.
 */

/** Gap → utility class. Dipakai Stack, Grid, Split. */
export type Spacing = 0 | 1 | 2 | 3 | 4 | 5 | 6 | 8 | 10 | 12;

/** Padding → utility class. */
export type Padding = 0 | 1 | 2 | 3 | 4 | 5 | 6 | 8;

export const SPACING: Record<Spacing, string> = {
  0: 'gap-0',
  1: 'gap-1',
  2: 'gap-2',
  3: 'gap-3',
  4: 'gap-4',
  5: 'gap-5',
  6: 'gap-6',
  8: 'gap-8',
  10: 'gap-10',
  12: 'gap-12',
};

export const PADDING: Record<Padding, string> = {
  0: 'p-0',
  1: 'p-1',
  2: 'p-2',
  3: 'p-3',
  4: 'p-4',
  5: 'p-5',
  6: 'p-6',
  8: 'p-8',
};

/** Lebar container yang tersedia. */
export type ContainerWidth = 'sm' | 'md' | 'lg' | 'xl' | 'full';

export const CONTAINER: Record<ContainerWidth, string> = {
  sm: 'max-w-2xl',
  md: 'max-w-4xl',
  lg: 'max-w-6xl',
  xl: 'max-w-7xl',
  full: 'max-w-full',
};

/** Lebar kolom untuk Split 2-kolom. */
export type SplitRatio = '1:1' | '1:2' | '2:1' | '1:3' | '3:1' | 'custom';