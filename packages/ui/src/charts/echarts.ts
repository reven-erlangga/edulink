/**
 * Fondasi ECharts untuk design system.
 *
 * - Import modular (`echarts/core`) supaya bundle tree-shakeable — hanya
 *   Bar/Pie/Line + Grid/Title + SVG renderer yang dibundel.
 * - Warna SELALU dari token: `resolveToken('--color-brand-500')` membaca nilai
 *   komputasi dari CSS variable (single source of truth di styles/index.css).
 *   Jangan hardcode hex/oklch di sini.
 * - Chart me-render ulang warnanya saat tema berubah (`edulink:theme-changed`,
 *   di-dispatch Topbar saat toggle matahari). Daftar lewat `onThemeChange()`.
 */
import * as echarts from 'echarts/core';
import { BarChart, PieChart, LineChart } from 'echarts/charts';
import { GridComponent } from 'echarts/components';
import { SVGRenderer } from 'echarts/renderers';
import type { ChartTone } from './chart.types';

echarts.use([BarChart, PieChart, LineChart, GridComponent, SVGRenderer]);

export type EChartsInstance = ReturnType<typeof echarts.init>;
export type EChartsOption = Parameters<EChartsInstance['setOption']>[0];

/** Baca nilai token dari CSS variable. Client-only (dipanggil saat mount). */
export function resolveToken(name: string, fallback = ''): string {
  if (typeof document === 'undefined') return fallback;
  return (
    getComputedStyle(document.documentElement).getPropertyValue(name).trim() || fallback
  );
}

/** Warna tone dari token, shade default 500. */
export function toneColor(tone: ChartTone, shade = 500): string {
  return resolveToken(`--color-${tone}-${shade}`);
}

/** Nama event global saat tema terang/gelap berubah. */
export const THEME_EVENT = 'edulink:theme-changed';

/** Daftarkan refresh saat tema berubah. Kembalikan fungsi unsubscribe. */
export function onThemeChange(listener: () => void): () => void {
  if (typeof window === 'undefined') return () => {};
  window.addEventListener(THEME_EVENT, listener);
  return () => window.removeEventListener(THEME_EVENT, listener);
}

/** Pasang chart ke elemen + auto-resize. Kembalikan cleanup untuk onMount. */
export function mountChart(
  el: HTMLElement,
  buildOption: () => EChartsOption,
): () => void {
  const chart = echarts.init(el, undefined, { renderer: 'svg' });
  chart.setOption(buildOption());

  const refresh = () => chart.setOption(buildOption(), { replaceMerge: ['series', 'xAxis', 'yAxis'] });
  const offTheme = onThemeChange(refresh);

  const ro = new ResizeObserver(() => chart.resize());
  ro.observe(el);

  return () => {
    ro.disconnect();
    offTheme();
    chart.dispose();
  };
}
