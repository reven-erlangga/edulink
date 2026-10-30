<!--
  ATOM · PopoverPanel
  Floating container surface untuk menu dropdown kustom, filter popup,
  dan contextual actions.
-->
<script lang="ts">
  import type { PopoverPanelProps } from './popover-panel.types';

  let {
    open = $bindable(false),
    placement = 'bottom-left',
    minWidth = 'min-w-48',
    children,
    onclose,
    class: className = '',
  }: PopoverPanelProps = $props();

  const PLACEMENTS = {
    'bottom-left': 'top-full left-0 mt-1.5 origin-top-left',
    'bottom-right': 'top-full right-0 mt-1.5 origin-top-right',
    'top-left': 'bottom-full left-0 mb-1.5 origin-bottom-left',
    'top-right': 'bottom-full right-0 mb-1.5 origin-bottom-right',
  } as const;

  function close() {
    open = false;
    onclose?.();
  }

  function handleKeydown(e: KeyboardEvent) {
    if (e.key === 'Escape' && open) {
      e.stopPropagation();
      close();
    }
  }
</script>

<svelte:window onkeydown={handleKeydown} />

{#if open}
  <!-- Click-away overlay -->
  <!-- svelte-ignore a11y_click_events_have_key_events -->
  <!-- svelte-ignore a11y_no_static_element_interactions -->
  <div class="fixed inset-0 z-30 bg-transparent" onclick={close}></div>

  <!-- Panel Surface: bg-neutral-0 dan border-neutral-200 adaptif ke dark mode -->
  <div
    role="region"
    aria-label="Popup Panel"
    class={[
      'absolute z-40 rounded-xl border border-neutral-200 bg-neutral-0 p-1.5 shadow-xl transition-all outline-hidden animate-popover',
      PLACEMENTS[placement],
      minWidth,
      className,
    ]}
  >
    {#if children}
      {@render children()}
    {/if}
  </div>
{/if}

<style>
  @keyframes popover-enter {
    from {
      opacity: 0;
      transform: scale(0.96) translateY(-4px);
    }
    to {
      opacity: 1;
      transform: scale(1) translateY(0);
    }
  }

  .animate-popover {
    animation: popover-enter 0.14s cubic-bezier(0.16, 1, 0.3, 1);
  }
</style>
