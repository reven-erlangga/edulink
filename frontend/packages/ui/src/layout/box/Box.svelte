<!--
  LAYOUT · Box
  Wrapper generik — hanya mengatur space (padding, border, surface, rounded).
  Bukan container layout; untuk flow/grid pakai Stack/Grid/Split.

  Catatan: `as` polymorphic tidak aman di Svelte 5 (dynamic tag berubah tipe),
  jadi elemen tetap `div`. Pakai wrapper semantik di luar bila perlu.
-->
<script lang="ts">
  import type { Snippet } from 'svelte';
  import type { ClassValue } from 'svelte/elements';
  import { PADDING, type Padding } from '../types';

  interface Props {
    padding?: Padding;
    bordered?: boolean;
    /** Background */
    surface?: 'none' | 'card' | 'muted' | 'brand';
    rounded?: 'none' | 'sm' | 'md' | 'lg' | 'xl';
    full?: boolean;
    /** Role semantik, hanya informational */
    role?: string;
    class?: ClassValue;
    children: Snippet;
  }

  let {
    padding = 0,
    bordered = false,
    surface = 'none',
    rounded = 'none',
    full = false,
    role,
    class: className = '',
    children,
  }: Props = $props();

  const SURFACE = {
    none: '',
    card: 'bg-neutral-0 shadow-xs',
    muted: 'bg-neutral-50',
    brand: 'bg-brand-50',
  } as const;

  const ROUNDED = {
    none: '',
    sm: 'rounded-sm',
    md: 'rounded-md',
    lg: 'rounded-lg',
    xl: 'rounded-xl',
  } as const;
</script>

<div
  role={role}
  class={[
    SURFACE[surface],
    bordered && 'border-neutral-200 border',
    ROUNDED[rounded],
    PADDING[padding],
    full && 'w-full',
    className,
  ]}
>
  {@render children()}
</div>