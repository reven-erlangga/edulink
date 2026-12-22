<!--
  MOLECULE · Card
  Permukaan standar: border, radius, padding, tone.

  Kalau `interactive`, dirender sebagai elemen interaktif sungguhan
  (`<a>` untuk navigasi, `<button>` untuk aksi) — bukan `<div role="button">`.
  Ini menghindari seluruh masalah a11y pada element non-interaktif.

  Struktur isi yang disarankan: `<CardHeader>` (title/subtitle/aksi) sebagai
  anak pertama, konten bebas, lalu `footer` (snippet bawah berborder-top).
  Tone pastel mendapat varian gelap (`dark:`) karena skala brand/semantik
  tidak ikut inversi token neutral. Tone `dark` sengaja mengikuti inversi
  token (jadi kartu terang di mode gelap) — kontras yang disengaja.
-->
<script lang="ts">
  import type { Snippet } from 'svelte';
  import type { ClassValue } from 'svelte/elements';
  import type { Padding } from '../../layout/types';
  import type { CardTone } from '../card.types';

  interface Props {
    tone?: CardTone;
    padding?: Padding | 'none';
    /** Card = tautan navigasi */
    href?: string | undefined;
    /** Card = aksi (klik) */
    onActivate?: (() => void) | undefined;
    elevated?: boolean;
    /** Konten bawah kartu — dirender dengan border-top + jarak dari children */
    footer?: Snippet | undefined;
    class?: ClassValue;
    children: Snippet;
  }

  let {
    tone = 'plain',
    padding = 4,
    href,
    onActivate,
    elevated = false,
    footer,
    class: className = '',
    children,
  }: Props = $props();

  const TONES: Record<CardTone, string> = {
    plain: 'bg-neutral-0 border-neutral-200',
    brand: 'bg-brand-50 border-brand-200 dark:bg-brand-500/10 dark:border-brand-500/30',
    success: 'bg-success-50 border-success-100 dark:bg-success-500/10 dark:border-success-500/30',
    warning: 'bg-warning-50 border-warning-100 dark:bg-warning-500/10 dark:border-warning-500/30',
    danger: 'bg-danger-50 border-danger-100 dark:bg-danger-500/10 dark:border-danger-500/30',
    info: 'bg-info-50 border-info-100 dark:bg-info-500/10 dark:border-info-500/30',
    dark: 'bg-neutral-900 border-neutral-800 text-neutral-0',
    outline: 'bg-transparent border-neutral-300',
  };

  const PADDING = {
    0: 'p-0',
    1: 'p-1',
    2: 'p-2',
    3: 'p-3',
    4: 'p-4',
    5: 'p-5',
    6: 'p-6',
    8: 'p-8',
    none: '',
  } as const;

  const interactive = $derived(Boolean(href) || Boolean(onActivate));

  const base = $derived([
    'rounded-xl border',
    TONES[tone],
    elevated ? 'shadow-md' : 'shadow-xs',
    PADDING[padding],
    interactive &&
      'hover:border-brand-300 hover:shadow-md transition-[border-color,box-shadow] duration-(--duration-base) ease-(--ease-out-soft)',
    className,
  ]);
</script>

{#snippet body()}
  {@render children()}
  {#if footer}
    <div class="border-neutral-200 mt-4 border-t pt-4">{@render footer()}</div>
  {/if}
{/snippet}

{#if href}
  <a {href} class={base}>
    {@render body()}
  </a>
{:else if onActivate}
  <button type="button" onclick={onActivate} class={[...base, 'cursor-pointer text-left w-full']}>
    {@render body()}
  </button>
{:else}
  <div class={base}>
    {@render body()}
  </div>
{/if}