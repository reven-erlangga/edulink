<!--
  MOLECULE · ProgressRow
  Baris "label + bar + nilai" — untuk Top Subjects, Class Routine,
  health signal per sekolah.

  WAJIB angka di kanan: bar tanpa nilai hanya mengandalkan panjang visual.
  Kalau bisa diklik → `<a>`/`<button>`, bukan `<div role="button">`.
-->
<script lang="ts">
  import type { ClassValue } from 'svelte/elements';
  import Progress from '../../atoms/progress/Progress.svelte';
  import type { ProgressTone } from '../../atoms/atoms.types';

  interface Props {
    label: string;
    value: number;
    showValue?: boolean;
    /** Format nilai kustom; default `${n}%` */
    displayValue?: string | undefined;
    tone?: ProgressTone;
    size?: 'xs' | 'sm';
    /** Tonjolkan baris (mis. breakdown yang sedang aktif) */
    highlight?: boolean;
    href?: string | undefined;
    onClick?: (() => void) | undefined;
    class?: ClassValue;
  }

  let {
    label,
    value,
    showValue = true,
    displayValue,
    tone = 'brand',
    size = 'sm',
    highlight = false,
    href,
    onClick,
    class: className = '',
  }: Props = $props();

  const HOVER =
    'hover:bg-neutral-50 -mx-2 flex items-center gap-3 rounded-lg px-2 py-1.5 transition-colors';
</script>

{#snippet inner()}
  <span
    class={[
      'w-24 shrink-0 truncate text-2xs md:w-28',
      highlight ? 'text-neutral-900 font-semibold' : 'text-neutral-500',
    ]}
  >
    {label}
  </span>

  <div class="min-w-0 flex-1">
    <Progress value={value} {tone} {size} label={`${label}: ${Math.round(value)}%`} />
  </div>

  {#if showValue}
    <span class="text-neutral-700 w-12 shrink-0 text-right text-2xs font-medium tabular">
      {displayValue ?? `${Math.round(value)}%`}
    </span>
  {/if}
{/snippet}

{#if href}
  <a {href} class={['w-full', HOVER, className]}>
    {@render inner()}
  </a>
{:else if onClick}
  <button type="button" onclick={onClick} class={['w-full cursor-pointer', HOVER, className]}>
    {@render inner()}
  </button>
{:else}
  <div class={['flex items-center gap-3 py-1.5', className]}>
    {@render inner()}
  </div>
{/if}