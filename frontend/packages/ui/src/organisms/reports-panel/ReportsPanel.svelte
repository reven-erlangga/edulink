<!--
  ORGANISM · ReportsPanel
  Panel dropdown ringkasan laporan & metrik cepat dengan navigasi ke laporan analitik lengkap.
-->
<script lang="ts">
  import PopoverPanel from '../../atoms/popover-panel/PopoverPanel.svelte';
  import ChartBar from 'svelte-heros-v2/ChartBar.svelte';
  import ArrowTrendingUp from 'svelte-heros-v2/ArrowTrendingUp.svelte';
  import DocumentChartBar from 'svelte-heros-v2/DocumentChartBar.svelte';
  import ArrowRight from 'svelte-heros-v2/ArrowRight.svelte';
  import type { ReportsPanelProps } from './reports-panel.types';

  let {
    open = $bindable(false),
    placement = 'bottom-right',
    items = [
      { key: 'attendance', title: 'Average Attendance', value: '96.4%', trend: '+1.2%', href: '/attendance' },
      { key: 'grades', title: 'Average Student Score', value: '84.2', trend: '+2.5', href: '/grades' },
      { key: 'finance', title: 'Tuition Collection Rate', value: '91.8%', trend: '+4.0%', href: '/reports' },
    ],
    onclose,
    class: className = '',
  }: ReportsPanelProps = $props();
</script>

<PopoverPanel bind:open {placement} minWidth="w-80 sm:w-96" class={className} {onclose}>
  <div class="flex flex-col">
    <!-- Header -->
    <div class="flex items-center justify-between border-b border-neutral-100 p-3.5 pb-3">
      <div class="flex items-center gap-2">
        <h3 class="text-sm font-bold text-neutral-900 tracking-tight">Reports & Analytics</h3>
        <span class="rounded-full bg-violet-50 px-2 py-0.5 text-3xs font-bold text-violet-700">
          Live Snapshot
        </span>
      </div>

      <a
        href="/reports"
        onclick={() => (open = false)}
        class="text-xs font-semibold text-brand-600 hover:text-brand-700 cursor-pointer"
      >
        View All
      </a>
    </div>

    <!-- Quick Metrics -->
    <div class="p-3 grid grid-cols-3 gap-2 border-b border-neutral-100 bg-neutral-50/50">
      {#each items as item (item.key)}
        <a
          href={item.href}
          onclick={() => (open = false)}
          class="rounded-lg border border-neutral-200 bg-neutral-0 p-2 text-center transition-all hover:border-neutral-300 hover:shadow-2xs cursor-pointer"
        >
          <span class="block truncate text-2xs font-medium text-neutral-500">{item.title}</span>
          <span class="mt-0.5 block text-sm font-bold text-neutral-900 tabular">{item.value}</span>
          {#if item.trend}
            <span class="inline-flex items-center gap-0.5 text-3xs font-semibold text-success-600">
              <ArrowTrendingUp class="size-2.5" />
              {item.trend}
            </span>
          {/if}
        </a>
      {/each}
    </div>

    <!-- Quick Report Shortcuts -->
    <div class="divide-y divide-neutral-100 p-1">
      <a
        href="/attendance"
        onclick={() => (open = false)}
        class="flex items-center justify-between gap-3 rounded-lg p-2.5 hover:bg-neutral-50 transition-colors cursor-pointer"
      >
        <div class="flex items-center gap-2.5">
          <div class="flex size-7 items-center justify-center rounded-md bg-info-50 text-info-600">
            <DocumentChartBar class="size-4" />
          </div>
          <div>
            <span class="block text-xs font-semibold text-neutral-900">Student Attendance Report</span>
            <span class="block text-2xs text-neutral-500">Daily and monthly attendance statistics</span>
          </div>
        </div>
        <ArrowRight class="size-3.5 text-neutral-400" />
      </a>

      <a
        href="/grades"
        onclick={() => (open = false)}
        class="flex items-center justify-between gap-3 rounded-lg p-2.5 hover:bg-neutral-50 transition-colors cursor-pointer"
      >
        <div class="flex items-center gap-2.5">
          <div class="flex size-7 items-center justify-center rounded-md bg-success-50 text-success-600">
            <ChartBar class="size-4" />
          </div>
          <div>
            <span class="block text-xs font-semibold text-neutral-900">Academic Grade Analytics</span>
            <span class="block text-2xs text-neutral-500">Subject evaluations and ranking reports</span>
          </div>
        </div>
        <ArrowRight class="size-3.5 text-neutral-400" />
      </a>
    </div>

    <!-- Footer -->
    <div class="border-t border-neutral-100 bg-neutral-50/50 p-2 text-center">
      <a
        href="/reports"
        onclick={() => (open = false)}
        class="inline-flex items-center gap-1.5 text-xs font-semibold text-brand-600 hover:text-brand-700 py-1 cursor-pointer"
      >
        <span>Open full analytics center</span>
        <ArrowRight class="size-3" />
      </a>
    </div>
  </div>
</PopoverPanel>
