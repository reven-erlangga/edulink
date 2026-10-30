<!--
  MOLECULE · Card
  Permukaan standar: border, radius, padding, tone.

  Kalau `interactive`, dirender sebagai elemen interaktif sungguhan
  (`<a>` untuk navigasi, `<button>` untuk aksi) — bukan `<div role="button">`.
  Ini menghindari seluruh masalah a11y pada element non-interaktif.
-->
<script lang="ts">
  import type { Snippet } from 'svelte';
  import type { ClassValue } from 'svelte/elements';
  import type { Padding } from '../layout/types';
  import type { CardTone } from './card.types';

  interface Props {
    tone?: CardTone;
    padding?: Padding | 'none';
    /** Card = tautan navigasi */
    href?: string | undefined;
    /** Card = aksi (klik) */
    onActivate?: (() => void) | undefined;
    elevated?: boolean;
    class?: ClassValue;
    children: Snippet;
  }

  let {
    tone = 'plain',
    padding = 4,
    href,
    onActivate,
    elevated = false,
    class: className = '',
    children,
  }: Props = $props();

  const TONES: Record<CardTone, string> = {
    plain: 'bg-neutral-0 border-neutral-200',
    brand: 'bg-brand-50 border-brand-200',
    success: 'bg-success-50 border-success-100',
    warning: 'bg-warning-50 border-warning-100',
    danger: 'bg-danger-50 border-danger-100',
    info: 'bg-info-50 border-info-100',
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

{#if href}
  <a {href} class={base}>
    {@render children()}
  </a>
{:else if onActivate}
  <button type="button" onclick={onActivate} class={[...base, 'cursor-pointer text-left w-full']}>
    {@render children()}
  </button>
{:else}
  <div class={base}>
    {@render children()}
  </div>
{/if}