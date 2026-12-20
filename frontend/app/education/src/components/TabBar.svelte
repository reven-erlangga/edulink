<!--
  TabBar belajar (organism wrapper) — konfigurasi untuk MobileTabBar bersama.
-->
<script lang="ts">
  import MobileTabBar from '@edulink/mobile-core/ui/organisms/MobileTabBar.svelte';
  import { t } from '../lib/i18n.svelte';

  const FAB_ICON = 'M4 20V11M10 20V5M16 20v-7M21 20H3';
  const PATHS: Record<string, string> = {
    home: 'M10 20v-6h4v6h5v-8h3L12 3 2 12h3v8h5Z',
    schedule: 'M11.99 2C6.47 2 2 6.48 2 12s4.47 10 9.99 10C17.52 22 22 17.52 22 12S17.52 2 11.99 2zM12 20c-4.42 0-8-3.58-8-8s3.58-8 8-8 8 3.58 8 8-3.58 8-8 8zm.5-13H11v6l5.25 3.15.75-1.23-4.5-2.67V7z',
    bills: 'M2 6a2 2 0 0 1 2-2h16a2 2 0 0 1 2 2v3H2V6Zm0 5h20v7a2 2 0 0 1-2 2H4a2 2 0 0 1-2-2V6Z',
    profile: 'M12 12c2.21 0 4-1.79 4-4s-1.79-4-4-4-4 1.79-4 4 1.79 4 4 4zm0 2c-2.67 0-8 1.34-8 4v2h16v-2c0-2.66-5.33-4-8-4z',
  };

  const TAB_ROOTS = new Set(['/', '/schedule', '/bills', '/grades', '/profile']);
  function visibleFor(pathname: string, query: string): boolean {
    if (!TAB_ROOTS.has(pathname)) return false;
    // Nilai/Tagihan dengan ?child= adalah tampilan detail anak (ada tombol back).
    if ((pathname === '/bills' || pathname === '/grades') && /[?&]child=/.test(query)) return false;
    return true;
  }

  const items = $derived([
    { key: 'home', href: '/', label: t('nav.home'), icon: PATHS.home },
    { key: 'schedule', href: '/schedule', label: t('nav.schedule'), icon: PATHS.schedule },
    { key: 'bills', href: '/bills', label: t('nav.bills'), icon: PATHS.bills },
    { key: 'profile', href: '/profile', label: t('nav.profile'), icon: PATHS.profile },
  ]);
  const fab = $derived({ href: '/grades', label: t('nav.grades'), icon: FAB_ICON });
</script>

<MobileTabBar {items} {fab} ariaLabel={t('nav.label')} {visibleFor} />
