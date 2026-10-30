<!--
  MOLECULE · CardHeader
  Judul + aksi kanan dalam satu baris.

  `children` = konten aksi (button, SelectMenu, link "lihat semua"). Ada di
  kanan. Kalau tidak ada children, hanya judul.

  Pemakaian:
    <CardHeader title="Tagihan">
      <SelectMenu … />
    </CardHeader>
-->
<script lang="ts">
  import type { Snippet } from 'svelte';
  import type { ClassValue } from 'svelte/elements';

  interface Props {
    title: string;
    subtitle?: string;
    size?: 'sm' | 'md';
    /** Lebar penuh untuk judul panjang */
    class?: ClassValue;
    children?: Snippet | undefined;
  }

  let { title, subtitle, size = 'md', class: className = '', children }: Props = $props();

  const SIZES = {
    sm: 'text-xs',
    md: 'text-sm',
  } as const;
</script>

<div class={['flex items-start justify-between gap-3', className]}>
  <div class="min-w-0">
    <h3 class={['text-neutral-800 truncate font-semibold', SIZES[size]]}>{title}</h3>
    {#if subtitle}
      <p class="text-neutral-400 mt-0.5 text-2xs">{subtitle}</p>
    {/if}
  </div>
  {#if children}
    <div class="flex shrink-0 items-center gap-1">{@render children()}</div>
  {/if}
</div>