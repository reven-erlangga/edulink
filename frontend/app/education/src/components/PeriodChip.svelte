<!--
  PeriodChip (wrapper data app) — ambil periode aktif, render atom PeriodChip bersama.
-->
<script lang="ts">
  import { onMount } from 'svelte';
  import PeriodChipAtom from '@edulink/mobile-core/ui/atoms/period-chip/PeriodChip.svelte';
  import { getActivePeriod, periodLabel, type PeriodInfo } from '../lib/data';

  let period = $state<PeriodInfo | null>(null);

  onMount(async () => {
    period = await getActivePeriod().catch(() => null);
  });

  const dates = $derived(
    period?.startDate && period.endDate ? `${period.startDate.slice(0, 10)} – ${period.endDate.slice(0, 10)}` : null,
  );
</script>

{#if period}
  <PeriodChipAtom label={periodLabel(period)} {dates} />
{/if}
