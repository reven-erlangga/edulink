<script lang="ts">
  import { onMount } from 'svelte';
  import { Page } from 'framework7-svelte';
  import PageHeader from '@edulink/mobile-core/ui/molecules/PageHeader.svelte';
  import EmptyState from '@edulink/mobile-core/ui/atoms/EmptyState.svelte';
  import LoadError from '@edulink/mobile-core/ui/molecules/LoadError.svelte';
  import Timeline from '@edulink/mobile-core/ui/molecules/timeline/Timeline.svelte';
  import { gql } from '@edulink/mobile-core';
  import { CONFIG } from '../lib/config';
  import { t } from '../lib/i18n.svelte';

  interface AttachmentItem {
    id: string;
    url: string;
    fileName: string | null;
    mimeType: string | null;
  }
  interface HistoryItem {
    id: string;
    action: string;
    reason: string | null;
    createdAt: string | null;
  }
  interface AttendanceDetail {
    sessionId: string;
    recordId: string | null;
    sessionDate: string;
    classId: string;
    className: string | null;
    subjectName: string | null;
    teacherName: string | null;
    startTime: string | null;
    endTime: string | null;
    room: string | null;
    periodStartAt: string | null;
    periodEndAt: string | null;
    status: string | null;
    note: string | null;
    source: string | null;
    arrivedAt: string | null;
    checkedInAt: string | null;
    attachments: AttachmentItem[];
    history: HistoryItem[];
  }

  interface Props {
    sessionId?: string;
    f7route?: { params?: Record<string, string>; query?: Record<string, string> };
  }
  let { sessionId = '', f7route }: Props = $props();
  const sid = $derived(sessionId || f7route?.params?.sessionId || '');
  const childId = $derived(f7route?.query?.child || '');

  let detail = $state<AttendanceDetail | null>(null);
  let loaded = $state(false);
  let failed = $state(false);

  const historyItems = $derived.by(() => {
    if (!detail) return [];
    return detail.history
      .filter((h) => Boolean(h.reason))
      .map((h) => ({
        id: h.id,
        title: t('attendance.reason', { reason: h.reason ?? '' }),
        timestamp: fmtDateTime(h.createdAt) || '—',
        dateTime: h.createdAt,
        tone: 'info' as const,
      }));
  });

  function statusLabel(v: string): string {
    return t(`attendance.status_${v}`);
  }

  function fmtDate(iso: string): string {
    const parts = String(iso ?? '').slice(0, 10).split('-');
    if (parts.length !== 3) return iso;
    return `${parts[2]}/${parts[1]}/${parts[0]}`;
  }

  function fmtDateLong(iso: string): string {
    const d = new Date(`${String(iso ?? '').slice(0, 10)}T00:00:00`);
    if (Number.isNaN(d.getTime())) return fmtDate(iso);
    return d.toLocaleDateString('id-ID', { weekday: 'long', day: '2-digit', month: 'long', year: 'numeric' });
  }

  function fmtIsoTime(iso: string | null): string {
    if (!iso) return '';
    const d = new Date(iso);
    if (Number.isNaN(d.getTime())) return '';
    return d.toLocaleTimeString('id-ID', { hour: '2-digit', minute: '2-digit' });
  }

  function fmtDateTime(iso: string | null): string {
    if (!iso) return '';
    const d = new Date(iso);
    if (Number.isNaN(d.getTime())) return '';
    return d.toLocaleString('id-ID', { day: '2-digit', month: '2-digit', year: 'numeric', hour: '2-digit', minute: '2-digit' });
  }

  function timeRange(d: AttendanceDetail): string {
    if (d.startTime && d.endTime) return `${d.startTime.slice(0, 5)}–${d.endTime.slice(0, 5)}`;
    const start = fmtIsoTime(d.periodStartAt);
    const end = fmtIsoTime(d.periodEndAt);
    if (start && end) return `${start}–${end}`;
    return '—';
  }

  async function load(): Promise<void> {
    failed = false;
    loaded = false;
    detail = null;
    if (!sid) {
      loaded = true;
      return;
    }
    try {
      const res = await gql<{ studentAttendanceDetail: AttendanceDetail | null }>(
        CONFIG as never,
        `query($sid: ID!, $studentId: ID) {
          studentAttendanceDetail(sessionId: $sid, studentId: $studentId) {
            sessionId recordId sessionDate classId className subjectName teacherName
            startTime endTime room periodStartAt periodEndAt
            status note source arrivedAt checkedInAt
            attachments { id url fileName mimeType }
            history { id action reason createdAt }
          }
        }`,
        { sid, studentId: childId || null },
      );
      detail = res.studentAttendanceDetail ?? null;
    } catch {
      failed = true;
    }
    loaded = true;
  }

  onMount(() => void load());
</script>

<Page>
  <PageHeader
    title={detail?.subjectName || detail?.className || t('attendance.detail_title')}
    subtitle={detail ? `${fmtDate(detail.sessionDate)} · ${timeRange(detail)}` : t('attendance.detail_subtitle')}
    backHref="/attendance"
  />

  <div style="padding-bottom:132px">
    {#if !loaded}
      <div style="margin:16px" aria-busy="true" aria-label={t('common.loading')}>
        <div class="edu-skeleton" style="height:120px"></div>
        <div class="edu-skeleton" style="height:220px;margin-top:12px"></div>
      </div>
    {:else if failed}
      <LoadError message={t('common.load_failed')} onRetry={load} />
    {:else if detail}
      <section class="sched-detail" aria-label={t('attendance.detail_title')}>
        <div class="sched-top">
          <span class="sched-icon" aria-hidden="true">
            <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M9 11l3 3 8-8"/><path d="M20 12v6a2 2 0 0 1-2 2H6a2 2 0 0 1-2-2V6a2 2 0 0 1 2-2h9"/></svg>
          </span>
          <span style="min-width:0;flex:1">
            <span class="sched-detail-badge">{t('attendance.detail_subtitle')}</span>
            <h2 class="sched-detail-title">{detail.subjectName || t('attendance.subject')}</h2>
            <p class="sched-detail-sub">
              {detail.className ?? '—'}{detail.room ? ` · ${detail.room}` : ''}
            </p>
            <span style="display:inline-flex;margin-top:8px">
              {#if detail.status}
                <span class="edu-status-badge" data-status={detail.status}>{statusLabel(detail.status)}</span>
              {:else}
                <span class="edu-status-badge">{t('attendance.not_filled')}</span>
              {/if}
            </span>
          </span>
        </div>

        <dl class="sched-detail-list">
          <div><dt>{t('attendance.subject')}</dt><dd>{detail.subjectName || '—'}</dd></div>
          <div><dt>{t('attendance.class')}</dt><dd>{detail.className || '—'}</dd></div>
          <div><dt>{t('attendance.date')}</dt><dd>{fmtDateLong(detail.sessionDate)}</dd></div>
          <div><dt>{t('attendance.lesson_time')}</dt><dd>{timeRange(detail)}</dd></div>
          <div><dt>{t('attendance.teacher')}</dt><dd>{detail.teacherName || '—'}</dd></div>
          <div><dt>{t('attendance.room')}</dt><dd>{detail.room || '—'}</dd></div>
          <div>
            <dt>{t('attendance.status')}</dt>
            <dd>
              {#if detail.status}
                <span class="edu-status-badge" data-status={detail.status}>{statusLabel(detail.status)}</span>
              {:else}
                {t('attendance.not_filled')}
              {/if}
            </dd>
          </div>
          <div><dt>{t('attendance.arrival_time')}</dt><dd>{fmtIsoTime(detail.arrivedAt || detail.checkedInAt) || '—'}</dd></div>
          {#if detail.note}
            <div><dt>{t('attendance.note')}</dt><dd>{detail.note}</dd></div>
          {/if}
        </dl>
      </section>

      {#if detail.attachments.length > 0}
        <h2 class="page-section">{t('attendance.attachments')}</h2>
        <div class="att-attach-row" style="padding:0 16px">
          {#each detail.attachments as a (a.id)}
            <a href={a.url} target="_blank" rel="noopener" aria-label={a.fileName ?? t('attendance.attachments')}>
              {#if (a.mimeType ?? '').startsWith('image/')}
                <img src={a.url} alt={a.fileName ?? ''} class="att-attach-thumb" style="width:72px;height:72px" />
              {:else}
                {a.fileName ?? a.url}
              {/if}
            </a>
          {/each}
        </div>
      {/if}

      {#if historyItems.length > 0}
        <h2 class="page-section">{t('attendance.history')}</h2>
        <div style="padding:0 16px">
          <Timeline items={historyItems} ariaLabel={t('attendance.history')} />
        </div>
      {/if}
    {:else}
      <div class="page-pad-x" style="padding-top:16px">
        <EmptyState title={t('attendance.detail_not_found_title')} body={t('attendance.detail_not_found_body')} icon="M4 6h16M4 12h16M4 18h10" />
      </div>
    {/if}
  </div>
</Page>
