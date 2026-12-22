<!--
  ORGANISM / MOLECULE · ExportModal
  Modal filter konfigurasi ekspor PDF / Excel dengan opsi cakupan data,
  rentang tanggal, dan pemilihan kolom agar data terarah dan tidak berlebihan.
-->
<script lang="ts">
  import Modal from '../../atoms/modal/Modal.svelte';
  import ArrowDownTray from 'svelte-heros-v2/ArrowDownTray.svelte';
  import DocumentText from 'svelte-heros-v2/DocumentText.svelte';
  import TableCells from 'svelte-heros-v2/TableCells.svelte';

  export interface ExportColumnOption {
    key: string;
    label: string;
    checked: boolean;
  }

  export interface ExportConfig {
    scope: 'all' | 'page';
    format: 'pdf' | 'excel';
    dateRange: string;
    columns: string[];
  }

  interface Props {
    open?: boolean;
    entityName?: string;
    totalCount?: number;
    pageCount?: number;
    availableColumns?: Array<{ key: string; label: string }>;
    onExport?: (config: ExportConfig) => void;
  }

  let {
    open = $bindable(false),
    entityName = 'Data',
    totalCount = 0,
    pageCount = 0,
    availableColumns = [
      { key: 'code', label: 'ID / Code' },
      { key: 'title', label: 'Full Name' },
      { key: 'subtitle', label: 'Class / Subtitle' },
      { key: 'phone', label: 'Phone Number' },
      { key: 'email', label: 'Email' },
      { key: 'status', label: 'Status' },
    ],
    onExport,
  }: Props = $props();

  let scope = $state<'all' | 'page'>('all');
  let format = $state<'pdf' | 'excel'>('pdf');
  let dateRange = $state('all');
  let selectedColumns = $state<Record<string, boolean>>({});

  // Initialize selected columns
  $effect(() => {
    const initial: Record<string, boolean> = {};
    for (const col of availableColumns) {
      initial[col.key] = true;
    }
    selectedColumns = initial;
  });

  function toggleAllColumns(checked: boolean) {
    const updated: Record<string, boolean> = {};
    for (const col of availableColumns) {
      updated[col.key] = checked;
    }
    selectedColumns = updated;
  }

  const allSelected = $derived(
    availableColumns.length > 0 &&
      availableColumns.every((c) => selectedColumns[c.key]),
  );

  function handleConfirmExport() {
    const chosenColumns = availableColumns
      .filter((c) => selectedColumns[c.key])
      .map((c) => c.key);

    onExport?.({
      scope,
      format,
      dateRange,
      columns: chosenColumns,
    });

    open = false;
  }
</script>

<Modal
  bind:open
  title={`Export ${entityName}`}
  description="Filter and configure the data columns to export."
  size="md"
>
  {#snippet children()}
    <div class="space-y-4.5">
      <!-- Format Pilihan (PDF vs Excel) -->
      <div>
        <label class="block text-xs font-bold text-neutral-800">
          Export Format
        </label>
        <div class="mt-1.5 grid grid-cols-2 gap-2.5">
          <button
            type="button"
            onclick={() => (format = 'pdf')}
            class={[
              'flex items-center gap-2.5 rounded-xl border p-3 text-left transition-all cursor-pointer',
              format === 'pdf'
                ? 'border-brand-600 bg-brand-50/50 text-brand-900 ring-1 ring-brand-600'
                : 'border-neutral-200 bg-neutral-0 text-neutral-700 hover:border-neutral-300',
            ]}
          >
            <div
              class={[
                'flex size-8 shrink-0 items-center justify-center rounded-lg',
                format === 'pdf'
                  ? 'bg-brand-600 text-white'
                  : 'bg-neutral-100 text-neutral-500',
              ]}
            >
              <DocumentText class="size-4.5" />
            </div>
            <div>
              <span class="block text-xs font-bold">PDF Document</span>
              <span class="text-2xs text-neutral-400">Formatted printable table</span>
            </div>
          </button>

          <button
            type="button"
            onclick={() => (format = 'excel')}
            class={[
              'flex items-center gap-2.5 rounded-xl border p-3 text-left transition-all cursor-pointer',
              format === 'excel'
                ? 'border-brand-600 bg-brand-50/50 text-brand-900 ring-1 ring-brand-600'
                : 'border-neutral-200 bg-neutral-0 text-neutral-700 hover:border-neutral-300',
            ]}
          >
            <div
              class={[
                'flex size-8 shrink-0 items-center justify-center rounded-lg',
                format === 'excel'
                  ? 'bg-brand-600 text-white'
                  : 'bg-neutral-100 text-neutral-500',
              ]}
            >
              <TableCells class="size-4.5" />
            </div>
            <div>
              <span class="block text-xs font-bold">Excel / CSV</span>
              <span class="text-2xs text-neutral-400">Raw spreadsheet data</span>
            </div>
          </button>
        </div>
      </div>

      <!-- Scope Pilihan (All vs Current Page) -->
      <div>
        <label class="block text-xs font-bold text-neutral-800">
          Data Records Scope
        </label>
        <div class="mt-1.5 flex gap-2">
          <button
            type="button"
            onclick={() => (scope = 'all')}
            class={[
              'flex-1 rounded-lg border px-3 py-2 text-center text-xs font-semibold transition-all cursor-pointer',
              scope === 'all'
                ? 'border-brand-600 bg-brand-50 text-brand-700 font-bold'
                : 'border-neutral-200 bg-neutral-0 text-neutral-600 hover:bg-neutral-50',
            ]}
          >
            All Matching Records ({totalCount})
          </button>
          <button
            type="button"
            onclick={() => (scope = 'page')}
            class={[
              'flex-1 rounded-lg border px-3 py-2 text-center text-xs font-semibold transition-all cursor-pointer',
              scope === 'page'
                ? 'border-brand-600 bg-brand-50 text-brand-700 font-bold'
                : 'border-neutral-200 bg-neutral-0 text-neutral-600 hover:bg-neutral-50',
            ]}
          >
            Current Page Only ({pageCount})
          </button>
        </div>
      </div>

      <!-- Kolom yang Disertakan -->
      <div>
        <div class="flex items-center justify-between">
          <label class="text-xs font-bold text-neutral-800">
            Columns to Include
          </label>
          <button
            type="button"
            onclick={() => toggleAllColumns(!allSelected)}
            class="text-xs font-semibold text-brand-600 hover:text-brand-700 cursor-pointer"
          >
            {allSelected ? 'Deselect All' : 'Select All'}
          </button>
        </div>
        <div class="mt-2 grid grid-cols-2 gap-2 rounded-xl border border-neutral-200 bg-neutral-50/50 p-3">
          {#each availableColumns as col (col.key)}
            <label class="flex items-center gap-2 text-xs font-medium text-neutral-700 cursor-pointer select-none">
              <input
                type="checkbox"
                bind:checked={selectedColumns[col.key]}
                class="size-4 rounded-sm border-neutral-300 text-brand-600 focus:ring-brand-500 cursor-pointer"
              />
              <span>{col.label}</span>
            </label>
          {/each}
        </div>
      </div>
    </div>
  {/snippet}

  {#snippet footer()}
    <button
      type="button"
      onclick={() => (open = false)}
      class="inline-flex h-9 items-center justify-center rounded-lg border border-neutral-200 bg-neutral-0 px-4 text-xs font-semibold text-neutral-700 transition-colors hover:bg-neutral-100 cursor-pointer"
    >
      Cancel
    </button>
    <button
      type="button"
      onclick={handleConfirmExport}
      class="inline-flex h-9 items-center gap-1.5 rounded-lg bg-brand-600 px-4 text-xs font-semibold text-white shadow-xs transition-colors hover:bg-brand-700 cursor-pointer"
    >
      <ArrowDownTray class="size-4" />
      <span>Start Export</span>
    </button>
  {/snippet}
</Modal>
