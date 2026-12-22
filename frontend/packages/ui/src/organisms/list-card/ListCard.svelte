<!--
  ORGANISM · ListCard
  Kartu daftar sederhana: judul + aksi kanan + daftar item + footer.

  `emptyMessage` WAJIB diisi. Layar kosong tanpa penjelasan adalah keluhan
  nomor satu user (plans/18 §18.8).
-->
<script lang="ts">
  import type { Snippet } from 'svelte';
  import type { ClassValue } from 'svelte/elements';
  import Card from '../../molecules/card/Card.svelte';
  import CardHeader from '../../molecules/card-header/CardHeader.svelte';

  interface Props {
    title: string;
    subtitle?: string;
    /** Aksi kanan di header */
    actions?: Snippet | undefined;
    /** Isi daftar (biasanya ListRow) */
    children: Snippet;
    /** Jumlah item — kalau 0 tampilkan empty state */
    itemCount?: number;
    /** Pesan saat kosong — WAJIB diisi kalau `emptyWhenEmpty` */
    emptyMessage?: string;
    emptyHint?: string;
    /** Aksi saat kosong (mis. "Tambah siswa") */
    emptyAction?: Snippet | undefined;
    footer?: Snippet | undefined;
    loading?: boolean;
    error?: string | undefined;
    class?: ClassValue;
  }

  let {
    title,
    subtitle,
    actions,
    children,
    itemCount,
    emptyMessage,
    emptyHint,
    emptyAction,
    footer,
    loading = false,
    error,
    class: className = '',
  }: Props = $props();

  const isEmpty = $derived(itemCount === 0);
</script>

<Card padding={4} class={['flex h-full flex-col', className]}>
  <CardHeader {title} {subtitle}>
    {#if actions}{@render actions()}{/if}
  </CardHeader>

  <div class="mt-2 min-h-0 flex-1">
    {#if loading}
      <div class="flex flex-col gap-3" role="status">
        <div class="skeleton h-10 w-full"></div>
        <div class="skeleton h-10 w-full"></div>
        <div class="skeleton h-10 w-full"></div>
        <span class="sr-only">Memuat {title}</span>
      </div>
    {:else if error}
      <div class="border-danger-100 text-danger-600 rounded-md border p-4 text-center text-xs">
        {error}
      </div>
    {:else if isEmpty && emptyMessage}
      <div class="flex flex-col items-center justify-center gap-2 px-4 py-10 text-center">
        <p class="text-neutral-500 text-xs">{emptyMessage}</p>
        {#if emptyHint}
          <p class="text-neutral-400 text-2xs">{emptyHint}</p>
        {/if}
        {#if emptyAction}
          <div class="mt-2">{@render emptyAction()}</div>
        {/if}
      </div>
    {:else}
      {@render children()}
    {/if}
  </div>

  {#if footer}
    <div class="border-neutral-100 mt-3 border-t pt-3">{@render footer()}</div>
  {/if}
</Card>