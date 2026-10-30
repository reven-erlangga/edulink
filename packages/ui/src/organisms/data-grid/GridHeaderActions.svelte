<script lang="ts">
  import ArrowPath from 'svelte-heros-v2/ArrowPath.svelte';
  import Printer from 'svelte-heros-v2/Printer.svelte';
  import ArrowDownTray from 'svelte-heros-v2/ArrowDownTray.svelte';
  import Plus from 'svelte-heros-v2/Plus.svelte';

  interface Props {
    addLabel?: string;
    addHref?: string;
    onRefresh?: () => void;
    onPrint?: () => void;
    onExport?: () => void;
  }

  let {
    addLabel = 'Add Student',
    addHref = '#',
    onRefresh = () => window.location.reload(),
    onPrint = () => window.print(),
    onExport = () => window.dispatchEvent(new CustomEvent('edulink:export-trigger')),
  }: Props = $props();
</script>

<div class="flex shrink-0 flex-wrap items-center gap-2">
  <!-- Refresh Button -->
  <button
    type="button"
    onclick={onRefresh}
    aria-label="Refresh data"
    title="Refresh"
    class="inline-flex size-10 items-center justify-center rounded-md border border-neutral-200 bg-neutral-0 text-neutral-600 transition-colors hover:bg-neutral-50 hover:text-neutral-900 cursor-pointer"
  >
    <ArrowPath class="size-4.5" />
  </button>

  <!-- Print Button -->
  <button
    type="button"
    onclick={onPrint}
    aria-label="Print data"
    title="Print"
    class="inline-flex size-10 items-center justify-center rounded-md border border-neutral-200 bg-neutral-0 text-neutral-600 transition-colors hover:bg-neutral-50 hover:text-neutral-900 cursor-pointer"
  >
    <Printer class="size-4.5" />
  </button>

  <!-- Export Button -->
  <button
    type="button"
    onclick={onExport}
    class="inline-flex h-10 items-center gap-1.5 rounded-md border border-neutral-200 bg-neutral-0 px-3.5 text-sm font-semibold text-neutral-700 transition-colors hover:bg-neutral-50 cursor-pointer"
  >
    <ArrowDownTray class="size-4.5" />
    <span>Export</span>
  </button>

  <!-- Add Button -->
  <a
    href={addHref}
    class="inline-flex h-10 items-center gap-2 rounded-md bg-brand-600 px-4 text-sm font-semibold text-white shadow-xs transition-colors hover:bg-brand-700 cursor-pointer"
  >
    <Plus class="size-4.5" />
    <span>{addLabel}</span>
  </a>
</div>
