// @ts-check
import { defineConfig } from 'astro/config';
import { fileURLToPath } from 'node:url';
import node from '@astrojs/node';
import svelte from '@astrojs/svelte';
import tailwindcss from '@tailwindcss/vite';

// https://astro.build/config
export default defineConfig({
  // SSR mandatory: access token tidak boleh pernah turun ke browser (plans/03 §3.1)
  output: 'server',
  adapter: node({ mode: 'standalone' }),

  // Svelte-first: satu-satunya UI framework untuk islands (plans/03 §3.3)
  integrations: [svelte()],

  vite: {
    plugins: [tailwindcss()],
    resolve: {
      alias: {
        '@': fileURLToPath(new URL('./src', import.meta.url)),
      },
    },
  },

  server: {
    host: true,
    port: 4321,
  },

  build: {
    assets: 'assets',
  },
});
