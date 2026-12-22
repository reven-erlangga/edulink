<!--
  MOLECULE · ActionTile
  Tile ikon + label untuk Quick Links & shortcut bar.
  Tap target minimum 48px (plans/18 §18.6 — device teachers).
-->
<script lang="ts">
  import type { Snippet } from 'svelte';
  import type { ClassValue } from 'svelte/elements';
  import type { TileTone } from '../card.types';
  import Icon from '../../icons/Icon.svelte';
  import type { IconName } from '../../icons/paths';

  interface Props {
    label: string;
    /** Ikon sebagai Snippet (pakai dari Svelte parent) */
    icon?: Snippet | undefined;
    /** Ikon sebagai nama — dipakai kalau data datang dari .astro frontmatter */
    iconName?: IconName | undefined;
    href?: string | undefined;
    tone?: TileTone;
    /** Tampilkan chevron di kanan */
    chevron?: boolean;
    /** Badge notifikasi di kanan */
    badge?: string | number | undefined;
    onClick?: () => void;
    class?: ClassValue;
  }

  let {
    label,
    icon,
    iconName,
    href,
    tone = 'brand',
    chevron = false,
    badge,
    onClick,
    class: className = '',
  }: Props = $props();

  const TILE_CLASS = [
    'group flex min-h-12 w-full items-center gap-2.5 rounded-lg border border-transparent px-3 py-2.5 text-left',
    'transition-colors duration-(--duration-base) ease-(--ease-out-soft)',
  ];

  const SURFACES: Record<TileTone, string> = {
    brand: 'bg-brand-50 hover:bg-brand-100 text-brand-600',
    success: 'bg-success-50 hover:bg-success-100 text-success-600',
    warning: 'bg-warning-50 hover:bg-warning-100 text-warning-600',
    danger: 'bg-danger-50 hover:bg-danger-100 text-danger-600',
    info: 'bg-info-50 hover:bg-info-100 text-info-600',
    accent: 'bg-accent-100 hover:bg-accent-400/30 text-accent-600',
    violet: 'bg-violet-100 hover:bg-violet-500/20 text-violet-600',
  };
</script>

{#snippet iconBox()}
  {#if iconName}
    <Icon name={iconName} />
  {:else if icon}
    {@render icon()}
  {/if}
{/snippet}

{#snippet inner()}
  <span class="flex size-9 shrink-0 items-center justify-center rounded-lg bg-white/70 [&_svg]:size-5">
    {@render iconBox()}
  </span>

  <span class="min-w-0 flex-1 truncate text-xs font-medium">{label}</span>

  {#if badge !== undefined}
    <span
      class="rounded-full bg-white/80 px-1 py-0.5 text-2xs font-semibold tabular"
      aria-label={`${badge} baru`}
    >
      {badge}
    </span>
  {/if}

  {#if chevron}
    <svg
      viewBox="0 0 16 16"
      class="size-3.5 shrink-0 opacity-50 transition-transform group-hover:translate-x-0.5"
      aria-hidden="true"
    >
      <path d="M6 3.5 10.5 8 6 12.5l-1-1L8.5 8 5 4.5l1-1Z" fill="currentColor" />
    </svg>
  {/if}
{/snippet}

{#if href}
  <a {href} class={[TILE_CLASS, SURFACES[tone], className]}>
    {@render inner()}
  </a>
{:else}
  <button type="button" onclick={onClick} class={[TILE_CLASS, SURFACES[tone], className]}>
    {@render inner()}
  </button>
{/if}
