import { vitePreprocess } from '@astrojs/svelte';

/**
 * Catatan: Svelte 5.5x tidak lagi mengekspor `defineConfig` dari `svelte/compiler`.
 * Format yang benar adalah plain object (default export).
 */
export default {
  preprocess: vitePreprocess(),
  compilerOptions: {
    runes: true,
  },
};
