<!--
  ATOM · IconButton
  Tombol ikon-only. WAJIB punya `label` (dipakai sebagai aria-label).
  Icon dikirim sebagai Snippet supaya design system tidak memaksa library ikon.
-->
<script lang="ts">
  import type { Snippet } from 'svelte';
  import type { ClassValue } from 'svelte/elements';
  import type { IconButtonTone } from '../atoms.types';

  interface Props {
    /** WAJIB — menjadi aria-label */
    label: string;
    icon: Snippet;
    size?: 'sm' | 'md';
    tone?: IconButtonTone;
    /** Tampilkan badge notifikasi */
    badge?: boolean;
    /** Warna titik badge — merah untuk notifikasi, biru untuk pesan */
    badgeTone?: 'danger' | 'info';
    active?: boolean;
    disabled?: boolean;
    onClick?: () => void;
    class?: ClassValue;
  }

  let {
    label,
    icon,
    size = 'md',
    tone = 'neutral',
    badge = false,
    badgeTone = 'danger',
    active = false,
    disabled = false,
    onClick,
    class: className = '',
  }: Props = $props();

  const SIZES = {
    sm: 'size-8 [&_svg]:size-4',
    md: 'size-9 [&_svg]:size-[18px]',
  } as const;

  const TONES = {
    neutral: 'text-neutral-600 hover:bg-neutral-100 hover:text-neutral-900',
    brand: 'text-brand-600 hover:bg-brand-50 hover:text-brand-700',
    danger: 'text-danger-600 hover:bg-danger-50 hover:text-danger-700',
    success: 'text-success-600 hover:bg-success-50 hover:text-success-700',
  } as const;

  const ACTIVE = 'bg-neutral-100 text-neutral-900';
</script>

<button
  type="button"
  onclick={onClick}
  disabled={disabled}
  aria-label={label}
  title={label}
  class={[
    'relative inline-flex shrink-0 items-center justify-center rounded-md cursor-pointer',
    'transition-colors duration-(--duration-fast) ease-(--ease-out-soft)',
    'disabled:pointer-events-none disabled:opacity-50 disabled:cursor-not-allowed',
    SIZES[size],
    active ? ACTIVE : TONES[tone],
    className,
  ]}
>
  {@render icon()}
  {#if badge}
    <span
      class={[
        'absolute -top-0.5 -right-0.5 size-2 rounded-full ring-2 ring-neutral-0',
        badgeTone === 'info' ? 'bg-info-500' : 'bg-danger-500',
      ]}
      aria-hidden="true"
    ></span>
    <span class="sr-only">Ada notifikasi baru</span>
  {/if}
</button>