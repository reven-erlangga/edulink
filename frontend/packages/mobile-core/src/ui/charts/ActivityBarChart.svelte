<!--
  CHART · ActivityBarChart (mobile-core charts layer)
  Bar chart ringan via ECharts modular (SVG renderer). Warna dari token mobile
  (--edu-*), ikut dark/light mode lewat event `edulink:theme-changed`, dan
  update otomatis saat data berubah. Dipakai di Beranda guru.
-->
<script lang="ts">
  import { onMount } from 'svelte';
  import * as echarts from 'echarts/core';
  import { BarChart } from 'echarts/charts';
  import { GridComponent, TooltipComponent } from 'echarts/components';
  import { SVGRenderer } from 'echarts/renderers';

  echarts.use([BarChart, GridComponent, TooltipComponent, SVGRenderer]);

  export interface ChartBar {
    label: string;
    value: number;
    /** Warna per bar sebagai nama token CSS (mis. '--edu-success'); kosong = primary. */
    color?: string;
  }

  interface Props {
    data: ChartBar[];
    height?: number;
    unit?: string;
    ariaLabel?: string;
  }

  let { data, height = 188, unit = '', ariaLabel = 'Grafik batang' }: Props = $props();

  let el: HTMLDivElement | undefined = $state();
  let chart: echarts.EChartsType | null = null;

  function token(name: string, fallback: string): string {
    if (typeof document === 'undefined') return fallback;
    return getComputedStyle(document.documentElement).getPropertyValue(name).trim() || fallback;
  }

  function buildOption(): echarts.EChartsCoreOption {
    const primary = token('--edu-primary', '#6d28d9');
    const ink = token('--edu-ink', '#16131f');
    const muted = token('--edu-muted', '#6e6b7b');
    const line = token('--edu-line', '#e8e6ee');
    const surface = token('--edu-card-strong', '#ffffff');
    return {
      animationDuration: 420,
      grid: { left: 6, right: 8, top: 26, bottom: 4, containLabel: true },
      tooltip: {
        trigger: 'axis',
        backgroundColor: surface,
        borderColor: line,
        textStyle: { color: ink, fontSize: 11 },
        axisPointer: { type: 'shadow', shadowStyle: { color: line, opacity: 0.35 } },
        formatter: (params: unknown) => {
          const first = Array.isArray(params) ? params[0] : params;
          const p = first as { name?: string; value?: number };
          return `${p.name ?? ''}: <b>${p.value ?? 0} ${unit}</b>`;
        },
      },
      xAxis: {
        type: 'category',
        data: data.map((d) => d.label),
        axisLine: { lineStyle: { color: line } },
        axisTick: { show: false },
        axisLabel: { color: muted, fontSize: 10, fontWeight: 600 },
      },
      yAxis: {
        type: 'value',
        min: 0,
        minInterval: 0.5,
        splitNumber: 3,
        axisLine: { show: false },
        axisTick: { show: false },
        splitLine: { lineStyle: { color: line, type: 'dashed' } },
        axisLabel: { color: muted, fontSize: 9, formatter: (v: number) => `${v}${unit ? ` ${unit}` : ''}` },
      },
      series: [
        {
          type: 'bar',
          name: unit || 'nilai',
          data: data.map((d) => (d.color ? { value: d.value, itemStyle: { color: token(d.color, primary) } } : d.value)),
          barMaxWidth: 26,
          itemStyle: { color: primary, borderRadius: [7, 7, 0, 0] },
          label: {
            show: true,
            position: 'top',
            color: ink,
            fontSize: 10,
            fontWeight: 700,
            formatter: (p: { value?: number }) => `${p.value ?? 0}`,
          },
        },
      ],
    };
  }

  function render(): void {
    if (!chart) return;
    chart.setOption(buildOption(), { notMerge: true });
  }

  onMount(() => {
    if (!el) return;
    chart = echarts.init(el, undefined, { renderer: 'svg' });
    render();
    const ro = new ResizeObserver(() => chart?.resize());
    ro.observe(el);
    const onTheme = () => render();
    window.addEventListener('edulink:theme-changed', onTheme);
    return () => {
      ro.disconnect();
      window.removeEventListener('edulink:theme-changed', onTheme);
      chart?.dispose();
      chart = null;
    };
  });

  // Data/unit berubah (mis. respons DB) → opsi chart ikut diperbarui.
  $effect(() => {
    void data;
    void unit;
    render();
  });
</script>

<div
  bind:this={el}
  class="mchart"
  role="img"
  aria-label={`${ariaLabel}: ${data.map((d) => `${d.label} ${d.value}${unit ? ` ${unit}` : ''}`).join(', ')}`}
  style={`height:${height}px`}
></div>
