<!--
  ORGANISM · ChartCard
  Kartu pembungkus chart + judul + filter periode + legenda.

  Wrapper seragam untuk semua chart di dashboard, supaya:
  - tinggi kartu seragam antar kartu
  - filter periode selalu di posisi yang sama
  - loading/empty/error punya perlakuan sama
-->
<script lang="ts">
  import type { Snippet } from 'svelte';
  import type { ClassValue } from 'svelte/elements';
  import Card from '../../molecules/card/Card.svelte';
  import CardHeader from '../../molecules/card-header/CardHeader.svelte';

  interface Props {
    title: string;
    subtitle?: string;
    /** Filter periode (SelectMenu, TabBar, dll) */
    filter?: Snippet | undefined;
    /** Legenda series */
    legend?: Snippet | undefined;
    /** Isi chart */
    children: Snippet;
    /** Area footer (total, ringkasan, tombol "lihat semua") */
    footer?: Snippet | undefined;
    /** Tinggi area chart */
    bodyHeight?: string;
    loading?: boolean;
    error?: string | undefined;
    class?: ClassValue;
  }

  let {
    title,
    subtitle,
    filter,
    legend,
    children,
    footer,
    bodyHeight = 'h-56',
    loading = false,
    error,
    class: className = '',
  }: Props = $props();
</script>

<Card padding={4} class={['flex h-full flex-col', className]}>
  <CardHeader {title} {subtitle}>
    {#if filter}{@render filter()}{/if}
  </CardHeader>

  {#if legend}
    <div class="mt-3">{@render legend()}</div>
  {/if}

  <!-- Body: loading / error / content -->
  <div class={['mt-4 flex min-h-0 flex-1 items-center', bodyHeight]}>
    {#if loading}
      <div class="skeleton h-full w-full" role="status">
        <span class="sr-only">Memuat {title}</span>
      </div>
    {:else if error}
      <div class="border-danger-100 text-danger-600 w-full rounded-md border p-4 text-center text-xs">
        {error}
      </div>
    {:else}
      <div class="w-full">{@render children()}</div>
    {/if}
  </div>

  {#if footer}
    <div class="border-neutral-100 mt-4 border-t pt-3">{@render footer()}</div>
  {/if}
</Card>