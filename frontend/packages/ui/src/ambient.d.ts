/// <reference types="astro/client" />

/**
 * `packages/ui` berisi .astro dan .svelte sekaligus, tapi tidak punya `.astro/types.d.ts`
 * (dirinya bukan aplikasi Astro). Modul .astro dideklarasikan manual di sini.
 */
declare module '*.astro' {
  import type { AstroComponentFactory } from 'astro/runtime/server/index.js';
  const component: AstroComponentFactory;
  export default component;
}
