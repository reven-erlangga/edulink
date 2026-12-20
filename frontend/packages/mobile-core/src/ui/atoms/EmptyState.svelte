<!-- Komponen state kosong seragam: ikon + judul + keterangan. -->
<script lang="ts">
  interface Props {
    title: string;
    body?: string;
    icon?: string;
    compact?: boolean;
  }
  let {
    title,
    body = undefined,
    icon = 'M4 6h16M4 12h16M4 18h10',
    compact = false,
  }: Props = $props();
</script>

<div class="dash-empty empty-state" class:empty-state-compact={compact} role="status">
  <span class="empty-state-icon" aria-hidden="true">
    <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d={icon} /></svg>
  </span>
  <span class="empty-state-text">
    <strong>{title}</strong>
    {#if body}<span>{body}</span>{/if}
  </span>
</div>
