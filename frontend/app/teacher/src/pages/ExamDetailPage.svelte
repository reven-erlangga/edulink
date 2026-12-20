<script lang="ts">
  import { onDestroy, onMount } from 'svelte';
  import { Page } from 'framework7-svelte';
  import PageHeader from '@edulink/mobile-core/ui/molecules/PageHeader.svelte';
  import LoadError from '@edulink/mobile-core/ui/molecules/LoadError.svelte';
  import EmptyState from '@edulink/mobile-core/ui/atoms/EmptyState.svelte';
  import {
    addExamQuestion,
    closeExam,
    deleteExam,
    deleteExamQuestion,
    getExamAttemptEvents,
    getExamAttempts,
    getExamConfigDefaults,
    getExamDetail,
    fmtDateTime,
    fmtShortDateTime,
    goTab,
    publishExam,
    type ExamDefaults,
    type ExamItem,
    type ExamMonitorAttempt,
    type ExamProctorEventItem,
  } from '@edulink/mobile-core';
  import { t } from '../lib/i18n.svelte';

  interface Props { id?: string }
  let { id = '' }: Props = $props();

  let exam = $state<ExamItem | null>(null);
  let attempts = $state<ExamMonitorAttempt[]>([]);
  let defaults = $state<ExamDefaults | null>(null);
  let loaded = $state(false);
  let failed = $state(false);
  let busy = $state(false);
  let msg = $state('');
  let msgKind = $state<'ok' | 'err'>('ok');
  let expanded = $state<string | null>(null);
  let events = $state<Record<string, ExamProctorEventItem[]>>({});
  let eventsBusy = $state('');
  let pollTimer: ReturnType<typeof setInterval> | null = null;

  // Form soal
  let qPrompt = $state('');
  let qPoints = $state('');
  let qOptions = $state<Array<{ label: string; correct: boolean }>>([
    { label: '', correct: true },
    { label: '', correct: false },
    { label: '', correct: false },
    { label: '', correct: false },
  ]);

  function eventLabel(type: string | null): string {
    if (!type) return '—';
    const key = `exam.evt_${type}`;
    const label = t(key);
    return label === key ? t('exam.evt_other') : label;
  }

  function statusLabel(status: string): string {
    if (status === 'auto_submitted') return t('exam.student_auto_submitted');
    if (status === 'submitted') return t('exam.student_submitted');
    return t('exam.student_in_progress');
  }

  function examStatusLabel(status: string): string {
    if (status === 'published') return t('exam.status_published');
    if (status === 'closed') return t('exam.status_closed');
    return t('exam.status_draft');
  }

  async function loadAttempts(): Promise<void> {
    if (!exam) return;
    try {
      attempts = await getExamAttempts(exam.id);
    } catch {
      /* polling gagal sementara: biarkan data lama */
    }
  }

  async function load(): Promise<void> {
    failed = false;
    loaded = false;
    try {
      const detail = await getExamDetail(id);
      exam = detail;
      const cfg = await getExamConfigDefaults(detail.schoolId).catch(() => null);
      defaults = cfg;
      attempts = await getExamAttempts(detail.id);
      if (pollTimer) clearInterval(pollTimer);
      const sec = Math.max(5, cfg?.heartbeatSeconds ?? 15);
      pollTimer = setInterval(() => void loadAttempts(), sec * 1000);
    } catch {
      failed = true;
    }
    loaded = true;
  }

  function setCorrect(index: number): void {
    qOptions = qOptions.map((o, i) => ({ ...o, correct: i === index }));
  }

  function addOption(): void {
    if (qOptions.length >= 6) return;
    qOptions = [...qOptions, { label: '', correct: false }];
  }

  function removeOption(index: number): void {
    if (qOptions.length <= 2) return;
    const removedCorrect = qOptions[index]?.correct;
    qOptions = qOptions.filter((_, i) => i !== index).map((o, i) => ({ ...o, correct: removedCorrect ? i === 0 : o.correct }));
  }

  async function submitQuestion(): Promise<void> {
    if (busy || !exam) return;
    msg = '';
    if (!qPrompt.trim()) {
      msg = t('exam.err_prompt');
      msgKind = 'err';
      return;
    }
    const pts = Number.parseFloat(qPoints);
    if (!Number.isFinite(pts) || pts <= 0) {
      msg = t('exam.err_points');
      msgKind = 'err';
      return;
    }
    if (qOptions.some((o) => !o.label.trim())) {
      msg = t('exam.err_option_label');
      msgKind = 'err';
      return;
    }
    if (qOptions.filter((o) => o.correct).length !== 1) {
      msg = t('exam.err_option_correct');
      msgKind = 'err';
      return;
    }
    busy = true;
    try {
      await addExamQuestion(
        exam.id,
        qPrompt.trim(),
        pts,
        qOptions.map((o) => ({ label: o.label.trim(), isCorrect: o.correct })),
      );
      msg = t('exam.question_saved');
      msgKind = 'ok';
      qPrompt = '';
      qPoints = '';
      qOptions = [
        { label: '', correct: true },
        { label: '', correct: false },
        { label: '', correct: false },
        { label: '', correct: false },
      ];
      exam = await getExamDetail(id);
      await loadAttempts();
    } catch (e) {
      msg = e instanceof Error && e.message ? e.message : t('exam.question_failed');
      msgKind = 'err';
    }
    busy = false;
  }

  async function removeQuestion(questionId: string): Promise<void> {
    if (busy || !exam) return;
    if (typeof window !== 'undefined' && !window.confirm(t('exam.confirm_delete_question'))) return;
    busy = true;
    try {
      await deleteExamQuestion(questionId);
      msg = t('exam.question_deleted');
      msgKind = 'ok';
      exam = await getExamDetail(id);
    } catch (e) {
      msg = e instanceof Error && e.message ? e.message : t('exam.question_failed');
      msgKind = 'err';
    }
    busy = false;
  }

  async function doPublish(): Promise<void> {
    if (busy || !exam) return;
    busy = true;
    msg = '';
    try {
      exam = await publishExam(exam.id);
      msg = t('exam.published_msg');
      msgKind = 'ok';
      await loadAttempts();
    } catch (e) {
      msg = e instanceof Error && e.message ? e.message : t('exam.publish_failed');
      msgKind = 'err';
    }
    busy = false;
  }

  async function doClose(): Promise<void> {
    if (busy || !exam) return;
    if (typeof window !== 'undefined' && !window.confirm(t('exam.confirm_close_exam'))) return;
    busy = true;
    msg = '';
    try {
      exam = await closeExam(exam.id);
      msg = t('exam.closed_msg');
      msgKind = 'ok';
      await loadAttempts();
    } catch (e) {
      msg = e instanceof Error && e.message ? e.message : t('exam.close_failed');
      msgKind = 'err';
    }
    busy = false;
  }

  async function doDelete(): Promise<void> {
    if (busy || !exam) return;
    if (typeof window !== 'undefined' && !window.confirm(t('exam.confirm_delete_exam'))) return;
    busy = true;
    try {
      await deleteExam(exam.id);
      goTab('/exams');
    } catch (e) {
      msg = e instanceof Error && e.message ? e.message : t('exam.delete_failed');
      msgKind = 'err';
    }
    busy = false;
  }

  async function toggleEvents(attemptId: string): Promise<void> {
    if (expanded === attemptId) {
      expanded = null;
      return;
    }
    expanded = attemptId;
    if (events[attemptId]) return;
    eventsBusy = attemptId;
    try {
      const list = await getExamAttemptEvents(attemptId);
      events = { ...events, [attemptId]: list };
    } catch {
      events = { ...events, [attemptId]: [] };
    }
    eventsBusy = '';
  }

  onMount(() => void load());
  onDestroy(() => {
    if (pollTimer) clearInterval(pollTimer);
  });
</script>

<Page>
  <PageHeader
    title={exam?.title ?? t('exam.detail_title')}
    subtitle={exam ? `${exam.className}${exam.subjectName ? ` · ${exam.subjectName}` : ''} · ${t('exam.detail_subtitle')}` : t('exam.detail_subtitle')}
    backHref="/exams"
  />

  <div class="page-body exam-page">
    {#if !loaded}
      <div class="list-gap" aria-busy="true" aria-label={t('common.loading')}>
        <div class="edu-skeleton" style="height:140px"></div>
        <div class="edu-skeleton" style="height:200px"></div>
      </div>
    {:else if failed || !exam}
      <LoadError message={t('exam.detail_failed')} onRetry={() => void load()} />
    {:else}
      {#if msg}
        <div class={`edu-banner ${msgKind === 'err' ? 'edu-banner-error' : ''}`} role={msgKind === 'err' ? 'alert' : 'status'}>
          <span class="edu-banner-dot" aria-hidden="true"></span><span>{msg}</span>
        </div>
      {/if}

      <section class="exam-info-card">
        <div class="exam-info-head">
          <span class={`dash-chip ${exam.status === 'published' ? 'dash-chip-success' : exam.status === 'closed' ? 'dash-chip-neutral' : 'dash-chip-warn'}`}>
            {examStatusLabel(exam.status)}
          </span>
          <span class="dash-chip">{t('exam.q_count', { count: exam.questionCount })}</span>
          <span class="dash-chip">{t('exam.points', { points: exam.totalPoints })}</span>
        </div>
        {#if exam.description}<p class="exam-desc">{exam.description}</p>{/if}
        <dl class="sched-detail-list">
          <div><dt>{t('exam.field_start')}</dt><dd>{fmtDateTime(exam.startAt)}</dd></div>
          <div><dt>{t('exam.field_end')}</dt><dd>{fmtDateTime(exam.endAt)}</dd></div>
          <div><dt>{t('exam.field_duration')}</dt><dd>{exam.durationMinutes}</dd></div>
          <div><dt>{t('exam.field_max_violations_short')}</dt><dd>{exam.maxViolations === 0 ? t('exam.log_only') : exam.maxViolations}</dd></div>
        </dl>
        <div class="exam-flags">
          {#if exam.proctoringEnabled}
            <span class="dash-chip dash-chip-success">{t('exam.flag_proctor')}</span>
            {#if exam.tabSwitchDetection}<span class="dash-chip">{t('exam.flag_tab')}</span>{/if}
            {#if exam.fullscreenRequired}<span class="dash-chip">{t('exam.flag_fullscreen')}</span>{/if}
            {#if exam.blockCopyPaste}<span class="dash-chip">{t('exam.flag_copy')}</span>{/if}
          {:else}
            <span class="dash-chip dash-chip-neutral">{t('exam.flag_no_proctor')}</span>
          {/if}
          {#if exam.shuffleQuestions}<span class="dash-chip">{t('exam.field_shuffle_q')}</span>{/if}
          {#if exam.shuffleOptions}<span class="dash-chip">{t('exam.field_shuffle_o')}</span>{/if}
        </div>

        <div class="form-actions exam-actions">
          {#if exam.status === 'draft'}
            <button type="button" class="edu-btn-primary" disabled={busy || exam.questionCount === 0} onclick={() => void doPublish()}>
              {busy ? t('exam.publishing') : t('exam.publish')}
            </button>
            <button type="button" class="edu-btn-outline-danger" disabled={busy} onclick={() => void doDelete()}>
              {t('exam.delete_exam')}
            </button>
          {:else if exam.status === 'published'}
            <button type="button" class="edu-btn-outline-danger" disabled={busy} onclick={() => void doClose()}>
              {busy ? t('exam.closing') : t('exam.close')}
            </button>
          {/if}
        </div>
      </section>

      {#if exam.status === 'draft'}
        <h2 class="page-section">{t('exam.add_question')}</h2>
        <div class="edu-form-card edu-form-stack exam-form">
          <label class="edu-field-label">{t('exam.question_prompt')}
            <textarea class="edu-field" rows="3" bind:value={qPrompt} placeholder={t('exam.question_prompt')}></textarea>
          </label>
          <label class="edu-field-label">{t('exam.question_points')}
            <input class="edu-field" type="number" min="0.5" step="0.5" bind:value={qPoints} placeholder="1" />
          </label>
          <p class="edu-form-hint">{t('exam.correct_hint')}</p>
          <div class="exam-options-editor">
            {#each qOptions as opt, idx (idx)}
              <div class="exam-option-row">
                <label class="exam-correct-pick" title={t('exam.option_correct')}>
                  <input type="radio" name="exam-correct-option" checked={opt.correct} onchange={() => setCorrect(idx)} aria-label={`${t('exam.option_correct')} ${idx + 1}`} />
                </label>
                <input class="edu-field" type="text" bind:value={opt.label} placeholder={t('exam.option_label', { n: idx + 1 })} aria-label={t('exam.option_label', { n: idx + 1 })} />
                <button type="button" class="exam-option-remove" disabled={qOptions.length <= 2} onclick={() => removeOption(idx)} aria-label={t('exam.remove_option')}>×</button>
              </div>
            {/each}
          </div>
          <button type="button" class="edu-btn-outline" disabled={qOptions.length >= 6} onclick={addOption}>{t('exam.add_option')}</button>
          <button type="button" class="edu-btn-primary" disabled={busy} onclick={() => void submitQuestion()}>
            {busy ? t('exam.saving') : t('exam.save_question')}
          </button>
        </div>
      {/if}

      <h2 class="page-section">{t('exam.questions_title')} ({exam.questions.length})</h2>
      {#if exam.questions.length === 0}
        <div class="page-pad-x">
          <EmptyState title={t('exam.no_questions_title')} body={t('exam.no_questions')} icon="M9 11l3 3 8-8M20 12v6a2 2 0 0 1-2 2H6a2 2 0 0 1-2-2V6a2 2 0 0 1 2-2h9" />
        </div>
      {:else}
        <div class="list-gap">
          {#each exam.questions as q, idx (q.id)}
            <div class="simple-card exam-question-card">
              <div class="dash-card-head">
                <span class="dash-card-title" style="font-size:13.5px">{idx + 1}. {q.prompt}</span>
                <span class="dash-chip">{q.points} {t('exam.point_unit')}</span>
              </div>
              <ul class="exam-option-list">
                {#each q.options as o (o.id)}
                  <li class:correct={o.isCorrect}>
                    <span aria-hidden="true">{o.isCorrect ? '✓' : '○'}</span> {o.label}
                  </li>
                {/each}
              </ul>
              {#if exam.status === 'draft'}
                <button type="button" class="edu-btn-outline-danger exam-small-btn" disabled={busy} onclick={() => void removeQuestion(q.id)}>
                  {t('exam.delete')}
                </button>
              {/if}
            </div>
          {/each}
        </div>
      {/if}

      <h2 class="page-section">{t('exam.monitor_title')} ({attempts.length})</h2>
      <p class="edu-form-hint" style="margin:-6px 16px 8px">
        {t('exam.monitor_hint', { seconds: Math.max(5, defaults?.heartbeatSeconds ?? 15) })}
      </p>
      {#if attempts.length === 0}
        <div class="page-pad-x">
          <EmptyState title={t('exam.no_attempts_title')} body={t('exam.no_attempts')} icon="M4 6h16M4 12h16M4 18h10" />
        </div>
      {:else}
        <div class="list-gap">
          {#each attempts as a (a.attemptId)}
            <div class="simple-card exam-attempt-card">
              <div class="dash-card-head">
                <span class="dash-card-title" style="font-size:14px">{a.studentName}</span>
                <span class={`dash-chip ${a.status === 'in_progress' ? 'dash-chip-warn' : a.status === 'auto_submitted' ? 'dash-chip-danger' : 'dash-chip-success'}`}>
                  {statusLabel(a.status)}
                </span>
              </div>
              <div class="edu-card-meta">
                <span class="edu-meta-item">NIS {a.nis}</span>
                {#if a.score !== null && a.maxScore !== null}
                  <span class="edu-meta-item">{t('exam.score_label', { score: a.score, max: a.maxScore })}</span>
                {/if}
                <span class="edu-meta-item">{t('exam.event_count', { count: a.eventCount })}</span>
              </div>
              {#if a.violationCount > 0 || a.maxViolations > 0}
                <div class="exam-attempt-violations">
                  <span class={`dash-chip ${a.violationCount >= a.maxViolations && a.maxViolations > 0 ? 'dash-chip-danger' : a.violationCount > 0 ? 'dash-chip-warn' : 'dash-chip-neutral'}`}>
                    {t('exam.violations', { count: a.violationCount, max: a.maxViolations })}
                  </span>
                  {#if a.lastEventType}
                    <span class="exam-last-event">{t('exam.last_event', { event: eventLabel(a.lastEventType) })} · {fmtShortDateTime(a.lastEventAt)}</span>
                  {/if}
                </div>
              {/if}
              {#if a.submitReason}
                <p class="edu-form-hint" style="margin:6px 0 0">
                  {a.submitReason === 'violation_limit' ? t('exam.reason_violation_limit') : a.submitReason === 'time_expired' ? t('exam.reason_time_expired') : t('exam.reason_manual')}
                </p>
              {/if}
              <div class="form-actions" style="margin-top:8px">
                <button type="button" class="edu-btn-outline exam-small-btn" onclick={() => void toggleEvents(a.attemptId)}>
                  {expanded === a.attemptId ? t('exam.events_hide') : t('exam.events_show')}
                </button>
              </div>
              {#if expanded === a.attemptId}
                <div class="exam-event-list" aria-live="polite">
                  {#if eventsBusy === a.attemptId && !events[a.attemptId]}
                    <p class="edu-form-hint">{t('common.loading')}</p>
                  {:else if (events[a.attemptId] ?? []).length === 0}
                    <p class="edu-form-hint">{t('exam.events_empty')}</p>
                  {:else}
                    {#each events[a.attemptId] as ev (ev.id)}
                      <div class="exam-event-row">
                        <span class={`dash-chip ${ev.counted ? 'dash-chip-danger' : 'dash-chip-neutral'}`}>{ev.counted ? t('exam.evt_counted') : t('exam.evt_logged')}</span>
                        <span class="exam-event-label">{eventLabel(ev.eventType)}</span>
                        <span class="exam-event-time">{fmtShortDateTime(ev.occurredAt)}</span>
                      </div>
                    {/each}
                  {/if}
                </div>
              {/if}
            </div>
          {/each}
        </div>
      {/if}
    {/if}
  </div>
</Page>
