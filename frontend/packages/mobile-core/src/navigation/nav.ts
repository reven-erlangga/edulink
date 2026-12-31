import { f7ready } from 'framework7-svelte';

/**
 * Navigasi tab utama — tanpa stack, sama sekali.
 *
 * Pola produksi:
 * - `preloadPreviousPage={false}` (App.svelte): halaman lama dihapus router.
 * - Listener permanen `routeChanged` di App.svelte memanggil
 *   `router.clearPreviousHistory()` — router.history selalu 1 entri.
 * - `goTab` mengantre bila animasi berjalan (tanpa timer) dan memanggil
 *   navigate dengan clearPreviousHistory.
 * - `parentFor` memetakan halaman detail → halaman induknya; dipakai tombol
 *   back UI maupun tombol/g gesture back hardware (popstate guard) agar back
 *   sistem kembali ke induk, bukan keluar aplikasi.
 */
export type NavAnim = 'push' | 'back' | 'fade';

let queuedHref: string | null = null;
let queuedAnim: NavAnim = 'push';
let queuedListening = false;
let pendingAnim: NavAnim = 'push';

/**
 * Tujuan back-fade dari Profil bila halaman itu dimasuki dari Beranda dengan
 * navigasi tab `fade` (`/` → `/profile`) — via avatar beranda maupun tab
 * Profil dari Beranda; keduanya memang harus identik. Back sistem dari
 * Profil lalu kembali ke Beranda dengan fade yang sama, persis seperti
 * pindah Beranda↔Profil lewat tab. Masuk Profil dari tab lain tidak
 * mengisinya (perilaku akar-tab biasa tidak berubah), dan setiap navigasi
 * keluar Profil mengosongkannya.
 */
let fadeReturnTo: string | null = null;

export function fadeBackTarget(pathname: string): string | null {
  return pathname === '/profile' ? fadeReturnTo : null;
}

/** Event yang diumumkan TEPAT SEBELUM router.navigate dimulai.
 * TabBar mendengarkannya agar animasi slide down/up berjalan bersamaan
 * dengan transisi halaman — bukan setelah routeChanged (transisi selesai). */
export const NAV_INTENT_EVENT = 'edulink:nav-intent';

export function announceNavIntent(href: string): void {
  if (typeof window === 'undefined') return;
  window.dispatchEvent(new CustomEvent<string>(NAV_INTENT_EVENT, { detail: href }));
}

/** Dipakai App.svelte untuk menentukan arah animasi pada navigasi berikutnya. */
export function consumeNavAnim(): NavAnim {
  const anim = pendingAnim;
  pendingAnim = 'push';
  return anim;
}

/**
 * Navigasi utama:
 * - `push` (default) — ke halaman lain, halaman baru masuk dari kanan.
 * - `back` — kembali, halaman induk masuk dari kiri.
 * - `fade` — ganti tab bar (Beranda/Presensi/Jadwal/Profil/Nilai), silang pudar.
 */
export function goTab(href: string, anim: NavAnim = 'push'): void {
  f7ready((f7) => {
    const router = f7.views.main?.router;
    if (!router) {
      window.location.href = href;
      return;
    }
    const current = `${window.location.pathname}${window.location.search}`;
    if (current === href) {
      document.querySelector('.page-current')?.scrollTo({ top: 0, behavior: 'smooth' });
      return;
    }
    if (router.allowPageChange === false) {
      queuedHref = href;
      queuedAnim = anim;
      if (!queuedListening) {
        queuedListening = true;
        router.on('routeChanged', () => {
          queuedListening = false;
          if (queuedHref) {
            const next = queuedHref;
            const nextAnim = queuedAnim;
            queuedHref = null;
            queuedAnim = 'push';
            goTab(next, nextAnim);
          }
        });
      }
      return;
    }
    if (anim === 'fade' && current.split('?')[0] === '/' && href === '/profile') {
      fadeReturnTo = '/';
    } else if (href !== '/profile') {
      fadeReturnTo = null;
    }
    pendingAnim = anim;
    announceNavIntent(href);
    router.navigate(href, { animate: true, clearPreviousHistory: true });
  });
}

export function goBack(href: string): void {
  goTab(href, 'back');
}

export function goFade(href: string): void {
  goTab(href, 'fade');
}

/**
 * Handler klik untuk `<a href>` agar tetap semantik + bisa navigasi via router.
 * `anim` diteruskan ke `goTab` — tautan ke halaman tab (mis. avatar profil di
 * beranda → `/profile`) memakai `'fade'` agar perpindahannya persis seperti
 * menekan tab tersebut di bottom navigation, termasuk saat kembali lewat tab.
 */
export function tabLink(event: Event, href: string, anim: NavAnim = 'push'): void {
  event.preventDefault();
  event.stopPropagation();
  goTab(href, anim);
}

/** Halaman detail → path induk. Null berarti halaman utama (tab). */
export function parentFor(pathname: string, search: string): string | null {
  const q = new URLSearchParams(search);
  if (pathname === '/classes') return '/';
  if (pathname === '/grades/new') return '/grades';
  if (pathname === '/grades/input') {
    const cid = q.get('classId');
    if (cid) return `/grades/${cid}`;
    return q.has('assessment') ? '/' : '/grades';
  }
  if (pathname.startsWith('/grades/') && pathname !== '/grades') return '/grades';
  if (pathname.startsWith('/schedule/')) return '/schedule';
  if (pathname.startsWith('/students/')) return '/classes';
  if (pathname.startsWith('/assignments/') && pathname !== '/assignments') return '/assignments';
  if (
    pathname === '/settings/profile' ||
    pathname === '/settings/devices' ||
    pathname === '/settings/password'
  ) {
    return '/profile';
  }
  if (
    pathname === '/notifications' ||
    pathname === '/assignments' ||
    pathname === '/materials' ||
    pathname === '/announcements' ||
    pathname === '/reports' ||
    pathname === '/analytics' ||
    pathname === '/leave' ||
    pathname === '/extracurriculars' ||
    pathname === '/attendance/recap' ||
    pathname === '/services'
  ) {
    return '/';
  }
  if (pathname.startsWith('/attendance/detail/')) return '/attendance';
  if (pathname === '/attendance' && (q.has('classId') || q.has('sessionId'))) return '/';
  if (pathname === '/grades' && q.has('assessment')) return '/';
  return null;
}

let backGuardInstalled = false;
let armedKey = '';

/**
 * Pasang penjaga back hardware satu kali. Saat berada di halaman detail,
 * dorong entri history kembar agar tombol back sistem tidak keluar dari app;
 * popstate ditangkap (capture) lalu diarahkan ke halaman induk via goTab.
 */
export function installDetailBackGuard(): void {
  if (backGuardInstalled || typeof window === 'undefined') return;
  backGuardInstalled = true;
  window.addEventListener(
    'popstate',
    (event) => {
      // Profil dari avatar beranda: back sistem = pindah tab kembali (fade).
      const fadeBack = fadeBackTarget(window.location.pathname);
      if (fadeBack) {
        event.stopImmediatePropagation();
        fadeReturnTo = null;
        goFade(fadeBack);
        return;
      }
      const parent = parentFor(window.location.pathname, window.location.search);
      if (!parent) return;
      event.stopImmediatePropagation();
      goBack(parent);
    },
    true,
  );
}

/** Dipanggil setiap routeChanged: bila halaman detail, pasang entri guard. */
export function armDetailBackGuard(): void {
  if (typeof window === 'undefined') return;
  const url = `${window.location.pathname}${window.location.search}`;
  // Halaman dengan tujuan back-fade (Profil via avatar) juga dipasangi entri
  // kembar agar popstate tertangkap saat masih di URL yang sama.
  const parent =
    parentFor(window.location.pathname, window.location.search) ??
    fadeBackTarget(window.location.pathname);
  if (!parent) {
    armedKey = '';
    return;
  }
  if (armedKey === url) return;
  armedKey = url;
  try {
    window.history.pushState(window.history.state, '', url);
  } catch {
    /* abaikan — history bisa diblokir */
  }
}
