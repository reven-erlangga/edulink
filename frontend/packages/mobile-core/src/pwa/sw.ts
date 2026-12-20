/// <reference lib="webworker" />
/**
 * Service worker bersama app mobile: precache Workbox + Web Push real-time.
 * Entry tipis tiap app memanggil `initServiceWorker(self, self.__WB_MANIFEST)`.
 */
import { cleanupOutdatedCaches, precacheAndRoute } from 'workbox-precaching';

interface PushPayload { title?: string; body?: string; url?: string; tag?: string }

export function initServiceWorker(scope: any, manifest: unknown): void {
  cleanupOutdatedCaches();
  precacheAndRoute((manifest as any[]) || []);

  scope.addEventListener('message', (event: any) => {
    if (event.data && event.data.type === 'SKIP_WAITING') scope.skipWaiting();
  });

  scope.addEventListener('push', (event: any) => {
    let payload: PushPayload = {};
    try {
      payload = event.data ? (event.data.json() as PushPayload) : {};
    } catch {
      payload = { title: 'EduLink', body: event.data ? event.data.text() : '' };
    }
    const title = payload.title || 'EduLink Guru';
    const options = {
      body: payload.body || 'Ada pembaruan baru untuk Anda.',
      icon: '/icons/icon-192.png',
      badge: '/icons/icon-192.png',
      tag: payload.tag || 'edulink',
      renotify: true,
      data: { url: payload.url || '/' },
    } as NotificationOptions;
    event.waitUntil(scope.registration.showNotification(title, options));
  });

  scope.addEventListener('notificationclick', (event: any) => {
    event.notification.close();
    const raw = (event.notification.data && event.notification.data.url) || '/';
    let target = raw;
    try {
      target = new URL(raw, scope.location.origin).href;
    } catch {
      target = '/';
    }
    event.waitUntil(
      scope.clients.matchAll({ type: 'window', includeUncontrolled: true }).then((list: any[]) => {
        for (const client of list) {
          if ('focus' in client) {
            void client.navigate(target).catch(() => {});
            return client.focus();
          }
        }
        return scope.clients.openWindow(target);
      }),
    );
  });
}
