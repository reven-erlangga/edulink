<!--
  CHART · BarChart (ECharts)
  Bar chart via library ECharts (SVG renderer).

  Mendukung:
  - Single series (satu batang per label)
  - Stacked (value + value2)

  A11y: `role="img"` + label ringkas, tabel data tersedia untuk screen reader
  lewat `<table class="sr-only">` (opsional `showTable`).

  Data serializable → bisa dikirim dari .astro frontmatter ke island.
  Chart di-mount saat island hidrasi (client:visible); SSR menaruh wadah
  setinggi `height` supaya tidak layout shift.
-->
<script lang="ts">
  import type { ClassValue } from 'svelte/elements';
  import { onMount } from 'svelte';
  import { mountChart, toneColor, resolveToken, type EChartsOption } from '../echarts';
  import { formatNumber, type BarDatum, type ChartTone } from '../chart.types';

  interface Props {
    data: BarDatum[];
    /** Tinggi area chart dalam px */
    height?: number;
    /** (Diabaikan ECharts — lebar selalu mengikuti container.) */
    width?: number;
    tone?: ChartTone;
    tone2?: ChartTone;
    /** Tampilkan sumbu Y dengan label */
    showAxis?: boolean;
    /** Jumlah ticks sumbu Y */
    yTicks?: number;
    /** Label sumbu Y (mis. "Siswa") */
    yLabel?: string;
    /** Sembunyikan label sumbu X (untuk data banyak) */
    showXLabels?: boolean;
    /** Sisipkan tabel data tersembunyi untuk a11y */
    showTable?: boolean;
    /** Radius batang */
    radius?: number;
    class?: ClassValue;
  }

  let {
    data,
    height = 220,
    width: _width = 600,
    tone = 'brand',
    tone2 = 'neutral',
    showAxis = true,
    yTicks = 4,
    yLabel,
    showXLabels = true,
    showTable = false,
    radius = 4,
    class: className = '',
  }: Props = $props();

  const uid = $props.id();
  const titleId = `bar-${uid}-title`;

  const hasStack = $derived(data.some((d) => d.value2 !== undefined));

  const title = $derived(
    `Grafik batang${hasStack ? ' bertumpuk' : ''}: ${data.length} kategori`,
  );

  let el: HTMLDivElement | undefined = undefined;

  /** Format tick Y yang ringkas: 1rb, dst. */
  function tickFormat(v: number): string {
    return v >= 1000 ? `${Math.round(v / 1000)}rb` : formatNumber(Math.round(v));
  }

  function buildOption(): EChartsOption {
    const c1 = toneColor(tone);
    const c2 = toneColor(tone2);
    const gridLine = resolveToken('--color-neutral-100');
    const tickColor = resolveToken('--color-neutral-400');
    return {
      animationDuration: 600,
      tooltip: { show: false },
      legend: { show: false },
      grid: {
        left: showAxis ? 44 : 8,
        right: 8,
        top: 12,
        bottom: showXLabels ? 28 : 8,
      },
      xAxis: {
        type: 'category',
        data: data.map((d) => d.label),
        show: showXLabels,
        axisLine: { show: false },
        axisTick: { show: false },
        axisLabel: { color: tickColor, fontSize: 9 },
      },
      yAxis: {
        type: 'value',
        min: 0,
        splitNumber: yTicks,
        show: showAxis,
        splitLine: { lineStyle: { color: gridLine } },
        axisLabel: { color: tickColor, fontSize: 9, formatter: tickFormat },
      },
      series: hasStack
        ? [
            {
              type: 'bar',
              name: 'Utama',
              stack: 'total',
              data: data.map((d) => d.value),
              itemStyle: { color: c1, borderRadius: 0 },
              barWidth: '50%',
              silent: true,
            },
            {
              type: 'bar',
              name: 'Kedua',
              stack: 'total',
              data: data.map((d) => d.value2 ?? 0),
              itemStyle: { color: c2, borderRadius: [radius, radius, 0, 0] },
              barWidth: '50%',
              silent: true,
            },
          ]
        : [
            {
              type: 'bar',
              name: 'Utama',
              data: data.map((d) => d.value),
              itemStyle: { color: c1, borderRadius: [radius, radius, 0, 0] },
              barWidth: '55%',
              silent: true,
            },
          ],
    };
  }

  onMount(() => {
    if (!el) return;
    return mountChart(el, buildOption);
  });
</script>

<figure class={['relative w-full', className]}>
  {#if yLabel}
    <figcaption class="text-neutral-400 mb-1 text-2xs">{yLabel}</figcaption>
  {/if}

  <div
    bind:this={el}
    role="img"
    aria-labelledby={titleId}
    style={`height:${height}px`}
    class="w-full"
  >
    <span id={titleId} class="sr-only">{title}</span>
  </div>

  {#if showTable}
    <table class="sr-only">
      <caption>Data grafik batang: {data.length} kategori</caption>
      <tbody>
        {#each data as d (d.label)}
          <tr>
            <th scope="row">{d.label}</th>
            <td>{formatNumber(d.value)}</td>
            {#if d.value2 !== undefined}
              <td>{formatNumber(d.value2)}</td>
            {/if}
          </tr>
        {/each}
      </tbody>
    </table>
  {/if}
</figure>
