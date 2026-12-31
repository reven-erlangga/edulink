<!--
  COMPONENT · SearchSelect (select reusable: panel melayang + cari + infinite scroll)
  - Trigger mengikuti gaya field form (`.edu-field`); panel melayang di-portal
    ke `<body>` dan diposisikan fixed mengikuti rect trigger (menempel select
    induknya) — portal perlu karena stacking context kartu form F7 bisa
    menelan panel absolute (blok kosong di bawah kartu menutupinya).
  - Cari: input di kepala panel. Mode async di-debounce 250ms lalu muat ulang
    dari halaman pertama; mode client menyaring `options` lokal secara instan.
  - Infinite scroll: sentinel di akhir daftar + IntersectionObserver pada
    kontainer daftar — mode client menambah jendela render, mode async
    memanggil `onLoadMore(query, offset, limit)` dan menggabungkan halaman.
  - Dua mode data (pilih salah satu):
    * Client: `options` penuh diberikan parent; komponen menyaring & memotong.
    * Async: `onLoadMore` yang mengambil halaman `{ items, hasMore }` —
      parent bisa membungkus API terhalaman sungguhan atau data lokal.
  - Keadaan: shimmer skeleton saat fetch awal & infinite scroll (aria-busy +
    teks memuat untuk screen reader), kosong, dan error + ketuk coba lagi.
  - A11y: combobox + listbox/option, Escape menutup, ↑/↓ + Enter memilih,
    klik luar menutup, fokus kembali ke trigger setelah memilih.
-->
<script lang="ts">
  import { tick } from 'svelte';
  import { portalToBody } from '../../navigation/portal';

  export interface SearchOption {
    value: string;
    label: string;
    hint?: string;
    disabled?: boolean;
  }

  export interface SearchPage {
    items: SearchOption[];
    hasMore: boolean;
  }

  export type SearchLoader = (query: string, offset: number, limit: number) => Promise<SearchPage>;

  interface Props {
    /** Nilai terpilih (bindable dua arah). */
    value?: string;
    /** Label nilai terpilih dari parent — dipakai bila opsi terpilih belum/sudah tidak ada di daftar termuat. */
    valueLabel?: string;
    /** Mode client: semua opsi dari parent. */
    options?: SearchOption[];
    /** Mode async: pemuat halaman dari parent. */
    onLoadMore?: SearchLoader;
    /** Berubah → daftar async dibuang dan dimuat ulang (mis. kelas berubah untuk penilaian). */
    resetKey?: unknown;
    placeholder?: string;
    searchPlaceholder?: string;
    emptyText?: string;
    loadingText?: string;
    errorText?: string;
    clearLabel?: string;
    ariaLabel?: string;
    disabled?: boolean;
    /** Jumlah opsi per gelombang (jendela client / limit loader async). */
    pageSize?: number;
    onChange?: (value: string, option: SearchOption) => void;
  }

  let {
    value = $bindable(''),
    valueLabel = undefined,
    options = [],
    onLoadMore = undefined,
    resetKey = undefined,
    placeholder = 'Pilih…',
    searchPlaceholder = 'Cari…',
    emptyText = 'Tidak ada hasil',
    loadingText = 'Memuat…',
    errorText = 'Gagal memuat. Ketuk untuk coba lagi.',
    clearLabel = 'Hapus pencarian',
    ariaLabel = undefined,
    disabled = false,
    pageSize = 15,
    onChange = undefined,
  }: Props = $props();

  const listboxId = `edu-select-list-${Math.random().toString(36).slice(2, 10)}`;
  // Lebar baris shimmer bervariasi agar daftar terasa seperti label asli.
  const SKELETON_WIDTHS = [68, 44, 58, 36, 62];
  const asyncMode = $derived(Boolean(onLoadMore));

  let open = $state(false);
  let query = $state('');
  let activeIndex = $state(-1);
  let rootEl = $state<HTMLDivElement | null>(null);
  let triggerEl = $state<HTMLButtonElement | null>(null);
  let searchEl = $state<HTMLInputElement | null>(null);
  let listEl = $state<HTMLElement | null>(null);
  let panelEl = $state<HTMLDivElement | null>(null);
  let sentinelEl = $state<HTMLElement | null>(null);
  let panelStyle = $state('');

  /**
   * Panel fixed mengikuti rect trigger dan MELEBAR dari trigger: tumbuh
   * simetris hingga mendekati tepi layar (margin 12px) — rasa dropdown
   * native mobile yang tidak sempit mengikuti lebar field. Membalik ke
   * atas bila ruang bawah sempit.
   */
  function placePanel(): void {
    const trigger = triggerEl;
    if (!trigger || typeof window === 'undefined') return;
    const rect = trigger.getBoundingClientRect();
    const gap = 6;
    const margin = 12;
    const estHeight = 340;
    const width = Math.min(window.innerWidth - margin * 2, Math.max(rect.width, rect.width + 64));
    const left = Math.max(margin, Math.min(rect.left - (width - rect.width) / 2, window.innerWidth - margin - width));
    const flipUp = rect.bottom + gap + estHeight > window.innerHeight && rect.top - gap - estHeight >= 0;
    panelStyle = flipUp
      ? `left:${left}px;bottom:${window.innerHeight - rect.top + gap}px;width:${width}px;transform-origin:bottom center`
      : `left:${left}px;top:${rect.bottom + gap}px;width:${width}px;transform-origin:top center`;
  }

  // Mode client: jendela render atas daftar tersaring.
  let visibleCount = $state(pageSize);
  const filteredClient = $derived.by(() => {
    const q = query.trim().toLowerCase();
    return q ? options.filter((o) => `${o.label} ${o.hint ?? ''}`.toLowerCase().includes(q)) : options;
  });

  // Mode async: halaman hasil loader yang terakumulasi.
  let items = $state<SearchOption[]>([]);
  let asyncHasMore = $state(false);
  let loading = $state(false);
  let loadError = $state(false);
  let loadedForQuery = $state<string | null>(null);
  let loadToken = 0;
  let lastPickedLabel = $state('');

  // Sedang mengambil data — termasuk jendela debounce sebelum loader dipanggil
  // dan fetch awal pertama. Selama ini shimmer tampil; teks kosong hanya
  // muncul setelah query benar-benar termuat dan hasilnya kosong (tidak ada
  // lagi kedipan "Tidak ada hasil" sesaat setelah panel dibuka).
  const fetching = $derived(asyncMode && !loadError && (loading || loadedForQuery !== query));

  const displayItems = $derived(asyncMode ? items : filteredClient.slice(0, visibleCount));
  const hasMoreNow = $derived(asyncMode ? asyncHasMore : visibleCount < filteredClient.length);
  const selectedLabel = $derived(
    valueLabel ?? options.find((o) => o.value === value)?.label ?? items.find((o) => o.value === value)?.label ?? lastPickedLabel,
  );

  async function loadPage(offset: number, append: boolean): Promise<void> {
    if (!onLoadMore) return;
    const token = ++loadToken;
    loading = true;
    loadError = false;
    try {
      const page = await onLoadMore(query.trim(), offset, pageSize);
      if (token !== loadToken) return; // respons basi (query berganti) — buang
      if (append) {
        const seen = new Set(items.map((o) => o.value));
        items = [...items, ...page.items.filter((o) => !seen.has(o.value))];
      } else {
        items = page.items;
        activeIndex = -1;
      }
      asyncHasMore = page.hasMore;
    } catch {
      if (token === loadToken) loadError = true;
    } finally {
      if (token === loadToken) loading = false;
    }
  }

  function loadMore(): void {
    if (disabled || loadError) return;
    if (!asyncMode) {
      if (visibleCount < filteredClient.length) visibleCount += pageSize;
      return;
    }
    if (loading || !asyncHasMore) return;
    void loadPage(items.length, true);
  }

  function retry(): void {
    if (!asyncMode) return;
    loadError = false;
    void loadPage(items.length, items.length > 0);
  }

  // Cari berubah: client cukup reset jendela; async muat ulang ter-debounce.
  $effect(() => {
    const q = query;
    const isOpen = open;
    if (!asyncMode) {
      visibleCount = pageSize;
      activeIndex = -1;
      return;
    }
    if (!isOpen || q === loadedForQuery) return;
    const timer = setTimeout(() => {
      loadedForQuery = q;
      void loadPage(0, false);
    }, 250);
    return () => clearTimeout(timer);
  });

  // Saat halaman berikutnya dimuat, gulir ke bawah agar baris shimmer
  // tambahan langsung terlihat di akhir daftar.
  $effect(() => {
    if (loading && displayItems.length > 0 && listEl) {
      const list = listEl;
      requestAnimationFrame(() => {
        list.scrollTop = list.scrollHeight;
      });
    }
  });

  // Fokus masuk ke pencarian saat panel dibuka; posisi panel mengikuti
  // trigger selama halaman di-scroll / ukuran layar berubah.
  $effect(() => {
    if (!open) return;
    placePanel();
    const timer = setTimeout(() => searchEl?.focus(), 0);
    const onScrollOrResize = () => placePanel();
    window.addEventListener('resize', onScrollOrResize);
    document.addEventListener('scroll', onScrollOrResize, true);
    return () => {
      clearTimeout(timer);
      window.removeEventListener('resize', onScrollOrResize);
      document.removeEventListener('scroll', onScrollOrResize, true);
    };
  });

  // Klik luar / Escape menutup panel (listener global, bukan overlay fixed
  // yang bisa tertelan stacking context halaman).
  $effect(() => {
    if (!open) return;
    const onPointerDown = (e: PointerEvent) => {
      const target = e.target as Node | null;
      // Panel di-portal ke <body> — klik di dalamnya bukan klik luar.
      const insidePanel = panelEl && target && panelEl.contains(target);
      if (rootEl && target && !insidePanel && !rootEl.contains(target)) {
        open = false;
        activeIndex = -1;
      }
    };
    const onDocKeydown = (e: KeyboardEvent) => {
      if (e.key === 'Escape') {
        open = false;
        activeIndex = -1;
      }
    };
    document.addEventListener('pointerdown', onPointerDown, true);
    document.addEventListener('keydown', onDocKeydown);
    return () => {
      document.removeEventListener('pointerdown', onPointerDown, true);
      document.removeEventListener('keydown', onDocKeydown);
    };
  });

  // Infinite scroll: sentinel akhir daftar memicu halaman berikutnya.
  $effect(() => {
    const sentinel = sentinelEl;
    const list = listEl;
    if (!open || !sentinel || !list) return;
    const observer = new IntersectionObserver(
      (entries) => {
        if (entries.some((en) => en.isIntersecting)) loadMore();
      },
      { root: list, threshold: 0, rootMargin: '80px' },
    );
    observer.observe(sentinel);
    return () => observer.disconnect();
  });

  // resetKey berubah (mis. induk/pembungkus data berganti): buang akumulasi.
  let lastResetKey: unknown = resetKey;
  $effect(() => {
    const rk = resetKey;
    if (rk === lastResetKey) return;
    lastResetKey = rk;
    visibleCount = pageSize;
    activeIndex = -1;
    if (asyncMode) {
      items = [];
      asyncHasMore = false;
      loadError = false;
      loadedForQuery = null;
      loadToken++;
      if (open) {
        loadedForQuery = query;
        void loadPage(0, false);
      }
    }
  });

  function toggle(): void {
    if (disabled) return;
    open = !open;
    if (open) {
      query = '';
      activeIndex = displayItems.findIndex((o) => o.value === value);
    } else {
      activeIndex = -1;
    }
  }

  async function choose(opt: SearchOption): Promise<void> {
    if (opt.disabled) return;
    value = opt.value;
    lastPickedLabel = opt.label;
    open = false;
    activeIndex = -1;
    onChange?.(opt.value, opt);
    await tick();
    triggerEl?.focus();
  }

  function moveActive(delta: number): void {
    const enabled = displayItems.map((o, i) => (o.disabled ? -1 : i)).filter((i) => i >= 0);
    if (enabled.length === 0) return;
    const pos = enabled.indexOf(activeIndex);
    const next = pos === -1 ? (delta > 0 ? 0 : enabled.length - 1) : Math.min(enabled.length - 1, Math.max(0, pos + delta));
    activeIndex = enabled[next] ?? -1;
    requestAnimationFrame(() => {
      listEl?.querySelector(`[data-idx="${activeIndex}"]`)?.scrollIntoView({ block: 'nearest' });
    });
  }

  function onSearchKeydown(e: KeyboardEvent): void {
    if (e.key === 'ArrowDown') {
      e.preventDefault();
      moveActive(1);
    } else if (e.key === 'ArrowUp') {
      e.preventDefault();
      moveActive(-1);
    } else if (e.key === 'Enter') {
      e.preventDefault();
      const opt = displayItems[activeIndex];
      if (opt) void choose(opt);
    } else if (e.key === 'Escape') {
      e.preventDefault();
      open = false;
      activeIndex = -1;
      triggerEl?.focus();
    }
  }
</script>

<div bind:this={rootEl} class="edu-select">
  <button
    bind:this={triggerEl}
    type="button"
    class="edu-select-trigger edu-field"
    {disabled}
    aria-haspopup="listbox"
    aria-expanded={open}
    aria-controls={listboxId}
    aria-label={ariaLabel}
    onclick={toggle}
  >
    <span class="edu-select-trigger-label" class:is-placeholder={!selectedLabel}>{selectedLabel || placeholder}</span>
    <svg class="edu-select-chevron" class:is-open={open} viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
      <path d="m6 9 6 6 6-6" />
    </svg>
  </button>

  {#if open}
    <div bind:this={panelEl} class="edu-select-panel" style={panelStyle} use:portalToBody>
      <div class="edu-select-search">
        <div class="edu-select-search-wrap">
          <svg class="edu-select-search-icon" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" aria-hidden="true">
            <circle cx="11" cy="11" r="7" /><path d="m20 20-3.8-3.8" />
          </svg>
          <input
            bind:this={searchEl}
            type="search"
            class="edu-select-search-input"
            value={query}
            placeholder={searchPlaceholder}
            aria-label={searchPlaceholder}
            oninput={(e: Event) => (query = (e.currentTarget as HTMLInputElement).value)}
            onkeydown={onSearchKeydown}
          />
          {#if query}
            <button
              type="button"
              class="edu-select-search-clear"
              aria-label={clearLabel}
              onclick={() => { query = ''; searchEl?.focus(); }}
            >
              <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5" stroke-linecap="round" aria-hidden="true"><path d="M6 6l12 12M18 6L6 18" /></svg>
            </button>
          {/if}
        </div>
      </div>
      <ul bind:this={listEl} id={listboxId} role="listbox" class="edu-select-list" aria-busy={fetching}>
        {#each displayItems as opt, i (opt.value)}
          <li>
            <button
              type="button"
              role="option"
              aria-selected={opt.value === value}
              class="edu-select-option"
              class:is-active={i === activeIndex}
              class:is-selected={opt.value === value}
              {disabled}
              data-idx={i}
              onclick={() => void choose(opt)}
              onmouseenter={() => (activeIndex = opt.disabled ? activeIndex : i)}
            >
              <span class="edu-select-option-label">
                {opt.label}{#if opt.hint}<span class="edu-select-option-hint">{opt.hint}</span>{/if}
              </span>
              {#if opt.value === value}
                <svg class="edu-select-option-check" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
                  <path d="M20 6 9 17l-5-5" />
                </svg>
              {/if}
            </button>
          </li>
        {/each}
        {#if fetching}
          <!-- Shimmer: fetch awal menampilkan 5 baris, infinite scroll 3 baris tambahan. -->
          {#each Array(displayItems.length === 0 ? 5 : 3) as _, i (i)}
            <li class="edu-select-skel-row" aria-hidden="true">
              <span class="edu-skeleton edu-select-skel" style="width:{SKELETON_WIDTHS[i % SKELETON_WIDTHS.length]}%"></span>
            </li>
          {/each}
          <li class="edu-select-sr-only" role="status">{loadingText}</li>
        {:else if loadError}
          <li><button type="button" class="edu-select-state edu-select-retry" onclick={retry}>{errorText}</button></li>
        {:else if displayItems.length === 0}
          <li class="edu-select-state">{emptyText}</li>
        {/if}
        {#if hasMoreNow}
          <li bind:this={sentinelEl} class="edu-select-more" aria-hidden="true"></li>
        {/if}
      </ul>
    </div>
  {/if}
</div>
