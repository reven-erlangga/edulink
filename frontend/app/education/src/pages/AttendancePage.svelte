<script lang="ts">
  import { onMount } from 'svelte';
  import PageHeader from '@edulink/mobile-core/ui/molecules/PageHeader.svelte';
  import EmptyState from '@edulink/mobile-core/ui/atoms/EmptyState.svelte';
  import EduCard from '@edulink/mobile-core/ui/molecules/EduCard.svelte';
  import { Page } from 'framework7-svelte';
  import { gql, tabLink } from '@edulink/mobile-core';
  import { CONFIG } from '../lib/config';
  import { getMe, getMyChildren, resolveEducationRole, type ChildItem } from '../lib/data';
  import { t } from '../lib/i18n.svelte';

  interface SessionItem { id: string; sessionDate: string; status: string }
  let isParent = $state(false);
  let role = $state<'student' | 'parent' | null>(null);
  let children = $state<ChildItem[]>([]);
  let childId = $state('');
  let sessions = $state<SessionItem[]>([]);
  let selectedSessionId = $state('');
  let myRecord = $state<{ status: string; note: string | null } | null>(null);
  let loaded = $state(false);
  let failed = $state(false);

  const selectedSession = $derived(sessions.find((s) => s.id === selectedSessionId) ?? null);

  function statusLabel(v: string): string {
    return t(`attendance.status_${v}`);
  }

  async function loadRecord() {
    myRecord = null;
    if (!selectedSessionId || !isParent || !childId) return;
    try {
      const data = await gql<{ attendanceRecords: Array<{ studentId: string; status: string; note: string | null }> }>(
        CONFIG as never,
        `query($s: ID!) { attendanceRecords(sessionId: $s) { studentId status note } }`,
        { s: selectedSessionId },
      );
      myRecord = (data.attendanceRecords ?? []).find((r) => r.studentId === childId) ?? null;
    } catch {
      myRecord = null;
    }
  }

  async function load(): Promise<void> {
    failed = false;
    loaded = false;
    try {
      const me = await getMe().catch(() => null);
      role = resolveEducationRole(me);
      isParent = role === 'parent';
      if (isParent) {
        children = await getMyChildren().catch(() => []);
        childId = children[0]?.id ?? '';
      }
      const data = await gql<{ attendanceSessions: SessionItem[] }>(CONFIG as never, `query { attendanceSessions { id sessionDate status } }`);
      sessions = data.attendanceSessions ?? [];
      selectedSessionId = sessions[0]?.id ?? '';
      await loadRecord();
    } catch {
      failed = true;
    }
    loaded = true;
  }

  onMount(() => void load());
</script>

<Page>
  <PageHeader title={t('attendance.title')} subtitle={t('attendance.subtitle')} backHref="/" />
  <div class="page-body" style="padding-bottom:132px" class:edu-parent-attendance={isParent} class:edu-student-attendance={!isParent}>
    {#if role === 'student'}
      <div class="page-pad-x" style="padding-top:8px">
        <a class="prevent-router checkin-entry" href="/attendance/checkin" onclick={(e: Event) => tabLink(e, '/attendance/checkin')}>
          <svg viewBox="0 0 24 24" width="18" height="18" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><rect x="3" y="3" width="7" height="7" rx="1.5"/><rect x="14" y="3" width="7" height="7" rx="1.5"/><rect x="3" y="14" width="7" height="7" rx="1.5"/><path d="M14 14h3v3h-3zM20 14v3M14 20h6"/></svg>
          {t('attendance.checkin_button')}
        </a>
      </div>
    {/if}
    {#if isParent && children.length > 0}
      <h2 class="page-section">{t('common.pick_child')}</h2>
      <div class="dash-chips" style="margin:0 16px 6px">
        {#each children as c (c.id)}
          <button type="button" class="dash-pick" class:active={childId === c.id} aria-pressed={childId === c.id} onclick={() => { childId = c.id; void loadRecord(); }}>{c.fullName}</button>
        {/each}
      </div>
    {/if}
    <h2 class="page-section">{t('attendance.sessions')}</h2>
    {#if !loaded}
      <div class="list-gap" aria-busy="true" aria-label={t('common.loading')}>
        <div class="edu-skeleton" style="height:64px"></div>
        <div class="edu-skeleton" style="height:64px"></div>
        <div class="edu-skeleton" style="height:96px"></div>
      </div>
    {:else if failed}
      <div class="page-pad-x"><EmptyState title={t('common.load_failed')} body={t('common.check_connection')} icon="M4 6h16M4 12h16M4 18h10" /></div>
    {:else if sessions.length === 0}
      <div class="page-pad-x"><EmptyState title={t('attendance.empty_title')} body={t('attendance.empty_body')} icon="M4 6h16M4 12h16M4 18h10" /></div>
    {:else}
      <div class="list-gap">
        {#each sessions as s (s.id)}
          <EduCard onclick={() => { selectedSessionId = s.id; void loadRecord(); }}>
            <span class="edu-card-head">
              <span class="edu-card-title">{s.sessionDate}</span>
              <span class={`dash-chip ${s.status === 'submitted' ? 'dash-chip-success' : 'dash-chip-neutral'}`}>{s.status === 'submitted' ? t('attendance.submitted') : t('attendance.draft')}</span>
            </span>
          </EduCard>
        {/each}
      </div>
      {#if selectedSession}
        <h2 class="page-section">{t('attendance.day')} {selectedSession.sessionDate}</h2>
        {#if isParent}
          {#if myRecord}
            <div class="list-gap">
              <div class="edu-card">
                <span class="edu-card-head">
                  <span class="edu-card-title">{t('attendance.your_child')}</span>
                  <span class="edu-status-badge" data-status={myRecord.status}>{statusLabel(myRecord.status)}</span>
                </span>
                {#if myRecord.note}<span class="edu-card-text" style="margin:6px 0 0">{myRecord.note}</span>{/if}
              </div>
            </div>
          {:else}
            <div class="page-pad-x"><EmptyState title={t('attendance.no_record_title')} body={t('attendance.no_record_body')} icon="M4 6h16M4 12h16M4 18h10" /></div>
          {/if}
        {:else}
          <div class="page-pad-x"><EmptyState title={t('attendance.selected_session')} body={t('attendance.student_note')} icon="M4 6h16M4 12h16M4 18h10" /></div>
        {/if}
      {/if}
    {/if}
  </div>
</Page>
