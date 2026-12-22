<!--
  LAYOUT · Stack
  Flow vertikal atau horizontal dengan jarak konsisten.
  Primitif paling dasar — dipakai di mana-mana.
  Layout only: tanpa warna, border, tipografi.
-->
<script lang="ts">
  import type { Snippet } from 'svelte';
  import type { ClassValue } from 'svelte/elements';
  import { SPACING, PADDING, type Spacing, type Padding } from '../types';

  interface Props {
    /** Arah flow */
    direction?: 'vertical' | 'horizontal';
    /** Jarak antar anak */
    gap?: Spacing;
    /** Padding container */
    padding?: Padding;
    /** Rata horizonal (untuk horizontal) */
    align?: 'start' | 'center' | 'end' | 'stretch';
    /** Rata vertikal (untuk vertical) */
    justify?: 'start' | 'center' | 'end' | 'between';
    /** Izinkan anak wrap (default true untuk horizontal) */
    wrap?: boolean;
    /** Lebar container */
    width?: 'auto' | 'full';
    /** Class tambahan dari pemanggil */
    class?: ClassValue;
    children: Snippet;
  }

  let {
    direction = 'vertical',
    gap = 4,
    padding = 0,
    align = 'stretch',
    justify = 'start',
    wrap = true,
    width = 'auto',
    class: className = '',
    children,
  }: Props = $props();

  const ALIGN = {
    start: 'items-start',
    center: 'items-center',
    end: 'items-end',
    stretch: 'items-stretch',
  } as const;

  const JUSTIFY = {
    start: 'justify-start',
    center: 'justify-center',
    end: 'justify-end',
    between: 'justify-between',
  } as const;
</script>

<div
  class={[
    direction === 'horizontal' ? 'flex flex-row' : 'flex flex-col',
    wrap && 'flex-wrap',
    ALIGN[align],
    JUSTIFY[justify],
    SPACING[gap],
    PADDING[padding],
    width === 'full' && 'w-full',
    className,
  ]}
>
  {@render children()}
</div>