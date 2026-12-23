<!--
  MOLECULE · Toast
  Satu toast notifikasi: posisi layar, tipe warna, timer otomatis dengan
  indikator progress di tepi bawah (hover/fokus menjeda timer), serta aksi
  di kanan (tombol aksi + close). Untuk banyak toast sekaligus pakai ToastHost.
-->
<script lang="ts">
  import { fly } from 'svelte/transition';
  import type { ClassValue } from 'svelte/elements';
  import Icon from '../../icons/Icon.svelte';
  import type { ToastAction, ToastPosition, ToastType } from './toast.types';

  interface Props {
    type?: ToastType;
    title: string;
    message?: string;
    position?: ToastPosition;
    /** ms sebelum tertutup otomatis; 0 = tetap tampil. Default 5000. */
    duration?: number;
    actions?: ToastAction[];
    open?: boolean | undefined;
    /** Di dalam ToastHost: jangan position fixed sendiri. */
    embedded?: boolean;
    closeLabel?: string;
    onClose?: () => void;
    class?: ClassValue;
  }

  let {
    type = 'info',
    title,
    message = undefined,
    position = 'bottom-right',
    duration = 5000,
    actions = [],
    open = $bindable(true),
    embedded = false,
    closeLabel = 'Tutup',
    onClose = undefined,
    class: className = '',
  }: Props = $props();

  const POSITION: Record<ToastPosition, string> = {
    'top-right': 'top-4 right-4',
    'top-left': 'top-4 left-4',
    'top-center': 'top-4 left-1/2 -translate-x-1/2',
    'bottom-right': 'bottom-4 right-4',
    'bottom-left': 'bottom-4 left-4',
    'bottom-center': 'bottom-4 left-1/2 -translate-x-1/2',
  };

  const ICON_BG: Record<ToastType, string> = {
    success: 'bg-emerald-50 text-emerald-600 dark:bg-emerald-500/15 dark:text-emerald-400',
    danger: 'bg-rose-50 text-rose-600 dark:bg-rose-500/15 dark:text-rose-400',
    warning: 'bg-amber-50 text-amber-600 dark:bg-amber-500/15 dark:text-amber-400',
    info: 'bg-brand-50 text-brand-600 dark:bg-brand-500/15 dark:text-brand-400',
  };
  const ICON_NAME: Record<ToastType, string> = {
    success: 'check',
    danger: 'warning',
    warning: 'warning',
    info: 'info',
  };
  const BAR: Record<ToastType, string> = {
    success: 'bg-emerald-500',
    danger: 'bg-rose-500',
    warning: 'bg-amber-500',
    info: 'bg-brand-500',
  };

  let remaining = $state(duration);
  let hovered = $state(false);

  $effect(() => {
    if (!open || duration <= 0) return;
    remaining = duration;
    const started = Date.now();
    let last = started;
    const iv = setInterval(() => {
      if (hovered) { last = Date.now(); return; }
      const now = Date.now();
      remaining -= now - last;
      last = now;
      if (remaining <= 0) close();
    }, 50);
    return () => clearInterval(iv);
  });

  function close() {
    open = false;
    onClose?.();
  }

  const progress = $derived(duration > 0 ? Math.max(0, Math.min(100, (remaining / duration) * 100)) : 0);
</script>

{#if open}
  <div
    role={type === 'danger' || type === 'warning' ? 'alert' : 'status'}
    transition:fly={{ y: position.startsWith('top') ? -8 : 8, duration: 220 }}
    onmouseenter={() => (hovered = true)}
    onmouseleave={() => (hovered = false)}
    onfocusin={() => (hovered = true)}
    onfocusout={() => (hovered = false)}
    class={[
      'border-neutral-200 bg-neutral-0 text-neutral-900 relative w-80 max-w-[calc(100vw-2rem)] overflow-hidden rounded-xl border shadow-lg',
      !embedded && `fixed z-50 ${POSITION[position]}`,
      className,
    ]}
  >
    <div class="flex items-start gap-3 p-4 pr-3">
      <span class={['flex size-8 shrink-0 items-center justify-center rounded-full', ICON_BG[type]]} aria-hidden="true">
        <Icon name={ICON_NAME[type] as never} class="size-4" />
      </span>
      <div class="min-w-0 flex-1">
        <p class="text-sm font-semibold break-words">{title}</p>
        {#if message}
          <p class="text-neutral-500 mt-0.5 text-xs leading-relaxed break-words">{message}</p>
        {/if}
      </div>
      <div class="flex shrink-0 items-center gap-1">
        {#each actions as act (act.label)}
          <button
            type="button"
            onclick={() => act.onClick?.()}
            class={act.primary
              ? 'bg-brand-600 hover:bg-brand-700 rounded-md px-2.5 py-1 text-xs font-semibold text-white transition-colors'
              : 'text-neutral-600 hover:bg-neutral-100 rounded-md px-2.5 py-1 text-xs font-medium transition-colors'}
          >{act.label}</button>
        {/each}
        <button
          type="button"
          aria-label={closeLabel}
          onclick={close}
          class="text-neutral-400 hover:text-neutral-700 hover:bg-neutral-100 inline-flex size-7 items-center justify-center rounded-md transition-colors"
        >
          <Icon name="close" class="size-4" />
        </button>
      </div>
    </div>
    {#if duration > 0}
      <div class="bg-neutral-100 absolute right-0 bottom-0 left-0 h-0.5" aria-hidden="true">
        <div class={['h-full transition-[width] duration-100 ease-linear', BAR[type]]} style="width: {progress}%"></div>
      </div>
    {/if}
  </div>
{/if}
