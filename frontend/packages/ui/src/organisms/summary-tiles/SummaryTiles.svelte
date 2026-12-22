<!--
  ORGANISM · SummaryTiles
  Baris kartu ringkasan angka kecil (Total Fees Collected, Student Not Paid,
  Total Outstanding). Berbeda dari StatCard: lebih ringkas, tanpa ikon besar.

  Untuk keuangan & dashboard yayasan (plans/18 §18.3 F-1).
-->
<script lang="ts">
  import type { ClassValue } from 'svelte/elements';
  import Sparkline from '../../charts/sparkline/Sparkline.svelte';
  import type { ChartTone } from '../../charts/chart.types';
  import {
    accentTint,
    patternBackground,
    patternSize,
    type StatCardPattern,
  } from '../../molecules/stat-card/stat-card.pattern';

  interface Tile {
    label: string;
    value: string | number;
    /** Persentase perubahan */
    delta?: number | undefined;
    /** Naik = bagus (default) / turun = bagus */
    positiveIsGood?: boolean;
    trend?: number[];
    tone?: ChartTone;
    /** Pattern latar dekoratif; warnanya mengikuti `tone` tile. */
    pattern?: StatCardPattern;
  }

  interface Props {
    tiles: Tile[];
    /** Tampilkan sparkline */
    showTrend?: boolean;
    /**
     * Jumlah kolom. Default responsif (1 → 2 → 4) seperti dashboard.
     * Isi angka eksplisit kalau butuh 1 kolom penuh (stack vertikal) atau 3.
     */
    cols?: 1 | 2 | 3 | 4;
    class?: ClassValue;
  }

  let { tiles, showTrend = true, cols, class: className = '' }: Props = $props();

  const COLS: Record<1 | 2 | 3 | 4, string> = {
    1: 'grid-cols-1',
    2: 'grid-cols-1 sm:grid-cols-2',
    3: 'grid-cols-1 sm:grid-cols-3',
    4: 'grid-cols-1 sm:grid-cols-2 lg:grid-cols-4',
  };

  /** Hijau kalau arahnya "bagus" (default: naik = bagus). */
  function deltaTone(tile: Tile): 'text-success-600' | 'text-danger-600' {
    if (tile.delta === undefined) return 'text-success-600';
    const rising = tile.delta >= 0;
    const good = (tile.positiveIsGood ?? true) ? rising : !rising;
    return good ? 'text-success-600' : 'text-danger-600';
  }
</script>

<div class={['grid gap-3', cols === undefined ? 'grid-cols-1 sm:grid-cols-2 lg:grid-cols-4' : COLS[cols], className]}>
  {#each tiles as tile (tile.label)}
    <div
      style:background-color={tile.pattern && tile.pattern !== 'none' ? accentTint(tile.tone ?? 'brand') : undefined}
      class="bg-neutral-0 border-neutral-200 relative flex flex-col gap-2 overflow-hidden rounded-xl border p-4"
    >
      {#if tile.pattern && tile.pattern !== 'none'}
        <span
          class="pointer-events-none absolute inset-0"
          style:background-image={patternBackground(tile.tone ?? 'brand', tile.pattern)}
          style:background-size={patternSize(tile.pattern)}
          style:-webkit-mask-image="linear-gradient(to bottom, black 55%, transparent 95%)"
          style:mask-image="linear-gradient(to bottom, black 55%, transparent 95%)"
          aria-hidden="true"
        ></span>
      {/if}
      <p class="text-neutral-500 relative text-2xs">{tile.label}</p>

      <div class="relative flex items-end justify-between gap-3">
        <div class="min-w-0">
          <!-- Skala angka SAMA dengan StatCard (text-2xl): dua-duanya angka KPI. -->
          <p class="text-neutral-900 truncate text-2xl leading-tight font-bold tabular">
            {typeof tile.value === 'number' ? tile.value.toLocaleString('id-ID') : tile.value}
          </p>
          {#if tile.delta !== undefined}
            <p class={['mt-0.5 flex items-center gap-0.5 text-2xs font-semibold tabular', deltaTone(tile)]}>
              <svg viewBox="0 0 16 16" class="size-3 fill-current" aria-hidden="true">
                <path d={tile.delta >= 0 ? 'M8 3.5 13 9H3l5-5.5Z' : 'M8 12.5 3 7h10l-5 5.5Z'} />
              </svg>
              {Math.abs(tile.delta)}%
            </p>
          {/if}
        </div>

        {#if showTrend && tile.trend && tile.trend.length > 1}
          <div class="w-20 shrink-0">
            <Sparkline
              points={tile.trend}
              tone={tile.tone ?? (tile.delta !== undefined && tile.delta < 0 ? 'danger' : 'success')}
              height={28}
              label={tile.label}
            />
          </div>
        {/if}
      </div>
    </div>
  {/each}
</div>