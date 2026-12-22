<!--
  LAYOUT · Split
  Dua panel side-by-side. Mobile = stacked vertikal, breakpoint naik = side-by-side.
  Dipakai untuk "kartu besar + kartu kecil" (Fees Collection + Leave Requests).
-->
<script lang="ts">
  import type { Snippet } from 'svelte';
  import type { ClassValue } from 'svelte/elements';
  import { SPACING, type Spacing, type SplitRatio } from '../types';

  interface Props {
    /** Rasio lebar kolom kiri:kanan */
    ratio?: SplitRatio;
    /** Class kustom untuk panel kiri (untuk span kolom) */
    primaryClass?: string;
    /** Class kustom untuk panel kanan */
    secondaryClass?: string;
    gap?: Spacing;
    /** Breakpoint saat mana berubah jadi side-by-side */
    breakpoint?: 'sm' | 'md' | 'lg' | 'xl';
    align?: 'start' | 'stretch';
    class?: ClassValue;
    /** Panel kiri (utama) */
    primary: Snippet;
    /** Panel kanan (tambahan) */
    secondary: Snippet;
  }

  let {
    ratio = '1:1',
    primaryClass = '',
    secondaryClass = '',
    gap = 4,
    breakpoint = 'lg',
    align = 'stretch',
    class: className = '',
    primary,
    secondary,
  }: Props = $props();

  // Rasio → grid-template-columns via arbitrary value
  const R: Record<SplitRatio, string> = {
    '1:1': 'grid-cols-1',
    '1:2': 'grid-cols-1',
    '2:1': 'grid-cols-1',
    '1:3': 'grid-cols-1',
    '3:1': 'grid-cols-1',
    custom: 'grid-cols-1',
  };

  // Kolom kiri harus bisa span-custom pada breakpoint atas.
  // Contoh 2:1 → primary span-8, secondary span-4 dalam grid-cols-12.
  const PRIMARY_SPAN: Record<SplitRatio, string> = {
    '1:1': 'sm:col-span-6',
    '1:2': 'sm:col-span-4',
    '2:1': 'sm:col-span-8',
    '1:3': 'sm:col-span-3',
    '3:1': 'sm:col-span-9',
    custom: 'sm:col-span-6',
  };

  const SECONDARY_SPAN: Record<SplitRatio, string> = {
    '1:1': 'sm:col-span-6',
    '1:2': 'sm:col-span-8',
    '2:1': 'sm:col-span-4',
    '1:3': 'sm:col-span-9',
    '3:1': 'sm:col-span-3',
    custom: 'sm:col-span-6',
  };

  const BP = { sm: 'sm', md: 'md', lg: 'lg', xl: 'xl' } as const;
</script>

<div
  class={[
    'grid',
    R[ratio],
    `${BP[breakpoint]}:grid-cols-12`,
    SPACING[gap],
    align === 'stretch' ? 'items-stretch' : 'items-start',
    className,
  ]}
>
  <div class={[PRIMARY_SPAN[ratio], primaryClass]}>{@render primary()}</div>
  <div class={[SECONDARY_SPAN[ratio], secondaryClass]}>{@render secondary()}</div>
</div>