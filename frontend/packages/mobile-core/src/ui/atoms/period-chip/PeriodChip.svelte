<!--
  ATOM · PeriodChip — chip status periode (presentasional; data dari pemanggil).
-->
<script lang="ts">
  import type { PeriodChipProps } from './period-chip.types';

  let { label, dates = null }: PeriodChipProps = $props();
</script>

<div class="period-chip" role="status" aria-label={label}>
  <span class="period-chip-dot" aria-hidden="true"></span>
  <span>{label}</span>
  {#if dates}<span class="period-chip-dates">{dates}</span>{/if}
</div>

<style>
  .period-chip {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 0.375rem;
    margin: 0.5rem 1rem 0;
    padding: 0.4375rem 0.75rem;
    border-radius: 999px;
    background: var(--f7-theme-color, #2563eb);
    color: #fff;
    font-size: 0.8125rem;
    font-weight: 600;
    line-height: 1.3;
  }
  .period-chip-dot {
    width: 0.5rem;
    height: 0.5rem;
    border-radius: 50%;
    background: #fff;
    flex: none;
  }
  .period-chip-dates {
    font-weight: 400;
    opacity: 0.85;
  }
</style>
