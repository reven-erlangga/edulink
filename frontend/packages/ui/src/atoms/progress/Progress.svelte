<!--
  ATOM · Progress
  Progress bar horizontal. Determinate (nilai 0–100) atau indeterminate.
  Selalu menyertakan nilai tekstual di sr-only — jangan hanya warna/panjang.
-->
<script lang="ts">
  import type { ClassValue } from 'svelte/elements';
  import type { ProgressTone } from '../atoms.types';

  interface Props {
    /** 0–100. Abaikan kalau `indeterminate` */
    value?: number;
    size?: 'xs' | 'sm' | 'md';
    tone?: ProgressTone;
    /** Lebar penuh (default true) */
    full?: boolean;
    /** Label aksesibilitas */
    label?: string;
    indeterminate?: boolean;
    class?: ClassValue;
  }

  let {
    value = 0,
    size = 'sm',
    tone = 'brand',
    full = true,
    label = 'Progres',
    indeterminate = false,
    class: className = '',
  }: Props = $props();

  const HEIGHTS = { xs: 'h-1', sm: 'h-1.5', md: 'h-2.5' } as const;

  const TONES = {
    brand: 'bg-brand-500',
    success: 'bg-success-500',
    warning: 'bg-warning-500',
    danger: 'bg-danger-500',
    info: 'bg-info-500',
    accent: 'bg-accent-500',
  } as const;

  const pct = $derived(Math.min(100, Math.max(0, value)));
</script>

<div
  role="progressbar"
  aria-valuenow={indeterminate ? undefined : pct}
  aria-valuemin="0"
  aria-valuemax="100"
  aria-label={label}
  class={[
    'bg-neutral-200 overflow-hidden rounded-full',
    HEIGHTS[size],
    full && 'w-full',
    className,
  ]}
>
  {#if indeterminate}
    <div class="bg-brand-500 h-full w-1/3 animate-pulse rounded-full"></div>
  {:else}
    <div
      class={['h-full rounded-full transition-[width] duration-(--duration-slow) ease-(--ease-out-soft)', TONES[tone]]}
      style={`width:${pct}%`}
    ></div>
  {/if}
  <span class="sr-only">{indeterminate ? 'Memuat' : `${Math.round(pct)}%`}</span>
</div>