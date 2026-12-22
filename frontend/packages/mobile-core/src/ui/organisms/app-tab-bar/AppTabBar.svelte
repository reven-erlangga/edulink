<!--
  ORGANISM · AppTabBar — bottom tab bar terkonfigurasi untuk app mobile
  (guru & belajar). Satu implementasi logika visibilitas; app hanya
  mengirim konfigurasi tab + label i18n-nya sendiri.
-->
<script lang="ts">
  import MobileTabBar from '../MobileTabBar.svelte';
  import type { AppTabBarProps } from './app-tab-bar.types';

  let {
    items,
    fab,
    ariaLabel,
    tabRoots,
    hideOnPathsWithQueryParam,
    hideOnPaths = [],
  }: AppTabBarProps = $props();

  const roots = new Set(tabRoots);
  function visibleFor(pathname: string, query: string): boolean {
    if (!roots.has(pathname)) return false;
    if (
      hideOnPathsWithQueryParam &&
      hideOnPaths.includes(pathname) &&
      new RegExp(`[?&]${hideOnPathsWithQueryParam}=`).test(query)
    )
      return false;
    return true;
  }
</script>

<MobileTabBar {items} {fab} {ariaLabel} {visibleFor} />
