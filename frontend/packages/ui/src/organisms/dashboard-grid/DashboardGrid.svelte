<!--
  ORGANISM · DashboardGrid
  Grid 12 kolom untuk dashboard. Kartu-kartu dashboard "dijahit" di sini supaya
  proporsi & ritme visual konsisten antar halaman.

  Pemakaian:
    <DashboardGrid>
      <div class="lg:col-span-8"><ChartCard /></div>   ← 2/3 lebar
      <div class="lg:col-span-4"><ListCard /></div>     ← 1/3 lebar
    </DashboardGrid>

  Kenapa tidak ada komponen `<Span>`: `size={8}` menyembunyikan class aslinya, dan
  hampir selalu butuh penyesuaian per layar. Class utility biasa lebih jujur dan
  lebih mudah di-debug.

  Mobile: SEMUA kartu jadi full width (col-span-12). Sengaja — kartu dashboard
  di HP selalu vertikal supaya tidak sempit (plans/18 §18.6).

  Baris baru otomatis: pakai `lg:col-start-1` pada kartu yang harus mulai baris.
-->
<script lang="ts">
  import type { Snippet } from 'svelte';
  import type { ClassValue } from 'svelte/elements';
  import type { Padding } from '../../layout/types';

  interface Props {
    /** Gap antar kartu */
    gap?: 2 | 3 | 4 | 5 | 6;
    /** Padding area dashboard (default 0 — halaman sudah punya px-4 via wrapper) */
    padding?: Padding;
    /** Lebar maksimum area */
    maxWidth?: 'sm' | 'md' | 'lg' | 'xl' | 'full';
    class?: ClassValue;
    children: Snippet;
  }

  let { gap = 4, padding = 0, maxWidth = 'full', class: className = '', children }: Props = $props();

  const GAP = { 2: 'gap-2', 3: 'gap-3', 4: 'gap-4', 5: 'gap-5', 6: 'gap-6' } as const;

  const PADDING = { 0: '', 1: 'p-1', 2: 'p-2', 3: 'p-3', 4: 'p-4', 5: 'p-5', 6: 'p-6', 8: 'p-8' } as const;

  const MAX = {
    sm: 'max-w-2xl',
    md: 'max-w-4xl',
    lg: 'max-w-6xl',
    xl: 'max-w-7xl',
    full: 'max-w-full',
  } as const;
</script>

<div
  class={[
    'mx-auto grid w-full grid-cols-12',
    GAP[gap],
    PADDING[padding],
    MAX[maxWidth],
    className,
  ]}
>
  {@render children()}
</div>