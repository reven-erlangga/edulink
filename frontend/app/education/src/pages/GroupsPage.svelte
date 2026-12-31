<script lang="ts">
  import { onMount } from 'svelte';
  import { Page } from 'framework7-svelte';
  import PageHeader from '@edulink/mobile-core/ui/molecules/PageHeader.svelte';
  import EmptyState from '@edulink/mobile-core/ui/atoms/EmptyState.svelte';
  import RetryState from '@edulink/mobile-core/ui/molecules/RetryState.svelte';
  import { getChatRooms, goTab, tabLink, type ChatRoomItem } from '@edulink/mobile-core';
  import { getMe, resolveEducationRole } from '../lib/data';
  import { t } from '../lib/i18n.svelte';

  let rooms = $state<ChatRoomItem[]>([]);
  let loaded = $state(false);
  let failed = $state(false);
  let role = $state<'student' | 'parent' | null>(null);

  async function load(): Promise<void> {
    failed = false;
    loaded = false;
    try {
      const [me, list] = await Promise.all([getMe(), getChatRooms()]);
      role = resolveEducationRole(me);
      rooms = list;
      // Siswa hanya punya satu kelas: langsung buka ruang grupnya tanpa langkah pilih kelas.
      if (role === 'student' && rooms.length === 1) {
        goTab(`/groups/${rooms[0].id}`);
        return;
      }
    } catch {
      failed = true;
    }
    loaded = true;
  }

  onMount(() => void load());
</script>

<Page>
  <PageHeader title={t('groups.title')} subtitle={t('groups.subtitle')} backHref="/" />
  <div class="page-body" style="padding-bottom:132px" class:edu-parent-groups={role === 'parent'} class:edu-student-groups={role === 'student'}>
    {#if failed}
      <div class="chat-retry-fill">
        <RetryState
          title={t('groups.error_title')}
          message={t('groups.error_body')}
          actionLabel={t('common.tap_retry')}
          onRetry={load}
        />
      </div>
    {:else}
    <h2 class="page-section">{role === 'parent' ? t('groups.parent_title') : t('groups.student_title')}</h2>
    {#if !loaded}
      <div class="list-gap" aria-busy="true" aria-label={t('common.loading')}>
        <div class="edu-skeleton" style="height:80px"></div>
        <div class="edu-skeleton" style="height:80px"></div>
      </div>
    {:else if rooms.length === 0}
      <div class="page-pad-x">
        <EmptyState title={t('groups.empty_title')} body={t('groups.empty_body')} icon="M17 20h5v-2a4 4 0 0 0-3-3.87M9 20H4v-2a4 4 0 0 1 3-3.87m6-1.13a4 4 0 1 0-4-8 4 4 0 0 0 4 8z" />
      </div>
    {:else}
      <div class="list-gap">
        {#each rooms as r (r.id)}
          <a class="prevent-router edu-card group-card" href={`/groups/${r.id}`} onclick={(e: Event) => tabLink(e, `/groups/${r.id}`)}>
            <span class="edu-card-icon" aria-hidden="true"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M21 15a2 2 0 0 1-2 2H7l-4 4V5a2 2 0 0 1 2-2h14a2 2 0 0 1 2 2z"/></svg></span>
            <span class="edu-card-body">
              <span class="edu-card-title" style="display:block;margin:0">{r.className}</span>
              <span class="edu-card-text" style="margin:2px 0 0">{r.lastMessage || t('groups.last_message')}</span>
              {#if role === 'parent' && r.childName}<span class="dash-chip" style="margin-top:5px">{r.childName}</span>{/if}
            </span>
            {#if r.unreadCount > 0}<span class="group-unread" aria-label={`${r.unreadCount} unread`}>{r.unreadCount > 99 ? '99+' : r.unreadCount}</span>{/if}
            <span class="roster-chevron" aria-hidden="true">›</span>
          </a>
        {/each}
      </div>
    {/if}
    {/if}
  </div>
</Page>
