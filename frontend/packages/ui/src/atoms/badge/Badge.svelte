<!--
  ATOM · Badge
  Status pill. Dipakai untuk status absensi, tagihan, rapor, PPDB.
  Tone determined by caller — komponen ini tidak tahu aturan domain.
-->
<script lang="ts">
  import type { BadgeProps, BadgeTone, BadgeSize } from './badge.types';

  let {
    tone = 'neutral',
    size = 'sm',
    dot = false,
    class: className = '',
    children,
  }: BadgeProps = $props();

  const TONES: Record<BadgeTone, string> = {
    neutral: 'bg-neutral-100 text-neutral-700',
    success: 'bg-success-50 text-success-700',
    warning: 'bg-warning-50 text-warning-700',
    danger: 'bg-danger-50 text-danger-700',
    info: 'bg-info-50 text-info-700',
    brand: 'bg-brand-50 text-brand-700',
  };

  const DOTS: Record<BadgeTone, string> = {
    neutral: 'bg-neutral-400',
    success: 'bg-success-500',
    warning: 'bg-warning-500',
    danger: 'bg-danger-500',
    info: 'bg-info-500',
    brand: 'bg-brand-500',
  };

  const SIZES: Record<BadgeSize, string> = {
    xs: 'px-1.5 py-0.5 text-3xs font-semibold',
    sm: 'px-2 py-0.5 text-xs font-medium',
    md: 'px-2.5 py-1 text-sm font-medium',
  };
</script>

<span
  class={[
    'inline-flex items-center gap-1.5 rounded-full whitespace-nowrap',
    SIZES[size],
    TONES[tone],
    className,
  ]}
>
  {#if dot}
    <span class={['size-1.5 rounded-full', DOTS[tone]]} aria-hidden="true"></span>
  {/if}
  {@render children()}
</span>
