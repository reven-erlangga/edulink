<!-- ORGANISM · MobileToastHost — snackbar native (bawah, di atas tab bar) untuk aksi sukses/error. -->
<script lang="ts">
  import { onMount } from 'svelte';
  import { fly } from 'svelte/transition';
  import { cubicOut } from 'svelte/easing';
  import { toastState, dismissToast, pauseToast, resumeToast, type MobileToastItem } from '../../toast.svelte';

  const ICON_PATHS: Record<string, string> = {
    success: 'M20 6 9 17l-5-5',
    error: 'M12 8v5M12 17h.01M10.3 3.9 1.8 18.4A2 2 0 0 0 3.5 21h17a2 2 0 0 0 1.7-2.6L13.7 3.9a2 2 0 0 0-3.4 0Z',
    warning: 'M12 9v4M12 17h.01M10.3 3.9 1.8 18.4A2 2 0 0 0 3.5 21h17a2 2 0 0 0 1.7-2.6L13.7 3.9a2 2 0 0 0-3.4 0Z',
    info: 'M12 11v5M12 8h.01M21 12a9 9 0 1 1-18 0 9 9 0 0 1 18 0Z',
  };

  let reducedMotion = $state(false);
  onMount(() => {
    reducedMotion = typeof window.matchMedia === 'function' && window.matchMedia('(prefers-reduced-motion: reduce)').matches;
  });

  function runAction(item: MobileToastItem): void {
    try {
      item.onAction?.();
    } finally {
      dismissToast(item.id);
    }
  }

  function onFocusOut(e: FocusEvent, id: string): void {
    const next = e.relatedTarget as Node | null;
    if (!next || !(e.currentTarget as HTMLElement).contains(next)) resumeToast(id);
  }
</script>

<div class="m-toast-host" aria-live="polite" aria-atomic="false">
  {#each toastState.items as item (item.id)}
    <!-- svelte-ignore a11y_no_static_element_interactions -->
    <div
      class="m-toast m-toast-{item.kind}"
      class:m-toast-paused={item.paused}
      role={item.kind === 'error' ? 'alert' : 'status'}
      transition:fly={{ y: reducedMotion ? 0 : 18, duration: reducedMotion ? 0 : 240, easing: cubicOut }}
      onmouseenter={() => pauseToast(item.id)}
      onmouseleave={() => resumeToast(item.id)}
      onfocusin={() => pauseToast(item.id)}
      onfocusout={(e) => onFocusOut(e, item.id)}
    >
      <span class="m-toast-icon" aria-hidden="true">
        <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
          <path d={ICON_PATHS[item.kind] ?? ICON_PATHS.info} />
        </svg>
      </span>
      <span class="m-toast-copy">
        <span class="m-toast-title">{item.title}</span>
        {#if item.message}<span class="m-toast-msg">{item.message}</span>{/if}
      </span>
      {#if item.actionLabel}
        <button type="button" class="m-toast-action" onclick={() => runAction(item)}>{item.actionLabel}</button>
      {/if}
      <button type="button" class="m-toast-close" aria-label="Tutup notifikasi" onclick={() => dismissToast(item.id)}>
        <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" aria-hidden="true"><path d="M18 6 6 18M6 6l12 12" /></svg>
      </button>
      {#if item.duration > 0}
        <span class="m-toast-progress-track" aria-hidden="true">
          <span
            class="m-toast-progress"
            class:m-toast-progress-paused={item.paused}
            style="animation-duration:{item.duration}ms"
          ></span>
        </span>
      {/if}
    </div>
  {/each}
</div>
