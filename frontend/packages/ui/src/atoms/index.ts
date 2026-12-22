/**
 * Atoms — satu responsibility, satu hal visual.
 *
 * LAYER: atoms (paling bawah)
 * Import: TIDAK BOLEH import apa pun dari design system.
 * Hanya boleh: nilai, snippet dari pemanggil, class eksternal.
 *
 * Aturan:
 * - Tanpa data fetching, tanpa store, tanpa routing, tanpa aturan bisnis.
 * - Sepenuhnya dikendalikan lewat props.
 * - Semua prop yang butuh aksesibilitas WAJIB punya label teks.
 */

export { default as Avatar } from './avatar/Avatar.svelte';
export { default as Badge } from './badge/Badge.svelte';
export { default as Button } from './button/Button.svelte';
export { default as Divider } from './divider/Divider.svelte';
export { default as Dot } from './dot/Dot.svelte';
export { default as IconButton } from './icon-button/IconButton.svelte';
export { default as Progress } from './progress/Progress.svelte';
export { default as Spinner } from './spinner/Spinner.svelte';
export { default as Toggle } from './toggle/Toggle.svelte';
export { default as DropdownSelect } from './dropdown-select/DropdownSelect.svelte';
export { default as Modal } from './modal/Modal.svelte';
export { default as PopoverPanel } from './popover-panel/PopoverPanel.svelte';
export * from './popover-panel/popover-panel.types';
export * from './modal/modal.types';
export * from './button/button.types';
export * from './badge/badge.types';

export type {
  AvatarSize,
  IconButtonTone,
  ProgressTone,
  ToggleSize,
} from './atoms.types';