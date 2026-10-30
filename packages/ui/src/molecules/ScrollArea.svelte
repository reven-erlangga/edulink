<!--
  MOLECULE · ScrollArea
  Area scroll dengan scrollbar minimalis (OverlayScrollbars, auto-hide).
  Dipakai untuk: nav Sidebar, dan area scroll lain yang butuh scrollbar halus.

  SSR-aman: server merender `<nav>` biasa (overflow-y-auto fallback),
  OverlayScrollbars di-attach saat mount. Konten tetap ada sebelum hidrasi.
-->
<script lang="ts">
  import { onMount } from 'svelte';
  import type { ClassValue } from 'svelte/elements';
  import { OverlayScrollbars } from 'overlayscrollbars';
  import type { Snippet } from 'svelte';

  interface Props {
    /** Label aksesibilitas region navigasi */
    label: string;
    children: Snippet;
    class?: ClassValue;
  }

  let { label, children, class: className = '' }: Props = $props();

  let el: HTMLElement | undefined = undefined;

  onMount(() => {
    if (!el) return;
    const instance = OverlayScrollbars(
      el,
      {
        scrollbars: {
          theme: 'os-theme-dark',
          autoHide: 'scroll',
          autoHideDelay: 600,
        },
      },
    );
    return () => instance.destroy();
  });
</script>

<nav bind:this={el} aria-label={label} class={['min-h-0 flex-1 overflow-y-auto', className]}>
  {@render children()}
</nav>
