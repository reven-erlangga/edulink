<!--
  LAYOUT · Grid
  Grid responsif. Default mobile = 1 kolom, naik ke N kolom di breakpoint `sm`.

  `cols`_accepts: 1 | 2 | 3 | 4 | 6 | 12
  `colsMd`_accepts:	N kolom mulai dari breakpoint md.
  Untuk layout 12-col yang lebih kompleks, pakai `DashboardGrid` (organism).
-->
<script lang="ts">
  import type { Snippet } from 'svelte';
  import type { ClassValue } from 'svelte/elements';
  import { SPACING, type Spacing } from '../../layout/types';

  type Cols = 1 | 2 | 3 | 4 | 6 | 12;

  interface Props {
    /** Jumlah kolom mobile */
    cols?: Cols;
    /** Jumlah kolom dari breakpoint sm */
    colsSm?: Cols;
    /** Jumlah kolom dari breakpoint md */
    colsMd?: Cols;
    /** Jumlah kolom dari breakpoint lg */
    colsLg?: Cols;
    /** Jarak antar sel */
    gap?: Spacing;
    /** Rata horizontal isi sel */
    align?: 'start' | 'center' | 'end' | 'stretch';
    class?: ClassValue;
    children: Snippet;
  }

  let {
    cols = 1,
    colsSm,
    colsMd,
    colsLg,
    gap = 4,
    align = 'stretch',
    class: className = '',
    children,
  }: Props = $props();

  // Map jumlah kolom ke utility class Tailwind
  const C: Record<Cols, string> = {
    1: 'grid-cols-1',
    2: 'grid-cols-2',
    3: 'grid-cols-3',
    4: 'grid-cols-4',
    6: 'grid-cols-6',
    12: 'grid-cols-12',
  };

  const ALIGN = {
    start: 'justify-items-start',
    center: 'justify-items-center',
    end: 'justify-items-end',
    stretch: 'justify-items-stretch',
  } as const;
</script>

<div
  class={[
    'grid',
    C[cols],
    colsSm && `sm:${C[colsSm]}`,
    colsMd && `md:${C[colsMd]}`,
    colsLg && `lg:${C[colsLg]}`,
    SPACING[gap],
    ALIGN[align],
    className,
  ]}
>
  {@render children()}
</div>