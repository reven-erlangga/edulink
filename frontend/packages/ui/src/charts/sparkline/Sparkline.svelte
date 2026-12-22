<!--
  CHART · Sparkline (ECharts)
  Garis tren mini tanpa sumbu/label via library ECharts (SVG renderer).
  Dipakai di dalam StatCard, list row, dan health indicator.

  Fewer than 2 points → renders a flat line in the middle.
-->
<script lang="ts">
  import type { ClassValue } from 'svelte/elements';
  import { onMount } from 'svelte';
  import { mountChart, toneColor, type EChartsOption } from '../echarts';
  import { type ChartTone } from '../chart.types';

  interface Props {
    points: number[];
    width?: number;
    height?: number;
    tone?: ChartTone;
    /** Isi area halus di bawah garis */
    filled?: boolean;
    strokeWidth?: number;
    label?: string;
    class?: ClassValue;
  }

  let {
    points,
    width: _width = 100,
    height = 28,
    tone = 'brand',
    filled = true,
    strokeWidth = 1.5,
    label = 'Tren',
    class: className = '',
  }: Props = $props();

  const uid = $props.id();
  const titleId = `spark-${uid}-title`;

  let el: HTMLDivElement | undefined = undefined;

  function buildOption(): EChartsOption {
    const color = toneColor(tone);
    return {
      animationDuration: 400,
      tooltip: { show: false },
      legend: { show: false },
      grid: { left: 0, right: 0, top: 2, bottom: 0 },
      xAxis: { type: 'category', data: points.map((_, i) => i), show: false },
      yAxis: { type: 'value', show: false, min: 'dataMin', max: 'dataMax' },
      series: [
        {
          type: 'line',
          data: points,
          symbol: 'none',
          lineStyle: { color, width: strokeWidth, cap: 'round' as const },
          areaStyle: filled ? { color, opacity: 0.1 } : undefined,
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

<div
  role="img"
  aria-labelledby={titleId}
  style={`height:${height}px`}
  class={['w-full', className]}
>
  <span id={titleId} class="sr-only">{label} — tren</span>
  <!-- Island client:visible — ECharts init saat hidrasi. -->
  <div bind:this={el} class="h-full w-full" aria-hidden="true"></div>
</div>
