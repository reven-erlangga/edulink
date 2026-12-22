/**
 * Charts — visualisasi data via library ECharts (SVG renderer, modular).
 * ECharts init saat hidrasi → selalu dipakai sebagai island `client:visible`
 * (SSR hanya menaruh wadah setinggi `height`, tanpa layout shift).
 *
 * LAYER: charts (setara molecules — boleh import atoms)
 * Import: TIDAK BOLEH import molecules/organisms.
 *
 * Alasan tanpa library:
 * - Bundle kecil; dashboard punya beberapa chart, tiap library menambah ~30–60 KB.
 * - 4 tipe ini (bar, donut, line, sparkline) menutup 90% kebutuhan dashboard.
 * - Kalau nanti butuh chart interaktif kompleks (zoom, brush), barulah pakai library
 *   — dan chart ini tetap dipakai untuk yang statis.
 *
 * Semua data serializable → bisa dikirim dari .astro frontmatter ke island.
 * A11y: `role="img"` + label ringkas, tabel data opsional untuk screen reader.
 */

export { default as BarChart } from './bar-chart/BarChart.svelte';
export { default as DonutChart } from './donut-chart/DonutChart.svelte';
export { default as LineChart } from './line-chart/LineChart.svelte';
export { default as Sparkline } from './sparkline/Sparkline.svelte';

export type { BarDatum, LinePoint, LineSeries, DonutSlice, ChartTone } from './chart.types';
export { formatNumber } from './chart.types';