<!--
  MOLECULE · StatCard
  Kartu KPI: angka besar + label + delta + (opsional) breakdown Active/Inactive.

  Untuk dashboard EduLink (plans/18 §18.3 S-1):
    - Total Siswa → stat card
    - Absensi hari ini → stat card
    - Tagihan tertunggak → stat card

  Kalau `onClick` diberikan, dirender sebagai `<button>` (elemen interaktif
  sungguhan). Tidak ada `role="button"` pada `<div>` — itu pola salah yang
  damaging untuk keyboard & screen reader.
-->
<script lang="ts">
  import type { Snippet } from 'svelte';
  import type { ClassValue } from 'svelte/elements';
  import type { StatAccentTone, StatDeltaTone } from '../card.types';
  import Progress from '../../atoms/progress/Progress.svelte';
  import Icon from '../../icons/Icon.svelte';
  import type { IconName } from '../../icons/paths';
  import { accentTint, patternBackground, patternSize, type StatCardPattern } from './stat-card.pattern';

  interface Props {
    label: string;
    value: string | number;
    /** Warna kotak ikon — aksen status kartu */
    accent?: StatAccentTone;
    /**
     * Pattern latar dekoratif (dinamis, bisa dipilih per kartu). Warna pattern
     * & tint mengikuti `accent` — sama dengan background chip ikon.
     */
    pattern?: StatCardPattern;
    /** Persentase perubahan vs periode lalu */
    delta?: number | undefined;
    deltaTone?: StatDeltaTone;
    deltaLabel?: string;
    /** Ikon sebagai Snippet (dari Svelte parent) */
    icon?: Snippet | undefined;
    /** Ikon sebagai nama — dipakai kalau data datang dari .astro frontmatter */
    iconName?: IconName | undefined;
    /** Pecah Active/Inactive — `{ label, value, tone }` */
    breakdown?: { label: string; value: string | number; tone?: 'default' | 'muted' }[] | undefined;
    /** Persentase untuk progress di atas breakdown */
    progress?: number | undefined;
    onClick?: (() => void) | undefined;
    class?: ClassValue;
  }

  let {
    label,
    value,
    accent = 'brand',
    pattern = 'none',
    delta,
    deltaTone,
    deltaLabel,
    icon,
    iconName,
    breakdown,
    progress,
    onClick,
    class: className = '',
  }: Props = $props();

  const ACCENTS: Record<StatAccentTone, string> = {
    brand: 'bg-brand-50 text-brand-600 dark:bg-brand-500/15',
    success: 'bg-success-50 text-success-600 dark:bg-success-500/15',
    warning: 'bg-warning-50 text-warning-600 dark:bg-warning-500/15',
    danger: 'bg-danger-50 text-danger-600 dark:bg-danger-500/15',
    info: 'bg-info-50 text-info-600 dark:bg-info-500/15',
    neutral: 'bg-neutral-100 text-neutral-600 dark:bg-neutral-500/15 dark:text-neutral-300',
  };

  const DELTA_TONES: Record<StatDeltaTone, string> = {
    success: 'bg-success-50 text-success-700 dark:bg-success-500/15 dark:text-success-400',
    danger: 'bg-danger-50 text-danger-700 dark:bg-danger-500/15 dark:text-danger-400',
    neutral: 'bg-neutral-100 text-neutral-600 dark:bg-neutral-500/15 dark:text-neutral-300',
  };

  /** Tone otomatis dari arah delta kalau tidak diberikan. */
  const resolvedTone = $derived<StatDeltaTone>(
    deltaTone ?? (delta === undefined ? 'neutral' : delta >= 0 ? 'success' : 'danger'),
  );
</script>

{#snippet body()}
  {#if pattern !== 'none'}
    <span
      class="pointer-events-none absolute inset-0"
      style:background-image={patternBackground(accent, pattern)}
      style:background-size={patternSize(pattern)}
      style:-webkit-mask-image="linear-gradient(to bottom, black 55%, transparent 95%)"
      style:mask-image="linear-gradient(to bottom, black 55%, transparent 95%)"
      aria-hidden="true"
    ></span>
  {/if}
  <!-- Ikon + label + delta -->
  <div class="relative flex items-start justify-between gap-2">
    <div class="flex items-center gap-2">
      {#if iconName || icon}
        <span
          class={['flex size-9 shrink-0 items-center justify-center rounded-lg [&_svg]:size-5', ACCENTS[accent]]}
          aria-hidden="true"
        >
          {#if iconName}
            <Icon name={iconName} />
          {:else if icon}
            {@render icon()}
          {/if}
        </span>
      {/if}
      <span class="text-neutral-500 text-xs font-medium">{label}</span>
    </div>

    {#if delta !== undefined}
      <span
        class={[
          'flex shrink-0 items-center gap-0.5 rounded-full px-2 py-0.5 text-2xs font-semibold tabular',
          DELTA_TONES[resolvedTone],
        ]}
        title={deltaLabel ?? 'Perubahan vs periode sebelumnya'}
      >
        <Icon name={(delta ?? 0) >= 0 ? 'arrowUp' : 'arrowDown'} class="size-3" />
        {Math.abs(delta)}%
      </span>
    {/if}
  </div>

  <!-- Nilai utama — angka diformat id-ID di sini supaya semua pemanggil konsisten
       (3.654 bukan 3654). String dibiarkan apa adanya (mis. "Rp …"). -->
  <div class="relative">
    <p class="text-neutral-900 text-2xl leading-tight font-bold tabular">
      {typeof value === 'number' ? value.toLocaleString('id-ID') : value}
    </p>
    {#if deltaLabel}
      <p class="text-neutral-500 mt-0.5 text-2xs">{deltaLabel}</p>
    {/if}
  </div>

  <!-- Breakdown Active / Inactive -->
  {#if breakdown && breakdown.length > 0}
    <div class="relative mt-auto flex flex-col gap-2">
      {#if progress !== undefined}
        <Progress value={progress} size="xs" label={`${label} — proporsi aktif`} />
      {/if}
      <div class="flex flex-wrap items-center gap-x-4 gap-y-1">
        {#each breakdown as row (row.label)}
          <span class="text-neutral-500 flex items-center gap-1.5 text-2xs">
            <span
              class={['size-1.5 rounded-full', row.tone === 'muted' ? 'bg-neutral-300' : 'bg-brand-400']}
              aria-hidden="true"
            ></span>
            {row.label}:
            <strong class="text-neutral-800 font-semibold tabular">
              {typeof row.value === 'number' ? row.value.toLocaleString('id-ID') : row.value}
            </strong>
          </span>
        {/each}
      </div>
    </div>
  {/if}
{/snippet}

{#if onClick}
  <button
    type="button"
    onclick={onClick}
    style:background-color={pattern !== 'none' ? accentTint(accent) : undefined}
    class={[
      'bg-neutral-0 border-neutral-200 hover:border-brand-300 hover:shadow-md relative flex w-full cursor-pointer',
      'flex-col gap-3 overflow-hidden rounded-xl border p-4 text-left shadow-xs transition-[border-color,box-shadow]',
      className,
    ]}
  >
    {@render body()}
  </button>
{:else}
  <div
    style:background-color={pattern !== 'none' ? accentTint(accent) : undefined}
    class={[
      'bg-neutral-0 border-neutral-200 relative flex flex-col gap-3 overflow-hidden rounded-xl border p-4 shadow-xs',
      className,
    ]}
  >
    {@render body()}
  </div>
{/if}