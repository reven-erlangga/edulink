<script lang="ts">
  import { onMount } from 'svelte';
  import { Page } from 'framework7-svelte';
  import PageHeader from '@edulink/mobile-core/ui/molecules/PageHeader.svelte';
  import EmptyState from '@edulink/mobile-core/ui/atoms/EmptyState.svelte';
  import EduCard from '@edulink/mobile-core/ui/molecules/EduCard.svelte';
  import { goTab, tabLink, getChatRooms, type ChatRoomItem } from '@edulink/mobile-core';
  import RetryState from '@edulink/mobile-core/ui/molecules/RetryState.svelte';

  let rooms = $state<ChatRoomItem[]>([]);
  let loaded = $state(false);
  let failed = $state(false);
  let audience = $state<'parent' | 'student' | null>(null);

  const parentRooms = $derived(rooms.filter((r) => r.audience === 'parent'));
  const studentRooms = $derived(rooms.filter((r) => r.audience === 'student'));
  const parentUnread = $derived(parentRooms.reduce((s, r) => s + r.unreadCount, 0));
  const studentUnread = $derived(studentRooms.reduce((s, r) => s + r.unreadCount, 0));
  const visible = $derived(audience === 'parent' ? parentRooms : audience === 'student' ? studentRooms : []);

  function chooseAudience(next: 'parent' | 'student'): void {
    audience = next;
    const list = next === 'parent' ? parentRooms : studentRooms;
    // Guru yang hanya mengajar satu kelas langsung masuk ruang kelas itu (tanpa langkah pilih kelas).
    if (loaded && list.length === 1) goTab(`/groups/${list[0].id}`);
  }

  async function load(): Promise<void> {
    failed = false;
    loaded = false;
    try {
      rooms = await getChatRooms();
    } catch {
      failed = true;
    }
    loaded = true;
  }

  onMount(() => void load());
</script>

<Page>
  <PageHeader title="Grup Kelas" subtitle="Chat kelas dengan orang tua dan siswa" backHref="/" />
  <div class="page-body" style="padding-bottom:132px">
    {#if failed}
      <div class="chat-retry-fill">
        <RetryState
          title="Grup kelas belum bisa dimuat"
          message="Periksa koneksi internetmu, lalu ketuk halaman ini untuk mencoba lagi."
          actionLabel="Ketuk untuk mencoba lagi"
          onRetry={load}
        />
      </div>
    {:else if audience === null}
      <h2 class="page-section">Pilih Jenis Grup</h2>
      <div class="list-gap">
        <EduCard onclick={() => chooseAudience('parent')} icon="M17 20h5v-2a4 4 0 0 0-3-3.87M9 20H4v-2a4 4 0 0 1 3-3.87m6-1.13a4 4 0 1 0-4-8 4 4 0 0 0 4 8zm6-6a3 3 0 1 0 0-6m-3.87 15H20v-2a4 4 0 0 0-3-3.87">
          <span class="edu-card-head">
            <span class="edu-card-title">Grup Orang Tua</span>
            <span class="dash-chip">Orang Tua + Guru</span>
          </span>
          <span class="edu-card-text" style="margin-bottom:0">Kelas yang Anda ajar langsung terbuka; pilih kelas hanya bila Anda mengajar lebih dari satu.</span>
          {#if parentUnread > 0}<span class="dash-chip dash-chip-warn" style="margin-top:8px">{parentUnread} belum dibaca</span>{/if}
        </EduCard>
        <EduCard onclick={() => chooseAudience('student')} icon="M16 11a4 4 0 1 0-4-4 4 4 0 0 0 4 4zm-8 0a4 4 0 1 0-4-4 4 4 0 0 0 4 4zm0 2c-2.7 0-8 1.3-8 4v3h8v-3m8-4c-2.7 0-8 1.3-8 4v3h16v-3c0-2.7-5.3-4-8-4z">
          <span class="edu-card-head">
            <span class="edu-card-title">Grup Siswa</span>
            <span class="dash-chip">Siswa + Guru</span>
          </span>
          <span class="edu-card-text" style="margin-bottom:0">Kelas yang Anda ajar langsung terbuka; pilih kelas hanya bila Anda mengajar lebih dari satu.</span>
          {#if studentUnread > 0}<span class="dash-chip dash-chip-warn" style="margin-top:8px">{studentUnread} belum dibaca</span>{/if}
        </EduCard>
      </div>
    {:else}
      <div class="group-audience-head">
        <button type="button" class="edu-btn-outline" onclick={() => (audience = null)}>‹ Ganti jenis grup</button>
        <h2 class="page-section" style="margin:12px 0 4px">{audience === 'parent' ? 'Grup Orang Tua' : 'Grup Siswa'}</h2>
        <p class="muted-note" style="margin:0">Ketuk untuk membuka ruang chat kelas.</p>
      </div>
      {#if !loaded}
        <div class="list-gap" aria-busy="true">
          <div class="edu-skeleton" style="height:80px"></div>
          <div class="edu-skeleton" style="height:80px"></div>
        </div>
      {:else if visible.length === 0}
        <div class="page-pad-x">
          <EmptyState title="Belum ada kelas" body="Grup kelas muncul untuk kelas yang Anda ajar atau walikan." icon="M3 21h18M5 21V7l7-4 7 4v14M9 21v-5h6v5" />
        </div>
      {:else}
        <div class="list-gap">
          {#each visible as r (r.id)}
            <a class="prevent-router edu-card group-card" href={`/groups/${r.id}`} onclick={(e: Event) => tabLink(e, `/groups/${r.id}`)}>
              <span class="edu-card-icon" aria-hidden="true"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M21 15a2 2 0 0 1-2 2H7l-4 4V5a2 2 0 0 1 2-2h14a2 2 0 0 1 2 2z"/></svg></span>
              <span class="edu-card-body">
                <span class="edu-card-title" style="display:block;margin:0">{r.className}</span>
                <span class="edu-card-text" style="margin:2px 0 0">{r.lastMessage || 'Belum ada pesan'}</span>
              </span>
              {#if r.unreadCount > 0}<span class="group-unread" aria-label={`${r.unreadCount} belum dibaca`}>{r.unreadCount}</span>{/if}
              <span class="roster-chevron" aria-hidden="true">›</span>
            </a>
          {/each}
        </div>
      {/if}
    {/if}
  </div>
</Page>
