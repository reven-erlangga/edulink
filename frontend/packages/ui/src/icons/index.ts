/**
 * Ikon — SVG path data, tanpa library eksternal.
 *
 * LAYER: atoms
 * Import: TIDAK BOLEH import apa pun dari design system.
 *
 * Semua ikon 24×24, `fill-current`, mewarisi warna dari `text-*`.
 * Ikon selalu dekoratif — label teks SELALU di luar (a11y).
 */

export { default as Icon } from './Icon.svelte';
export { ICON_VIEWBOX, NAV_PATHS, ACTION_PATHS } from './paths';
export type { IconName, NavIconName, ActionIconName } from './paths';