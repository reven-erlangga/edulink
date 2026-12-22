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
  import FilterBar from '../../molecules/filter-bar/FilterBar.svelte';
  import Icon from '../../icons/Icon.svelte';
  import Badge from '../../atoms/badge/Badge.svelte';
  import Avatar from '../../atoms/avatar/Avatar.svelte';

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
  }

  export type DataRow = Record<string, string | number | undefined> & {
    id: string;
    /** Tautan detail baris (dibuat di server/frontmatter). */
    href?: string;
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

  const keys = $derived(searchKeys ?? columns.map((c) => c.key));

  const filtered = $derived.by(() => {
    const q = query.trim().toLowerCase();
    if (!q) return rows;
    return rows.filter((r) =>
      keys.some((k) => String(r[k] ?? '').toLowerCase().includes(q)),
    );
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

  const pageCount = $derived(Math.max(1, Math.ceil(sorted.length / pageSize)));
  const safePage = $derived(Math.min(page, pageCount));
  const visible = $derived(sorted.slice((safePage - 1) * pageSize, safePage * pageSize));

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
    return String(row[key] ?? '—');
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

  <FilterBar class="mt-3">
    {#snippet search()}
      <SearchField
        placeholder={searchPlaceholder}
        value={query}
        onSearch={(t) => {
          query = t;
          page = 1;
        }}
      />
    {/snippet}
  </FilterBar>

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
            {#if hasLinks}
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
              {#if hasLinks}
                <td class="px-2 py-2.5 text-right">
                  {#if row.href}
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
            </div>
          {/if}
        </li>
      {/each}
    </ul>

    <!-- Paginasi -->
    {#if pageCount > 1}
      <nav
        aria-label={`Halaman ${title}`}
        class="border-neutral-100 mt-3 flex items-center justify-between border-t pt-3"
      >
        <p class="text-neutral-500 text-2xs tabular">
          {fillTemplate(pageTemplate, { page: safePage, pages: pageCount })}
        </p>
        <div class="flex gap-1.5">
          <button
            type="button"
            onclick={() => (page = Math.max(1, page - 1))}
            disabled={safePage <= 1}
            class="border-neutral-200 text-neutral-600 hover:bg-neutral-100 inline-flex h-8 items-center gap-1 rounded-md border px-3 text-xs font-medium transition-colors disabled:opacity-40"
          >
            <Icon name="chevronLeft" class="size-3.5" />
            {prevLabel}
          </button>
          <button
            type="button"
            onclick={() => (page = Math.min(pageCount, page + 1))}
            disabled={safePage >= pageCount}
            class="border-neutral-200 text-neutral-600 hover:bg-neutral-100 inline-flex h-8 items-center gap-1 rounded-md border px-3 text-xs font-medium transition-colors disabled:opacity-40"
          >
            {nextLabel}
            <Icon name="chevronRight" class="size-3.5" />
          </button>
        </div>
      </nav>
    {/if}
  {/if}
</Card>
