<script lang="ts">
  import { onMount } from 'svelte';
  import { App, View, f7ready } from 'framework7-svelte';
  import { routes } from './routes';
  import TabBar from './components/TabBar.svelte';
  import MobileToastHost from '@edulink/mobile-core/ui/organisms/MobileToastHost.svelte';
  import { armDetailBackGuard, consumeNavAnim, installDetailBackGuard } from '@edulink/mobile-core';
  let offline = $state(typeof navigator !== 'undefined' ? !navigator.onLine : false);

  const f7params = {
    routes,
    name: 'EduLink Belajar',
    theme: 'auto',
    pushState: true,
  };

  // Mulai dari path browser saat ini (mis. /auth/callback setelah login SSO);
  // url="/" tetap akan memuat Beranda dan halaman callback tidak pernah jalan.
  const startUrl = window.location.pathname.startsWith('/') ? window.location.pathname : '/';

  // Jaminan tanpa stack: setiap routeChanged (klik anchor F7, goTab, Back —
  // siapa pun yang menavigasi) memotong router.history kembali menjadi
  // tepat halaman aktif. Tanpa listener permanen ini, push dari handler
  // anchor F7 menumbuhkan history di setiap pindah tab (terukur di browser).
  onMount(() => {
    const on = () => (offline = false);
    const off = () => (offline = true);
    window.addEventListener('online', on);
    window.addEventListener('offline', off);
    f7ready((f7) => {
      const router = f7.views.main?.router;
      if (router) {
        const params = router.params as unknown as {
          animateCustom?: (oldPage: unknown, newPage: unknown, direction: string, done: () => void) => void;
        };
        params.animateCustom = (oldPage, newPage, _direction, done) => {
          const mode = consumeNavAnim();
          const pick = (page: unknown): HTMLElement | null => {
            if (!page) return null;
            if (page instanceof HTMLElement) return page;
            const first = (page as ArrayLike<unknown>)[0];
            return first instanceof HTMLElement ? first : null;
          };
          const oldEl = pick(oldPage);
          const newEl = pick(newPage);
          const reduced = typeof window.matchMedia === 'function' && window.matchMedia('(prefers-reduced-motion: reduce)').matches;
          if (!oldEl || !newEl || reduced || typeof newEl.animate !== 'function') {
            done();
            return;
          }
          // Fade dibuat simetris & lebih lama (350ms, ease-in-out) agar benar-benar
          // terlihat: easing lama (easeOutExpo 200ms) selesai sebelum mata menangkapnya.
          const duration = mode === 'fade' ? 350 : 300;
          const easing = mode === 'fade' ? 'cubic-bezier(0.42, 0, 0.58, 1)' : 'cubic-bezier(0.22, 1, 0.36, 1)';
          let oldFrames: Keyframe[];
          let newFrames: Keyframe[];
          if (mode === 'fade') {
            oldFrames = [
              { transform: 'translate3d(0,0,0)', opacity: 1 },
              { transform: 'translate3d(0,0,0)', opacity: 0 },
            ];
            newFrames = [
              { transform: 'translate3d(0,0,0)', opacity: 0 },
              { transform: 'translate3d(0,0,0)', opacity: 1 },
            ];
          } else if (mode === 'back') {
            // Kembali: halaman induk masuk dari kiri, halaman lama keluar ke kanan.
            oldFrames = [
              { transform: 'translate3d(0,0,0)', opacity: 1 },
              { transform: 'translate3d(22%,0,0)', opacity: 0.72 },
            ];
            newFrames = [
              { transform: 'translate3d(-100%,0,0)', opacity: 1 },
              { transform: 'translate3d(0,0,0)', opacity: 1 },
            ];
          } else {
            // Ke halaman lain: halaman baru masuk dari kanan, halaman lama geser kiri.
            oldFrames = [
              { transform: 'translate3d(0,0,0)', opacity: 1 },
              { transform: 'translate3d(-22%,0,0)', opacity: 0.72 },
            ];
            newFrames = [
              { transform: 'translate3d(100%,0,0)', opacity: 1 },
              { transform: 'translate3d(0,0,0)', opacity: 1 },
            ];
          }
          const prevZ = newEl.style.zIndex;
          if (mode === 'fade') newEl.style.zIndex = '2';
          const out = oldEl.animate(oldFrames, { duration, easing, fill: 'both' });
          const inn = newEl.animate(newFrames, { duration, easing, fill: 'both' });
          Promise.allSettled([out.finished, inn.finished]).then(() => {
            out.cancel();
            inn.cancel();
            newEl.style.zIndex = prevZ;
            done();
          });
        };
      }
      router?.on('routeChanged', () => {
        router.clearPreviousHistory();
        armDetailBackGuard();
      });
      // Stack dari sesi sebelumnya (localStorage F7) juga dipotong sejak start.
      router?.clearPreviousHistory();
      installDetailBackGuard();
      armDetailBackGuard();
    });
    return () => {
      window.removeEventListener('online', on);
      window.removeEventListener('offline', off);
    };
  });
</script>

{#if offline}<div class="offline-bar" role="status">Mode offline — data tersimpan tetap bisa dibaca</div>{/if}
<App {...f7params}>
  <View main url={startUrl} browserHistory={true} browserHistorySeparator="" preloadPreviousPage={false} />
</App>
<!-- Di luar <App>: tidak ikut transform transisi halaman F7 sama sekali. -->
<TabBar />
<MobileToastHost />
