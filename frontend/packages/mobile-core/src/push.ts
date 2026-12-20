/**
 * Push notification PWA (Web Push / VAPID) — web, Android, iOS (PWA standalone).
 * Aktif secara default: mendaftarkan service worker + PushManager lalu menyimpan
 * subscription ke backend (tabel push_subscriptions). Tanpa tombol/toggle UI.
 */
import { gql, type ApiConfig } from './api';

export type PushState = 'subscribed' | 'granted-not-subscribed' | 'default' | 'denied' | 'unsupported' | 'error';

function urlBase64ToUint8Array(base64String: string): Uint8Array {
  const padding = '='.repeat((4 - (base64String.length % 4)) % 4);
  const base64 = (base64String + padding).replace(/-/g, '+').replace(/_/g, '/');
  const raw = atob(base64);
  const out = new Uint8Array(raw.length);
  for (let i = 0; i < raw.length; i += 1) out[i] = raw.charCodeAt(i);
  return out;
}

function platform(): string {
  const ua = navigator.userAgent || '';
  if (/Android/i.test(ua)) return 'android';
  if (/iPhone|iPad|iPod/i.test(ua)) return 'ios';
  return 'web';
}

async function subscribeAndSave(config: ApiConfig, publicKey: string): Promise<PushState> {
  try {
    const reg = await navigator.serviceWorker.ready;
    let sub = await reg.pushManager.getSubscription();
    if (!sub) {
      sub = await reg.pushManager.subscribe({
        userVisibleOnly: true,
        applicationServerKey: urlBase64ToUint8Array(publicKey) as unknown as BufferSource,
      });
    }
    const json = sub.toJSON();
    if (!json.endpoint || !json.keys?.p256dh || !json.keys?.auth) return 'granted-not-subscribed';
    await gql(
      config,
      `mutation($e: String!, $p: String!, $a: String!, $ua: String, $pl: String) {
        registerPushSubscription(endpoint: $e, p256dh: $p, auth: $a, userAgent: $ua, platform: $pl)
      }`,
      {
        e: json.endpoint,
        p: json.keys.p256dh,
        a: json.keys.auth,
        ua: navigator.userAgent || '',
        pl: platform(),
      },
    );
    return 'subscribed';
  } catch {
    return 'error';
  }
}

/** Dipanggil sekali saat boot (main.ts). Tidak pernah melempar error. */
export async function initPush(config: ApiConfig, publicKey: string): Promise<PushState> {
  if (typeof window === 'undefined') return 'unsupported';
  if (!('serviceWorker' in navigator) || !('PushManager' in window) || !('Notification' in window)) {
    return 'unsupported';
  }
  if (!publicKey) return 'unsupported';
  if (Notification.permission === 'denied') return 'denied';

  if (Notification.permission === 'granted') {
    return subscribeAndSave(config, publicKey);
  }

  // Default = aktif: minta izin otomatis. iOS hanya mengizinkan permintaan
  // dari gestur pengguna → bila ditolak/ditunda, coba lagi pada sentuhan pertama.
  try {
    const result = await Notification.requestPermission();
    if (result === 'granted') return subscribeAndSave(config, publicKey);
  } catch {
    /* butuh gestur — fallback di bawah */
  }
  let retried = false;
  const retry = () => {
    if (retried) return;
    retried = true;
    if (Notification.permission === 'granted') void subscribeAndSave(config, publicKey);
    else if (Notification.permission === 'default') {
      void Notification.requestPermission().then((p) => {
        if (p === 'granted') void subscribeAndSave(config, publicKey);
      });
    }
  };
  window.addEventListener('pointerdown', retry, { once: true, passive: true });
  window.addEventListener('touchend', retry, { once: true, passive: true });
  return 'default';
}

export async function unsubscribePush(config: ApiConfig): Promise<void> {
  if (typeof window === 'undefined' || !('serviceWorker' in navigator)) return;
  try {
    const reg = await navigator.serviceWorker.ready;
    const sub = await reg.pushManager.getSubscription();
    if (!sub) return;
    const endpoint = sub.endpoint;
    try {
      await gql(config, `mutation($e: String!) { unregisterPushSubscription(endpoint: $e) }`, { e: endpoint });
    } catch {
      /* tetap unsubscribe lokal */
    }
    await sub.unsubscribe();
  } catch {
    /* abaikan */
  }
}
