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

  interface StudentSessionItem {
    sessionId: string;
    recordId: string | null;
    sessionDate: string;
    classId: string;
    className: string | null;
    subjectName: string | null;
    teacherName: string | null;
    startTime: string | null;
    endTime: string | null;
    status: string | null;
    arrivedAt: string | null;
    checkedInAt: string | null;
  }

  let role = $state<'student' | 'parent' | null>(null);
  let children = $state<ChildItem[]>([]);
  let childId = $state('');
  let sessions = $state<StudentSessionItem[]>([]);
  let loaded = $state(false);
  let failed = $state(false);

  const isParent = $derived(role === 'parent');

  function statusLabel(v: string): string {
    return t(`attendance.status_${v}`);
  }

  function fmtDate(iso: string): string {
    const parts = String(iso ?? '').slice(0, 10).split('-');
    if (parts.length !== 3) return iso;
    return `${parts[2]}/${parts[1]}/${parts[0]}`;
  }

  function fmtIsoTime(iso: string | null): string {
    if (!iso) return '';
    const d = new Date(iso);
    if (Number.isNaN(d.getTime())) return '';
    return d.toLocaleTimeString('id-ID', { hour: '2-digit', minute: '2-digit' });
  }

  function timeRange(s: StudentSessionItem): string {
    if (s.startTime && s.endTime) return `${s.startTime.slice(0, 5)}–${s.endTime.slice(0, 5)}`;
    if (s.arrivedAt) return fmtIsoTime(s.arrivedAt);
    return '';
  }

  function detailHref(s: StudentSessionItem): string {
    const childQuery = isParent && childId ? `?child=${encodeURIComponent(childId)}` : '';
    return `/attendance/detail/${encodeURIComponent(s.sessionId)}${childQuery}`;
  }

  async function loadSessions(): Promise<void> {
    failed = false;
    loaded = false;
    try {
      const studentId = isParent ? childId : null;
      if (isParent && !studentId) {
        sessions = [];
        loaded = true;
        return;
      }
      const data = await gql<{ studentAttendance: StudentSessionItem[] }>(
        CONFIG as never,
        `query($studentId: ID) {
          studentAttendance(studentId: $studentId) {
            sessionId recordId sessionDate classId className subjectName teacherName
            startTime endTime status arrivedAt checkedInAt
          }
        }`,
        { studentId },
      );
      sessions = data.studentAttendance ?? [];
    } catch {
      failed = true;
      sessions = [];
    }
    loaded = true;
  }

  async function load(): Promise<void> {
    failed = false;
    loaded = false;
    try {
      const me = await getMe().catch(() => null);
      role = resolveEducationRole(me);
      if (role === 'parent') {
        children = await getMyChildren().catch(() => []);
        childId = children[0]?.id ?? '';
      }
      await loadSessions();
    } catch {
      failed = true;
      loaded = true;
    }
  }

  function pickChild(id: string): void {
    childId = id;
    void loadSessions();
  }

  onMount(() => void load());
</script>

<Page>
  <PageHeader title={t('attendance.title')} subtitle={t('attendance.subtitle')} backHref="/" />
  <div class="page-body" style="padding-bottom:132px">
    {#if role === 'student'}
      <div class="page-pad-x" style="padding-top:8px">
        <a class="prevent-router checkin-entry" href="/attendance/checkin" onclick={(e: Event) => tabLink(e, '/attendance/checkin')}>
          <svg viewBox="0 0 24 24" width="18" height="18" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><rect x="3" y="3" width="7" height="7" rx="1.5"/><rect x="14" y="3" width="7" height="7" rx="1.5"/><rect x="3" y="14" width="7" height="7" rx="1.5"/><path d="M14 14h3v3h-3zM20 14v3M14 20h6"/></svg>
          {t('attendance.checkin_button')}
        </a>
      </div>
    {/if}
    {#if isParent && children.length > 1}
      <h2 class="page-section">{t('common.pick_child')}</h2>
      <div class="dash-chips" style="margin:0 16px 6px">
        {#each children as c (c.id)}
          <button type="button" class="dash-pick" class:active={childId === c.id} aria-pressed={childId === c.id} onclick={() => pickChild(c.id)}>{c.fullName}</button>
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
        {#each sessions as s (s.sessionId)}
          <a
            class="prevent-router edu-card"
            href={detailHref(s)}
            onclick={(e: Event) => tabLink(e, detailHref(s))}
          >
            <span class="edu-card-row">
              <span class="edu-card-body">
                <span class="edu-card-head">
                  <span class="edu-card-title">
                    {s.subjectName || s.className || t('attendance.day')}
                  </span>
                  {#if s.status}
                    <span class="edu-status-badge" data-status={s.status}>{statusLabel(s.status)}</span>
                  {:else}
                    <span class="edu-status-badge">{t('attendance.not_filled')}</span>
                  {/if}
                </span>
                <span class="edu-card-text" style="margin:6px 0 0">
                  {fmtDate(s.sessionDate)}{#if timeRange(s)} · {timeRange(s)}{/if}{#if s.className} · {s.className}{/if}
                </span>
                {#if s.teacherName}
                  <span class="edu-card-text" style="margin:4px 0 0">{t('attendance.teacher')}: {s.teacherName}</span>
                {/if}
                {#if s.arrivedAt}
                  <span class="att-arrival-chip" style="margin-top:4px">
                    {t('attendance.arrived_at', { time: fmtIsoTime(s.arrivedAt) })}
                  </span>
                {/if}
              </span>
            </span>
          </a>
        {/each}
      </div>
    {/if}
  </div>
</Page>
