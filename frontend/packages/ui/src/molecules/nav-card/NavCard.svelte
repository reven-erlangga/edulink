<!--
  MOLECULE · NavCard
  Kartu navigasi: permukaan seperti Card, isi ikon + judul + subjudul,
  badge opsional, chevron penanda tautan. Semantika `<a>` asli.

  Dipakai untuk shortcut dashboard (impor siswa, rekap, rapor, notifikasi)
  menggantikan tile inline satu-satu di halaman.
-->
<script lang="ts">
  import type { NavCardProps } from './nav-card.types';
  import type { TileTone } from '../card.types';
  import Icon from '../../icons/Icon.svelte';

  let {
    href,
    title,
    subtitle,
    icon,
    iconName,
    badge,
    tone = 'brand',
    class: className = '',
  }: NavCardProps = $props();

  const TONE_BOXES: Record<TileTone, string> = {
    brand: 'bg-brand-50 text-brand-600 dark:bg-brand-500/15',
    success: 'bg-success-50 text-success-600 dark:bg-success-500/15',
    warning: 'bg-warning-50 text-warning-600 dark:bg-warning-500/15',
    danger: 'bg-danger-50 text-danger-600 dark:bg-danger-500/15',
    info: 'bg-info-50 text-info-600 dark:bg-info-500/15',
    accent: 'bg-accent-100 text-accent-600 dark:bg-accent-500/15',
    violet: 'bg-violet-100 text-violet-600 dark:bg-violet-500/15',
  };
</script>

<a
  {href}
  class={[
    'group border-neutral-200 bg-neutral-0 hover:border-brand-300 hover:shadow-md flex items-center gap-3 rounded-xl border p-5 shadow-xs transition-[border-color,box-shadow] duration-(--duration-base) ease-(--ease-out-soft)',
    className,
  ]}
>
  {#if iconName || icon}
    <span
      class={['flex size-10 shrink-0 items-center justify-center rounded-lg [&_svg]:size-5', TONE_BOXES[tone]]}
      aria-hidden="true"
    >
      {#if iconName}
        <Icon name={iconName} />
      {:else if icon}
        {@render icon()}
      {/if}
    </span>
  {/if}

  <span class="min-w-0 flex-1">
    <span class="text-neutral-900 block truncate text-sm font-semibold">{title}</span>
    {#if subtitle}
      <span class="text-neutral-500 block truncate text-xs">{subtitle}</span>
    {/if}
  </span>

  {#if badge !== undefined}
    <span
      class="bg-brand-600 text-white flex shrink-0 items-center justify-center rounded-full px-2 py-0.5 text-2xs font-semibold tabular"
      aria-label={`${badge} baru`}
    >
      {badge}
    </span>
  {/if}

  <Icon
    name="chevronRight"
    class="text-neutral-400 group-hover:text-neutral-700 size-3.5 shrink-0 transition-[color,transform] group-hover:translate-x-0.5"
  />
</a>
