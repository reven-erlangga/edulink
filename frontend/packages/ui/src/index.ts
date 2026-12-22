/**
 * Design System · @edulink/ui
 *
 * ATOMIC DESIGN. Import satu arah, tidak ada siklus:
 *
 *   atoms → molecules → organisms → templates (astro) → pages (app)
 *              ↘ layout  ↗   charts  ↗
 *
 * Struktur:
 *   src/atoms/       — satu responsibility, tanpa data fetching
 *   src/molecules/   — gabungan atom, state UI lokal kecil
 *   src/layout/      — primitif Stack/Grid/Split/Box/Container (space only)
 *   src/charts/      — chart SVG murni, tanpa library
 *   src/organisms/   — region UI utuh, boleh interaksi
 *   src/templates/   — app shell (Astro)
 *   src/styles/      — design tokens (@theme Tailwind v4)
 *
 * Aturan yang berlaku di SEMUA layer:
 * 1. No hardcoded values — warna/size dari `styles/index.css`.
 * 2. Svelte 5 runes only.
 * 3. Semua interaksi accessible: elemen interaktif sungguhan, bukan
 *    `<div role="button">`. Label teks selalu ada.
 * 4. Tanpa data fetching di design system — data masuk lewat props.
 * 5. Tanpa aturan bisnis — itu domain (plans/07) & config (plans/17).
 *
 * Import yang disarankan di app:
 *   import Button from '@edulink/ui/atoms/button/Button.svelte';   // eksplisit, jelas layer
 *   import { Button } from '@edulink/ui/atoms';              // juga boleh
 *
 * Hindari root barrel `@edulink/ui` untuk production code — batas layer
 * jadi tidak terlihat dan tree-shaking bisa terganggu.
 */

export * from './atoms/index';
export * from './molecules/index';
export * from './layout/index';
export * from './charts/index';
export * from './organisms/index';