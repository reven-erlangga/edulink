<!--
  TabBar guru — konfigurasi tab untuk AppTabBar bersama (@edulink/mobile-core).
  Tab Presensi dihapus (presensi dibuka dari detail jadwal) dan diganti Tugas Saya.
-->
<script lang="ts">
  import AppTabBar from '@edulink/mobile-core/ui/organisms/app-tab-bar/AppTabBar.svelte';
  import { TAB_ICONS } from '@edulink/mobile-core';
  import { t } from '../lib/i18n.svelte';

  const items = $derived([
    { key: 'home', href: '/', label: t('nav.home'), icon: TAB_ICONS.home },
    { key: 'tasks', href: '/tasks', label: t('nav.tasks'), icon: TAB_ICONS.tasks },
    { key: 'schedule', href: '/schedule', label: t('nav.schedule'), icon: TAB_ICONS.schedule },
    { key: 'profile', href: '/profile', label: t('nav.profile'), icon: TAB_ICONS.profile },
  ]);
  const fab = $derived({ href: '/grades', label: t('nav.grades'), icon: TAB_ICONS.grades });
</script>

<AppTabBar
  {items}
  {fab}
  ariaLabel={t('nav.label')}
  tabRoots={['/', '/tasks', '/schedule', '/profile', '/grades']}
/>
