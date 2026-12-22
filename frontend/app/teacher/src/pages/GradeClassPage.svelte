<script lang="ts">
  import { onMount } from 'svelte';
  import { Page, Progressbar } from 'framework7-svelte';
  import { gql, initialsOf } from '@edulink/mobile-core';
  import PageHeader from '@edulink/mobile-core/ui/molecules/PageHeader.svelte';
  import EmptyState from '@edulink/mobile-core/ui/atoms/EmptyState.svelte';
  import LoadError from '@edulink/mobile-core/ui/molecules/LoadError.svelte';
  import { tabLink } from '@edulink/mobile-core';
  import { CONFIG } from '../lib/config';
  import { getClasses, getDefaultPassingGrade, getRoster, type RosterItem } from '../lib/data';
  import { t } from '../lib/i18n.svelte';

  interface Props { classId?: string }
  let { classId = '' }: Props = $props();

  interface Assessment { id: string; title: string; maxScore: number; category?: string | null }

  const PAGE_SIZE = 3;

  let className = $state(t('gradeclass.title_fallback'));
  let assessments = $state<Assessment[]>([]);
  let assessmentId = $state('');
  let roster = $state<RosterItem[]>([]);
  let scores = $state<Record<string, number | undefined>>({});
  let kkm = $state(70);
  let loaded = $state(false);
  let failed = $state(false);
  let loadingMore = $state(false);
  let visibleCount = $state(PAGE_SIZE);
  let sentinel: HTMLDivElement | undefined = $state(undefined);
  let creatingRemedial = $state(false);
  let msg = $state('');
  let msgKind = $state<'ok' | 'err'>('ok');

  const current = $derived(assessments.find((a) => a.id === assessmentId) ?? null);
  const maxScore = $derived(current?.maxScore ?? 100);
  const visibleRoster = $derived(roster.slice(0, visibleCount));
  const gradedCount = $derived(roster.filter((s) => scores[s.id] !== undefined).length);
  const remedialCount = $derived(roster.filter((s) => scores[s.id] !== undefined && (scores[s.id] as number) < kkm).length);

  async function loadGrades(): Promise<void> {
    scores = {};
    if (!assessmentId) return;
    const data = await gql<{ grades: Array<{ studentId: string; score: number }> }>(
      CONFIG as never,
      `query($a: ID!) { grades(assessmentId: $a) { studentId score } }`,
      { a: assessmentId },
    );
    const next: Record<string, number | undefined> = {};
    for (const g of data.grades ?? []) next[g.studentId] = Number(g.score);
    scores = next;
  }

  async function loadAssessments(): Promise<void> {
    const aRes = await gql<{ assessments: Assessment[] }>(
      CONFIG as never,
      `query($c: ID!) { assessments(classId: $c) { id title maxScore category } }`,
      { c: classId },
    );
    assessments = aRes.assessments ?? [];
  }

  async function load(): Promise<void> {
    failed = false;
    loaded = false;
    try {
      const [classes, passing] = await Promise.all([
        getClasses(),
        getDefaultPassingGrade(kkm),
      ]);
      kkm = passing;
      className = classes.find((c) => c.id === classId)?.name ?? t('gradeclass.title_fallback');
      await loadAssessments();
      assessmentId = assessments[0]?.id ?? '';
      roster = await getRoster(classId);
      await loadGrades();
    } catch {
      failed = true;
    }
    loaded = true;
  }

  function loadMore(): void {
    if (loadingMore || visibleCount >= roster.length) return;
    loadingMore = true;
    window.setTimeout(() => {
      visibleCount = Math.min(roster.length, visibleCount + PAGE_SIZE);
      loadingMore = false;
    }, 300);
  }

  $effect(() => {
    const el = sentinel;
    visibleCount;
    roster.length;
    if (!el || typeof IntersectionObserver === 'undefined') return;
    const io = new IntersectionObserver(
      (entries) => {
        if (entries.some((en) => en.isIntersecting)) loadMore();
      },
      { rootMargin: '120px' },
    );
    io.observe(el);
    return () => io.disconnect();
  });

  onMount(() => void load());

  async function pickAssessment(id: string): Promise<void> {
    assessmentId = id;
    visibleCount = PAGE_SIZE;
    msg = '';
    try {
      await loadGrades();
    } catch {
      msg = t('gradeclass.err_grades');
      msgKind = 'err';
    }
  }

  async function buatRemedial(): Promise<void> {
    if (!assessmentId || creatingRemedial) return;
    creatingRemedial = true;
    msg = '';
    try {
      const res = await gql<{ createRemedial: { id: string; title?: string | null; maxScore?: number } | null }>(
        CONFIG as never,
        `mutation($a: ID!) { createRemedial(assessmentId: $a) { id title maxScore } }`,
        { a: assessmentId },
      );
      if (!res.createRemedial) throw new Error('gagal');
      await loadAssessments();
      assessmentId = res.createRemedial.id;
      visibleCount = PAGE_SIZE;
      await loadGrades();
      msg = t('gradeclass.notice_remedial', { title: res.createRemedial.title ?? '' });
      msgKind = 'ok';
    } catch (e) {
      msg = e instanceof Error ? e.message : t('gradeclass.err_remedial');
      msgKind = 'err';
    }
    creatingRemedial = false;
  }
</script>

<Page>
  <PageHeader title={className} subtitle={t('gradeclass.subtitle')} backHref="/grades" />

  <div style="padding-bottom:132px">
    {#if failed}
      <LoadError message={t('gradeclass.err_load')} onRetry={load} />
    {/if}

    {#if msg}
      <div class="edu-banner {msgKind === 'err' ? 'edu-banner-error' : 'edu-banner-ok'}" role="status">
        <span class="edu-banner-dot" aria-hidden="true"></span><span>{msg}</span>
      </div>
    {/if}

    {#if !loaded}
      <div class="dash-list" style="margin:16px" aria-busy="true" aria-label={t('gradeclass.loading')}>
        <div class="edu-skeleton" style="height:92px"></div>
        <div class="edu-skeleton" style="height:76px"></div>
        <div class="edu-skeleton" style="height:76px"></div>
      </div>
    {:else if !failed && assessments.length === 0}
      <div class="page-pad-x">
        <EmptyState title={t('gradeclass.empty_title')} body={t('gradeclass.empty_body')} icon="M4 20V11M10 20V5M16 20v-7M21 20H3" />
        <a class="prevent-router edu-btn-outline" style="margin-top:8px" href={`/grades/new`} onclick={(e: Event) => tabLink(e, '/grades/new')}>{t('gradeclass.create')}</a>
      </div>
    {:else if assessments.length > 0}
      {#if assessments.length > 1}
        <div class="dash-chips" style="margin:12px 16px 0">
          {#each assessments as a (a.id)}
            <button
              type="button"
              class="dash-pick"
              class:active={assessmentId === a.id}
              aria-pressed={assessmentId === a.id}
              onclick={() => void pickAssessment(a.id)}
            >{a.title}</button>
          {/each}
        </div>
      {/if}

      <section class="grade-summary" aria-label={t('gradeclass.progress_label')}>
        <div class="grade-summary-head">
          <span>{current?.title ?? t('gradeclass.assessment_fallback')}</span>
          <strong>{t('gradeclass.of_students', { graded: gradedCount, total: roster.length })}</strong>
        </div>
        <Progressbar progress={roster.length ? Math.round((gradedCount / roster.length) * 100) : 0} />
        <p class="grade-summary-sub">
          {t('gradeclass.summary_sub', { kkm, max: maxScore, graded: gradedCount, pending: roster.length - gradedCount })}
        </p>
        <div class="form-actions">
          <a
            class="prevent-router edu-btn-outline"
            href={`/grades/input?classId=${classId}&assessment=${assessmentId}`}
            onclick={(e: Event) => tabLink(e, `/grades/input?classId=${classId}&assessment=${assessmentId}`)}
          >{t('gradeclass.enter_scores')}</a>
          {#if current?.category !== 'remedial' && remedialCount > 0 && gradedCount > 0}
            <button type="button" class="edu-btn-outline" disabled={creatingRemedial} onclick={() => void buatRemedial()}>
              {creatingRemedial ? t('gradeclass.creating_remedial') : t('gradeclass.create_remedial', { count: remedialCount })}
            </button>
          {/if}
        </div>
      </section>

      <h2 class="page-section">{t('gradeclass.list')}</h2>
      {#if roster.length === 0}
        <div class="page-pad-x"><EmptyState title={t('gradeclass.roster_empty_title')} body={t('gradeclass.roster_empty_body')} icon="M16 11a4 4 0 1 0-4-4 4 4 0 0 0 4 4zm-8 0a4 4 0 1 0-4-4 4 4 0 0 0 4 4zm0 2c-2.7 0-8 1.3-8 4v3h8v-3c0-1.2.6-2.2 1.6-3-.5-.1-1.1-.1-1.6-.1zm8 0c-2.7 0-8 1.3-8 4v3h16v-3c0-2.7-5.3-4-8-4z" /></div>
      {:else}
        <div class="grade-student-list">
          {#each visibleRoster as s (s.id)}
            <a class="prevent-router grade-student-card grade-student-link" href={`/students/${s.id}`} onclick={(e: Event) => tabLink(e, `/students/${s.id}`)}>
              <span class="grade-student-avatar" aria-hidden="true">{initialsOf(s.fullName)}</span>
              <span class="grade-student-who">
                <span class="grade-student-name">{s.fullName}</span>
                <span class="grade-student-nis">NIS {s.nis}</span>
              </span>
              {#if scores[s.id] !== undefined}
                <span class="grade-status" data-state={(scores[s.id] as number) < kkm ? 'remedial' : 'graded'}>
                  <strong>{scores[s.id]}<small>/{maxScore}</small></strong>
                  <small>{(scores[s.id] as number) < kkm ? t('gradeclass.remedial') : t('gradeclass.passed')}</small>
                </span>
              {:else}
                <span class="grade-status" data-state="pending">
                  <strong>—</strong>
                  <small>{t('gradeclass.ungraded')}</small>
                </span>
              {/if}
            </a>
          {/each}
          <div bind:this={sentinel} class="grade-sentinel" aria-live="polite">
            {#if loadingMore}
              {t('gradeclass.loading_more')}
            {:else if visibleCount < roster.length}
              {t('gradeclass.scroll_more')}
            {:else}
              {t('gradeclass.all_shown', { count: roster.length })}
            {/if}
          </div>
        </div>
      {/if}
    {/if}
  </div>
</Page>
