<!--
  ATOM · Modal
  Dialog modal modern berbasis elemen <dialog> HTML5.
-->
<script lang="ts">
  import XMark from 'svelte-heros-v2/XMark.svelte';
  import type { ModalProps } from './modal.types';

  let {
    open = $bindable(false),
    title,
    description,
    size = 'md',
    children,
    footer,
    onclose,
    class: className = '',
  }: ModalProps = $props();

  let dialogEl = $state<HTMLDialogElement | null>(null);
  let isClosing = $state(false);

  // Sinkronisasi status open dengan showModal() dan animasi keluar
  $effect(() => {
    if (!dialogEl) return;
    if (open && !dialogEl.open) {
      dialogEl.showModal();
      dialogEl.classList.remove('modal-animating-out');
      dialogEl.classList.add('modal-animating-in');
      const timer = setTimeout(() => {
        dialogEl?.classList.remove('modal-animating-in');
      }, 210);
      return () => clearTimeout(timer);
    } else if (!open && dialogEl.open && !isClosing) {
      closeWithAnimation();
    }
  });

  function closeWithAnimation() {
    if (!dialogEl || isClosing) return;
    isClosing = true;
    dialogEl.classList.remove('modal-animating-in');
    dialogEl.classList.add('modal-animating-out');

    setTimeout(() => {
      dialogEl?.classList.remove('modal-animating-out');
      if (dialogEl?.open) {
        dialogEl.close();
      }
      open = false;
      isClosing = false;
      onclose?.();
    }, 170);
  }

  function handleCancel(e: Event) {
    e.preventDefault();
    closeWithAnimation();
  }

  function handleBackdropClick(e: MouseEvent) {
    if (!dialogEl || isClosing) return;
    if (e.target === dialogEl) {
      const rect = dialogEl.getBoundingClientRect();
      const isInside =
        rect.top <= e.clientY &&
        e.clientY <= rect.top + rect.height &&
        rect.left <= e.clientX &&
        e.clientX <= rect.left + rect.width;
      if (!isInside) {
        closeWithAnimation();
      }
    }
  }

  const SIZES = {
    sm: 'max-w-sm',
    md: 'max-w-md',
    lg: 'max-w-lg',
    xl: 'max-w-2xl',
  } as const;
</script>

<!-- svelte-ignore a11y_click_events_have_key_events -->
<!-- svelte-ignore a11y_no_noninteractive_element_interactions -->
<dialog
  bind:this={dialogEl}
  oncancel={handleCancel}
  onclick={handleBackdropClick}
  aria-labelledby={title ? 'modal-title' : undefined}
  class={[
    'fixed inset-0 m-auto w-[calc(100%-2rem)] rounded-2xl border border-neutral-200 bg-neutral-0 p-0 shadow-2xl outline-hidden overflow-hidden',
    'backdrop:bg-black/45 dark:backdrop:bg-black/75 backdrop:backdrop-blur-xs dark:backdrop:backdrop-blur-sm',
    SIZES[size],
    className,
  ]}
>
  <div class="flex flex-col">
    <!-- Header -->
    <div class="flex items-start justify-between border-b border-neutral-100 p-5 pb-4">
      <div class="min-w-0 pr-4">
        {#if title}
          <h2 id="modal-title" class="text-base font-bold text-neutral-900">
            {title}
          </h2>
        {/if}
        {#if description}
          <p class="mt-1 text-xs text-neutral-500">
            {description}
          </p>
        {/if}
      </div>

      <button
        type="button"
        onclick={closeWithAnimation}
        aria-label="Close modal"
        class="text-neutral-400 hover:bg-neutral-100 hover:text-neutral-600 -mr-1.5 -mt-1.5 flex size-8 items-center justify-center rounded-lg transition-colors cursor-pointer"
      >
        <XMark class="size-5" />
      </button>
    </div>

    <!-- Body -->
    {#if children}
      <div class="p-5 text-neutral-800 text-sm">
        {@render children()}
      </div>
    {/if}

    <!-- Footer -->
    {#if footer}
      <div class="flex items-center justify-end gap-2.5 border-t border-neutral-100 bg-neutral-50 px-5 py-3.5 rounded-b-2xl">
        {@render footer()}
      </div>
    {/if}
  </div>
</dialog>
