<!--
  ORGANISM · Topbar
  Bar navigasi atas terpadu dengan pencarian global, dropdown tahun akademik,
  panel notifikasi, panel pesan, panel laporan analitik, toggle mode terang/gelap
  beranimasi circular reveal, dan pemilih bahasa.
  Catatan: Widget profil user di navbar ditiadakan karena sudah permanen di footer Sidebar.
-->
<script lang="ts">
  import Bars3 from 'svelte-heros-v2/Bars3.svelte';
  import MagnifyingGlass from 'svelte-heros-v2/MagnifyingGlass.svelte';
  import Sun from 'svelte-heros-v2/Sun.svelte';
  import Moon from 'svelte-heros-v2/Moon.svelte';
  import Bell from 'svelte-heros-v2/Bell.svelte';
  import ChatBubbleLeftRight from 'svelte-heros-v2/ChatBubbleLeftRight.svelte';
  import ChartBar from 'svelte-heros-v2/ChartBar.svelte';
  import ArrowsPointingOut from 'svelte-heros-v2/ArrowsPointingOut.svelte';
  import CalendarDays from 'svelte-heros-v2/CalendarDays.svelte';

  import DropdownPanel from '../../molecules/dropdown-panel/DropdownPanel.svelte';
  import NotificationPanel from '../notification-panel/NotificationPanel.svelte';
  import MessagePanel from '../message-panel/MessagePanel.svelte';
  import ReportsPanel from '../reports-panel/ReportsPanel.svelte';
  import CommandPalette from '../command-palette/CommandPalette.svelte';

  import type { TopbarProps } from './topbar.types';
  import type { NotificationItem } from '../notification-panel/notification-panel.types';
  import type { MessageThread } from '../message-panel/message-panel.types';

  let {
    activePath = '/',
    search,
    periodPicker,
    academicYear = '2024 / 2025',
    showMenuButton = false,
    onMenuClick,
    showThemeToggle = true,
    showFullscreen = true,
    showLocale = true,
    locale = 'en',
    onLocaleChange,
    sticky = true,
    class: className = '',
  }: TopbarProps = $props();

  let dark = $state(false);
  let currentYear = $state(academicYear);
  let currentLocale = $state<'id' | 'en'>(locale);

  // Panel Popover States
  let notifOpen = $state(false);
  let msgOpen = $state(false);
  let reportsOpen = $state(false);
  let searchModalOpen = $state(false);
  let toggleButtonEl = $state<HTMLButtonElement | null>(null);

  // Live Notifications State
  let notifications = $state<NotificationItem[]>([
    {
      id: '1',
      title: 'New Student Enrolled',
      message: 'Sarah Jenkins has been registered into Grade 7-A roster.',
      time: '5m ago',
      type: 'academic',
      read: false,
    },
    {
      id: '2',
      title: 'Daily Attendance Alert',
      message: 'Attendance verification pending for Grade 8-B morning session.',
      time: '45m ago',
      type: 'attendance',
      read: false,
    },
    {
      id: '3',
      title: 'Tuition Payment Received',
      message: 'Receipt #INV-2024-884 for Rp 750.000 has been verified.',
      time: '2h ago',
      type: 'finance',
      read: false,
    },
    {
      id: '4',
      title: 'System Security Notice',
      message: 'Platform database backup completed successfully.',
      time: '1d ago',
      type: 'security',
      read: true,
    },
  ]);

  // Live Messages State
  let messages = $state<MessageThread[]>([
    {
      id: '1',
      sender: 'Ratna Sari',
      role: 'Homeroom 7-A',
      snippet: 'Please verify the final semester grading sheet before 3 PM.',
      time: '10m ago',
      unread: true,
    },
    {
      id: '2',
      sender: 'Ahmad Fauzi',
      role: 'Math Teacher',
      snippet: 'Submitted curriculum adaptation request for Grade 9 algebra.',
      time: '1h ago',
      unread: true,
    },
    {
      id: '3',
      sender: 'Principal Office',
      role: 'Administration',
      snippet: 'Teachers coordination briefing scheduled for Friday 08:30 AM.',
      time: '1d ago',
      unread: false,
    },
  ]);

  const unreadNotifsCount = $derived(notifications.filter((n) => !n.read).length);
  const unreadMessagesCount = $derived(messages.filter((m) => m.unread).length);

  $effect(() => {
    try {
      const storedTheme = localStorage.getItem('edulink-theme');
      const isSystemDark = window.matchMedia('(prefers-color-scheme: dark)').matches;
      const isDark = storedTheme ? storedTheme === 'dark' : isSystemDark;
      dark = isDark;
      document.documentElement.dataset.theme = isDark ? 'dark' : 'light';
      document.documentElement.classList.toggle('dark', isDark);
    } catch {
      dark = document.documentElement.dataset.theme === 'dark';
    }

    try {
      const savedLocale = localStorage.getItem('edulink-locale');
      if (savedLocale === 'id' || savedLocale === 'en') {
        currentLocale = savedLocale;
      }
    } catch {}
  });

  // Transisi tema: ripple lingkaran dari titik tombol (View Transition).
  // Satu momen animasi saja; tanpa View Transition/reduced-motion → instan.
  let themeTransition: ViewTransition | null = null;

  function toggleTheme() {
    const nextDark = !dark;
    const applyTheme = () => {
      dark = nextDark;
      document.documentElement.dataset.theme = dark ? 'dark' : 'light';
      document.documentElement.classList.toggle('dark', dark);
      try {
        localStorage.setItem('edulink-theme', dark ? 'dark' : 'light');
      } catch {}
      window.dispatchEvent(new CustomEvent('edulink:theme-changed', { detail: { dark } }));
    };

    const reducedMotion = window.matchMedia('(prefers-reduced-motion: reduce)').matches;
    if (reducedMotion || !document.startViewTransition || themeTransition) {
      applyTheme();
      return;
    }

    const rect = toggleButtonEl?.getBoundingClientRect();
    const x = rect ? rect.left + rect.width / 2 : window.innerWidth / 2;
    const y = rect ? rect.top + rect.height / 2 : 0;
    const startRadius = rect ? Math.max(rect.width, rect.height) / 2 : 24;
    const endRadius =
      Math.hypot(Math.max(x, window.innerWidth - x), Math.max(y, window.innerHeight - y)) + 40;

    document.documentElement.classList.add('theme-transitioning');
    themeTransition = document.startViewTransition(applyTheme);
    themeTransition.ready
      .then(() => {
        document.documentElement.animate(
          {
            clipPath: [
              `circle(${startRadius}px at ${x}px ${y}px)`,
              `circle(${endRadius}px at ${x}px ${y}px)`,
            ],
          },
          {
            duration: 650,
            easing: 'cubic-bezier(0.35, 0, 0.15, 1)',
            pseudoElement: '::view-transition-new(root)',
          },
        );
      })
      .catch(() => {});
    themeTransition.finished
      .catch(() => {})
      .finally(() => {
        themeTransition = null;
        document.documentElement.classList.remove('theme-transitioning');
      });
  }

  function toggleFullscreen() {
    if (document.fullscreenElement) {
      void document.exitFullscreen();
    } else {
      void document.documentElement.requestFullscreen();
    }
  }

  function toggleLocale() {
    const nextLocale = currentLocale === 'id' ? 'en' : 'id';
    currentLocale = nextLocale;
    document.documentElement.lang = nextLocale;
    try {
      localStorage.setItem('edulink-locale', nextLocale);
    } catch {}
    onLocaleChange?.(nextLocale);
    window.dispatchEvent(new CustomEvent('edulink:locale-changed', { detail: { locale: nextLocale } }));
  }
</script>

<header
  class={[
    'border-neutral-200 bg-neutral-0 sticky top-0 z-30 flex h-(--topbar-height) items-center border-b px-4 md:px-6 transition-colors',
    sticky && 'sticky top-0 z-30',
    className,
  ]}
>
  <div class="flex w-full items-center justify-between gap-3">
    <!-- Kiri: Mobile Hamburger + Global Search Input -->
    <div class="flex flex-1 items-center gap-2.5 max-w-xs sm:max-w-sm md:max-w-md">
      {#if showMenuButton}
        <button
          type="button"
          onclick={() => {
            // Shell .astro tidak bisa memasang callback ke island (props harus
            // serializable), jadi tanpa handler eksplisit tombol memberi tahu
            // shell lewat event DOM — DashboardShell membuka drawer mobile.
            if (onMenuClick) onMenuClick();
            else window.dispatchEvent(new CustomEvent('edulink:nav-toggle'));
          }}
          aria-label="Toggle Navigation"
          class="inline-flex size-9 items-center justify-center rounded-md border border-neutral-200 bg-neutral-0 text-neutral-600 hover:bg-neutral-100 hover:text-neutral-900 md:hidden cursor-pointer shrink-0"
        >
          <Bars3 class="size-5" />
        </button>
      {/if}

      {#if search}
        <button
          type="button"
          onclick={() => (searchModalOpen = true)}
          aria-label="Buka pencarian global (⌘K)"
          class="group relative flex h-9 w-full items-center justify-between rounded-lg border border-neutral-200 bg-neutral-50/75 pl-9 pr-2.5 text-xs text-neutral-400 transition-colors hover:border-brand-500 hover:bg-neutral-0 hover:text-neutral-700 focus:border-brand-500 focus:bg-neutral-0 focus:outline-hidden cursor-pointer"
        >
          <div class="pointer-events-none absolute left-3 top-1/2 -translate-y-1/2 text-neutral-400 group-hover:text-brand-600 transition-colors">
            <MagnifyingGlass class="size-4" />
          </div>
          <span class="truncate pr-2 text-left">{search.placeholder ?? 'Cari di sistem…'}</span>
          <div class="pointer-events-none rounded-sm border border-neutral-200 bg-neutral-0 px-1.5 py-0.5 text-3xs font-semibold text-neutral-400 shadow-2xs group-hover:border-neutral-300">
            {search.hint ?? '⌘K'}
          </div>
        </button>

        <CommandPalette
          bind:open={searchModalOpen}
          placeholder={search.placeholder}
          items={search.items}
          onselect={search.onSelect}
        />
      {/if}
    </div>

    <!-- Kanan: Action Buttons & Popovers -->
    <div class="flex shrink-0 items-center gap-1.5 sm:gap-2">
      <!-- 1. Academic Year Dropdown Picker -->
      {#if periodPicker}
        {@render periodPicker()}
      {:else}
        <div class="hidden sm:inline-flex">
          <DropdownPanel
            options={[
              { value: '2024 / 2025', label: 'Academic Year : 2024 / 2025' },
              { value: '2023 / 2024', label: 'Academic Year : 2023 / 2024' },
              { value: '2022 / 2023', label: 'Academic Year : 2022 / 2023' },
            ]}
            bind:value={currentYear}
            placement="bottom-right"
            size="sm"
          >
            {#snippet leadingIcon()}
              <CalendarDays class="size-3.5 text-neutral-400" />
            {/snippet}
          </DropdownPanel>
        </div>
      {/if}

      <!-- 2. Language Switcher (EN / ID) -->
      {#if showLocale}
        <button
          type="button"
          onclick={toggleLocale}
          aria-label={currentLocale === 'id' ? 'Switch to English' : 'Beralih ke Bahasa Indonesia'}
          title={currentLocale === 'id' ? 'Language: Indonesia (Click for English)' : 'Language: English (Click for Indonesian)'}
          class="inline-flex size-9 shrink-0 items-center justify-center rounded-md border border-neutral-200 bg-neutral-0 transition-colors hover:bg-neutral-50 cursor-pointer"
        >
          {#if currentLocale === 'id'}
            <svg viewBox="0 0 20 14" class="h-3.5 w-5 rounded-[2px]" aria-hidden="true">
              <rect width="20" height="7" fill="#e11d48" />
              <rect y="7" width="20" height="7" fill="#f8fafc" />
            </svg>
          {:else}
            <svg viewBox="0 0 20 14" class="h-3.5 w-5 rounded-[2px]" aria-hidden="true">
              <rect width="20" height="14" fill="#f8fafc" />
              {#each [0, 2, 4, 6, 8, 10, 12] as y (y)}
                <rect y={y} width="20" height="1" fill="#e11d48" />
              {/each}
              <rect width="9" height="7" fill="#1d4ed8" />
            </svg>
          {/if}
        </button>
      {/if}

      <!-- 3. Theme Toggle (Sun / Moon) — ripple lingkaran dari tombol -->
      {#if showThemeToggle}
        <button
          bind:this={toggleButtonEl}
          type="button"
          onclick={toggleTheme}
          aria-label={dark ? 'Switch to Light mode' : 'Switch to Dark mode'}
          title={dark ? 'Light mode' : 'Dark mode'}
          class="relative inline-flex size-9 shrink-0 items-center justify-center rounded-md border border-neutral-200 bg-neutral-0 text-neutral-600 transition-all hover:bg-neutral-50 hover:text-neutral-900 cursor-pointer active:scale-95"
        >
          <span class="inline-flex">
            {#if dark}
              <Sun class="size-4.5 text-amber-500" />
            {:else}
              <Moon class="size-4.5 text-indigo-500" />
            {/if}
          </span>
        </button>
      {/if}

      <!-- 4. Interactive Notifications Popover -->
      <div class="relative inline-flex">
        <button
          type="button"
          onclick={() => {
            notifOpen = !notifOpen;
            msgOpen = false;
            reportsOpen = false;
          }}
          aria-label={unreadNotifsCount > 0 ? `${unreadNotifsCount} unread notifications` : 'Notifications'}
          aria-haspopup="dialog"
          aria-expanded={notifOpen}
          title="Notifications"
          class={[
            'relative inline-flex size-9 shrink-0 items-center justify-center rounded-md border transition-colors cursor-pointer',
            notifOpen
              ? 'border-brand-500 bg-brand-50/50 text-brand-700'
              : 'border-neutral-200 bg-neutral-0 text-neutral-600 hover:bg-neutral-50 hover:text-neutral-900',
          ]}
        >
          <Bell class="size-4.5" />
          {#if unreadNotifsCount > 0}
            <span
              class="absolute -top-1 -right-1 flex h-4 min-w-4 items-center justify-center rounded-full bg-danger-500 px-1 text-3xs font-bold text-white shadow-2xs ring-2 ring-neutral-0"
              aria-hidden="true"
            >
              {unreadNotifsCount > 9 ? '9+' : unreadNotifsCount}
            </span>
          {/if}
        </button>

        <NotificationPanel bind:open={notifOpen} bind:notifications placement="bottom-right" />
      </div>

      <!-- 5. Interactive Messages Popover -->
      <div class="relative hidden sm:inline-flex">
        <button
          type="button"
          onclick={() => {
            msgOpen = !msgOpen;
            notifOpen = false;
            reportsOpen = false;
          }}
          aria-label={unreadMessagesCount > 0 ? `${unreadMessagesCount} unread messages` : 'Messages'}
          aria-haspopup="dialog"
          aria-expanded={msgOpen}
          title="Messages"
          class={[
            'relative inline-flex size-9 shrink-0 items-center justify-center rounded-md border transition-colors cursor-pointer',
            msgOpen
              ? 'border-brand-500 bg-brand-50/50 text-brand-700'
              : 'border-neutral-200 bg-neutral-0 text-neutral-600 hover:bg-neutral-50 hover:text-neutral-900',
          ]}
        >
          <ChatBubbleLeftRight class="size-4.5" />
          {#if unreadMessagesCount > 0}
            <span
              class="absolute -top-1 -right-1 flex h-4 min-w-4 items-center justify-center rounded-full bg-info-500 px-1 text-3xs font-bold text-white shadow-2xs ring-2 ring-neutral-0"
              aria-hidden="true"
            >
              {unreadMessagesCount > 9 ? '9+' : unreadMessagesCount}
            </span>
          {/if}
        </button>

        <MessagePanel bind:open={msgOpen} bind:threads={messages} placement="bottom-right" />
      </div>

      <!-- 6. Interactive Reports & Analytics Popover -->
      <div class="relative hidden sm:inline-flex">
        <button
          type="button"
          onclick={() => {
            reportsOpen = !reportsOpen;
            notifOpen = false;
            msgOpen = false;
          }}
          aria-label="Reports & Analytics"
          aria-haspopup="dialog"
          aria-expanded={reportsOpen}
          title="Reports & Analytics"
          class={[
            'inline-flex size-9 shrink-0 items-center justify-center rounded-md border transition-colors cursor-pointer',
            reportsOpen
              ? 'border-brand-500 bg-brand-50/50 text-brand-700'
              : 'border-neutral-200 bg-neutral-0 text-neutral-600 hover:bg-neutral-50 hover:text-neutral-900',
          ]}
        >
          <ChartBar class="size-4.5" />
        </button>

        <ReportsPanel bind:open={reportsOpen} placement="bottom-right" />
      </div>

      <!-- 7. Fullscreen Toggle -->
      {#if showFullscreen}
        <button
          type="button"
          onclick={toggleFullscreen}
          aria-label="Toggle Fullscreen"
          title="Fullscreen"
          class="hidden md:inline-flex size-9 shrink-0 items-center justify-center rounded-md border border-neutral-200 bg-neutral-0 text-neutral-600 transition-colors hover:bg-neutral-50 hover:text-neutral-900 cursor-pointer"
        >
          <ArrowsPointingOut class="size-4.5" />
        </button>
      {/if}
    </div>
  </div>
</header>
