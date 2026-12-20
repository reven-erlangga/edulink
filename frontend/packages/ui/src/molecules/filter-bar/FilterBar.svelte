<!--
  MOLECULE · FilterBar
  Baris toolbar filter: slot `search` (biasanya SearchField) + kontrol
  filter lain sebagai children. Layout saja — state filter milik parent,
  supaya molekul tidak mengimpor molekul lain (aturan layer).

  Pemakaian dari .svelte:
    <FilterBar>
      {#snippet search()}<SearchField … />{/snippet}
      <SelectMenu … />
    </FilterBar>

  Pemakaian dari .astro:
    <FilterBar>
      <Fragment slot="search"><SearchField … /></Fragment>
      …
    </FilterBar>
-->
<script lang="ts">
  import type { FilterBarProps } from './filter-bar.types';

  let { search, children, class: className = '' }: FilterBarProps = $props();
</script>

<div class={['flex flex-col gap-2 sm:flex-row sm:items-center', className]}>
  {#if search}
    <div class="w-full shrink-0 sm:max-w-xs sm:flex-1">{@render search()}</div>
  {/if}
  {#if children}
    <div class="flex flex-wrap items-center gap-2">{@render children()}</div>
  {/if}
</div>
