<!--
  TabBar guru (organism wrapper) — konfigurasi + label i18n untuk MobileTabBar bersama.
  Tab Presensi dihapus (presensi dibuka dari detail jadwal) dan diganti Tugas Saya.
-->
<script lang="ts">
  import MobileTabBar from '@edulink/mobile-core/ui/organisms/MobileTabBar.svelte';
  import { t } from '../lib/i18n.svelte';

  const FAB_ICON = 'M4 20V11M10 20V5M16 20v-7M21 20H3';
  const PATHS: Record<string, string> = {
    home: 'M10 20v-6h4v6h5v-8h3L12 3 2 12h3v8h5Z',
    schedule: 'M11.99 2C6.47 2 2 6.48 2 12s4.47 10 9.99 10C17.52 22 22 17.52 22 12S17.52 2 11.99 2zM12 20c-4.42 0-8-3.58-8-8s3.58-8 8-8 8 3.58 8 8-3.58 8-8 8zm.5-13H11v6l5.25 3.15.75-1.23-4.5-2.67V7z',
    profile: 'M12 12c2.21 0 4-1.79 4-4s-1.79-4-4-4-4 1.79-4 4 1.79 4 4 4zm0 2c-2.67 0-8 1.34-8 4v2h16v-2c0-2.66-5.33-4-8-4z',
    tasks: 'M19 3H5c-1.1 0-2 .9-2 2v14c0 1.1.9 2 2 2h14c1.1 0 2-.9 2-2V5c0-1.1-.9-2-2-2zm-9 14l-5-5 1.41-1.41L10 14.17l7.59-7.59L19 8l-9 9z',
  };

  // Bottom nav hanya di halaman tab utama; halaman detail (presensi, settings, dll.) menyembunyikannya.
  const TAB_ROOTS = new Set(['/', '/tasks', '/schedule', '/profile', '/grades']);
  function visibleFor(pathname: string, _query: string): boolean {
    return TAB_ROOTS.has(pathname);
  }

  const items = $derived([
    { key: 'home', href: '/', label: t('nav.home'), icon: PATHS.home },
    { key: 'tasks', href: '/tasks', label: t('nav.tasks'), icon: PATHS.tasks },
    { key: 'schedule', href: '/schedule', label: t('nav.schedule'), icon: PATHS.schedule },
    { key: 'profile', href: '/profile', label: t('nav.profile'), icon: PATHS.profile },
  ]);
  const fab = $derived({ href: '/grades', label: t('nav.grades'), icon: FAB_ICON });
</script>

<MobileTabBar {items} {fab} ariaLabel={t('nav.label')} {visibleFor} />
