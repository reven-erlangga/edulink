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
  - Menu aktif awalnya dari `activePath` (pathname server), lalu disinkronkan
    dari URL sendiri — supaya tetap benar saat island dipersist shell antar
    navigasi ClientRouter (prop tidak berubah pada elemen persist).
  - Posisi scroll menu disimpan ke localStorage (desktop) dan dipulihkan
    saat mount, jadi reload penuh pun tidak me-reset scroll ke atas.
-->
<script lang="ts">
  import { onMount, tick } from 'svelte';
  import { fly } from 'svelte/transition';
  import { cubicOut } from 'svelte/easing';
  import type { Snippet } from 'svelte';
  import type { ClassValue } from 'svelte/elements';
  import ScrollArea from '../../molecules/scroll-area/ScrollArea.svelte';
  import NavGroup from '../../molecules/nav-group/NavGroup.svelte';
  import NavItem from '../../molecules/nav-item/NavItem.svelte';
  import Icon from '../../icons/Icon.svelte';
  import { chromeStrings, type UiLocale } from '../../i18n';
  import type { NavSection } from '../nav.types';

  const STORAGE_KEY = 'edulink:sidebar-collapsed';
  // Persist posisi scroll ditangani script inline DashboardShell (capture-phase
  // listener + restore setelah swap): bekerja sebelum hidrasi island dan pada
  // viewport OverlayScrollbars yang sebenarnya, bukan elemen <nav> luar.
  const SCROLL_STORAGE_KEY = 'edulink:sidebar-scroll';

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
    /** Bahasa label chrome (aria) sidebar */
    locale?: UiLocale;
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
    locale = 'id',
    class: className = '',
  }: Props = $props();

  const chrome = $derived(chromeStrings(locale));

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

  /** Path aktif: awal dari prop, lalu disinkron dari URL (island persist). */
  let currentPath = $state(activePath);
  $effect(() => {
    currentPath = activePath;
  });

  /**
   * Drill-in: item beranak (mis. Subjects) membuka sub-menu sendiri dengan
   * tombol back di atas — BUKAN children inline di navbar utama. Diturunkan
   * dari path aktif agar konsisten setelah navigasi/swap; tombol back hanya
   * mengubah state lokal dan MENGEMBALIKAN posisi scroll navbar utama persis
   * seperti sebelum drill dibuka.
   */
  function parentKeyForPath(path: string): string | null {
    for (const section of sections) {
      for (const item of section.items) {
        if (!item.children?.length) continue;
        const hrefs = [item.href, ...item.children.map((c) => c.href)].filter(Boolean) as string[];
        if (hrefs.some((h) => path === h || path.startsWith(h + '/'))) return item.key;
      }
    }
    return null;
  }

  let drillKey = $state<string | null>(parentKeyForPath(currentPath));
  $effect(() => {
    drillKey = parentKeyForPath(currentPath);
  });

  const drillItem = $derived(
    drillKey
      ? (sections.flatMap((s) => s.items).find((i) => i.key === drillKey && i.children?.length) ?? null)
      : null,
  );

  let scrollViewport: HTMLElement | undefined = $state(undefined);
  let mainScrollBeforeDrill = 0;

  function enterDrill(key: string): void {
    if (scrollViewport) mainScrollBeforeDrill = scrollViewport.scrollTop;
    drillKey = key;
  }

  const flyDuration =
    typeof window !== 'undefined' && window.matchMedia('(prefers-reduced-motion: reduce)').matches ? 0 : 220;

  async function exitDrill(): Promise<void> {
    drillKey = null;
    // Pulihkan posisi menu utama dari localStorage (shell yang menyimpan):
    // nilai di memori hilang saat island remount pasca-navigasi.
    let saved = mainScrollBeforeDrill;
    try {
      const fromStorage = Number(localStorage.getItem(SCROLL_STORAGE_KEY));
      if (fromStorage > 0) saved = fromStorage;
    } catch {
      /* abaikan */
    }
    // Restore sinkron sebelum paint (tick = tepat setelah DOM flush), lalu
    // tegaskan lagi di rAF dan setelah animasi fly selesai — content swap
    // drill→utama sempat meng-clamp scrollTop ke 0 di antara frame tersebut,
    // dan tanpanya menu utama terlihat melompat ke atas dulu baru turun.
    await tick();
    if (scrollViewport) scrollViewport.scrollTop = saved;
    requestAnimationFrame(() => {
      if (scrollViewport) scrollViewport.scrollTop = saved;
    });
    setTimeout(() => {
      if (scrollViewport) scrollViewport.scrollTop = saved;
    }, flyDuration + 30);
  }

  // Simpan posisi scroll menu utama setiap scroll — agar klik menu (navigasi
  // halaman) tidak me-reset sidebar ke atas. Hanya menu utama (bukan drill).
  // Event scroll inisialisasi (scrollTop=0) di jendela restore diabaikan agar
  // tidak menimpa posisi tersimpan sebelum sempat dipulihkan.
  let restoreGuardUntil = 0;
  $effect(() => {
    const vp = scrollViewport;
    if (!vp) return;
    const save = () => {
      if (drillKey !== null || Date.now() < restoreGuardUntil) return;
      // Nilai 0 dari inisialisasi viewport tidak menimpa posisi tersimpan;
      // tanpa simpanan, restore memang default ke atas (0).
      if (vp.scrollTop === 0) return;
      try {
        localStorage.setItem(SCROLL_STORAGE_KEY, String(vp.scrollTop));
      } catch {
        /* abaikan */
      }
    };
    vp.addEventListener('scroll', save, { passive: true });
    return () => vp.removeEventListener('scroll', save);
  });

  function restoreMainScroll() {
    if (!scrollViewport || drillKey !== null) return;
    let saved = 0;
    try {
      saved = Number(localStorage.getItem(SCROLL_STORAGE_KEY)) || 0;
    } catch {
      /* abaikan */
    }
    restoreGuardUntil = Date.now() + 800;
    if (saved > 0) {
      scrollViewport.scrollTop = saved;
      requestAnimationFrame(() => {
        if (scrollViewport) scrollViewport.scrollTop = saved;
      });
    }
  }

  onMount(() => {
    void tick().then(restoreMainScroll);
    const syncPath = () => {
      currentPath = window.location.pathname;
      void tick().then(restoreMainScroll);
    };
    document.addEventListener('astro:after-swap', syncPath);
    window.addEventListener('popstate', syncPath);

    return () => {
      document.removeEventListener('astro:after-swap', syncPath);
      window.removeEventListener('popstate', syncPath);
    };
  });

  /** Cocokkan path: item aktif kalau sama persis, atau path-nya prefix. */
  function matchesPath(href: string | undefined): boolean {
    if (!href) return false;
    if (href === '/') return currentPath === '/';
    return currentPath === href || currentPath.startsWith(href + '/');
  }

  /**
   * Hanya satu item aktif — dihitung per KEY item, bukan per href: beberapa item
   * bisa berbagi href yang sama (mis. Consolidated/All/Financial Reports →
   * /reports di nav gabungan multi-role) dan semuanya dulu ikut ter-highlight.
   * Pemenang: kecocokan persis > terpanjang (mis. /teacher/schedule mengalahkan
   * /teacher); seri persis dimenangkan item pertama.
   */
  const activeKey = $derived.by(() => {
    let bestKey: string | null = null;
    let bestScore = -1;
    for (const section of sections) {
      for (const item of section.items) {
        const candidates = [
          { key: item.key, href: item.href },
          ...(item.children ?? []).map((c) => ({ key: c.key, href: c.href })),
        ];
        for (const cand of candidates) {
          if (!cand.href || !matchesPath(cand.href)) continue;
          // Anak (child) menang seri atas induknya yang href-nya sama
          // (mis. Subjects → Subject List sama-sama /subjects): yang tampil
          // di drill-view adalah child, jadi child yang harus ter-highlight.
          const isChild = cand.key !== item.key;
          const score = (currentPath === cand.href ? 1000 : 0) + cand.href.length + (isChild ? 0.5 : 0);
          if (score > bestScore) {
            bestScore = score;
            bestKey = cand.key;
          }
        }
      }
    }
    return bestKey;
  });

  function isActive(key: string): boolean {
    return key === activeKey;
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
  aria-label={chrome.mainNavLabel}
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
  <ScrollArea label="Menu" bind:viewport={scrollViewport}>
    <div class="px-3 py-3">
      {#if drillItem}
        <div class="flex flex-col will-change-transform" transition:fly={{ x: 24, duration: flyDuration, easing: cubicOut }}>
        <button
          type="button"
          class={[
            'flex h-10 w-full items-center rounded-lg text-xs font-semibold text-neutral-700 transition-colors hover:bg-neutral-100 hover:text-neutral-900 cursor-pointer',
            isCollapsed ? 'justify-center' : 'px-2.5 gap-2',
          ]}
          aria-label={drillItem.label}
          onclick={exitDrill}
        >
          <svg viewBox="0 0 16 16" class="size-3.5 shrink-0 fill-current" aria-hidden="true">
            <path d="M10 3.5 5.5 8 10 12.5l1-1L9.5 8l2-3.5-1-1Z" />
          </svg>
          {#if !isCollapsed}<span class="min-w-0 flex-1 truncate text-left">{drillItem.label}</span>{/if}
        </button>
        <div class="mt-1 flex flex-col gap-0.5" data-drill-view>
          {#each drillItem.children ?? [] as child (child.key)}
            <NavItem
              label={child.label}
              href={child.href}
              iconName={child.icon as never}
              active={isActive(child.key)}
              badge={child.badge}
              collapsed={isCollapsed}
            />
          {/each}
        </div>
        </div>
      {:else}
      <div class="flex flex-col will-change-transform" transition:fly={{ x: -24, duration: flyDuration, easing: cubicOut }}>
      {#each sections as section (section.key)}
        <NavGroup
          label={section.key === 'main' ? '' : section.label}
          collapsed={isCollapsed}
          collapsible={section.collapsible ?? false}
        >
          {#each section.items as item (item.key)}
            <NavItem
              label={item.label}
              href={item.href}
              iconName={item.icon as never}
              active={isActive(item.key)}
              hasChildren={(item.children?.length ?? 0) > 0}
              badge={item.badge}
              collapsed={isCollapsed}
              onClick={() => {
                if (item.children?.length) enterDrill(item.key);
              }}
            />
          {/each}
        </NavGroup>
      {/each}
      </div>
      {/if}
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
          aria-label={isCollapsed ? chrome.expandNav : chrome.collapseNav}
          aria-expanded={!isCollapsed}
          title={isCollapsed ? chrome.expandPanel : chrome.collapsePanel}
          class="text-neutral-400 hover:bg-neutral-100 hover:text-neutral-900 flex size-8 shrink-0 items-center justify-center rounded-md transition-colors [&_svg]:size-4"
        >
          <Icon name={isCollapsed ? 'chevronRight' : 'chevronLeft'} />
        </button>
      {/if}
    </div>
  {/if}
</aside>
