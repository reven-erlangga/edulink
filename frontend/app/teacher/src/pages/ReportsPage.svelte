<script lang="ts">
  import { onMount } from 'svelte';
  import { Page } from 'framework7-svelte';
  import { gql, initialsOf } from '@edulink/mobile-core';
  import PageHeader from '@edulink/mobile-core/ui/molecules/PageHeader.svelte';
  import EmptyState from '@edulink/mobile-core/ui/atoms/EmptyState.svelte';
  import LoadError from '@edulink/mobile-core/ui/molecules/LoadError.svelte';
  import { tabLink } from '@edulink/mobile-core';
  import { CONFIG } from '../lib/config';
  import { getClasses, getRoster, getAcademicYears, type AcademicYear, type ClassItem, type RosterItem } from '../lib/data';
  import { t } from '../lib/i18n.svelte';

  interface ReportCard { id: string; studentId: string; academicYearId: string; status: string; finalAverage: number | null; publishedAt: string | null }

  let classes = $state<ClassItem[]>([]);
  let classId = $state('');
  let roster = $state<RosterItem[]>([]);
  let reports = $state<ReportCard[]>([]);
  let schoolId = $state('');
  let yearId = $state('');
  let years = $state<AcademicYear[]>([]);
  let loaded = $state(false);
  let failed = $state(false);
  let busyId = $state('');
  let msg = $state('');
  let msgKind = $state<'ok' | 'err'>('ok');

  const reportFor = (studentId: string): ReportCard | undefined =>
    reports.find((r) => r.studentId === studentId && (!yearId || r.academicYearId === yearId)) ??
    reports.find((r) => r.studentId === studentId);

  async function loadReports(): Promise<void> {
    const res = await gql<{ reportCards: ReportCard[] }>(
      CONFIG as never,
      `query { reportCards { id studentId academicYearId status finalAverage publishedAt } }`,
    );
    reports = res.reportCards ?? [];
  }

  async function loadClass(): Promise<void> {
    if (!classId) return;
    failed = false;
    loaded = false;
    try {
      const [det, ros] = await Promise.all([
        gql<{ classDetail: { id: string; schoolId: string; academicYearId: string } | null }>(
          CONFIG as never,
          `query($id: ID!) { classDetail(classId: $id) { id schoolId academicYearId } }`,
          { id: classId },
        ),
        getRoster(classId),
      ]);
      schoolId = det.classDetail?.schoolId ?? '';
      yearId = det.classDetail?.academicYearId ?? years.find((y) => y.isActive)?.id ?? years[0]?.id ?? '';
      roster = ros;
      await loadReports();
    } catch {
      failed = true;
    }
    loaded = true;
  }

  async function init(): Promise<void> {
    failed = false;
    try {
      const [cls, yr] = await Promise.all([
        getClasses(),
        getAcademicYears().catch(() => [] as AcademicYear[]),
      ]);
      classes = cls;
      years = yr;
      if (!classes.some((c) => c.id === classId)) classId = classes[0]?.id ?? '';
      if (classId) await loadClass();
      else loaded = true;
    } catch {
      failed = true;
      loaded = true;
    }
  }

  async function generate(student: RosterItem): Promise<void> {
    if (!schoolId || !yearId) {
      msg = t('reports.err_context');
      msgKind = 'err';
      return;
    }
    busyId = student.id;
    msg = '';
    try {
      const res = await gql<{ generateReportCard: ReportCard | null }>(
        CONFIG as never,
        `mutation($sc: ID!, $st: ID!, $ay: ID!) { generateReportCard(schoolId: $sc, studentId: $st, academicYearId: $ay) { id status finalAverage } }`,
        { sc: schoolId, st: student.id, ay: yearId },
      );
      const r = res.generateReportCard;
      msg = r?.status === 'blocked'
        ? t('reports.notice_blocked', { name: student.fullName })
        : t('reports.notice_created', { name: student.fullName, status: r?.status ?? 'draft' });
      msgKind = r?.status === 'blocked' ? 'err' : 'ok';
      await loadReports();
    } catch (e) {
      msg = e instanceof Error ? e.message : t('reports.err_generate');
      msgKind = 'err';
    }
    busyId = '';
  }

  async function publish(rc: ReportCard): Promise<void> {
    busyId = rc.id;
    msg = '';
    try {
      await gql(
        CONFIG as never,
        `mutation($id: ID!) { publishReportCard(reportCardId: $id) { id status } }`,
        { id: rc.id },
      );
      msg = t('reports.notice_published');
      msgKind = 'ok';
      await loadReports();
    } catch (e) {
      msg = e instanceof Error ? e.message : t('reports.err_publish');
      msgKind = 'err';
    }
    busyId = '';
  }

  const yearLabel = (id: string) => years.find((y) => y.id === id)?.name ?? t('reports.year_fallback');

  onMount(() => void init());
</script>

<Page>
  <PageHeader title={t('reports.title')} subtitle={t('reports.subtitle')} backHref="/" />

  <div style="padding-bottom:132px">
    {#if failed}
      <LoadError message={t('reports.err_load')} onRetry={init} />
    {/if}
    {#if msg}
      <div class="edu-banner {msgKind === 'err' ? 'edu-banner-error' : 'edu-banner-ok'}" role="status">
        <span class="edu-banner-dot" aria-hidden="true"></span><span>{msg}</span>
      </div>
    {/if}

    <div class="edu-form-card">
      <div class="edu-field-label"><span class="edu-field-label-text">{t('reports.class')}</span>
<select aria-label={t('reports.class')} class="edu-field" bind:value={classId} onchange={() => void loadClass()}>
          {#each classes as c (c.id)}<option value={c.id}>{c.name}</option>{/each}
        </select></div>
      <div class="edu-field-label"><span class="edu-field-label-text">{t('reports.year')}</span>
<select aria-label={t('reports.year')} class="edu-field" bind:value={yearId}>
          {#each years as y (y.id)}<option value={y.id}>{y.isActive ? t('reports.year_active', { name: y.name }) : y.name}</option>{/each}
        </select></div>
    </div>

    {#if !loaded}
      <div class="list-gap" aria-busy="true"><div class="edu-skeleton" style="height:90px"></div><div class="edu-skeleton" style="height:90px"></div></div>
    {:else if roster.length === 0}
      <div class="page-pad-x"><EmptyState title={t('reports.empty_title')} body={t('reports.empty_body')} icon="M16 11a4 4 0 1 0-4-4 4 4 0 0 0 4 4zm-8 0a4 4 0 1 0-4-4 4 4 0 0 0 4 4zm0 2c-2.7 0-8 1.3-8 4v3h8v-3c0-1.2.6-2.2 1.6-3-.5-.1-1.1-.1-1.6-.1zm8 0c-2.7 0-8 1.3-8 4v3h16v-3c0-2.7-5.3-4-8-4z" /></div>
    {:else}
      <h2 class="page-section">{t('reports.students', { count: roster.length })}</h2>
      <div class="list-gap">
        {#each roster as st (st.id)}
          {@const rc = reportFor(st.id)}
          <div class="edu-card report-card">
            <span class="roster-avatar" aria-hidden="true">{initialsOf(st.fullName)}</span>
            <span class="report-body">
            <div class="dash-card-head">
              <a class="prevent-router dash-card-title" style="font-size:14px;text-decoration:none" href={`/students/${st.id}`} onclick={(e: Event) => tabLink(e, `/students/${st.id}`)}>{st.fullName}</a>
              {#if rc}
                <span class={`dash-chip ${rc.status === 'published' ? 'dash-chip-success' : rc.status === 'blocked' ? 'dash-chip-warn' : 'dash-chip-neutral'}`}>
                  {rc.status === 'published' ? t('reports.status_published') : rc.status === 'blocked' ? t('reports.status_blocked') : t('reports.status_draft')}
                </span>
              {:else}
                <span class="dash-chip dash-chip-neutral">{t('reports.not_created')}</span>
              {/if}
            </div>
            <div class="dash-card-meta">
              <span class="dash-meta-item">NIS {st.nis}</span>
              {#if rc?.finalAverage !== null && rc?.finalAverage !== undefined}
                <span class="dash-meta-item">{t('reports.avg', { avg: rc.finalAverage.toFixed(1) })}</span>
              {/if}
              {#if rc}<span class="dash-meta-item">{yearLabel(rc.academicYearId)}</span>{/if}
            </div>
            <div class="form-actions" style="margin-top:9px">
              <button type="button" class="edu-btn-outline" disabled={busyId !== ''} onclick={() => void generate(st)}>
                {busyId === st.id ? t('reports.processing') : rc ? t('reports.regenerate') : t('reports.generate')}
              </button>
              {#if rc && rc.status === 'draft'}
                <button type="button" class="edu-btn-primary" disabled={busyId !== ''} onclick={() => void publish(rc)}>
                  {busyId === rc.id ? t('reports.processing') : t('reports.publish')}
                </button>
              {/if}
            </div>
            </span>
          </div>
        {/each}
      </div>
    {/if}
  </div>
</Page>
