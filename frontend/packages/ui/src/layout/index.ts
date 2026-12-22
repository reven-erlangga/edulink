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

export { default as Stack } from './stack/Stack.svelte';
export { default as Grid } from './grid/Grid.svelte';
export { default as Split } from './split/Split.svelte';
export { default as Box } from './box/Box.svelte';
export { default as Container } from './container/Container.svelte';

export type {
  Spacing,
  Padding,
  ContainerWidth,
  SplitRatio,
} from './types';