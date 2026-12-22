<!--
  ORGANISM · MobileNav
  Bottom navigation untuk mobile. **Maksimal 5 item** (plans/18 §18.1) —
  lebih dari itu jadi tidak bisa dijangkau ibu jari.

  Setiap item WAJIB punya `label` teks, bukan ikon saja.
-->
<script lang="ts">
  import type { Snippet } from 'svelte';
  import type { ClassValue } from 'svelte/elements';
  import Icon from '../../icons/Icon.svelte';
  import type { IconName } from '../../icons/paths';

  interface Item {
    key: string;
    label: string;
    href: string;
    /** Ikon sebagai Snippet (pakai dari Svelte parent) */
    icon?: Snippet | undefined;
    /** Ikon sebagai nama — WAJIB kalau data datang dari .astro frontmatter */
    iconName?: IconName | undefined;
    badge?: string | number;
  }

  interface Props {
    items: Item[];
    activePath: string;
    /** Tombol "menu" tambahan di kanan (untuk membuka drawer) */
    more?: { label: string; icon?: Snippet; iconName?: IconName; onClick?: () => void } | undefined;
    class?: ClassValue;
  }

  let { items, activePath, more, class: className = '' }: Props = $props();

  const MAX_ITEMS = 5;

  const visible = $derived(items.slice(0, MAX_ITEMS));

  // Hanya satu item aktif per KEY (bukan href — href bisa dipakai dua item):
  // persis > terpanjang menang; seri persis dimenangkan item pertama.
  const activeKey = $derived.by(() => {
    let best: { key: string; score: number } | null = null;
    for (const item of visible) {
      const href = item.href;
      const matches =
        href === '/' ? activePath === '/' : activePath === href || activePath.startsWith(href + '/');
      if (!matches) continue;
      const score = (activePath === href ? 1000 : 0) + href.length;
      if (best === null || score > best.score) best = { key: item.key, score };
    }
    return best?.key ?? null;
  });

  function isActive(key: string): boolean {
    return key === activeKey;
  }
</script>

<!--
  Bottom nav hanya tampil di mobile. Di tablet+ navigasi utama pakai sidebar.
  `env(safe-area-inset-bottom)` supaya tidak tertutup gesture bar iOS.
-->
<!--
  Render sebagai `<nav>` hanya kalau ada item. Shell selalu mengirim komponen
  ini (supaya tidak ada conditional render di template), jadi hide-nya di sini.
-->
{#if visible.length > 0}
  <nav
    class={[
      'border-neutral-200 bg-neutral-0 fixed inset-x-0 bottom-0 z-40 border-t',
      'flex items-stretch md:hidden',
      className,
    ]}
    style="padding-bottom:env(safe-area-inset-bottom)"
    aria-label="Navigasi cepat"
  >
    {#each visible as item (item.key)}
      <a
        href={item.href}
        aria-current={isActive(item.key) ? 'page' : undefined}
        class={[
          'relative flex min-h-14 flex-1 flex-col items-center justify-center gap-0.5 px-1',
          'text-2xs transition-colors',
          isActive(item.key) ? 'text-brand-600' : 'text-neutral-500',
        ]}
      >
        <span class="relative [&_svg]:size-5">
          {#if item.iconName}
            <Icon name={item.iconName} />
          {:else if item.icon}
            {@render item.icon()}
          {/if}
          {#if item.badge !== undefined}
            <span
              class="bg-danger-500 absolute -top-1 -right-1.5 min-w-3.5 rounded-full px-1 text-center text-[9px] leading-3.5 font-semibold text-white"
            >
              {item.badge}
            </span>
          {/if}
        </span>
        <span class="max-w-full truncate font-medium">{item.label}</span>
      </a>
    {/each}

    {#if more}
      <button
        type="button"
        onclick={more.onClick}
        class="text-neutral-500 flex min-h-14 flex-1 flex-col items-center justify-center gap-0.5 px-1 text-2xs transition-colors"
      >
        <span class="[&_svg]:size-5">
          {#if more.iconName}
            <Icon name={more.iconName} />
          {:else if more.icon}
            {@render more.icon()}
          {/if}
        </span>
        <span class="font-medium">{more.label}</span>
      </button>
    {/if}
  </nav>
  {/if}