<!--
  MOLECULE · NavItem
  Satu item menu sidebar. `active` menandai halaman saat ini.

  `icon` opsional — untuk sub-item bertingkat (indent) ikon boleh dihilangkan.

  A11y: `aria-current="page"` saat aktif — bukan hanya styling.
-->
<script lang="ts">
  import type { Snippet } from 'svelte';
  import type { ClassValue } from 'svelte/elements';
  import Icon from '../../icons/Icon.svelte';
  import type { IconName } from '../../icons/paths';

  interface Props {
    label: string;
    href?: string | undefined;
    /** Ikon sebagai Snippet (pakai kalau component) */
    icon?: Snippet | undefined;
    /** Ikon sebagai nama — WAJIB kalau data datang dari Astro frontmatter */
    iconName?: IconName | undefined;
    active?: boolean;
    /** Jumlah anak item → mengaktifkan chevron */
    hasChildren?: boolean;
    expanded?: boolean;
    /** Badge di kanan (jumlah, "baru", dll) */
    badge?: string | number | undefined;
    /** Mode collapsed: sembunyikan label, sisakan `title` */
    collapsed?: boolean;
    /** Indentasi (untuk sub-item) */
    nested?: boolean;
    onClick?: () => void;
    class?: ClassValue;
  }

  let {
    label,
    href,
    icon,
    iconName,
    active = false,
    hasChildren = false,
    expanded = false,
    badge,
    collapsed = false,
    nested = false,
    onClick,
    class: className = '',
  }: Props = $props();

  const ROW = $derived([
    'flex items-center rounded-lg text-xs font-medium transition-colors duration-(--duration-fast)',
    collapsed ? 'h-10 w-10 justify-center' : nested ? 'h-8 w-full pl-2' : 'h-10 w-full px-2.5 gap-2.5',
    active
      ? 'bg-brand-50 text-brand-700 font-semibold dark:bg-brand-950 dark:text-brand-200'
      : 'text-neutral-600 hover:bg-neutral-100 hover:text-neutral-900',
  ]);

  /** Kotak ikon ala referensi: 28px, rounded, border halus. Saat aktif, kotaknya
      ikut gelap di atas pill terang. Sub-item (nested) tidak punya kotak ikon. */
  const ICON_BOX = $derived([
    'flex shrink-0 items-center justify-center rounded-md border [&_svg]:size-4',
    nested
      ? 'hidden'
      : collapsed
        ? 'size-7'
        : 'size-7',
    active
      ? 'border-brand-200 bg-neutral-0 text-brand-700 dark:border-brand-800 dark:bg-brand-900 dark:text-brand-200'
      : 'border-neutral-200 bg-neutral-0 text-neutral-500',
  ]);
</script>

{#snippet iconBox()}
  {#if !nested}
    {#if iconName}
      <span class={ICON_BOX} aria-hidden="true">
        <Icon name={iconName} />
      </span>
    {:else if icon}
      <span class={ICON_BOX} aria-hidden="true">
        {@render icon()}
      </span>
    {/if}
  {/if}
{/snippet}

{#snippet inner()}
  {@render iconBox()}

  {#if !collapsed}
    <span class="min-w-0 flex-1 truncate text-left">{label}</span>

    {#if badge !== undefined}
      <span
        class={[
          'rounded-full px-1.5 py-0.5 text-2xs font-semibold tabular',
          active
            ? 'bg-brand-100 text-brand-700 dark:bg-brand-900 dark:text-brand-200'
            : 'bg-neutral-100 text-neutral-600',
        ]}
      >
        {badge}
      </span>
    {/if}

    {#if hasChildren}
      <svg
        viewBox="0 0 16 16"
        class={[
          'size-3.5 shrink-0 fill-current transition-transform',
          active ? 'text-brand-600' : 'text-neutral-400',
          expanded && 'rotate-90',
        ]}
        aria-hidden="true"
      >
        <path d="M6 3.5 10.5 8 6 12.5l-1-1L8.5 8 5 4.5l1-1Z" />
      </svg>
    {/if}
  {:else}
    <span class="sr-only">{label}</span>
  {/if}
{/snippet}

{#if href}
  <a
    {href}
    aria-current={active ? 'page' : undefined}
    title={collapsed ? label : undefined}
    onclick={onClick}
    class={[...ROW, className]}
  >
    {@render inner()}
  </a>
{:else}
  <button
    type="button"
    aria-current={active ? 'page' : undefined}
    title={collapsed ? label : undefined}
    onclick={onClick}
    class={[
      ...ROW,
      !href && 'w-full cursor-pointer',
      nested && 'w-full',
      !collapsed && !nested && 'w-full',
      className,
    ]}
  >
    {@render inner()}
  </button>
{/if}