<script lang="ts">
  import { onMount } from 'svelte';
  import { Page } from 'framework7-svelte';
  import { fmtShortDateTime, gql } from '@edulink/mobile-core';
  import PageHeader from '@edulink/mobile-core/ui/molecules/PageHeader.svelte';
  import EmptyState from '@edulink/mobile-core/ui/atoms/EmptyState.svelte';
  import LoadError from '@edulink/mobile-core/ui/molecules/LoadError.svelte';
  import { CONFIG } from '../lib/config';
  import { getAssignments, type AssignmentItem } from '../lib/data';
  import { t } from '../lib/i18n.svelte';

  interface Props { id?: string }
  let { id = '' }: Props = $props();

  interface Submission { id: string; assignmentId: string; studentId: string; studentName: string | null; content: string | null; attachmentUrl: string | null; score: number | null; feedback: string | null; late: boolean; submittedAt: string; gradedAt: string | null }

  let assignment = $state<AssignmentItem | null>(null);
  let submissions = $state<Submission[]>([]);
  let loaded = $state(false);
  let failed = $state(false);
  let msg = $state('');
  let msgKind = $state<'ok' | 'err'>('ok');
  let busyId = $state('');
  let scoreDraft = $state<Record<string, string>>({});
  let feedbackDraft = $state<Record<string, string>>({});

  async function load(): Promise<void> {
    failed = false;
    loaded = false;
    try {
      const [asg, subs] = await Promise.all([
        getAssignments(),
        gql<{ assignmentSubmissions: Submission[] }>(
          CONFIG as never,
          `query($id: ID!) { assignmentSubmissions(assignmentId: $id) { id assignmentId studentId studentName content attachmentUrl score feedback late submittedAt gradedAt } }`,
          { id },
        ),
      ]);
      assignment = asg.find((a) => a.id === id) ?? null;
      if (!assignment) throw new Error('not found');
      submissions = subs.assignmentSubmissions ?? [];
      const sd: Record<string, string> = {};
      const fd: Record<string, string> = {};
      for (const s of submissions) {
        sd[s.id] = s.score !== null ? String(s.score) : '';
        fd[s.id] = s.feedback ?? '';
      }
      scoreDraft = sd;
      feedbackDraft = fd;
    } catch {
      failed = true;
    }
    loaded = true;
  }

  async function grade(sub: Submission): Promise<void> {
    if (!assignment) return;
    msg = '';
    const raw = String(scoreDraft[sub.id] ?? '').trim();
    const value = Number(raw.replace(',', '.'));
    if (raw === '' || Number.isNaN(value) || value < 0 || value > assignment.maxScore) {
      msg = t('asgdetail.err_score', { max: assignment.maxScore });
      msgKind = 'err';
      return;
    }
    busyId = sub.id;
    try {
      await gql(
        CONFIG as never,
        `mutation($sid: ID!, $sc: Float!, $fb: String) { gradeSubmission(submissionId: $sid, score: $sc, feedback: $fb) { id score feedback gradedAt } }`,
        { sid: sub.id, sc: value, fb: (feedbackDraft[sub.id] ?? '').trim() || null },
      );
      msg = t('asgdetail.notice_saved', { name: sub.studentName ?? t('asgdetail.student_fallback') });
      msgKind = 'ok';
      await load();
    } catch (e) {
      msg = e instanceof Error ? e.message : t('asgdetail.err_save');
      msgKind = 'err';
    }
    busyId = '';
  }

  onMount(() => void load());
</script>

<Page>
  <PageHeader title={assignment?.title ?? t('asgdetail.title_fallback')} subtitle={assignment ? t('asgdetail.max_due', { max: assignment.maxScore, due: fmtShortDateTime(assignment.dueAt) }) : t('asgdetail.subtitle_class')} backHref="/assignments" />

  <div style="padding-bottom:132px">
    {#if failed}
      <LoadError message={t('asgdetail.err_load')} onRetry={load} />
    {:else if !loaded}
      <div style="margin:16px" aria-busy="true"><div class="edu-skeleton" style="height:140px"></div></div>
    {:else if assignment}
      {#if msg}
        <div class="edu-banner {msgKind === 'err' ? 'edu-banner-error' : 'edu-banner-ok'}" role="status">
          <span class="edu-banner-dot" aria-hidden="true"></span><span>{msg}</span>
        </div>
      {/if}

      <section class="sched-detail" aria-label={t('asgdetail.info_label')}>
        <span class="sched-detail-badge">{t('asgdetail.badge')}</span>
        <h2 class="sched-detail-title">{assignment.title}</h2>
        {#if assignment.description}<p class="sched-detail-sub" style="margin-top:8px">{assignment.description}</p>{/if}
        <dl class="sched-detail-list">
          <div><dt>{t('asgdetail.max_score')}</dt><dd>{assignment.maxScore}</dd></div>
          <div><dt>{t('asgdetail.due')}</dt><dd>{fmtShortDateTime(assignment.dueAt)}</dd></div>
          <div><dt>{t('asgdetail.submissions')}</dt><dd>{t('asgdetail.submissions_count', { count: submissions.length })}</dd></div>
        </dl>
      </section>

      <h2 class="page-section">{t('asgdetail.list')}</h2>
      {#if submissions.length === 0}
        <div class="page-pad-x"><EmptyState title={t('asgdetail.empty_title')} body={t('asgdetail.empty_body')} icon="M4 6h16M4 12h16M4 18h10" /></div>
      {:else}
        <div class="list-gap">
          {#each submissions as sub (sub.id)}
            <div class="simple-card">
              <div class="dash-card-head">
                <span class="dash-card-title" style="font-size:14px">{sub.studentName ?? t('asgdetail.student_fallback')}</span>
                {#if sub.late}<span class="dash-chip dash-chip-warn">{t('asgdetail.late')}</span>{/if}
                <span class={`dash-chip ${sub.gradedAt ? 'dash-chip-success' : 'dash-chip-neutral'}`}>{sub.gradedAt ? t('asgdetail.score_chip', { score: sub.score ?? '—' }) : t('asgdetail.ungraded')}</span>
              </div>
              <div class="dash-card-meta">
                <span class="dash-meta-item">{t('asgdetail.submitted_at', { at: fmtShortDateTime(sub.submittedAt) })}</span>
                {#if sub.attachmentUrl}<a class="edu-btn-outline" href={sub.attachmentUrl} target="_blank" rel="noopener">{t('asgdetail.attachment')}</a>{/if}
              </div>
              {#if sub.content}<p class="muted-note" style="margin:8px 0 0">{sub.content}</p>{/if}
              <div class="inline-form-row" style="margin-top:10px">
                <label class="edu-field-label">{t('asgdetail.score')}
                  <input class="edu-field" type="number" inputmode="decimal" min="0" max={assignment.maxScore} step="0.1" bind:value={scoreDraft[sub.id]} placeholder={`0–${assignment.maxScore}`} />
                </label>
                <label class="edu-field-label">{t('asgdetail.feedback')}
                  <input class="edu-field" type="text" bind:value={feedbackDraft[sub.id]} placeholder={t('asgdetail.feedback_ph')} />
                </label>
              </div>
              <div class="form-actions" style="margin-top:10px">
                <button type="button" class="edu-btn-primary" disabled={busyId === sub.id} onclick={() => void grade(sub)}>
                  {busyId === sub.id ? t('asgdetail.saving') : t('asgdetail.save_score')}
                </button>
              </div>
            </div>
          {/each}
        </div>
      {/if}
    {:else}
      <div class="page-pad-x"><EmptyState title={t('asgdetail.not_found_title')} body={t('asgdetail.not_found_body')} icon="M4 6h16M4 12h16M4 18h10" /></div>
    {/if}
  </div>
</Page>
