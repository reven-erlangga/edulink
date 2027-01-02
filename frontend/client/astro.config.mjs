// @ts-check
import { defineConfig } from 'astro/config';
import { fileURLToPath } from 'node:url';
import node from '@astrojs/node';
import svelte from '@astrojs/svelte';
import tailwindcss from '@tailwindcss/vite';
import { AstroPWAIntegration } from '@vite-pwa/astro';

// https://astro.build/config
export default defineConfig({
  // SSR mandatory: access token tidak boleh pernah turun ke browser (plans/03 §3.1)
  output: 'server',
  adapter: node({ mode: 'standalone' }),

  // Astro's built-in checkOrigin only compares exact request origin and runs
  // before middleware, so it cannot return the JSON/no-store auth guard
  // response or allow configured teacher/education origins. The equivalent
  // same-origin form check for non-auth routes lives in src/middleware.ts,
  // while auth routes use the stricter Origin/Referer + CSRF guard.
  security: { checkOrigin: false },

  // Svelte-first: satu-satunya UI framework untuk islands (plans/03 §3.3)
  // PWA (plans/30 §6): satu SW root scope (injectManifest, src/sw.ts),
  // manifest per surface sebagai file statis yang ditautkan per layout.
  integrations: [
    svelte(),
    AstroPWAIntegration({
      strategies: 'buildSW',
      registerType: 'prompt',
      manifest: false,
      includeAssets: ['favicon.svg', 'icons/*.png', 'manifests/*.webmanifest'],
      buildSW: {
        swSrc: 'src/sw.ts',
        globPatterns: ['**/*.{js,css,html,svg,png,ico,webmanifest}'],
      },
      devOptions: { enabled: false },
    }),
  ],

  vite: {
    // Dev server Vite menjawab preflight CORS sebelum handler endpoint;
    // tanpa ini fetch credentialed dari origin SPA (guru/belajar) gagal di
    // dev karena Allow-Credentials kosong. Origin tetap dipantulkan hanya
    // untuk preflight — guard Origin/CSRF di middleware tetap otoritatif.
    server: {
      cors: {
        origin: true,
        credentials: true,
        methods: ['GET', 'POST', 'OPTIONS'],
      },
    },
    // svelte-heros-v2 tidak di-prebundle: scan gagal pada subpath ikon dan
    // runtime Svelte ganda merusak hidrasi island di dev (prod build aman).
    optimizeDeps: { exclude: ['svelte-heros-v2'] },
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
