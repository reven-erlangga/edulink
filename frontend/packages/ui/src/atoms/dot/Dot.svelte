<!--
  ATOM · Dot
  Titik status. Selalu dipakai bersama label teks di pemanggil — bukan
  sebagai penanda tunggal yang hanya mengandalkan warna (a11y).
-->
<script lang="ts">
  import type { ClassValue } from 'svelte/elements';
  import type { ProgressTone } from '../atoms.types';

  interface Props {
    tone?: ProgressTone | 'neutral';
    size?: 'xs' | 'sm' | 'md';
    /** Berdenyut — untuk "live"/"baru" */
    pulse?: boolean;
    label?: string;
    class?: ClassValue;
  }

  let {
    tone = 'neutral',
    size = 'sm',
    pulse = false,
    label,
    class: className = '',
  }: Props = $props();

  const SIZES = { xs: 'size-1.5', sm: 'size-2', md: 'size-2.5' } as const;

  const TONES = {
    brand: 'bg-brand-500',
    success: 'bg-success-500',
    warning: 'bg-warning-500',
    danger: 'bg-danger-500',
    info: 'bg-info-500',
    accent: 'bg-accent-500',
    neutral: 'bg-neutral-400',
  } as const;
</script>

<span
  class={[
    'inline-block shrink-0 rounded-full',
    SIZES[size],
    TONES[tone],
    pulse && 'animate-pulse',
    className,
  ]}
  aria-hidden={label ? undefined : 'true'}
>
  {#if label}
    <span class="sr-only">{label}</span>
  {/if}
</span>