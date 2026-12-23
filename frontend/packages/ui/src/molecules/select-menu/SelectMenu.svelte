<!--
  MOLECULE · SelectMenu
  Dropdown pilihan. Dipakai untuk: Academic Year picker, filter periode,
  status filter, dll.

  ĀSLIYA: listbox dengan keyboard support (↑ ↓ Enter Esc).
  `disabled` option → dipakai untuk "modul belum aktif di paket".
-->
<script lang="ts">
  import { tick, type Snippet } from 'svelte';
  import type { ClassValue } from 'svelte/elements';

  export interface SelectOption {
    value: string;
    label: string;
    disabled?: boolean;
    /** Group/kelompok — opsi dengan group sama digabung */
    group?: string;
  }

  interface Props {
    label: string;
    options: SelectOption[];
    value?: string | undefined;
    placeholder?: string;
    disabled?: boolean;
    size?: 'sm' | 'md';
    /** Ikon sebelum label (chevron dll) */
    leading?: Snippet | undefined;
    onChange?: (value: string) => void;
    /** Nama field untuk ikut ter-submit di form native (hidden input). */
    name?: string | undefined;
    /** Langsung submit form terdekat setelah memilih (filter GET auto-submit). */
    submitOnChange?: boolean;
    /** Tampilkan kolom cari di panel. Tanpa onSearch → filter lokal instan. */
    searchable?: boolean;
    searchPlaceholder?: string;
    /** Mode server-side search: parent memuat ulang options per query. */
    onSearch?: (query: string) => void;
    /** Dipanggil saat panel hampir mencapai bawah (infinite scroll). */
    onLoadMore?: () => void;
    /** Masih ada halaman berikutnya (untuk infinite scroll server-paged). */
    hasMore?: boolean;
    loadingMore?: boolean;
    /** Jumlah opsi yang dirender per gelombang saat scroll (mode lokal). */
    pageSize?: number;
    loadingLabel?: string;
    noResultsLabel?: string;
    class?: ClassValue;
  }

  let {
    label,
    options,
    value = $bindable<string | undefined>(undefined),
    placeholder = 'Pilih…',
    disabled = false,
    size = 'md',
    leading,
    onChange,
    name = undefined,
    submitOnChange = false,
    searchable = false,
    searchPlaceholder = 'Cari…',
    onSearch = undefined,
    onLoadMore = undefined,
    hasMore = false,
    loadingMore = false,
    pageSize = 30,
    loadingLabel = 'Memuat…',
    noResultsLabel = 'Tidak ada hasil',
    class: className = '',
  }: Props = $props();

  const uid = $props.id();
  const listboxId = `select-${uid}-list`;
  const buttonId = `select-${uid}`;

  let open = $state(false);
  let activeIndex = $state(-1);

  const selected = $derived(options.find((o) => o.value === value));

  const HEIGHTS = { sm: 'h-8 text-xs', md: 'h-10 text-sm' } as const;

  // --- Search + infinite scroll -------------------------------------------
  let query = $state('');
  let visibleCount = $state(pageSize);
  const filtered = $derived(
    onSearch || !query.trim()
      ? options
      : options.filter((o) => o.label.toLowerCase().includes(query.trim().toLowerCase())),
  );
  const visibleOptions = $derived(
    onLoadMore ? filtered : filtered.slice(0, visibleCount),
  );
  const enabledOptions = $derived(visibleOptions.filter((o) => !o.disabled));

  $effect(() => {
    void query;
    visibleCount = pageSize;
    activeIndex = -1;
  });

  function handleScroll(e: Event) {
    const el = e.currentTarget as HTMLElement;
    const nearBottom = el.scrollTop + el.clientHeight >= el.scrollHeight - 24;
    if (!nearBottom) return;
    if (onLoadMore) {
      if (hasMore && !loadingMore) onLoadMore();
    } else if (visibleCount < filtered.length) {
      visibleCount = Math.min(filtered.length, visibleCount + pageSize);
    }
  }

  let rootEl: HTMLElement | undefined = $state(undefined);

  /**
   * Klik di luar dropdown menutup panel. Listener global (bukan overlay
   * `fixed inset-0` yang bisa tertutup stacking context Topbar/Sidebar).
   */
  $effect(() => {
    if (!open) return;
    const onPointerDown = (e: PointerEvent) => {
      const target = e.target as Node | null;
      if (rootEl && target && !rootEl.contains(target)) {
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

  async function choose(opt: SelectOption) {
    if (opt.disabled) return;
    value = opt.value;
    open = false;
    activeIndex = -1;
    onChange?.(opt.value);
    if (submitOnChange) {
      await tick();
      rootEl?.closest('form')?.requestSubmit();
    }
  }

  function onKeydown(e: KeyboardEvent) {
    if (disabled) return;

    switch (e.key) {
      case 'ArrowDown':
        e.preventDefault();
        open = true;
        activeIndex = Math.min(enabledOptions.length - 1, activeIndex + 1);
        break;
      case 'ArrowUp':
        e.preventDefault();
        activeIndex = Math.max(0, activeIndex - 1);
        break;
      case 'Enter':
      case ' ':
        e.preventDefault();
        if (open && activeIndex >= 0) {
          const opt = enabledOptions[activeIndex];
          if (opt) choose(opt);
        } else if (!open) {
          open = true;
        }
        break;
      case 'Escape':
        if (open) {
          e.preventDefault();
          open = false;
          activeIndex = -1;
        }
        break;
      case 'Tab':
        open = false;
        break;
    }
  }
</script>

<div bind:this={rootEl} class={['relative', className]}>
  {#if name}
    <input type="hidden" {name} value={value ?? ''} />
  {/if}
  <button
    id={buttonId}
    type="button"
    role="combobox"
    aria-haspopup="listbox"
    aria-expanded={open}
    aria-controls={listboxId}
    {disabled}
    onclick={() => (open = !open)}
    onkeydown={onKeydown}
    class={[
      'text-neutral-700 hover:bg-neutral-50 flex w-full items-center gap-2 rounded-lg border px-3',
      'border-neutral-200 bg-neutral-0 text-neutral-900 transition-colors duration-(--duration-fast) disabled:cursor-not-allowed',
      'disabled:bg-neutral-50 disabled:text-neutral-400',
      HEIGHTS[size],
    ]}
  >
    {#if leading}
      <span class="text-neutral-400 flex shrink-0 [&_svg]:size-4" aria-hidden="true">
        {@render leading()}
      </span>
    {/if}
    <span class={['flex-1 truncate text-left', !selected && 'text-neutral-400']}>
      {selected?.label ?? placeholder}
    </span>
    <svg
      viewBox="0 0 16 16"
      class={[
        'text-neutral-400 size-4 shrink-0 fill-current transition-transform',
        open && 'rotate-180',
      ]}
      aria-hidden="true"
    >
      <path d="M8 10.5 3.5 6l1-1L8 8.5 11.5 5l1 1L8 10.5Z" />
    </svg>
  </button>

  {#if open}
    <div
      class="border-neutral-200 bg-neutral-0 absolute top-full left-0 z-20 mt-1 w-full min-w-max overflow-hidden rounded-lg border shadow-lg"
    >
      {#if searchable}
        <div class="border-neutral-100 border-b p-2">
          <!-- svelte-ignore a11y_autofocus -->
          <input
            type="search"
            value={query}
            placeholder={searchPlaceholder}
            aria-label={searchPlaceholder}
            autofocus
            oninput={(e) => {
              query = (e.currentTarget as HTMLInputElement).value;
              onSearch?.(query);
            }}
            class="border-neutral-200 bg-neutral-0 focus:border-brand-500 focus:ring-brand-500/20 w-full rounded-md border px-3 py-2 text-sm text-neutral-900 placeholder:text-neutral-400 focus:ring-3 focus:outline-hidden"
          />
        </div>
      {/if}
    <ul
      id={listboxId}
      role="listbox"
      aria-labelledby={buttonId}
      onscroll={handleScroll}
      class="max-h-64 w-full overflow-auto py-1"
    >
      {#each visibleOptions as opt, i (opt.value)}
        {#if opt.disabled}
          <li
            role="option"
            aria-selected={false}
            aria-disabled="true"
            class="text-neutral-300 cursor-not-allowed px-3 py-2 text-xs"
          >
            {opt.label}
          </li>
        {:else}
          <li role="presentation">
            <button
              type="button"
              role="option"
              aria-selected={opt.value === value}
              onclick={() => choose(opt)}
              onmouseenter={() => (activeIndex = enabledOptions.findIndex((o) => o.value === opt.value))}
              class={[
                'flex w-full items-center gap-2 px-3 py-2 text-left text-xs transition-colors',
                opt.value === value
                  ? 'bg-brand-50 text-brand-700 font-medium'
                  : activeIndex === enabledOptions.findIndex((o) => o.value === opt.value)
                    ? 'bg-neutral-50 text-neutral-800'
                    : 'text-neutral-700',
              ]}
            >
              {#if opt.value === value}
                <svg viewBox="0 0 16 16" class="size-3.5 fill-current" aria-hidden="true">
                  <path d="M13.3 4.3a1 1 0 0 1 0 1.4l-6 6a1 1 0 0 1-1.4 0l-3-3a1 1 0 0 1 1.4-1.4l2.3 2.3 5.3-5.3a1 1 0 0 1 1.4 0Z" />
                </svg>
              {/if}
              {opt.label}
            </button>
          </li>
        {/if}
      {/each}
      {#if visibleOptions.length === 0}
        <li class="text-neutral-400 px-3 py-3 text-center text-xs">{noResultsLabel}</li>
      {:else if loadingMore}
        <li class="text-neutral-400 px-3 py-3 text-center text-xs" aria-live="polite">{loadingLabel}</li>
      {/if}
    </ul>
    </div>
  {/if}
</div>