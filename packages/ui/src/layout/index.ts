/**
 * Layout primitives — fondasi "dijahit".
 *
 * LAYER: layout (bawah molecules/organisms)
 * Import: HANYA leaf components (atoms), tidak boleh import molecules/organisms.
 *
 * Aturan:
 * - Layout hanya mengatur space & flow. Tanpa warna, border, tipografi.
 * - Semua spacing dari token (types.ts), bukan pixel mentah.
 * - Mobile-first: default 1 kolom, breakpoint naik = multi kolom.
 */

export { default as Stack } from './Stack.svelte';
export { default as Grid } from './Grid.svelte';
export { default as Split } from './Split.svelte';
export { default as Box } from './Box.svelte';
export { default as Container } from './Container.svelte';

export type {
  Spacing,
  Padding,
  ContainerWidth,
  SplitRatio,
} from './types';