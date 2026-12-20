<!-- MOLECULE · RetryState — state gagal dengan avatar + pesan; ketuk seluruh area untuk coba lagi. -->
<script lang="ts">
  interface Props {
    title?: string;
    message?: string;
    actionLabel?: string;
    avatarUrl?: string;
    onRetry?: () => void;
  }

  let {
    title = 'Gagal memuat pesan',
    message = 'Periksa koneksi internetmu, lalu ketuk halaman ini untuk mencoba lagi.',
    actionLabel = 'Ketuk untuk mencoba lagi',
    avatarUrl = '',
    onRetry = undefined,
  }: Props = $props();

  function retry(): void {
    onRetry?.();
  }
</script>

<button
  type="button"
  class="retry-state"
  onclick={retry}
  aria-label={`${title}. ${message} ${actionLabel}`}
>
  <span class="retry-avatar-wrap" aria-hidden="true">
    <span class="retry-avatar">
      {#if avatarUrl}
        <img src={avatarUrl} alt="" />
      {:else}
        <svg viewBox="0 0 64 64" fill="none" stroke="currentColor" stroke-width="2.4" stroke-linecap="round" stroke-linejoin="round">
          <circle cx="32" cy="25" r="11" />
          <circle cx="27.5" cy="23.5" r="1.4" fill="currentColor" stroke="none" />
          <circle cx="36.5" cy="23.5" r="1.4" fill="currentColor" stroke="none" />
          <path d="M27.5 31c2.8-3.2 6.2-3.2 9 0" />
          <path d="M14 54c1.5-9.5 8.5-14 18-14s16.5 4.5 18 14" />
        </svg>
      {/if}
    </span>
    <span class="retry-badge">
      <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.4" stroke-linecap="round" stroke-linejoin="round">
        <path d="M21 12a9 9 0 1 1-2.64-6.36" />
        <path d="M21 3v6h-6" />
      </svg>
    </span>
  </span>
  <span class="retry-title">{title}</span>
  <span class="retry-message">{message}</span>
  <span class="retry-action">{actionLabel}</span>
</button>
