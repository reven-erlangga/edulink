<!--
  ORGANISM · Sidebar
  Navigasi utama aplikasi. Sidebar penuh (desktop) yang bisa di-collapse ke
  icon-rail (64px).

  Tema TERANG mengikuti referensi desain yang disepakati:
  - background putih, label section kecil abu-abu (normal case),
    item = kotak ikon ber-border + label, pill brand untuk item aktif.

  State minimize/maximize dikelola SENDIRI (uncontrolled, tersimpan di
  localStorage) supaya bisa dipakai dari `.astro` yang stateless. Mode
  controlled tetap didukung lewat `collapsed` + `onToggleCollapse`.
  Snippet `header`/`footer` dari shell menyesuaikan lewat
  `group-data-[collapsed=true]/sidebar:hidden` (CSS, bukan JS).

  Scroll area memakai OverlayScrollbars (scrollbar minimalis auto-hide),
  bukan scrollbar bawaan browser.

  Aturan penting:
  - Hanya item yang relevan untuk role-nya yang boleh masuk (plans/18 §18.1:
    menu pendek lebih baik daripada menu disabled).
  - Mobile: sidebar tidak dipakai sebagai layout — digantikan bottom nav di shell.
    Komponen ini tetap dipakai sebagai drawer (variant="drawer") di mobile.
  - Menu aktif ditentukan oleh `activePath` (pathname server), bukan state island.
-->
<script lang="ts">
  import type { Snippet } from 'svelte';
  import type { ClassValue } from 'svelte/elements';
  import ScrollArea from '../molecules/ScrollArea.svelte';
  import NavGroup from '../molecules/NavGroup.svelte';
  import NavItem from '../molecules/NavItem.svelte';
  import Icon from '../icons/Icon.svelte';
  import type { NavSection } from './nav.types';

  const STORAGE_KEY = 'edulink:sidebar-collapsed';

  interface Props {
    sections: NavSection[];
    /** Pathname aktif (dari Astro.url.pathname) */
    activePath: string;
    /** Mode controlled — kalau diisi, state internal diabaikan */
    collapsed?: boolean | undefined;
    /** Nilai awal mode uncontrolled */
    defaultCollapsed?: boolean;
    /** Header: logo + nama tenant + school switcher */
    header?: Snippet | undefined;
    /** Footer: user card atau info */
    footer?: Snippet | undefined;
    onToggleCollapse?: ((collapsed: boolean) => void) | undefined;
    /** Mobile: tampilkan sebagai overlay penuh */
    variant?: 'desktop' | 'drawer';
    class?: ClassValue;
  }

  let {
    sections,
    activePath,
    collapsed,
    defaultCollapsed = false,
    header,
    footer,
    onToggleCollapse,
    variant = 'desktop',
    class: className = '',
  }: Props = $props();

  /** State mandiri — hanya dipakai kalau parent tidak mengontrol. */
  let internalCollapsed = $state<boolean | undefined>(undefined);

  // Pulihkan preferensi user (client-only; $effect tidak jalan saat SSR).
  $effect(() => {
    if (collapsed !== undefined) return;
    try {
      internalCollapsed = localStorage.getItem(STORAGE_KEY) === '1';
    } catch {
      /* abaikan — storage bisa diblokir */
    }
  });

  const isCollapsed = $derived(collapsed ?? internalCollapsed ?? defaultCollapsed);

  function toggle() {
    const next = !isCollapsed;
    if (collapsed === undefined) {
      internalCollapsed = next;
      try {
        localStorage.setItem(STORAGE_KEY, next ? '1' : '0');
      } catch {
        /* abaikan */
      }
    }
    onToggleCollapse?.(next);
  }

  /** Cocokkan path: item aktif kalau sama persis, atau path-nya prefix. */
  function isActive(href: string | undefined): boolean {
    if (!href) return false;
    if (href === '/') return activePath === '/';
    return activePath === href || activePath.startsWith(href + '/');
  }
</script>

<aside
  data-collapsed={isCollapsed}
  class={[
    'group/sidebar border-neutral-200 bg-neutral-0 text-neutral-700 flex h-full shrink-0 flex-col border-r',
    'transition-[width] duration-(--duration-base) ease-(--ease-out-soft)',
    isCollapsed ? 'w-(--sidebar-width-collapsed)' : 'w-(--sidebar-width)',
    variant === 'drawer' && 'w-(--sidebar-width) shadow-lg',
    className,
  ]}
  aria-label="Navigasi utama"
>
  <!-- Header: logo, tenant (Tinggi terkunci sama persis dengan Topbar) -->
  {#if header}
    <div
      class={[
        'h-(--topbar-height) flex shrink-0 items-center border-b border-neutral-200 transition-all',
        isCollapsed ? 'justify-center px-2' : 'px-3.5',
      ]}
    >
      {@render header()}
    </div>
  {/if}

  <!-- Menu — scroll mandiri via ScrollArea (OverlayScrollbars minimalis) -->
  <ScrollArea label="Menu">
    <div class="px-3 py-3">
      {#each sections as section (section.key)}
        <NavGroup
          label={section.label}
          collapsed={isCollapsed}
          collapsible={section.collapsible ?? false}
        >
          {#each section.items as item (item.key)}
            <NavItem
              label={item.label}
              href={item.href}
              iconName={item.icon as never}
              active={isActive(item.href)}
              hasChildren={(item.children?.length ?? 0) > 0}
              badge={item.badge}
              collapsed={isCollapsed}
            />
            <!-- Sub-item: flat list, indent, tanpa ikon -->
            {#if item.children && item.children.length > 0 && isActive(item.href)}
              <div
                class="border-neutral-200 ml-4 mt-0.5 flex flex-col gap-0.5 border-l pl-2"
              >
                {#each item.children as child (child.key)}
                  <NavItem
                    label={child.label}
                    href={child.href}
                    active={isActive(child.href)}
                    badge={child.badge}
                    nested
                    collapsed={isCollapsed}
                  />
                {/each}
              </div>
            {/if}
          {/each}
        </NavGroup>
      {/each}
    </div>
  </ScrollArea>

  <!-- Footer: user card + tombol minimize/maximize -->
  {#if footer || variant === 'desktop'}
    <div
      class={[
        'border-neutral-200 flex shrink-0 items-center border-t',
        isCollapsed ? 'justify-center p-2' : 'justify-between gap-2 p-3',
      ]}
    >
      {#if !isCollapsed && footer}
        <div class="min-w-0 flex-1">{@render footer()}</div>
      {/if}
      {#if variant === 'desktop'}
        <button
          type="button"
          onclick={toggle}
          aria-label={isCollapsed ? 'Perluas panel navigasi' : 'Ciutkan panel navigasi'}
          aria-expanded={!isCollapsed}
          title={isCollapsed ? 'Perluas panel' : 'Ciutkan panel'}
          class="text-neutral-400 hover:bg-neutral-100 hover:text-neutral-900 flex size-8 shrink-0 items-center justify-center rounded-md transition-colors [&_svg]:size-4"
        >
          <Icon name={isCollapsed ? 'chevronRight' : 'chevronLeft'} />
        </button>
      {/if}
    </div>
  {/if}
</aside>
