import { vitePreprocess } from '@astrojs/svelte';

/**
 * Svelte config.
 *
 * Catatan: Svelte 5.5x tidak lagi mengekspor `defineConfig` dari `svelte/compiler`.
 * Format yang benar adalah plain object (default export).
 */
export default {
  // Astro membungkus preprocessing Svelte + styling otomatis untuk island
  preprocess: vitePreprocess(),
  compilerOptions: {
    // Runes mode eksplisit: wajib untuk Svelte 5 di dalam Astro islands
    runes: true,
  },
};
