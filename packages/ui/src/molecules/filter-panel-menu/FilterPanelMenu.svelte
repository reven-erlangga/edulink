<!--
  MOLECULE · FilterPanelMenu
  Menu popup filter kustom berstruktur kategori dengan badge counter dan reset instan.
-->
<script lang="ts">
  import PopoverPanel from '../../atoms/popover-panel/PopoverPanel.svelte';
  import Funnel from 'svelte-heros-v2/Funnel.svelte';
  import Check from 'svelte-heros-v2/Check.svelte';
  import type { FilterPanelMenuProps } from './filter-panel-menu.types';

  let {
    groups,
    activeFilters = $bindable({}),
    placement = 'bottom-right',
    onFilterChange,
    onReset,
    class: className = '',
  }: FilterPanelMenuProps = $props();

  let open = $state(false);

  const activeCount = $derived(
    Object.values(activeFilters).filter((v) => v && v !== 'all').length,
  );

  function selectFilter(key: string, val: string) {
    activeFilters[key] = val;
    onFilterChange?.(key, val);
  }

  function handleReset() {
    activeFilters = {};
    onReset?.();
  }
</script>

<div class={['relative inline-flex', className]}>
  <!-- Trigger Button -->
  <button
    type="button"
    onclick={() => (open = !open)}
    aria-haspopup="dialog"
    aria-expanded={open}
    title={activeCount > 0 ? `${activeCount} filters active` : 'Filter data'}
    class={[
      'inline-flex h-9 items-center gap-1.5 rounded-md border px-2.5 text-xs font-semibold shadow-2xs transition-all cursor-pointer select-none',
      open && 'ring-1 ring-brand-500 border-brand-500',
      activeCount > 0
        ? 'border-brand-300 bg-brand-50 text-brand-700 hover:bg-brand-100/80'
        : 'border-neutral-200 bg-neutral-0 text-neutral-700 hover:bg-neutral-100/50',
    ]}
  >
    <Funnel class="size-3.5" />
    <span>Filter</span>

    {#if activeCount > 0}
      <span class="inline-flex size-4 items-center justify-center rounded-full bg-brand-600 text-3xs font-bold text-white">
        {activeCount}
      </span>
    {/if}
  </button>

  <!-- Filter Panel Popup -->
  <PopoverPanel bind:open {placement} minWidth="w-72 sm:w-80">
    <div class="flex flex-col">
      <!-- Header -->
      <div class="flex items-center justify-between border-b border-neutral-100 p-3 pb-2.5">
        <div class="flex items-center gap-2">
          <span class="text-xs font-bold text-neutral-900">Filter By</span>
          {#if activeCount > 0}
            <span class="rounded-full bg-brand-50 px-2 py-0.5 text-3xs font-semibold text-brand-700">
              {activeCount} active
            </span>
          {/if}
        </div>

        {#if activeCount > 0}
          <button
            type="button"
            onclick={handleReset}
            class="text-xs font-semibold text-brand-600 hover:text-brand-700 cursor-pointer"
          >
            Reset All
          </button>
        {/if}
      </div>

      <!-- Filter Sections -->
      <div class="max-h-80 overflow-y-auto divide-y divide-neutral-100 p-3 space-y-3">
        {#each groups as group (group.key)}
          {@const isAll = !activeFilters[group.key] || activeFilters[group.key] === 'all'}
          <div class="pt-2.5 first:pt-0">
            <span class="block text-2xs font-bold uppercase tracking-wider text-neutral-400">
              {group.label}
            </span>

            <div class="mt-2 flex flex-wrap gap-1.5">
              <!-- Opsi 'All' -->
              <button
                type="button"
                onclick={() => selectFilter(group.key, 'all')}
                class={[
                  'rounded-md px-2.5 py-1 text-xs font-medium transition-all cursor-pointer',
                  isAll
                    ? 'bg-brand-600 text-white font-semibold shadow-2xs'
                    : 'border border-neutral-200 bg-neutral-0 text-neutral-600 hover:border-neutral-300 hover:bg-neutral-100/50',
                ]}
              >
                All
              </button>

              <!-- Opsi Per Grup -->
              {#each group.options as opt (opt.value)}
                {@const isSelected = activeFilters[group.key] === opt.value}
                <button
                  type="button"
                  onclick={() => selectFilter(group.key, opt.value)}
                  class={[
                    'inline-flex items-center gap-1 rounded-md px-2.5 py-1 text-xs font-medium transition-all cursor-pointer',
                    isSelected
                      ? 'bg-brand-600 text-white font-semibold shadow-2xs'
                      : 'border border-neutral-200 bg-neutral-0 text-neutral-600 hover:border-neutral-300 hover:bg-neutral-100/50',
                  ]}
                >
                  {#if isSelected}
                    <Check class="size-3 text-white" />
                  {/if}
                  <span>{opt.label}</span>
                </button>
              {/each}
            </div>
          </div>
        {/each}
      </div>

      <!-- Footer -->
      <div class="border-t border-neutral-100 bg-neutral-50/50 p-2 text-right">
        <button
          type="button"
          onclick={() => (open = false)}
          class="inline-flex h-7.5 items-center justify-center rounded-md bg-neutral-0 border border-neutral-200 px-3 text-xs font-semibold text-neutral-700 shadow-2xs hover:bg-neutral-100/50 cursor-pointer"
        >
          Apply & Close
        </button>
      </div>
    </div>
  </PopoverPanel>
</div>
