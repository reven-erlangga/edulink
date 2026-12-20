<script lang="ts">
  import { onMount } from 'svelte';
  import { Page } from 'framework7-svelte';
  import PageHeader from '@edulink/mobile-core/ui/molecules/PageHeader.svelte';
  import EmptyState from '@edulink/mobile-core/ui/atoms/EmptyState.svelte';
  import LoadError from '@edulink/mobile-core/ui/molecules/LoadError.svelte';
  import { tabLink, type MyExamItem } from '@edulink/mobile-core';
  import { getMyExams } from '@edulink/mobile-core';
  import { getMe, resolveEducationRole } from '../lib/data';
  import { t } from '../lib/i18n.svelte';

  let exams = $state<MyExamItem[]>([]);
  let loaded = $state(false);
  let failed = $state(false);
  let studentOnly = $state(false);

  function fmtDateTime(iso: string | null): string {
    if (!iso) return '—';
    const d = new Date(iso);
    if (Number.isNaN(d.getTime())) return iso;
    return new Intl.DateTimeFormat('id-ID', { dateStyle: 'medium', timeStyle: 'short' }).format(d);
  }

  function phaseLabel(phase: string): string {
    if (phase === 'open') return t('exam.phase_open');
    if (phase === 'upcoming') return t('exam.phase_upcoming');
    return t('exam.phase_closed');
  }

  function attemptLabel(status: string | null): string {
    if (status === 'auto_submitted') return t('exam.status_auto_submitted');
    if (status === 'submitted') return t('exam.status_submitted');
    if (status === 'in_progress') return t('exam.status_in_progress');
    return '';
  }

  async function load(): Promise<void> {
    failed = false;
    loaded = false;
    try {
      const me = await getMe().catch(() => null);
      if (resolveEducationRole(me) === 'parent') {
        studentOnly = true;
        loaded = true;
        return;
      }
      exams = await getMyExams();
    } catch {
      failed = true;
    }
    loaded = true;
  }

  onMount(() => void load());
</script>

<Page>
  <PageHeader title={t('exam.title')} subtitle={t('exam.subtitle_student')} backHref="/" />
  <div class="page-body exam-page" style="padding-bottom:48px">
    {#if !loaded}
      <div class="list-gap" aria-busy="true" aria-label={t('common.loading')}>
        <div class="edu-skeleton" style="height:110px"></div>
        <div class="edu-skeleton" style="height:110px"></div>
      </div>
    {:else if failed}
      <LoadError message={t('exam.load_failed')} onRetry={() => void load()} />
    {:else if studentOnly}
      <div class="page-pad-x">
        <EmptyState title={t('exam.student_only_title')} body={t('exam.student_only_body')} icon="M9 11l3 3 8-8M20 12v6a2 2 0 0 1-2 2H6a2 2 0 0 1-2-2V6a2 2 0 0 1 2-2h9" />
      </div>
    {:else if exams.length === 0}
      <div class="page-pad-x">
        <EmptyState title={t('exam.empty_title')} body={t('exam.empty_body_student')} icon="M9 11l3 3 8-8M20 12v6a2 2 0 0 1-2 2H6a2 2 0 0 1-2-2V6a2 2 0 0 1 2-2h9" />
      </div>
    {:else}
      <div class="list-gap">
        {#each exams as ex (ex.id)}
          <a class="prevent-router edu-card exam-card" href={`/exams/${ex.id}`} onclick={(e: Event) => tabLink(e, `/exams/${ex.id}`)}>
            <span class="edu-card-head">
              <span class="edu-card-title">{ex.title}</span>
              <span class={`dash-chip ${ex.phase === 'open' ? 'dash-chip-success' : ex.phase === 'upcoming' ? 'dash-chip-warn' : 'dash-chip-neutral'}`}>
                {phaseLabel(ex.phase)}
              </span>
            </span>
            <span class="edu-card-meta">
              <span class="edu-meta-item">{ex.className}</span>
              {#if ex.subjectName}<span class="edu-meta-item">{ex.subjectName}</span>{/if}
              <span class="edu-meta-item">{ex.durationMinutes} {t('exam.minute_unit')}</span>
              <span class="edu-meta-item">{fmtDateTime(ex.startAt)} – {fmtDateTime(ex.endAt)}</span>
            </span>
            <span class="exam-card-stats">
              {#if ex.attemptStatus}
                <span class={`dash-chip ${ex.attemptStatus === 'in_progress' ? 'dash-chip-warn' : 'dash-chip-success'}`}>{attemptLabel(ex.attemptStatus)}</span>
              {/if}
              {#if ex.score !== null && ex.maxScore !== null}
                <span class="dash-chip dash-chip-primary">{t('exam.score_label', { score: ex.score, max: ex.maxScore })}</span>
              {/if}
              {#if ex.proctoringEnabled}
                <span class="dash-chip">{t('exam.proctor_badge')}</span>
              {/if}
            </span>
          </a>
        {/each}
      </div>
    {/if}
  </div>
</Page>
