<!--
  ORGANISM · DataTable
  Tabel data generik: search + sort + paginasi + empty state.
  Dipakai untuk: daftar siswa, guru, tagihan, dan semua list administratif.

  Desain untuk .astro (plans/06 Fase 4 eksplisit butuh data table):
  - `columns` + `rows` serializable (tanpa Snippet/render-function).
  - Search/sort/page = state internal island → halaman .astro cukup oper data.
  - Mobile: tabel disembunyikan, diganti kartu (`mobileCards: true`) supaya tidak
    ada scroll horizontal (aturan: no `<table>` di HP).

  A11y: `<table>` asli dengan `<th scope>`, `aria-sort`, caption sr-only,
  pagination sebagai nav dengan aria-label.
-->
<script lang="ts">
  import type { ClassValue } from 'svelte/elements';
  import Card from '../../molecules/card/Card.svelte';
  import CardHeader from '../../molecules/card-header/CardHeader.svelte';
  import SearchField from '../../molecules/search-field/SearchField.svelte';
  import Icon from '../../icons/Icon.svelte';
  import Badge from '../../atoms/badge/Badge.svelte';
  import Avatar from '../../atoms/avatar/Avatar.svelte';

  export interface DataFilterDef {
    key: string;
    label: string;
    options: Array<{ value: string; label: string }>;
  }

  export interface DataColumn {
    key: string;
    label: string;
    /** Rata kanan untuk angka */
    numeric?: boolean;
    /** Bisa di-sort lewat klik header */
    sortable?: boolean;
    /** Render sebagai Badge (butuh `tones` untuk peta nilai → tone) */
    badge?: boolean;
    /** Render avatar + teks (butuh field nama di key ini) */
    avatar?: boolean;
    /** Format nilai: 'currency' → "Rp 1.500.000" (id-ID) */
    format?: 'currency';
  }

  export interface DataRowActionForm {
    action: string;
    label: string;
    fields: Record<string, string>;
    tone?: 'brand' | 'danger';
  }

  export type DataRow = {
    id: string;
    /** Tautan detail baris (dibuat di server/frontmatter). */
    href?: string;
    /**
     * Tombol aksi POST per baris (mis. Arsipkan/Aktifkan/Hapus) — dirender
     * sebagai form native dengan hidden fields, di kolom Aksi.
     */
    actionForm?: DataRowActionForm;
    [key: string]: string | number | undefined | DataRowActionForm;
  };

  type BadgeTone = 'neutral' | 'success' | 'warning' | 'danger' | 'info' | 'brand';

  interface Props {
    title: string;
    subtitle?: string;
    columns: DataColumn[];
    rows: DataRow[];
    /** Kunci yang ikut di-search (default: semua kolom teks) */
    searchKeys?: string[];
    searchPlaceholder?: string;
    /** Peta nilai → tone badge (mis. { Aktif: 'success' }) */
    tones?: Record<string, BadgeTone>;
    pageSize?: number;
    emptyMessage: string;
    emptyHint?: string;
    /** Template lokalisasi — placeholder: {filtered} {total} */
    countTemplate?: string;
    /** Template lokalisasi — placeholder: {page} {pages} */
    pageTemplate?: string;
    prevLabel?: string;
    nextLabel?: string;
    /** Template lokalisasi — placeholder: {query} */
    noResultsTemplate?: string;
    /** Tampilkan tombol Export CSV (semua baris hasil filter+sort) */
    showExport?: boolean;
    exportLabel?: string;
    exportFileName?: string;
    /** Tampilkan tombol Print (window.print) */
    showPrint?: boolean;
    printLabel?: string;
    /** Panel filter (tombol Filter) — select per kolom, aktif seketika */
    filters?: DataFilterDef[];
    filterLabel?: string;
    resetLabel?: string;
    /** Baris total di kaki tabel: jumlah numerik kolom terpilih atas data terfilter */
    totals?: Array<{ key: string; label: string }>;
    showEntriesLabel?: string;
    entriesLabel?: string;
    totalSuffix?: string;
    pageSizeOptions?: number[];
    class?: ClassValue;
  }

  let {
    title,
    subtitle,
    columns,
    rows,
    searchKeys,
    searchPlaceholder = 'Cari…',
    tones = {},
    pageSize = 10,
    emptyMessage,
    emptyHint,
    countTemplate = '{filtered} dari {total} data',
    pageTemplate = 'Hal. {page} dari {pages}',
    prevLabel = 'Sebelumnya',
    nextLabel = 'Berikutnya',
    noResultsTemplate = 'Tidak ada hasil untuk “{query}”.',
    showExport = false,
    exportLabel = 'Export CSV',
    exportFileName = undefined,
    showPrint = false,
    printLabel = 'Print',
    filters = [],
    filterLabel = 'Filter',
    resetLabel = 'Reset',
    totals = [],
    showEntriesLabel = 'Show',
    entriesLabel = 'entries',
    totalSuffix = 'total',
    pageSizeOptions = [8, 10, 25, 50],
    class: className = '',
  }: Props = $props();

  function fillTemplate(template: string, vars: Record<string, string | number>): string {
    return Object.entries(vars).reduce(
      (acc, [key, value]) => acc.replaceAll(`{${key}}`, String(value)),
      template,
    );
  }

  let query = $state('');
  let sortKey = $state<string | undefined>(undefined);
  let sortDir = $state<1 | -1>(1);
  let page = $state(1);
  let currentPageSize = $state(pageSize);
  let filterOpen = $state(false);
  let filterValues = $state<Record<string, string>>({});

  const keys = $derived(searchKeys ?? columns.map((c) => c.key));
  const activeFilterCount = $derived(Object.values(filterValues).filter(Boolean).length);

  const filtered = $derived.by(() => {
    let out = rows;
    const q = query.trim().toLowerCase();
    if (q) {
      out = out.filter((r) =>
        keys.some((k) => String(r[k] ?? '').toLowerCase().includes(q)),
      );
    }
    for (const [key, val] of Object.entries(filterValues)) {
      if (val) out = out.filter((r) => String(r[key] ?? '') === val);
    }
    return out;
  });

  const sorted = $derived.by(() => {
    if (!sortKey) return filtered;
    const dir = sortDir;
    return [...filtered].sort((a, b) => {
      const av = a[sortKey!] ?? '';
      const bv = b[sortKey!] ?? '';
      if (typeof av === 'number' && typeof bv === 'number') return (av - bv) * dir;
      return String(av).localeCompare(String(bv), 'id') * dir;
    });
  });

  const pageCount = $derived(Math.max(1, Math.ceil(sorted.length / currentPageSize)));
  const safePage = $derived(Math.min(page, pageCount));
  const visible = $derived(sorted.slice((safePage - 1) * currentPageSize, safePage * currentPageSize));

  /** Daftar nomor halaman ringkas: 1 … 4 5 6 … 12 */
  const pageList = $derived.by(() => {
    if (pageCount <= 7) return Array.from({ length: pageCount }, (_, i) => i + 1);
    const near = [safePage - 1, safePage, safePage + 1].filter((p) => p > 1 && p < pageCount);
    return [1, ...(near[0]! > 2 ? ['…'] : []), ...near, ...(near.at(-1)! < pageCount - 1 ? ['…'] : []), pageCount] as Array<number | string>;
  });

  const totalOf = (key: string) =>
    sorted.reduce((acc, r) => acc + (Number(r[key]) || 0), 0).toLocaleString('id-ID');

  /** Kaki tabel: label membentang sampai kolom total pertama, lalu jumlah per kolom. */
  const totalCells = $derived.by(() => {
    const idxs = totals
      .map((t) => columns.findIndex((c) => c.key === t.key))
      .filter((i) => i >= 0);
    const firstIdx = idxs.length ? Math.min(...idxs) : columns.length;
    return {
      firstIdx,
      label: totals.find((t) => t.key === columns[firstIdx]?.key)?.label ?? '',
    };
  });

  function exportCsv() {
    const esc = (v: unknown) => {
      const s = String(v ?? '');
      return /[",\n]/.test(s) ? `"${s.replaceAll('"', '""')}"` : s;
    };
    const lines = [
      columns.map((c) => esc(c.label)).join(','),
      ...sorted.map((r) => columns.map((c) => esc(r[c.key])).join(',')),
    ];
    const blob = new Blob([lines.join('\n')], { type: 'text/csv;charset=utf-8' });
    const url = URL.createObjectURL(blob);
    const a = document.createElement('a');
    a.href = url;
    a.download = exportFileName ?? `${title.toLowerCase().replace(/\s+/g, '-')}.csv`;
    a.click();
    URL.revokeObjectURL(url);
  }

  /** Baris punya tautan detail? (kolom aksi hanya kalau ada) */
  const hasLinks = $derived(rows.some((r) => r.href));

  function toggleSort(key: string) {
    if (sortKey !== key) {
      sortKey = key;
      sortDir = 1;
    } else if (sortDir === 1) {
      sortDir = -1;
    } else {
      sortKey = undefined;
      sortDir = 1;
    }
    page = 1;
  }

  function cellText(row: DataRow, key: string): string {
    const col = columns.find((c) => c.key === key);
    const v = row[key];
    if (col?.format === 'currency') return `Rp ${Number(v ?? 0).toLocaleString('id-ID')}`;
    return String(v ?? '—');
  }

  function badgeTone(value: string): BadgeTone {
    return tones[value] ?? 'neutral';
  }
</script>

<Card padding={4} class={['flex flex-col', className]}>
  <CardHeader {title} {subtitle}>
    <span class="text-neutral-500 text-2xs tabular">
      {fillTemplate(countTemplate, { filtered: filtered.length, total: rows.length })}
    </span>
  </CardHeader>

  <div class="mt-3 flex flex-wrap items-center gap-2">
    <div class="w-full min-w-0 sm:max-w-xs sm:flex-1">
      <SearchField
        placeholder={searchPlaceholder}
        value={query}
        onSearch={(t) => {
          query = t;
          page = 1;
        }}
      />
    </div>
    <div class="ml-auto flex flex-wrap items-center gap-2">
      {#if showExport}
        <button type="button" onclick={exportCsv} class="border-neutral-200 text-neutral-700 hover:bg-neutral-50 inline-flex h-10 items-center gap-1.5 rounded-lg border bg-neutral-0 px-3 text-sm font-medium transition-colors">
          <Icon name="download" class="text-brand-700 size-4" />
          {exportLabel}
        </button>
      {/if}
      {#if showPrint}
        <button type="button" onclick={() => window.print()} class="border-neutral-200 text-neutral-700 hover:bg-neutral-50 inline-flex h-10 items-center gap-1.5 rounded-lg border bg-neutral-0 px-3 text-sm font-medium transition-colors">
          <Icon name="print" class="text-brand-700 size-4" />
          {printLabel}
        </button>
      {/if}
      {#if filters.length > 0}
        <button
          type="button"
          onclick={() => (filterOpen = !filterOpen)}
          aria-expanded={filterOpen}
          class="border-neutral-200 text-neutral-700 hover:bg-neutral-50 inline-flex h-10 items-center gap-1.5 rounded-lg border bg-neutral-0 px-3 text-sm font-medium transition-colors"
        >
          <Icon name="filter" class="text-brand-700 size-4" />
          {filterLabel}
          {#if activeFilterCount > 0}
            <span class="bg-brand-600 inline-flex min-w-5 items-center justify-center rounded-full px-1 text-[10px] font-bold text-white">{activeFilterCount}</span>
          {/if}
        </button>
      {/if}
    </div>
  </div>

  {#if filters.length > 0}
    <div
      class="grid transition-all duration-300 ease-in-out"
      style="grid-template-rows: {filterOpen ? '1fr' : '0fr'}; opacity: {filterOpen ? '1' : '0'}"
      aria-hidden={!filterOpen}
      inert={!filterOpen}
    >
      <div class="overflow-hidden">
        <div class="border-neutral-100 bg-neutral-50 mt-3 flex flex-wrap items-end gap-3 rounded-lg border p-3">
          {#each filters as f (f.key)}
            <label class="text-neutral-600 flex flex-col gap-1 text-xs font-medium">
              {f.label}
              <select
                class="field-control-sm w-44"
                value={filterValues[f.key] ?? ''}
                onchange={(e) => { filterValues[f.key] = (e.currentTarget as HTMLSelectElement).value; page = 1; }}
              >
                <option value="">{f.label}: Semua</option>
                {#each f.options as o (o.value)}<option value={o.value}>{o.label}</option>{/each}
              </select>
            </label>
          {/each}
          {#if activeFilterCount > 0}
            <button
              type="button"
              onclick={() => { filterValues = {}; page = 1; }}
              class="border-neutral-200 text-neutral-600 hover:bg-neutral-100 ml-auto inline-flex h-8 items-center rounded-md border bg-neutral-0 px-3 text-xs font-medium transition-colors"
            >
              {resetLabel}
            </button>
          {/if}
        </div>
      </div>
    </div>
  {/if}

  {#if sorted.length === 0}
    <div class="flex flex-col items-center justify-center gap-1 px-4 py-10 text-center">
      <p class="text-neutral-500 text-xs font-medium">{emptyMessage}</p>
      {#if emptyHint}
        <p class="text-neutral-500 text-2xs">{emptyHint}</p>
      {/if}
      {#if query}
        <p class="text-neutral-500 text-2xs">
          {fillTemplate(noResultsTemplate, { query })}
        </p>
      {/if}
    </div>
  {:else}
    <!-- Desktop: tabel asli -->
    <div class="mt-3 hidden overflow-x-auto md:block">
      <table class="w-full border-collapse text-left">
        <caption class="sr-only">{title}</caption>
        <thead>
          <tr class="border-neutral-200 border-b">
            {#each columns as col (col.key)}
              <th
                scope="col"
                aria-sort={col.sortable && sortKey === col.key
                  ? sortDir === 1
                    ? 'ascending'
                    : 'descending'
                  : undefined}
                class={['px-2 py-2', col.numeric && 'text-right']}
              >
                {#if col.sortable}
                  <button
                    type="button"
                    onclick={() => toggleSort(col.key)}
                    aria-label={`Urutkan ${col.label}`}
                    class="text-neutral-500 hover:text-neutral-900 inline-flex items-center gap-1 text-2xs font-semibold uppercase tracking-wider"
                  >
                    {col.label}
                    <Icon
                      name={sortKey === col.key && sortDir === -1 ? 'chevronDown' : 'chevronUp'}
                      class={['size-3 transition-opacity', sortKey !== col.key && 'opacity-30']}
                    />
                  </button>
                {:else}
                  <span
                    class="text-neutral-500 text-2xs font-semibold tracking-wider uppercase"
                  >
                    {col.label}
                  </span>
                {/if}
              </th>
            {/each}
            {#if hasLinks || rows.some((r) => r.actionForm)}
              <th scope="col">
                <span class="sr-only">Aksi</span>
              </th>
            {/if}
          </tr>
        </thead>
        <tbody class="divide-neutral-100 divide-y">
          {#each visible as row (row.id)}
            <tr class="hover:bg-neutral-50 transition-colors">
              {#each columns as col, ci (col.key)}
                {@const first = ci === 0 && row.href}
                <td class={['px-2 py-2.5 text-xs', col.numeric && 'text-right tabular']}>
                  {#if first}
                    <a
                      href={row.href}
                      class="text-brand-700 hover:text-brand-800 font-medium hover:underline"
                    >
                      {#if col.avatar}
                        <span class="flex items-center gap-2">
                          <Avatar name={cellText(row, col.key)} size="sm" />
                          <span class="text-neutral-800">{cellText(row, col.key)}</span>
                        </span>
                      {:else if col.badge}
                        <Badge tone={badgeTone(cellText(row, col.key))}>
                          {cellText(row, col.key)}
                        </Badge>
                      {:else}
                        <span class="text-neutral-800">{cellText(row, col.key)}</span>
                      {/if}
                    </a>
                  {:else if col.avatar}
                    <span class="flex items-center gap-2">
                      <Avatar name={cellText(row, col.key)} size="sm" />
                      <span class="text-neutral-800">{cellText(row, col.key)}</span>
                    </span>
                  {:else if col.badge}
                    <Badge tone={badgeTone(cellText(row, col.key))}>
                      {cellText(row, col.key)}
                    </Badge>
                  {:else}
                    <span class="text-neutral-600">{cellText(row, col.key)}</span>
                  {/if}
                </td>
              {/each}
              {#if hasLinks || row.actionForm}
                <td class="px-2 py-2.5 text-right">
                  {#if row.actionForm}
                    <form method="POST" action={row.actionForm.action} class="inline">
                      {#each Object.entries(row.actionForm.fields) as [k, v] (k)}
                        <input type="hidden" name={k} value={v} />
                      {/each}
                      <button
                        type="submit"
                        class={[
                          'text-xs font-medium hover:underline',
                          row.actionForm.tone === 'danger' ? 'text-danger-600' : 'text-brand-600',
                        ]}
                      >{row.actionForm.label}</button>
                    </form>
                  {:else if row.href}
                    <a
                      href={row.href}
                      aria-label={`Detail ${cellText(row, columns[0]!.key)}`}
                      class="text-brand-600 hover:text-brand-800 inline-flex size-8 items-center justify-center rounded-md [&_svg]:size-4"
                    >
                      <Icon name="chevronRight" />
                    </a>
                  {/if}
                </td>
              {/if}
            </tr>
          {/each}
        </tbody>
        {#if totals.length > 0}
          <tfoot>
            <tr class="border-neutral-200 border-t">
              {#if totalCells.firstIdx > 0}
                <td colspan={totalCells.firstIdx} class="px-2 py-2.5 text-right text-xs font-bold text-neutral-900">{totalCells.label}</td>
              {/if}
              {#each columns.slice(totalCells.firstIdx) as col (col.key)}
                <td class="px-2 py-2.5 text-right text-xs font-bold text-neutral-900 tabular">
                  {totals.some((t) => t.key === col.key) ? totalOf(col.key) : ''}
                </td>
              {/each}
              {#if hasLinks || rows.some((r) => r.actionForm)}<td></td>{/if}
            </tr>
          </tfoot>
        {/if}
      </table>
    </div>

    <!-- Mobile: kartu (tanpa scroll horizontal) -->
    <ul class="mt-3 flex flex-col gap-2 md:hidden">
      {#each visible as row (row.id)}
        <li>
          {#if row.href}
            <a
              href={row.href}
              class="border-neutral-200 flex items-center gap-3 rounded-lg border p-3 transition-colors active:bg-neutral-50"
            >
              <Avatar name={cellText(row, columns[0]!.key)} size="sm" />
              <span class="min-w-0 flex-1">
                <span class="text-neutral-800 block truncate text-xs font-medium">
                  {cellText(row, columns[0]!.key)}
                </span>
                <span class="text-neutral-500 block truncate text-2xs">
                  {columns
                    .slice(1, 3)
                    .map((c) => cellText(row, c.key))
                    .join(' · ')}
                </span>
              </span>
              {#if columns.some((c) => c.badge)}
                {@const badgeCol = columns.find((c) => c.badge)!}
                <Badge tone={badgeTone(cellText(row, badgeCol.key))}>
                  {cellText(row, badgeCol.key)}
                </Badge>
              {/if}
            </a>
          {:else}
            <div class="border-neutral-200 flex items-center gap-3 rounded-lg border p-3">
              <Avatar name={cellText(row, columns[0]!.key)} size="sm" />
              <span class="min-w-0 flex-1">
                <span class="text-neutral-800 block truncate text-xs font-medium">
                  {cellText(row, columns[0]!.key)}
                </span>
                <span class="text-neutral-500 block truncate text-2xs">
                  {columns
                    .slice(1, 3)
                    .map((c) => cellText(row, c.key))
                    .join(' · ')}
                </span>
              </span>
              {#if row.actionForm}
                <form method="POST" action={row.actionForm.action} class="shrink-0">
                  {#each Object.entries(row.actionForm.fields) as [k, v] (k)}
                    <input type="hidden" name={k} value={v} />
                  {/each}
                  <button
                    type="submit"
                    class={[
                      'text-xs font-medium hover:underline',
                      row.actionForm.tone === 'danger' ? 'text-danger-600' : 'text-brand-600',
                    ]}
                  >{row.actionForm.label}</button>
                </form>
              {/if}
            </div>
          {/if}
        </li>
      {/each}
    </ul>

    <!-- Paginasi: Show entries (kiri) + nomor halaman (kanan) -->
    <div class="border-neutral-100 mt-3 flex flex-wrap items-center justify-between gap-3 border-t pt-3">
      <div class="text-neutral-500 flex items-center gap-2 text-xs">
        <label for={`pagesize-${title.replace(/\s+/g, '-').toLowerCase()}`}>{showEntriesLabel}</label>
        <select
          id={`pagesize-${title.replace(/\s+/g, '-').toLowerCase()}`}
          class="field-control-sm w-16"
          value={currentPageSize}
          onchange={(e) => { currentPageSize = Number((e.currentTarget as HTMLSelectElement).value); page = 1; }}
        >
          {#each pageSizeOptions as n (n)}<option value={n}>{n}</option>{/each}
        </select>
        <span>{entriesLabel}</span>
        <span class="tabular">{sorted.length} {totalSuffix}</span>
      </div>
      {#if pageCount > 1}
        <nav aria-label={`Halaman ${title}`} class="flex items-center gap-1.5">
          <button
            type="button"
            aria-label={prevLabel}
            onclick={() => (page = Math.max(1, page - 1))}
            disabled={safePage <= 1}
            class="border-neutral-200 text-neutral-600 hover:bg-neutral-100 inline-flex size-8 items-center justify-center rounded-md border transition-colors disabled:opacity-40"
          >
            <Icon name="chevronLeft" class="size-4" />
          </button>
          {#each pageList as p (p)}
            {#if p === '…'}
              <span class="text-neutral-400 px-1 text-xs" aria-hidden="true">…</span>
            {:else}
              <button
                type="button"
                onclick={() => (page = Number(p))}
                aria-current={p === safePage ? 'page' : undefined}
                class={[
                  'inline-flex size-8 items-center justify-center rounded-md border text-xs font-medium tabular transition-colors',
                  p === safePage
                    ? 'border-brand-600 bg-brand-600 text-white'
                    : 'border-neutral-200 text-neutral-600 hover:bg-neutral-100',
                ]}
              >{p}</button>
            {/if}
          {/each}
          <button
            type="button"
            aria-label={nextLabel}
            onclick={() => (page = Math.min(pageCount, page + 1))}
            disabled={safePage >= pageCount}
            class="border-neutral-200 text-neutral-600 hover:bg-neutral-100 inline-flex size-8 items-center justify-center rounded-md border transition-colors disabled:opacity-40"
          >
            <Icon name="chevronRight" class="size-4" />
          </button>
        </nav>
      {/if}
      <p class="sr-only">{fillTemplate(pageTemplate, { page: safePage, pages: pageCount })}</p>
    </div>
  {/if}
</Card>
