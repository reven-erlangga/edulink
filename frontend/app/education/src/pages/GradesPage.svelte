<script lang="ts">
  import { onMount } from 'svelte';
  import PageHeader from '@edulink/mobile-core/ui/molecules/PageHeader.svelte';
  import PeriodChip from '../components/PeriodChip.svelte';
  import EmptyState from '@edulink/mobile-core/ui/atoms/EmptyState.svelte';
  import EduCard from '@edulink/mobile-core/ui/molecules/EduCard.svelte';
  import { Page } from 'framework7-svelte';
  import { gql } from '@edulink/mobile-core';
  import { CONFIG } from '../lib/config';
  import { getAcademicYears, getMe, getMyChildren, getStudentDashboard, resolveEducationRole, type ChildItem } from '../lib/data';
  import { t } from '../lib/i18n.svelte';

  interface Assessment { id: string; title: string; maxScore: number; academicYearId: string | null }
  let isParent = $state(false);
  let children = $state<ChildItem[]>([]);
  let childId = $state('');
  let assessments = $state<Assessment[]>([]);
  let assessmentId = $state('');
  let entries = $state<Array<{ studentId: string; score: number }>>([]);
  let recentGrades = $state<Array<{ title: string; score: number }>>([]);
  interface ReportCardRow { id: string; studentId: string; status: string; finalAverage: number | null; publishedAt: string | null; academicYearId: string | null }
  let yearNames = $state<Record<string, string>>({});
  let activeYearId = $state<string | null>(null);
  const yearLabel = (rc: ReportCardRow): string => (rc.academicYearId ? (yearNames[rc.academicYearId] ?? '') : '');
  let reportCards = $state<ReportCardRow[]>([]);
  const visibleReports = $derived(
    reportCards.filter((rc) => rc.status === 'published' && (!isParent || rc.studentId === childId)),
  );
  let loaded = $state(false);
  let failed = $state(false);

  interface Props { f7route?: { query?: Record<string, string> } }
  let { f7route }: Props = $props();
  const hasDetailContext = $derived(Boolean(f7route?.query?.child));
  const myScore = $derived(isParent && childId ? entries.find((e) => e.studentId === childId)?.score : undefined);
  const selectedAssessment = $derived(assessments.find((a) => a.id === assessmentId) ?? null);

  async function loadEntries() {
    entries = [];
    if (!assessmentId) return;
    try {
      const data = await gql<{ grades: Array<{ studentId: string; score: number }> }>(
        CONFIG as never,
        `query($a: ID!) { grades(assessmentId: $a) { studentId score } }`,
        { a: assessmentId },
      );
      entries = data.grades ?? [];
    } catch {
      entries = [];
    }
  }

  async function loadReportCards(): Promise<void> {
    try {
      const data = await gql<{ reportCards: ReportCardRow[] }>(
        CONFIG as never,
        'query { reportCards { id studentId status finalAverage publishedAt academicYearId } }',
      );
      reportCards = data.reportCards ?? [];
    } catch {
      reportCards = [];
    }
  }

  async function init(): Promise<void> {
    failed = false;
    loaded = false;
    try {
      const me = await getMe().catch(() => null);
      isParent = resolveEducationRole(me) === 'parent';
      if (isParent) {
        children = await getMyChildren().catch(() => []);
        childId = children[0]?.id ?? '';
      } else {
        const dash = await getStudentDashboard().catch(() => null);
        recentGrades = dash?.recent_grades ?? [];
      }
      const years = await getAcademicYears().catch(() => []);
      yearNames = Object.fromEntries(years.map((y) => [y.id, y.name]));
      activeYearId = years.find((y) => y.isActive)?.id ?? null;
      const scoped = await gql<{ assessments: Assessment[] }>(
        CONFIG as never,
        `query($a: ID) { assessments(academicYearId: $a) { id title maxScore academicYearId } }`,
        { a: activeYearId },
      ).catch(() => null);
      assessments = scoped?.assessments ?? [];
      assessmentId = assessments[0]?.id ?? '';
      await loadEntries();
      await loadReportCards();
    } catch {
      failed = true;
    }
    loaded = true;
  }

  onMount(() => void init());
</script>

<Page>
  <PageHeader title={t('grades.title')} subtitle={t('grades.subtitle')} backHref={hasDetailContext ? '/' : undefined} />
  <PeriodChip />
  <div class="page-body" style="padding-bottom:132px" class:edu-parent-grades={isParent} class:edu-student-grades={!isParent}>
    {#if isParent && children.length > 0}
      <h2 class="page-section">{t('common.pick_child')}</h2>
      <div class="dash-chips" style="margin:0 16px 6px">
        {#each children as c (c.id)}
          <button type="button" class="dash-pick" class:active={childId === c.id} aria-pressed={childId === c.id} onclick={() => { childId = c.id; void loadReportCards(); }}>{c.fullName}</button>
        {/each}
      </div>
    {/if}

    <h2 class="page-section">{t('grades.assessment')}</h2>
    {#if !loaded}
      <div class="list-gap" aria-busy="true" aria-label={t('common.loading')}>
        <div class="edu-skeleton" style="height:70px"></div>
        <div class="edu-skeleton" style="height:120px"></div>
      </div>
    {:else if failed}
      <div class="page-pad-x"><EmptyState title={t('common.load_failed')} body={t('common.check_connection')} icon="M4 20V11M10 20V5M16 20v-7M21 20H3" /></div>
    {:else if assessments.length === 0}
      <div class="page-pad-x"><EmptyState title={t('grades.empty_title')} body={t('grades.empty_body')} icon="M4 20V11M10 20V5M16 20v-7M21 20H3" /></div>
    {:else}
      <div class="edu-form-card">
        <div class="edu-field-label"><span class="edu-field-label-text">{t('grades.assessment')}</span>
          <select aria-label={t('grades.assessment')} class="edu-field" value={assessmentId} onchange={(e: Event) => { assessmentId = (e.target as HTMLSelectElement).value; void loadEntries(); }}>
            {#each assessments as a (a.id)}<option value={a.id} selected={a.id === assessmentId}>{a.title}{a.academicYearId && yearNames[a.academicYearId] ? ` · ${yearNames[a.academicYearId]}` : ''}</option>{/each}
          </select>
        </div>
      </div>

      <h2 class="page-section">{t('grades.result')}</h2>
      {#if !selectedAssessment}
        <div class="page-pad-x"><EmptyState title={t('grades.empty_title')} body={t('grades.empty_body')} icon="M4 20V11M10 20V5M16 20v-7M21 20H3" /></div>
      {:else if isParent}
        {#if myScore !== undefined}
          <div class="list-gap">
            <div class="edu-card">
              <span class="edu-card-head">
                <span class="edu-card-title">{selectedAssessment.title}</span>
                <span class="dash-chip dash-chip-success">{t('grades.score_label', { score: myScore, max: selectedAssessment.maxScore })}</span>
              </span>
            </div>
          </div>
        {:else}
          <div class="page-pad-x"><EmptyState title={t('grades.not_available_title')} body={t('grades.not_available_body')} icon="M4 20V11M10 20V5M16 20v-7M21 20H3" /></div>
        {/if}
      {:else}
        <div class="page-pad-x">
          <EmptyState title={selectedAssessment.title} body={t('grades.student_note', { max: selectedAssessment.maxScore })} icon="M4 20V11M10 20V5M16 20v-7M21 20H3" compact />
        </div>
      {/if}

      <h2 class="page-section">{t('grades.report_title')}</h2>
      {#if visibleReports.length === 0}
        <div class="page-pad-x"><EmptyState title={t('grades.report_title')} body={t('grades.report_empty')} icon="M4 20V11M10 20V5M16 20v-7M21 20H3" compact /></div>
      {:else}
        <div class="list-gap">
          {#each visibleReports as rc (rc.id)}
            <div class="edu-card">
              <span class="edu-card-head">
                <span class="edu-card-title">{t('grades.final_average')}{yearLabel(rc) ? ` · ${yearLabel(rc)}` : ''}</span>
                <span class="dash-chip dash-chip-success">{rc.finalAverage ?? '—'}</span>
                {#if rc.academicYearId && rc.academicYearId === activeYearId}<span class="dash-chip dash-chip-primary">{t('grades.current_year')}</span>{/if}
              </span>
              {#if rc.publishedAt}<span class="edu-card-meta"><span class="edu-meta-item">{t('grades.report_published_on', { date: rc.publishedAt.slice(0, 10) })}</span></span>{/if}
            </div>
          {/each}
        </div>
      {/if}

      {#if !isParent && recentGrades.length > 0}
        <h2 class="page-section">{t('grades.latest')}</h2>
        <div class="list-gap">
          {#each recentGrades as g (g.title)}
            <EduCard>
              <span class="edu-card-head">
                <span class="edu-card-title">{g.title}</span>
                <span class="dash-chip dash-chip-success">{t('grades.score_value', { score: g.score })}</span>
              </span>
            </EduCard>
          {/each}
        </div>
      {/if}
    {/if}
  </div>
</Page>
