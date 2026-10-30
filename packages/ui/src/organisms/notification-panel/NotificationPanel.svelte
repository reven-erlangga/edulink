<!--
  ORGANISM · NotificationPanel
  Pusat notifikasi interaktif dalam floating popover dengan unread counter nyata,
  filter all/unread, mark as read, dan navigasi ke halaman notifikasi penuh.
-->
<script lang="ts">
  import PopoverPanel from '../../atoms/popover-panel/PopoverPanel.svelte';
  import Bell from 'svelte-heros-v2/Bell.svelte';
  import Check from 'svelte-heros-v2/Check.svelte';
  import AcademicCap from 'svelte-heros-v2/AcademicCap.svelte';
  import Banknotes from 'svelte-heros-v2/Banknotes.svelte';
  import Clock from 'svelte-heros-v2/Clock.svelte';
  import ShieldCheck from 'svelte-heros-v2/ShieldCheck.svelte';
  import ArrowRight from 'svelte-heros-v2/ArrowRight.svelte';
  import EnvelopeOpen from 'svelte-heros-v2/EnvelopeOpen.svelte';
  import type { NotificationPanelProps, NotificationItem } from './notification-panel.types';

  let {
    open = $bindable(false),
    placement = 'bottom-right',
    notifications = $bindable([]),
    onread,
    onmarkallread,
    onclose,
    class: className = '',
  }: NotificationPanelProps = $props();

  let filterTab = $state<'all' | 'unread'>('all');

  const unreadCount = $derived(notifications.filter((n) => !n.read).length);
  const displayedList = $derived(
    filterTab === 'unread' ? notifications.filter((n) => !n.read) : notifications,
  );

  function markRead(item: NotificationItem) {
    if (!item.read) {
      item.read = true;
      onread?.(item.id);
    }
  }

  function markAllRead() {
    notifications.forEach((n) => (n.read = true));
    onmarkallread?.();
  }
</script>

<PopoverPanel bind:open {placement} minWidth="w-80 sm:w-96" class={className} {onclose}>
  <div class="flex flex-col">
    <!-- Header -->
    <div class="flex items-center justify-between border-b border-neutral-100 p-3.5 pb-3">
      <div class="flex items-center gap-2">
        <h3 class="text-sm font-bold text-neutral-900 tracking-tight">Notifications</h3>
        {#if unreadCount > 0}
          <span class="rounded-full bg-brand-50 px-2 py-0.5 text-3xs font-bold text-brand-700">
            {unreadCount} unread
          </span>
        {/if}
      </div>

      {#if unreadCount > 0}
        <button
          type="button"
          onclick={markAllRead}
          class="inline-flex items-center gap-1 text-xs font-semibold text-brand-600 hover:text-brand-700 cursor-pointer"
        >
          <Check class="size-3" />
          Mark all as read
        </button>
      {/if}
    </div>

    <!-- Filter Tabs (All / Unread) -->
    <div class="flex border-b border-neutral-100 bg-neutral-50/50 px-3 py-1.5 gap-2">
      <button
        type="button"
        onclick={() => (filterTab = 'all')}
        class={[
          'rounded-md px-2.5 py-1 text-2xs font-semibold transition-colors cursor-pointer',
          filterTab === 'all'
            ? 'bg-neutral-0 text-neutral-900 shadow-2xs border border-neutral-200'
            : 'text-neutral-500 hover:text-neutral-800',
        ]}
      >
        All ({notifications.length})
      </button>
      <button
        type="button"
        onclick={() => (filterTab = 'unread')}
        class={[
          'rounded-md px-2.5 py-1 text-2xs font-semibold transition-colors cursor-pointer',
          filterTab === 'unread'
            ? 'bg-neutral-0 text-neutral-900 shadow-2xs border border-neutral-200'
            : 'text-neutral-500 hover:text-neutral-800',
        ]}
      >
        Unread ({unreadCount})
      </button>
    </div>

    <!-- Notification List -->
    <div class="max-h-80 overflow-y-auto divide-y divide-neutral-100">
      {#if displayedList.length === 0}
        <div class="flex flex-col items-center justify-center p-8 text-center">
          <div class="flex size-10 items-center justify-center rounded-full bg-neutral-100 text-neutral-400">
            <EnvelopeOpen class="size-5" />
          </div>
          <p class="mt-2 text-xs font-medium text-neutral-600">No notifications found</p>
          <p class="text-2xs text-neutral-400">You're all caught up!</p>
        </div>
      {:else}
        {#each displayedList as notif (notif.id)}
          <!-- svelte-ignore a11y_click_events_have_key_events -->
          <!-- svelte-ignore a11y_no_static_element_interactions -->
          <div
            onclick={() => markRead(notif)}
            class={[
              'flex items-start gap-3 p-3 transition-colors cursor-pointer',
              notif.read ? 'bg-neutral-0 hover:bg-neutral-50' : 'bg-brand-50/30 hover:bg-brand-50/50',
            ]}
          >
            <!-- Type Icon -->
            <div
              class={[
                'mt-0.5 flex size-8 shrink-0 items-center justify-center rounded-lg',
                notif.type === 'academic' && 'bg-info-50 text-info-600',
                notif.type === 'finance' && 'bg-success-50 text-success-600',
                notif.type === 'attendance' && 'bg-warning-50 text-warning-600',
                notif.type === 'security' && 'bg-danger-50 text-danger-600',
                (!notif.type || notif.type === 'system') && 'bg-neutral-100 text-neutral-600',
              ]}
            >
              {#if notif.type === 'academic'}
                <AcademicCap class="size-4" />
              {:else if notif.type === 'finance'}
                <Banknotes class="size-4" />
              {:else if notif.type === 'attendance'}
                <Clock class="size-4" />
              {:else if notif.type === 'security'}
                <ShieldCheck class="size-4" />
              {:else}
                <Bell class="size-4" />
              {/if}
            </div>

            <!-- Content -->
            <div class="min-w-0 flex-1">
              <div class="flex items-center justify-between gap-2">
                <span class={[
                  'text-xs truncate font-medium',
                  notif.read ? 'text-neutral-800' : 'text-neutral-900 font-bold',
                ]}>
                  {notif.title}
                </span>
                <span class="text-3xs text-neutral-400 shrink-0 tabular">{notif.time}</span>
              </div>
              <p class="mt-0.5 line-clamp-2 text-2xs text-neutral-500 leading-snug">
                {notif.message}
              </p>
            </div>

            <!-- Unread Dot Indicator -->
            {#if !notif.read}
              <span class="mt-1.5 size-2 shrink-0 rounded-full bg-brand-600" aria-label="Unread"></span>
            {/if}
          </div>
        {/each}
      {/if}
    </div>

    <!-- Footer -->
    <div class="border-t border-neutral-100 bg-neutral-50/50 p-2 text-center">
      <a
        href="/notifications"
        onclick={() => (open = false)}
        class="inline-flex items-center gap-1.5 text-xs font-semibold text-brand-600 hover:text-brand-700 py-1 cursor-pointer"
      >
        <span>View all notifications</span>
        <ArrowRight class="size-3" />
      </a>
    </div>
  </div>
</PopoverPanel>
