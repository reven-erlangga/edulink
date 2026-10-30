<!--
  ORGANISM · MessagePanel
  Panel dropdown pesan masuk dan percakapan terbaru dengan unread badge dinamis,
  preview teks, dan aksi cepat tulis pesan baru.
-->
<script lang="ts">
  import PopoverPanel from '../../atoms/popover-panel/PopoverPanel.svelte';
  import ChatBubbleLeftRight from 'svelte-heros-v2/ChatBubbleLeftRight.svelte';
  import PencilSquare from 'svelte-heros-v2/PencilSquare.svelte';
  import ArrowRight from 'svelte-heros-v2/ArrowRight.svelte';
  import type { MessagePanelProps, MessageThread } from './message-panel.types';

  let {
    open = $bindable(false),
    placement = 'bottom-right',
    threads = $bindable([]),
    onread,
    onclose,
    class: className = '',
  }: MessagePanelProps = $props();

  const unreadCount = $derived(threads.filter((t) => t.unread).length);

  function markRead(thread: MessageThread) {
    if (thread.unread) {
      thread.unread = false;
      onread?.(thread.id);
    }
  }
</script>

<PopoverPanel bind:open {placement} minWidth="w-80 sm:w-96" class={className} {onclose}>
  <div class="flex flex-col">
    <!-- Header -->
    <div class="flex items-center justify-between border-b border-neutral-100 p-3.5 pb-3">
      <div class="flex items-center gap-2">
        <h3 class="text-sm font-bold text-neutral-900 tracking-tight">Messages</h3>
        {#if unreadCount > 0}
          <span class="rounded-full bg-info-50 px-2 py-0.5 text-3xs font-bold text-info-700">
            {unreadCount} unread
          </span>
        {/if}
      </div>

      <a
        href="/messages"
        title="Compose new message"
        class="inline-flex size-7 items-center justify-center rounded-md border border-neutral-200 text-neutral-600 hover:bg-neutral-100 hover:text-neutral-900 transition-colors cursor-pointer"
      >
        <PencilSquare class="size-3.5" />
      </a>
    </div>

    <!-- Threads List -->
    <div class="max-h-80 overflow-y-auto divide-y divide-neutral-100">
      {#if threads.length === 0}
        <div class="flex flex-col items-center justify-center p-8 text-center">
          <div class="flex size-10 items-center justify-center rounded-full bg-neutral-100 text-neutral-400">
            <ChatBubbleLeftRight class="size-5" />
          </div>
          <p class="mt-2 text-xs font-medium text-neutral-600">No messages yet</p>
          <p class="text-2xs text-neutral-400">Start a new conversation</p>
        </div>
      {:else}
        {#each threads as thread (thread.id)}
          <!-- svelte-ignore a11y_click_events_have_key_events -->
          <!-- svelte-ignore a11y_no_static_element_interactions -->
          <div
            onclick={() => markRead(thread)}
            class={[
              'flex items-start gap-3 p-3 transition-colors cursor-pointer',
              thread.unread ? 'bg-info-50/25 hover:bg-info-50/40' : 'bg-neutral-0 hover:bg-neutral-50',
            ]}
          >
            <!-- Avatar / Initial -->
            <div class="flex size-8 shrink-0 items-center justify-center rounded-full bg-brand-100 text-xs font-bold text-brand-700">
              {thread.sender.charAt(0)}
            </div>

            <!-- Content -->
            <div class="min-w-0 flex-1">
              <div class="flex items-center justify-between gap-2">
                <div class="flex items-center gap-1.5 min-w-0">
                  <span class={[
                    'text-xs truncate font-medium',
                    thread.unread ? 'text-neutral-900 font-bold' : 'text-neutral-800',
                  ]}>
                    {thread.sender}
                  </span>
                  {#if thread.role}
                    <span class="text-2xs text-neutral-400 truncate">· {thread.role}</span>
                  {/if}
                </div>
                <span class="text-3xs text-neutral-400 shrink-0 tabular">{thread.time}</span>
              </div>
              <p class="mt-0.5 line-clamp-1 text-2xs text-neutral-500 leading-snug">
                {thread.snippet}
              </p>
            </div>

            <!-- Unread Dot Indicator -->
            {#if thread.unread}
              <span class="mt-2 size-2 shrink-0 rounded-full bg-info-500" aria-label="Unread message"></span>
            {/if}
          </div>
        {/each}
      {/if}
    </div>

    <!-- Footer -->
    <div class="border-t border-neutral-100 bg-neutral-50/50 p-2 text-center">
      <a
        href="/messages"
        onclick={() => (open = false)}
        class="inline-flex items-center gap-1.5 text-xs font-semibold text-brand-600 hover:text-brand-700 py-1 cursor-pointer"
      >
        <span>View all messages</span>
        <ArrowRight class="size-3" />
      </a>
    </div>
  </div>
</PopoverPanel>
