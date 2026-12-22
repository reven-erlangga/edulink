<!--
  ORGANISM · DataGrid
  Grid entitas serbaguna dengan Search lebar fleksibel, Custom DropdownPanel view,
  FilterPanelMenu popover kategori interaktif, Animasi transisi halus saat ganti Grid <-> List,
  Export Modal dengan Audio Chime, dan Pagination bernomor pengganti "Load More".
-->
<script lang="ts">
  import { onMount } from 'svelte';
  import { fly, fade } from 'svelte/transition';
  import SearchField from '../../molecules/search-field/SearchField.svelte';
  import { chromeStrings } from '../../i18n';
  import Pagination from '../../molecules/pagination/Pagination.svelte';
  import DropdownPanel from '../../molecules/dropdown-panel/DropdownPanel.svelte';
  import FilterPanelMenu from '../../molecules/filter-panel-menu/FilterPanelMenu.svelte';
  import CalendarDays from 'svelte-heros-v2/CalendarDays.svelte';
  import ArrowsUpDown from 'svelte-heros-v2/ArrowsUpDown.svelte';
  import Squares2x2 from 'svelte-heros-v2/Squares2x2.svelte';
  import Bars4 from 'svelte-heros-v2/Bars4.svelte';
  import MagnifyingGlass from 'svelte-heros-v2/MagnifyingGlass.svelte';
  import CheckCircle from 'svelte-heros-v2/CheckCircle.svelte';
  import XMark from 'svelte-heros-v2/XMark.svelte';
  import EntityCard from './EntityCard.svelte';
  import ExportModal from './ExportModal.svelte';
  import { playNotificationChime } from '../../lib/sound';
  import type { DataGridProps } from './data-grid.types';

  let {
    locale = 'id',
    title,
    items,
    dateRange,
    searchPlaceholder,
    searchKeys = ['title', 'subtitle', 'code'],
    sortOptions,
    filterGroups = [],
    pageSize = 12,
    viewMode = 'grid',
    emptyMessage,
    emptyHint,
    class: className = '',
  }: DataGridProps = $props();

  const chrome = $derived(chromeStrings(locale));
  const effSearchPlaceholder = $derived(searchPlaceholder ?? chrome.searchGeneric);
  const effEmptyMessage = $derived(emptyMessage ?? chrome.noDataFound);
  const effEmptyHint = $derived(emptyHint ?? chrome.emptyHintGrid);
  const effSortOptions = $derived(
    sortOptions ?? [
      { label: chrome.sortAz, key: 'title', direction: 'asc' as const },
      { label: chrome.sortZa, key: 'title', direction: 'desc' as const },
    ],
  );

  let query = $state('');
  let currentSort = $state('');
  let activeFilters = $state<Record<string, string>>({});
  let currentView = $state<'grid' | 'list'>('grid');
  let page = $state(1);

  // Export Modal & Notification State
  let exportModalOpen = $state(false);
  let toast = $state<{ text: string; visible: boolean } | null>(null);

  // Date Range Filter State
  let selectedDateRange = $state('all');
  const dateOptions = $derived([
    { value: 'all', label: dateRange ? dateRange : 'All Dates' },
    { value: 'academic-year', label: 'Academic Year 2024/2025' },
    { value: 'last-30', label: 'Last 30 Days' },
  ]);

  // Sync initial sort & viewMode
  $effect(() => {
    if (!currentSort && effSortOptions.length > 0) {
      currentSort = `${effSortOptions[0]!.key}:${effSortOptions[0]!.direction ?? 'asc'}`;
    }
  });

  $effect(() => {
    currentView = viewMode;
  });

  // Hitung filter yang sedang aktif
  const activeFilterCount = $derived(
    Object.values(activeFilters).filter((v) => v && v !== 'all').length,
  );

  function resetAllFilters() {
    activeFilters = {};
    query = '';
    selectedDateRange = 'all';
    page = 1;
  }

  // Filter & Search
  const filteredItems = $derived.by(() => {
    let result = items;

    // Filter per grup (Class, Subject, Status, dll)
    for (const [key, val] of Object.entries(activeFilters)) {
      if (val && val !== 'all') {
        result = result.filter((item) => String(item[key] ?? '') === val);
      }
    }

    // Search query
    const q = query.trim().toLowerCase();
    if (q) {
      result = result.filter((item) =>
        searchKeys.some((k) => String(item[k] ?? '').toLowerCase().includes(q)),
      );
    }

    return result;
  });

  // Sorting
  const sortedItems = $derived.by(() => {
    if (!currentSort) return filteredItems;
    const [sortKey, sortDir] = currentSort.split(':');
    const dir = sortDir === 'desc' ? -1 : 1;

    return [...filteredItems].sort((a, b) => {
      const valA = a[sortKey!] ?? '';
      const valB = b[sortKey!] ?? '';
      if (typeof valA === 'number' && typeof valB === 'number') {
        return (valA - valB) * dir;
      }
      return String(valA).localeCompare(String(valB), 'id') * dir;
    });
  });

  // Reset page ke 1 saat filter / query berganti
  $effect(() => {
    void query;
    void activeFilters;
    void selectedDateRange;
    page = 1;
  });

  // Paginasi Data
  const paginatedItems = $derived.by(() => {
    const start = (page - 1) * pageSize;
    return sortedItems.slice(start, start + pageSize);
  });

  // Listener untuk trigger ekspor & cetak global dari GridHeaderActions
  onMount(() => {
    function handleExportTrigger() {
      exportModalOpen = true;
    }

    window.addEventListener('edulink:export-trigger', handleExportTrigger);
    return () => {
      window.removeEventListener('edulink:export-trigger', handleExportTrigger);
    };
  });

  function handleExecuteExport(config: {
    scope: 'all' | 'page';
    format: 'pdf' | 'excel';
    dateRange: string;
    columns: string[];
  }) {
    // 1. Tampilkan notifikasi proses
    toast = {
      text: `Generating ${config.format.toUpperCase()} export for ${config.scope === 'all' ? sortedItems.length : paginatedItems.length} records…`,
      visible: true,
    };

    // 2. Simulasi proses async latar belakang
    setTimeout(() => {
      // Mainkan suara nada chime Web Audio API
      playNotificationChime();

      // Update toast ke sukses
      toast = {
        text: `Export ready! ${config.format.toUpperCase()} downloaded successfully.`,
        visible: true,
      };

      // Broadcast notifikasi sistem ke navbar/topbar
      window.dispatchEvent(
        new CustomEvent('edulink:notify', {
          detail: {
            title: `Export ${title ?? 'Data'} Ready`,
            description: `${config.format.toUpperCase()} document completed with ${config.columns.length} columns.`,
          },
        }),
      );

      // Jika PDF, picu dialog cetak/simpan PDF browser yang bersih
      if (config.format === 'pdf') {
        setTimeout(() => {
          window.print();
        }, 300);
      }

      // Sembunyikan toast setelah beberapa detik
      setTimeout(() => {
        if (toast) toast.visible = false;
      }, 4000);
    }, 1100);
  }
</script>

<div class={['flex flex-col gap-4', className]}>
  <!-- Toast Status Notifikasi Asinkron -->
  {#if toast && toast.visible}
    <div
      role="status"
      aria-live="polite"
      class="flex items-center justify-between gap-3 rounded-xl border border-brand-200 bg-brand-50 px-4 py-3 text-xs font-semibold text-brand-900 transition-all"
    >
      <div class="flex items-center gap-2">
        <CheckCircle class="size-4.5 text-brand-600 shrink-0" />
        <span>{toast.text}</span>
      </div>
      <button
        type="button"
        onclick={() => (toast!.visible = false)}
        class="text-brand-500 hover:text-brand-700 cursor-pointer"
        aria-label="Tutup notifikasi"
      >
        <XMark class="size-4" />
      </button>
    </div>
  {/if}

  <!-- Toolbar Atas: Search Fleksibel Lebar & Control Bar Custom Panel View -->
  <div
    class="flex flex-col gap-3 rounded-xl border border-neutral-200 bg-neutral-0 p-4 md:flex-row md:items-center md:justify-between"
  >
    <!-- Search Bar Melebar (Judul dihilangkan agar search leluasa) -->
    <div class="w-full flex-1 max-w-sm sm:max-w-md lg:max-w-xl">
      <SearchField
        bind:value={query}
        placeholder={effSearchPlaceholder}
        onSearch={(val) => (query = val)}
      />
    </div>

    <!-- Kolom Kanan: Custom Dropdown Panels & View Toggle -->
    <div class="flex flex-wrap items-center gap-2">
      <!-- Date Range Panel Dropdown -->
      <DropdownPanel
        options={dateOptions}
        bind:value={selectedDateRange}
        placement="bottom-right"
        size="sm"
      >
        {#snippet leadingIcon()}
          <CalendarDays class="size-3.5" />
        {/snippet}
      </DropdownPanel>

      <!-- Popup Filter Panel Menu -->
      {#if filterGroups.length > 0}
        <FilterPanelMenu
          groups={filterGroups}
          bind:activeFilters
          onReset={resetAllFilters}
          placement="bottom-right"
        />
      {/if}

      <!-- Sort Panel Dropdown -->
      {#if effSortOptions.length > 0}
        <DropdownPanel
          options={effSortOptions.map((s) => ({
            value: `${s.key}:${s.direction ?? 'asc'}`,
            label: s.label,
          }))}
          bind:value={currentSort}
          placement="bottom-right"
          size="sm"
        >
          {#snippet leadingIcon()}
            <ArrowsUpDown class="size-3.5" />
          {/snippet}
        </DropdownPanel>
      {/if}

      <!-- View Switcher (List vs Grid) -->
      <div class="inline-flex h-9 items-center rounded-md border border-neutral-200 bg-neutral-50/80 p-0.5">
        <button
          type="button"
          onclick={() => (currentView = 'list')}
          aria-label="Tampilan List"
          title="List View"
          class={[
            'inline-flex size-7.5 items-center justify-center rounded-sm transition-colors cursor-pointer',
            currentView === 'list'
              ? 'bg-brand-600 text-white shadow-2xs font-semibold'
              : 'text-neutral-500 hover:text-neutral-800',
          ]}
        >
          <Bars4 class="size-4" />
        </button>
        <button
          type="button"
          onclick={() => (currentView = 'grid')}
          aria-label="Tampilan Grid"
          title="Grid View"
          class={[
            'inline-flex size-7.5 items-center justify-center rounded-sm transition-colors cursor-pointer',
            currentView === 'grid'
              ? 'bg-brand-600 text-white shadow-2xs font-semibold'
              : 'text-neutral-500 hover:text-neutral-800',
          ]}
        >
          <Squares2x2 class="size-4" />
        </button>
      </div>
    </div>
  </div>

  <!-- Content Items Area: Grid View / List View (Dengan Animasi Transisi Halus) -->
  <div class="printable-grid-content min-h-[300px]">
    {#if paginatedItems.length === 0}
      <div
        in:fade={{ duration: 150 }}
        class="flex flex-col items-center justify-center rounded-xl border border-neutral-200 bg-neutral-0 py-12 px-4 text-center"
      >
        <div
          class="flex size-12 items-center justify-center rounded-full bg-neutral-100 text-neutral-400"
        >
          <MagnifyingGlass class="size-6" />
        </div>
        <h3 class="mt-3 text-sm font-semibold text-neutral-800">{effEmptyMessage}</h3>
        <p class="mt-1 text-xs text-neutral-400">{effEmptyHint}</p>
        {#if activeFilterCount > 0 || query}
          <button
            type="button"
            onclick={resetAllFilters}
            class="mt-4 inline-flex h-8 items-center rounded-md bg-neutral-100 px-3 text-xs font-semibold text-neutral-800 transition-colors hover:bg-neutral-200 cursor-pointer"
          >
            {chrome.resetFilters}
          </button>
        {/if}
      </div>
    {:else if currentView === 'grid'}
      <!-- Grid Mode: Animasi fly-in halus saat beralih -->
      <div
        in:fly={{ y: 8, duration: 180 }}
        class="grid grid-cols-1 gap-4 sm:grid-cols-2 lg:grid-cols-3 xl:grid-cols-4"
      >
        {#each paginatedItems as item (item.id)}
          <EntityCard {item} />
        {/each}
      </div>
    {:else}
      <!-- List Mode: Animasi fly-in halus saat beralih -->
      <div
        in:fly={{ y: 8, duration: 180 }}
        class="flex flex-col divide-y divide-neutral-200 rounded-xl border border-neutral-200 bg-neutral-0"
      >
        {#each paginatedItems as item (item.id)}
          <div class="flex items-center justify-between p-4 transition-colors hover:bg-neutral-50/75">
            <div class="flex items-center gap-3 min-w-0">
              <div class="size-10 shrink-0">
                <img
                  src={item.avatarUrl || `https://ui-avatars.com/api/?name=${encodeURIComponent(item.title)}&background=random`}
                  alt={item.title}
                  class="size-10 rounded-full object-cover"
                />
              </div>
              <div class="min-w-0">
                <a
                  href={item.href ?? '#'}
                  class="truncate text-sm font-bold text-neutral-900 hover:text-brand-600"
                >
                  {item.title}
                </a>
                <div class="flex items-center gap-2 text-2xs text-neutral-500">
                  {#if item.code}
                    <span class="font-semibold text-brand-600">{item.code}</span>
                    <span>•</span>
                  {/if}
                  <span>{item.subtitle}</span>
                </div>
              </div>
            </div>

            <div class="flex items-center gap-4">
              {#if item.meta && item.meta.length > 0}
                <div class="hidden sm:flex items-center gap-4 text-right">
                  {#each item.meta.slice(0, 2) as m}
                    <div>
                      <span class="block text-2xs text-neutral-400">{m.label}</span>
                      <span class="block text-xs font-semibold text-neutral-700">{m.value}</span>
                    </div>
                  {/each}
                </div>
              {/if}

              {#if item.status}
                <span
                  class="inline-flex rounded-full bg-success-50 px-2 py-0.5 text-xs font-semibold text-success-700"
                >
                  {item.status.label}
                </span>
              {/if}

              {#if item.href}
                <a
                  href={item.href}
                  class="inline-flex h-8 items-center justify-center rounded-md bg-neutral-100 px-3 text-xs font-semibold text-neutral-800 hover:bg-neutral-200 cursor-pointer"
                >
                  Detail
                </a>
              {/if}
            </div>
          </div>
        {/each}
      </div>
    {/if}
  </div>

  <!-- Footer Pagination (Menggantikan Load More) -->
  {#if sortedItems.length > 0}
    <div class="no-print">
      <Pagination
        bind:page
        totalItems={sortedItems.length}
        {pageSize}
        {locale}
      />
    </div>
  {/if}

  <!-- Modal Konfigurasi Export PDF / Excel -->
  <ExportModal
    bind:open={exportModalOpen}
    entityName={title ?? (locale === 'en' ? 'Records' : 'Data')}
    totalCount={sortedItems.length}
    pageCount={paginatedItems.length}
    onExport={handleExecuteExport}
  />
</div>
