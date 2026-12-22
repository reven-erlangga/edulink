<!--
  CHART · LineChart (ECharts)
  Line/area via library ECharts (SVG renderer).
  Mendukung multi-series, dengan area fill opsional.

  A11y: role="img" + label ringkas.
-->
<script lang="ts">
  import type { ClassValue } from 'svelte/elements';
  import { onMount } from 'svelte';
  import { mountChart, toneColor, resolveToken, type EChartsOption } from '../echarts';
  import { formatNumber, type LineSeries } from '../chart.types';

  interface Props {
    series: LineSeries[];
    labels: string[];
    height?: number;
    width?: number;
    showArea?: boolean;
    showDots?: boolean;
    showXLabels?: boolean;
    class?: ClassValue;
  }

  let {
    series,
    labels,
    height = 160,
    width: _width = 400,
    showArea = true,
    showDots = false,
    showXLabels = true,
    class: className = '',
  }: Props = $props();

  const uid = $props.id();
  const titleId = `line-${uid}-title`;

  const title = $derived(`Grafik garis: ${series.map((s) => s.name).join(', ')}`);

  let el: HTMLDivElement | undefined = undefined;

  /** Format tick Y yang ringkas. */
  function tickFormat(v: number): string {
    return formatNumber(Math.round(v));
  }

  function buildOption(): EChartsOption {
    const tickColor = resolveToken('--color-neutral-400');
    const gridLine = resolveToken('--color-neutral-100');
    return {
      animationDuration: 600,
      tooltip: { show: false },
      legend: { show: false },
      grid: { left: 42, right: 10, top: 10, bottom: showXLabels ? 22 : 8 },
      xAxis: {
        type: 'category',
        data: labels,
        show: showXLabels,
        axisLine: { show: false },
        axisTick: { show: false },
        axisLabel: { color: tickColor, fontSize: 9 },
      },
      yAxis: {
        type: 'value',
        show: true,
        splitNumber: 3,
        splitLine: { lineStyle: { color: gridLine } },
        axisLabel: { color: tickColor, fontSize: 9, formatter: tickFormat },
      },
      series: series.map((s) => {
        const color = toneColor(s.tone ?? 'brand');
        const filled = showArea || s.filled === true;
        return {
          type: 'line',
          name: s.name,
          data: s.points,
          smooth: false,
          symbol: showDots ? 'circle' : 'none',
          symbolSize: 5,
          lineStyle: { color, width: 2, cap: 'round' as const, join: 'round' as const },
          itemStyle: { color },
          areaStyle: filled ? { color, opacity: 0.15 } : undefined,
          silent: true,
        };
      }),
    };
  }

  onMount(() => {
    if (!el) return;
    return mountChart(el, buildOption);
  });
</script>

<figure class={['w-full', className]} role="img" aria-labelledby={titleId}>
  <span id={titleId} class="sr-only">{title}</span>
  <!-- Island client:visible — ECharts init saat hidrasi. -->
  <div bind:this={el} style={`height:${height}px`} class="w-full" aria-hidden="true"></div>
</figure>
