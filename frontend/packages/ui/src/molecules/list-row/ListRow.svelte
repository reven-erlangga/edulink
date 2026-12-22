<!--
  MOLECULE · ListRow
  Baris daftar generik: leading (ikon/avatar) + konten (judul, subjudul) +
  trailing (badge, aksi, waktu).

  Dipakai untuk: Leave Requests, Notice Board, Student Activity, Todo,
  Upcoming Events — semua list card.

  Kalau bisa diklik → dirender sebagai `<a>`/`<button>`, bukan `<div role="button">`.
-->
<script lang="ts">
  import type { Snippet } from 'svelte';
  import type { ClassValue } from 'svelte/elements';
  import Icon from '../../icons/Icon.svelte';
  import type { IconName } from '../../icons/paths';

  interface Props {
    title: string;
    subtitle?: string;
    accent?: 'none' | 'brand' | 'success' | 'warning' | 'danger' | 'info';
    leading?: Snippet | undefined;
    /** Ikon pemandu sebagai nama — untuk data dari .astro frontmatter */
    leadingIcon?: IconName | undefined;
    badge?: Snippet | undefined;
    trailing?: Snippet | undefined;
    /** Row = tautan navigasi */
    href?: string | undefined;
    /** Row = aksi (klik) */
    onClick?: (() => void) | undefined;
    divided?: boolean;
    class?: ClassValue;
  }

  let {
    title,
    subtitle,
    accent = 'none',
    leading,
    leadingIcon,
    badge,
    trailing,
    href,
    onClick,
    divided = true,
    class: className = '',
  }: Props = $props();

  const ACCENTS = {
    none: '',
    brand: 'bg-brand-500',
    success: 'bg-success-500',
    warning: 'bg-warning-500',
    danger: 'bg-danger-500',
    info: 'bg-info-500',
  } as const;

  const HOVER =
    'hover:bg-neutral-50 -mx-2 rounded-lg px-2 transition-colors duration-(--duration-fast)';
</script>

{#snippet inner()}
  {#if accent !== 'none'}
    <span
      class={['absolute top-3 bottom-3 left-0 w-0.5 rounded-full', ACCENTS[accent]]}
      aria-hidden="true"
    ></span>
  {/if}

  {#if leadingIcon}
    <div class="shrink-0 [&_svg]:size-4" aria-hidden="true">
      <Icon name={leadingIcon} />
    </div>
  {:else if leading}
    <div class="shrink-0">{@render leading()}</div>
  {/if}

  <div class="min-w-0 flex-1">
    <div class="flex flex-wrap items-center gap-1.5">
      <p class="text-neutral-800 truncate text-xs font-medium">{title}</p>
      {#if badge}
        {@render badge()}
      {/if}
    </div>
    {#if subtitle}
      <p class="text-neutral-400 mt-0.5 truncate text-2xs">{subtitle}</p>
    {/if}
  </div>

  {#if trailing}
    <div class="flex shrink-0 items-center gap-1.5">{@render trailing()}</div>
  {/if}
{/snippet}

{#if href}
  <a
    {href}
    class={[
      'relative flex w-full items-center gap-3 py-3 text-left',
      divided && 'border-neutral-100 border-b last:border-b-0',
      HOVER,
      className,
    ]}
  >
    {@render inner()}
  </a>
{:else if onClick}
  <button
    type="button"
    onclick={onClick}
    class={[
      'relative flex w-full cursor-pointer items-center gap-3 py-3 text-left',
      divided && 'border-neutral-100 border-b last:border-b-0',
      HOVER,
      className,
    ]}
  >
    {@render inner()}
  </button>
{:else}
  <div
    class={[
      'relative flex items-center gap-3 py-3',
      divided && 'border-neutral-100 border-b last:border-b-0',
      className,
    ]}
  >
    {@render inner()}
  </div>
{/if}