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
    /**
     * Elemen yang BENAR-BENAR scroll (viewport OverlayScrollbars bila sudah
     * terpasang, elemen ini sebelum itu). Pemanggil wajib membaca/menulis
     * scrollTop dari sini — menulis ke elemen luar tidak berpengaruh.
     */
    viewport?: HTMLElement;
    children: Snippet;
    class?: ClassValue;
  }

  let { label, viewport = $bindable(undefined), children, class: className = '' }: Props = $props();

  let el: HTMLElement | undefined = undefined;

  onMount(() => {
    if (!el) return;
    viewport = el;
    let instance: ReturnType<typeof OverlayScrollbars> | undefined;
    try {
      instance = OverlayScrollbars(el, {
        scrollbars: {
          theme: 'os-theme-dark',
          autoHide: 'scroll',
          autoHideDelay: 600,
        },
      });
      viewport = instance.elements().viewport as HTMLElement;
    } catch {
      // Engine tanpa dukungan OS penuh (mis. browser ringan): konstruktor bisa
      // terlanjur membuat .os-viewport sebelum gagal — pakai elemen yang benar-
      // benar scroll bila ada, jika tidak scroll native elemen ini.
      viewport = el.querySelector<HTMLElement>('.os-viewport') ?? el;
    }
    return () => {
      instance?.destroy();
      viewport = undefined;
    };
  });
</script>

<nav bind:this={el} aria-label={label} class={['min-h-0 flex-1 overflow-y-auto', className]}>
  {@render children()}
</nav>
