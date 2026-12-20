<!-- Komponen state error seragam: pesan jelas + tombol coba lagi. -->
<script lang="ts">
  interface Props {
    message?: string;
    onRetry?: () => void;
  }
  let {
    message = 'Data belum bisa dimuat. Periksa koneksi lalu coba lagi.',
    onRetry = undefined,
  }: Props = $props();
</script>

<div class="edu-banner edu-banner-error load-error" role="alert">
  <span class="edu-banner-dot" aria-hidden="true"></span>
  <span class="load-error-text">{message}</span>
  {#if onRetry}
    <button type="button" class="edu-btn-outline" onclick={onRetry}>Coba lagi</button>
  {/if}
</div>
