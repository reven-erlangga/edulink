<!--
  MOLECULE · Pagination
  Kontrol navigasi halaman berdesain presisi (numbered pills + Prev/Next).
  Menggantikan tombol "Load More" agar perpindahan halaman cepat & konsisten.
-->
<script lang="ts">
  import ChevronLeft from 'svelte-heros-v2/ChevronLeft.svelte';
  import ChevronRight from 'svelte-heros-v2/ChevronRight.svelte';
  import type { PaginationProps } from '../pagination.types';

  let {
    page = $bindable(1),
    totalItems,
    pageSize = 12,
    siblingCount = 1,
    showSummary = true,
    locale = 'id',
    onPageChange,
    class: className = '',
  }: PaginationProps = $props();

  const summaryLead = $derived(locale === 'en' ? 'Showing' : 'Menampilkan');
  const summaryMid = $derived(locale === 'en' ? 'of' : 'dari');
  const summaryTail = $derived(locale === 'en' ? 'entries' : 'data');
  const prevLabel = $derived(locale === 'en' ? 'Prev' : 'Sebelumnya');
  const nextLabel = $derived(locale === 'en' ? 'Next' : 'Berikutnya');
  const prevAria = $derived(locale === 'en' ? 'Previous page' : 'Halaman sebelumnya');
  const nextAria = $derived(locale === 'en' ? 'Next page' : 'Halaman berikutnya');

  const totalPages = $derived(Math.max(1, Math.ceil(totalItems / pageSize)));
  const safePage = $derived(Math.min(Math.max(1, page), totalPages));

  const startItem = $derived(totalItems === 0 ? 0 : (safePage - 1) * pageSize + 1);
  const endItem = $derived(Math.min(safePage * pageSize, totalItems));

  type PageItem = number | 'dots-start' | 'dots-end';

  const pages = $derived.by<PageItem[]>(() => {
    // Jika total halaman sedikit, tampilkan semua
    const totalNumbers = siblingCount * 2 + 3; // first, last, current, + 2 siblings
    const totalBlocks = totalNumbers + 2; // + 2 ellipsis

    if (totalPages <= totalBlocks) {
      return Array.from({ length: totalPages }, (_, i) => i + 1);
    }

    const leftSiblingIndex = Math.max(safePage - siblingCount, 1);
    const rightSiblingIndex = Math.min(safePage + siblingCount, totalPages);

    const shouldShowLeftDots = leftSiblingIndex > 2;
    const shouldShowRightDots = rightSiblingIndex < totalPages - 2;

    const firstPageIndex = 1;
    const lastPageIndex = totalPages;

    if (!shouldShowLeftDots && shouldShowRightDots) {
      const leftItemCount = 3 + 2 * siblingCount;
      const leftRange = Array.from({ length: leftItemCount }, (_, i) => i + 1);
      return [...leftRange, 'dots-end', lastPageIndex];
    }

    if (shouldShowLeftDots && !shouldShowRightDots) {
      const rightItemCount = 3 + 2 * siblingCount;
      const rightRange = Array.from(
        { length: rightItemCount },
        (_, i) => totalPages - rightItemCount + i + 1,
      );
      return [firstPageIndex, 'dots-start', ...rightRange];
    }

    if (shouldShowLeftDots && shouldShowRightDots) {
      const middleRange = Array.from(
        { length: rightSiblingIndex - leftSiblingIndex + 1 },
        (_, i) => leftSiblingIndex + i,
      );
      return [firstPageIndex, 'dots-start', ...middleRange, 'dots-end', lastPageIndex];
    }

    return [];
  });

  function goTo(newPage: number) {
    if (newPage < 1 || newPage > totalPages || newPage === safePage) return;
    page = newPage;
    onPageChange?.(newPage);
  }
</script>

<nav
  aria-label="Paginasi data"
  class={[
    'flex flex-col sm:flex-row items-center justify-between gap-3 pt-4 border-t border-neutral-200',
    className,
  ]}
>
  {#if showSummary}
    <p class="text-xs text-neutral-500 order-2 sm:order-1 tabular">
      {summaryLead} <span class="font-semibold text-neutral-800">{startItem}</span>–<span
        class="font-semibold text-neutral-800">{endItem}</span> {summaryMid} <span class="font-semibold text-neutral-800">{totalItems}</span> {summaryTail}
    </p>
  {/if}

  <div class="flex items-center gap-1 order-1 sm:order-2">
    <!-- Tombol Prev -->
    <button
      type="button"
      onclick={() => goTo(safePage - 1)}
      disabled={safePage <= 1}
      aria-label={prevAria}
      class="inline-flex h-8.5 px-2.5 items-center justify-center gap-1 rounded-md text-xs font-medium text-neutral-700 transition-colors hover:bg-neutral-100 hover:text-neutral-900 disabled:pointer-events-none disabled:opacity-40 cursor-pointer"
    >
      <ChevronLeft class="size-3.5" />
      <span class="hidden md:inline">{prevLabel}</span>
    </button>

    <!-- Numbered Pills -->
    <div class="flex items-center gap-1">
      {#each pages as p, i (i)}
        {#if typeof p === 'number'}
          <button
            type="button"
            onclick={() => goTo(p)}
            aria-current={p === safePage ? 'page' : undefined}
            class={[
              'inline-flex size-8.5 items-center justify-center rounded-md text-xs font-semibold transition-colors cursor-pointer',
              p === safePage
                ? 'bg-brand-600 text-white shadow-xs'
                : 'text-neutral-700 hover:bg-neutral-100 hover:text-neutral-900',
            ]}
          >
            {p}
          </button>
        {:else}
          <span
            class="inline-flex size-8.5 items-center justify-center text-xs text-neutral-400 select-none"
            aria-hidden="true"
          >
            …
          </span>
        {/if}
      {/each}
    </div>

    <!-- Tombol Next -->
    <button
      type="button"
      onclick={() => goTo(safePage + 1)}
      disabled={safePage >= totalPages}
      aria-label={nextAria}
      class="inline-flex h-8.5 px-2.5 items-center justify-center gap-1 rounded-md text-xs font-medium text-neutral-700 transition-colors hover:bg-neutral-100 hover:text-neutral-900 disabled:pointer-events-none disabled:opacity-40 cursor-pointer"
    >
      <span class="hidden md:inline">{nextLabel}</span>
      <ChevronRight class="size-3.5" />
    </button>
  </div>
</nav>
