import Framework7 from 'framework7/lite-bundle';
import Framework7Svelte from 'framework7-svelte';
import 'framework7/css/bundle';
import { mount } from 'svelte';
import { registerSW } from 'virtual:pwa-register';
import App from './App.svelte';
import { CONFIG, VAPID_PUBLIC_KEY } from './lib/config';
import { ensureSession, initPush, initTelemetry, installRootBackTrap, setApiConfig, startLogin } from '@edulink/mobile-core';
import '@edulink/mobile-core/styles/native.css';

import { initTheme } from '@edulink/mobile-core';
import { initI18n } from './lib/i18n.svelte';

// Guard sesi: tanpa sesi yang bisa dipakai → login Hydra (kecuali sedang callback).
// ensureSession memperbaiki token kedaluwarsa (refresh sekali) dan membersihkan
// token mati, supaya app tidak ter-mount dengan sesi rusak yang membuat login
// pertama tampak me-refresh/gagal dan baru berhasil di percobaan kedua.
initTheme();
initI18n();
initTelemetry();

setApiConfig(CONFIG);

async function boot(): Promise<void> {
  if (window.location.pathname !== '/auth/callback' && !(await ensureSession(CONFIG))) {
    // Simpan tujuan internal (mis. deep link push /attendance/checkin/<id>) agar
    // setelah login Hydra pengguna kembali ke sesi check-in, bukan ke beranda.
    try {
      const next = `${window.location.pathname}${window.location.search}`;
      if (next.startsWith('/') && !next.startsWith('//') && !next.startsWith('/auth/') && next !== '/') {
        sessionStorage.setItem('edulink_login_next', next);
      }
    } catch {
      /* storage bisa diblokir */
    }
    startLogin(CONFIG);
    return;
  }
  Framework7.use(Framework7Svelte);
  mount(App, { target: document.getElementById('app')! });
  installRootBackTrap();
  // Push default aktif (tanpa toggle) — daftar subscription diam-diam.
  void initPush(CONFIG, VAPID_PUBLIC_KEY);

  let updateSW: (reloadPage?: boolean) => Promise<void> = async () => {};
  updateSW = registerSW({
    immediate: true,
    onNeedRefresh() {
      // Toast reusable design system (bukan toast Framework7 bawaan).
      void import('@edulink/ui/molecules/toast/Toast.svelte').then(({ default: Toast }) => {
        const host = document.createElement('div');
        document.body.appendChild(host);
        mount(Toast, {
          target: host,
          props: {
            type: 'info',
            title: 'Versi baru tersedia.',
            position: 'bottom-center',
            duration: 0,
            closeLabel: 'Muat ulang',
            onClose: () => void updateSW(true),
          },
        });
      });
    },
  });
}

void boot();
