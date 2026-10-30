<!--
  ATOM · Spinner
  Indikator loading. Untuk aksi >300ms. Jangan dipakai sebagai pengganti
  skeleton saat memuat daftar (plans/18 §18.8).
-->
<script lang="ts">
  import type { ClassValue } from 'svelte/elements';
  interface Props {
    size?: 'xs' | 'sm' | 'md' | 'lg';
    /** Label untuk screen reader. Wajib ada teks tak terlihat. */
    label?: string;
    class?: ClassValue;
  }

  let { size = 'sm', label = 'Memuat', class: className = '' }: Props = $props();

  const SIZES = { xs: 'size-3', sm: 'size-4', md: 'size-6', lg: 'size-8' } as const;
</script>

<span class={['inline-flex items-center gap-2', className]} role="status">
  <span
    class={[
      'border-current animate-spin rounded-full border-2 border-t-transparent',
      SIZES[size],
    ]}
    aria-hidden="true"
  ></span>
  <span class="sr-only">{label}</span>
</span>