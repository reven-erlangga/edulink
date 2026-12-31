<!-- MOLECULE · AlertBanner — banner alert gaya native iOS/Android.
     Ikon di kiri, judul + subjudul di tengah, aksi ikon bulat di kanan.
     Semua isi sejajar tengah vertikal (tidak ada indikator titik / ikon tumpang di bawah). -->
<script lang="ts">
  interface Props {
    title?: string;
    subtitle?: string;
    tone?: 'error' | 'warn' | 'success' | 'info';
    actionLabel?: string;
    onAction?: () => void;
  }

  let {
    title = 'Terjadi kesalahan.',
    subtitle = '',
    tone = 'error',
    actionLabel = 'Coba lagi',
    onAction = undefined,
  }: Props = $props();
</script>

<div class={`edu-alert edu-alert-${tone}`} role="alert" aria-live="assertive">
  <span class="edu-alert-icon" aria-hidden="true">
    <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round">
      <circle cx="12" cy="12" r="9" />
      <path d="M12 8v5" />
      <path d="M12 16.4v.2" />
    </svg>
  </span>
  <div class="edu-alert-body">
    <p class="edu-alert-title">{title}</p>
    {#if subtitle}
      <p class="edu-alert-subtitle">{subtitle}</p>
    {/if}
  </div>
  {#if onAction}
    <button
      type="button"
      class="edu-alert-action"
      aria-label={actionLabel}
      title={actionLabel}
      onclick={onAction}
    >
      <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
        <path d="M21 12a9 9 0 1 1-2.64-6.36" />
        <path d="M21 3v6h-6" />
      </svg>
    </button>
  {/if}
</div>
