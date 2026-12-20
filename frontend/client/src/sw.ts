/// <reference lib="webworker" />
/**
 * Service worker EduLink admin (injectManifest) — plans/30 §6.
 * Surface teacher/education kini aplikasi Framework7 terpisah dengan SW
 * masing-masing; SW ini hanya melayani app admin di origin yang sama.
 * TIDAK PERNAH meng-cache /api/* dan halaman /auth/*.
 */
import { cleanupOutdatedCaches, precacheAndRoute } from 'workbox-precaching';
import { registerRoute } from 'workbox-routing';
import { NetworkOnly, StaleWhileRevalidate } from 'workbox-strategies';
import { ExpirationPlugin } from 'workbox-expiration';

declare const self: ServiceWorkerGlobalScope & {
  __WB_MANIFEST: Array<{ url: string; revision: string | null }>;
};

cleanupOutdatedCaches();
precacheAndRoute(self.__WB_MANIFEST);

const DENY = [/^\/api\//, /^\/auth\//];
const isDenied = (pathname: string) => DENY.some((re) => re.test(pathname));

// Navigasi SELALU NetworkOnly: halaman SSR memuat data pengguna terautentikasi.
// NetworkFirst lama meng-cache HTML sesi sebelumnya — setelah logout→login,
// SW menyajikan halaman basi/redirect lama (login pertama terpental, kedua baru
// berhasil) dan membocorkan halaman privat dari cache. Offline untuk halaman
// admin memang tidak didukung; aset statis tetap di-precache di atas.
registerRoute(
  ({ request, url }) => request.mode === 'navigate' && !isDenied(url.pathname),
  new NetworkOnly(),
  'GET',
);

registerRoute(
  ({ request, url }) =>
    request.destination === 'image' && url.origin === self.location.origin,
  new StaleWhileRevalidate({
    cacheName: 'images-runtime',
    plugins: [new ExpirationPlugin({ maxEntries: 60, maxAgeSeconds: 60 * 60 * 24 * 30 })],
  }),
  'GET',
);

self.addEventListener('message', (event) => {
  if ((event.data as { type?: string } | undefined)?.type === 'SKIP_WAITING') {
    void self.skipWaiting();
  }
});
