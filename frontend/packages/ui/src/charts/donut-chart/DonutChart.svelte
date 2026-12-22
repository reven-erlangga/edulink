<!--
  CHART · DonutChart (ECharts)
  Donut via library ECharts (SVG renderer).
  `centerLabel` + `centerValue` untuk isi tengah donut (via title ECharts,
  sehingga ikut me-render saat SSR tidak tersedia — teks tengah selalu ada
  karena juga dirender sebagai HTML di bawah).

  A11y: role="img" + label ringkas.
-->
<script lang="ts">
  import type { ClassValue } from 'svelte/elements';
  import { onMount } from 'svelte';
  import { mountChart, toneColor, resolveToken, type EChartsOption } from '../echarts';
  import { type DonutSlice } from '../chart.types';

  interface Props {
    data: DonutSlice[];
    size?: number;
    /** Lebar cincin (px) */
    thickness?: number;
    /** Label di tengah atas */
    centerLabel?: string;
    /** Nilai besar di tengah */
    centerValue?: string | number;
    /** Label kecil di bawah nilai tengah */
    centerSub?: string;
    /** Jarak antar irisan (derajat — ECharts memakai derajat, terverifikasi) */
    gap?: number;
    class?: ClassValue;
  }

  let {
    data,
    size = 180,
    thickness = 22,
    centerLabel,
    centerValue,
    centerSub,
    gap = 2,
    class: className = '',
  }: Props = $props();

  const uid = $props.id();
  const titleId = `donut-${uid}-title`;

  const total = $derived(Math.max(1, data.reduce((acc, d) => acc + d.value, 0)));

  const title = $derived(
    `Donut chart: ${data.map((d) => `${d.label} ${Math.round((d.value / total) * 100)}%`).join(', ')}`,
  );

  let el: HTMLDivElement | undefined = undefined;

  function buildOption(): EChartsOption {
    return {
      animationDuration: 600,
      tooltip: { show: false },
      legend: { show: false },
      // Teks tengah TIDAK di sini (sudah ada sebagai HTML overlay di bawah,
      // supaya tampil sebelum hidrasi dan tidak dobel).
      series: [
        {
          type: 'pie',
          radius: [size / 2 - thickness, size / 2],
          center: ['50%', '50%'],
          padAngle: gap,
          label: { show: false },
          labelLine: { show: false },
          emphasis: { disabled: true },
          data: data.map((d) => ({
            name: d.label,
            value: d.value,
            itemStyle: { color: toneColor(d.tone ?? 'brand') },
          })),
        },
      ],
    };
  }

  onMount(() => {
    if (!el) return;
    return mountChart(el, buildOption);
  });
</script>

<figure
  class={['relative inline-flex items-center justify-center', className]}
  style={`width:${size}px;height:${size}px`}
  role="img"
  aria-labelledby={titleId}
>
  <span id={titleId} class="sr-only">{title}</span>
  <!-- Island client:visible — ECharts init saat hidrasi. Teks tengah berupa
       HTML (selalu ada, termasuk sebelum JS jalan). -->
  <div bind:this={el} class="absolute inset-0" aria-hidden="true"></div>

  {#if centerLabel || centerValue || centerSub}
    <div
      class="pointer-events-none absolute inset-0 flex flex-col items-center justify-center text-center"
    >
      {#if centerValue !== undefined}
        <span class="text-neutral-900 text-xl leading-tight font-bold tabular">
          {typeof centerValue === 'number' ? centerValue.toLocaleString('id-ID') : centerValue}
        </span>
      {/if}
      {#if centerLabel}
        <span class="text-neutral-500 text-2xs">{centerLabel}</span>
      {/if}
      {#if centerSub}
        <span class="text-neutral-400 mt-0.5 text-2xs">{centerSub}</span>
      {/if}
    </div>
  {/if}
</figure>
