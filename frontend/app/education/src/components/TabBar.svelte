<!--
  TabBar belajar — konfigurasi tab untuk AppTabBar bersama (@edulink/mobile-core).
  Nilai/Tagihan dengan ?child= adalah tampilan detail anak (ada tombol back) → tab bar sembunyi.
-->
<script lang="ts">
  import AppTabBar from '@edulink/mobile-core/ui/organisms/app-tab-bar/AppTabBar.svelte';
  import { TAB_ICONS } from '@edulink/mobile-core';
  import { t } from '../lib/i18n.svelte';

  const items = $derived([
    { key: 'home', href: '/', label: t('nav.home'), icon: TAB_ICONS.home },
    { key: 'schedule', href: '/schedule', label: t('nav.schedule'), icon: TAB_ICONS.schedule },
    { key: 'bills', href: '/bills', label: t('nav.bills'), icon: TAB_ICONS.bills },
    { key: 'profile', href: '/profile', label: t('nav.profile'), icon: TAB_ICONS.profile },
  ]);
  const fab = $derived({ href: '/grades', label: t('nav.grades'), icon: TAB_ICONS.grades });
</script>

<AppTabBar
  {items}
  {fab}
  ariaLabel={t('nav.label')}
  tabRoots={['/', '/schedule', '/bills', '/grades', '/profile']}
  hideOnPathsWithQueryParam="child"
  hideOnPaths={['/bills', '/grades']}
/>
