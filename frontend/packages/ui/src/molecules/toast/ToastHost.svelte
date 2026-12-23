<!--
  MOLECULE · ToastHost
  Penampung tumpukan Toast pada satu posisi layar. Pemanggil mengelola
  array `toasts` (bindable) — tambah item untuk menampilkan, hapus untuk
  menutup. Timer & progress per-toast diatur komponen Toast.
-->
<script lang="ts">
  import Toast from './Toast.svelte';
  import type { ToastItem, ToastPosition } from './toast.types';

  interface Props {
    toasts?: ToastItem[];
    position?: ToastPosition;
  }

  let { toasts = $bindable([]), position = 'bottom-right' }: Props = $props();

  const POSITION: Record<ToastPosition, string> = {
    'top-right': 'top-4 right-4 items-end',
    'top-left': 'top-4 left-4 items-start',
    'top-center': 'top-4 left-1/2 -translate-x-1/2 items-center',
    'bottom-right': 'right-4 bottom-4 items-end',
    'bottom-left': 'bottom-4 left-4 items-start',
    'bottom-center': 'bottom-4 left-1/2 -translate-x-1/2 items-center',
  };

  function dismiss(id: string) {
    toasts = toasts.filter((t) => t.id !== id);
  }
</script>

{#if toasts.length > 0}
  <div class={['pointer-events-none fixed z-50 flex flex-col gap-2', POSITION[position]]} aria-live="polite">
    {#each toasts as toast (toast.id)}
      <div class="pointer-events-auto">
        <Toast
          embedded
          type={toast.type ?? 'info'}
          title={toast.title}
          message={toast.message}
          duration={toast.duration ?? 5000}
          actions={toast.actions ?? []}
          onClose={() => dismiss(toast.id)}
        />
      </div>
    {/each}
  </div>
{/if}
