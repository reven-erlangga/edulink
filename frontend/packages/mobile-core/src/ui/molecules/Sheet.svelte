<!--
  COMPONENT · Sheet (reusable bottom sheet / dialog)
  - Animasi slide up saat dibuka, slide down saat ditutup (Svelte transition).
  - Backdrop fade + klik backdrop menutup (bisa dimatikan via dismissOnBackdrop).
  - Escape menutup, fokus masuk ke panel saat buka dan kembali ke pemicu saat tutup.
  - Scroll body dikunci selama sheet terbuka; menghormati prefers-reduced-motion.
  - Root di-portal ke <body> (use:portalToBody): sheet selalu di DEPAN
    bottom navigation (body-level) — tanpa portal, stacking context halaman
    F7 menelan z-index sheet sehingga tab bar melayang di atas backdrop.
  - Slot: `children` (isi) + `{#snippet footer()}...{/snippet}` (aksi bawah).
-->
<script lang="ts">
  import type { Snippet } from 'svelte';
  import { fade, fly } from 'svelte/transition';
  import { cubicOut } from 'svelte/easing';
  import { portalToBody } from '../../navigation/portal';

  interface Props {
    open: boolean;
    onClose: () => void;
    title?: string;
    subtitle?: string;
    closeLabel?: string;
    /** Label aksesibilitas bila tanpa `title`. */
    ariaLabel?: string;
    showClose?: boolean;
    dismissOnBackdrop?: boolean;
    /** Class tambahan pada root (mis. override z-index). */
    sheetClass?: string;
    children?: Snippet;
    footer?: Snippet;
  }

  let {
    open,
    onClose,
    title = '',
    subtitle = '',
    closeLabel = 'Tutup',
    ariaLabel = undefined,
    showClose = true,
    dismissOnBackdrop = true,
    sheetClass = '',
    children,
    footer,
  }: Props = $props();

  const titleId = `edu-sheet-title-${Math.random().toString(36).slice(2, 10)}`;

  let panelEl = $state<HTMLDivElement | null>(null);

  const reducedMotion = (() => {
    try {
      return typeof window !== 'undefined' && typeof window.matchMedia === 'function'
        ? window.matchMedia('(prefers-reduced-motion: reduce)').matches
        : false;
    } catch {
      return false;
    }
  })();
  const fadeMs = reducedMotion ? 0 : 180;
  const slideMs = reducedMotion ? 0 : 260;

  function handleKeydown(e: KeyboardEvent): void {
    if (!open) return;
    if (e.key === 'Escape') {
      e.preventDefault();
      onClose();
    }
  }

  function handleBackdrop(e: MouseEvent): void {
    if (dismissOnBackdrop && e.target === e.currentTarget) onClose();
  }

  $effect(() => {
    if (!open || typeof document === 'undefined') return;
    const prevFocus = document.activeElement instanceof HTMLElement ? document.activeElement : null;
    const prevOverflow = document.body.style.overflow;
    document.body.style.overflow = 'hidden';
    const focusTimer = setTimeout(() => panelEl?.focus(), 0);
    return () => {
      clearTimeout(focusTimer);
      document.body.style.overflow = prevOverflow;
      prevFocus?.focus?.();
    };
  });
</script>

<svelte:window onkeydown={handleKeydown} />

{#if open}
  <div class={`edu-sheet-root ${sheetClass}`.trim()} use:portalToBody>
    <div
      class="edu-sheet-backdrop"
      role="presentation"
      aria-hidden="true"
      onclick={handleBackdrop}
      transition:fade={{ duration: fadeMs }}
    ></div>
    <div class="edu-sheet-viewport">
      <div
        bind:this={panelEl}
        class="edu-sheet-panel"
        role="dialog"
        aria-modal="true"
        aria-labelledby={title ? titleId : undefined}
        aria-label={!title ? ariaLabel : undefined}
        tabindex="-1"
        transition:fly={{ y: 360, duration: slideMs, opacity: 1, easing: cubicOut }}
      >
        {#if title || subtitle || showClose}
          <div class="edu-sheet-head">
            <div class="edu-sheet-head-text">
              {#if title}<h2 id={titleId} class="edu-sheet-title">{title}</h2>{/if}
              {#if subtitle}<p class="edu-sheet-sub">{subtitle}</p>{/if}
            </div>
            {#if showClose}
              <button type="button" class="edu-sheet-close" aria-label={closeLabel} title={closeLabel} onclick={onClose}>
                <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" aria-hidden="true">
                  <path d="M6 6l12 12M18 6L6 18" />
                </svg>
              </button>
            {/if}
          </div>
        {/if}
        {#if children}
          <div class="edu-sheet-body">{@render children()}</div>
        {/if}
        {#if footer}
          <div class="edu-sheet-actions">{@render footer()}</div>
        {/if}
      </div>
    </div>
  </div>
{/if}
