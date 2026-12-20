<script lang="ts">
  import { onMount } from 'svelte';
  import { Page } from 'framework7-svelte';
  import { fmtShortDateTime, gql } from '@edulink/mobile-core';
  import PageHeader from '@edulink/mobile-core/ui/molecules/PageHeader.svelte';
  import EmptyState from '@edulink/mobile-core/ui/atoms/EmptyState.svelte';
  import LoadError from '@edulink/mobile-core/ui/molecules/LoadError.svelte';
  import EduCard from '@edulink/mobile-core/ui/molecules/EduCard.svelte';
  import { goTab } from '@edulink/mobile-core';
  import { CONFIG } from '../lib/config';

  interface NotifItem {
    id: string;
    title: string;
    body: string;
    category: string;
    link: string | null;
    isRead: boolean;
    createdAt: string;
  }

  let items = $state<NotifItem[]>([]);
  let loaded = $state(false);
  let failed = $state(false);
  let filter = $state<'all' | 'unread'>('all');
  let busy = $state(false);
  let msg = $state('');

  const ICONS: Record<string, string> = {
    assignment: 'M9 11l3 3 8-8M20 12v6a2 2 0 0 1-2 2H6a2 2 0 0 1-2-2V6a2 2 0 0 1 2-2h9',
    announcement: 'M18 8a6 6 0 1 0-12 0c0 7-3 8-3 8h18s-3-1-3-8M13.7 21a2 2 0 0 1-3.4 0',
    grades: 'M4 20V11M10 20V5M16 20v-7M21 20H3',
    attendance: 'M9 11l3 3 8-8M20 12v6a2 2 0 0 1-2 2H6a2 2 0 0 1-2-2V6a2 2 0 0 1 2-2h9',
  };

  const visible = $derived(filter === 'unread' ? items.filter((n) => !n.isRead) : items);
  const unreadCount = $derived(items.filter((n) => !n.isRead).length);

  function iconFor(cat: string): string {
    const c = (cat || '').toLowerCase();
    if (c.includes('grade') || c.includes('report')) return ICONS.grades;
    if (c.includes('announce')) return ICONS.announcement;
    if (c.includes('assign')) return ICONS.assignment;
    return ICONS.attendance;
  }

  async function load(): Promise<void> {
    failed = false;
    loaded = false;
    try {
      const res = await gql<{ notifications: NotifItem[] }>(
        CONFIG as never,
        `query { notifications { id title body category link isRead createdAt } }`,
      );
      items = res.notifications ?? [];
    } catch {
      failed = true;
    }
    loaded = true;
  }

  async function openItem(n: NotifItem): Promise<void> {
    if (!n.isRead) {
      try {
        await gql(CONFIG as never, `mutation($id: ID!) { markNotificationRead(notificationId: $id) }`, { id: n.id });
        items = items.map((x) => (x.id === n.id ? { ...x, isRead: true } : x));
        window.dispatchEvent(new CustomEvent('edulink:notifications-changed'));
      } catch {
        /* navigasi tetap jalan walau mark read gagal */
      }
    }
    if (n.link) {
      if (n.link.startsWith('/')) goTab(n.link);
      else window.location.href = n.link;
    }
  }

  async function markAll(): Promise<void> {
    if (busy || unreadCount === 0) return;
    busy = true;
    msg = '';
    try {
      await gql(CONFIG as never, `mutation { markAllNotificationsRead }`);
      items = items.map((x) => ({ ...x, isRead: true }));
      window.dispatchEvent(new CustomEvent('edulink:notifications-changed'));
      msg = 'Semua notifikasi ditandai sudah dibaca.';
    } catch {
      msg = 'Gagal menandai notifikasi. Coba lagi.';
    }
    busy = false;
  }

  onMount(() => void load());
</script>

<Page>
  <PageHeader title="Notifikasi" subtitle="Pemberitahuan terbaru untuk Anda" backHref="/" />

  <div style="padding-bottom:132px">
    {#if failed}
      <LoadError message="Notifikasi belum bisa dimuat." onRetry={load} />
    {/if}

    {#if msg}
      <div class="edu-banner edu-banner-ok" role="status"><span class="edu-banner-dot" aria-hidden="true"></span><span>{msg}</span></div>
    {/if}

    <div class="tab-pill-row" role="tablist" aria-label="Filter notifikasi">
      <button type="button" class="tab-pill" class:active={filter === 'all'} aria-pressed={filter === 'all'} onclick={() => (filter = 'all')}>Semua ({items.length})</button>
      <button type="button" class="tab-pill" class:active={filter === 'unread'} aria-pressed={filter === 'unread'} onclick={() => (filter = 'unread')}>Belum dibaca ({unreadCount})</button>
    </div>

    {#if unreadCount > 0}
      <div class="form-actions page-actions">
        <button type="button" class="edu-btn-outline" disabled={busy} onclick={() => void markAll()}>
          {busy ? 'Memproses…' : 'Tandai semua dibaca'}
        </button>
      </div>
    {/if}

    <h2 class="page-section">Hari ini</h2>
    {#if !loaded}
      <div class="dash-list" style="margin:0 16px" aria-busy="true" aria-label="Memuat notifikasi">
        <div class="edu-skeleton" style="height:86px"></div>
        <div class="edu-skeleton" style="height:86px"></div>
      </div>
    {:else if !failed && visible.length === 0}
      <div class="page-pad-x"><EmptyState title={filter === 'unread' ? 'Semua sudah dibaca' : 'Belum ada notifikasi'} body={filter === 'unread' ? 'Tidak ada notifikasi baru.' : 'Pemberitahuan tugas, pengumuman, dan nilai akan muncul di sini.'} icon="M4 6h16M4 12h16M4 18h10" /></div>
    {:else if visible.length > 0}
      <div class="dash-list" style="margin:0 16px">
        {#each visible as n (n.id)}
          <EduCard icon={iconFor(n.category)} unread={!n.isRead} onclick={() => void openItem(n)}>
            <span class="edu-card-title">{n.title}</span>
            <span class="edu-card-text">{n.body}</span>
            <span class="edu-card-meta">
              <span class="edu-meta-item">{fmtShortDateTime(n.createdAt, '')}</span>
              {#if !n.isRead}<span class="dash-chip">Baru</span>{/if}
            </span>
          </EduCard>
        {/each}
      </div>
    {/if}
  </div>
</Page>
