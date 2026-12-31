<script lang="ts">
  import { onDestroy, onMount } from 'svelte';
  import { Page } from 'framework7-svelte';
  import PageHeader from '@edulink/mobile-core/ui/molecules/PageHeader.svelte';
  import EmptyState from '@edulink/mobile-core/ui/atoms/EmptyState.svelte';
  import LoadError from '@edulink/mobile-core/ui/molecules/LoadError.svelte';
  import {
    ApiError,
    canRetry,
    examAnswerQueue,
    retryBackoffMs,
    exitExamFullscreen,
    getExamAttempt,
    getExamAttemptStatus,
    getMyExam,
    isExamFullscreen,
    portalToBody,
    proctorEventKey,
    recordExamProctorEvent,
    recordExamProctorEventKeepalive,
    requestExamFullscreen,
    saveExamAnswer,
    startExamAttempt,
    startExamProctor,
    submitExamAttempt,
    tabLink,
    type ExamAttempt,
    type ExamAttemptStatus,
    type ExamProctorHandle,
    type ExamProctorResult,
    type MyExamItem,
  } from '@edulink/mobile-core';
  import { t } from '../lib/i18n.svelte';

  interface Props {
    examId?: string;
    f7route?: { params?: Record<string, string> };
  }
  let { examId = '', f7route }: Props = $props();
  const eid = $derived(examId || f7route?.params?.examId || '');

  let loading = $state(true);
  let failed = $state(false);
  let errorMsg = $state('');
  let exam = $state<MyExamItem | null>(null);
  let attempt = $state<ExamAttempt | null>(null);
  let status = $state<ExamAttemptStatus | null>(null);
  let resultAttempt = $state<ExamAttempt | null>(null);
  let phase = $state<'intro' | 'taking' | 'result'>('intro');
  let starting = $state(false);
  let submitting = $state(false);
  let showSubmitConfirm = $state(false);
  let currentIndex = $state(0);
  let selected = $state<Record<string, string | null>>({});
  let saveState = $state<'idle' | 'saving' | 'saved' | 'error' | 'queued'>('idle');
  let saveError = $state('');
  let remaining = $state(0);
  let serverOffsetMs = $state(0);
  let fullscreenActive = $state(false);
  let warning = $state<{
    reason: string;
    message: string;
    violationCount: number;
    maxViolations: number;
    remainingWarnings: number;
    needFullscreen: boolean;
  } | null>(null);
  let syncBusy = $state(false);

  let proctor: ExamProctorHandle | null = null;
  let tickTimer: ReturnType<typeof setInterval> | null = null;
  let heartbeatTimer: ReturnType<typeof setInterval> | null = null;
  let timeUpTriggered = false;
  let disposed = false;

  const questions = $derived(attempt?.questions ?? []);
  const currentQuestion = $derived(questions[currentIndex] ?? null);
  const questionCount = $derived(questions.length);
  const answeredCount = $derived(questions.filter((q) => Boolean(selected[q.id])).length);
  const unansweredCount = $derived(Math.max(0, questionCount - answeredCount));
  const selectedOptionId = $derived(currentQuestion ? selected[currentQuestion.id] ?? null : null);
  const timerText = $derived(formatTimer(remaining));
  const timerUrgent = $derived(remaining <= 60);
  const isTaking = $derived(phase === 'taking' && attempt?.status === 'in_progress');
  const showFullscreenPrompt = $derived(isTaking && Boolean(attempt?.fullscreenRequired) && !fullscreenActive);
  const progressPct = $derived(questionCount > 0 ? Math.round(((currentIndex + 1) / questionCount) * 100) : 0);

  function formatTimer(sec: number): string {
    const s = Math.max(0, Math.floor(sec));
    const h = Math.floor(s / 3600);
    const m = Math.floor((s % 3600) / 60);
    const r = s % 60;
    const pad = (n: number) => String(n).padStart(2, '0');
    return h > 0 ? `${pad(h)}:${pad(m)}:${pad(r)}` : `${pad(m)}:${pad(r)}`;
  }

  function fmtDateTime(iso: string | null): string {
    if (!iso) return '—';
    const d = new Date(iso);
    if (Number.isNaN(d.getTime())) return iso;
    return new Intl.DateTimeFormat('id-ID', { dateStyle: 'medium', timeStyle: 'short' }).format(d);
  }

  function examError(e: unknown): string {
    if (e instanceof ApiError) {
      if (e.code === 'NOT_OPEN') return t('exam.err_not_open');
      if (e.code === 'CLOSED') return t('exam.err_closed');
      if (e.code === 'PERMISSION_DENIED') return t('exam.err_not_enrolled');
      if (e.code === 'UNAUTHENTICATED' || e.code === 'TOKEN_EXPIRED' || e.code === 'TOKEN_INVALID') return t('exam.err_session');
      if (e.code === 'NETWORK' || e.code === 'HTTP_ERROR') return t('common.check_connection');
      if (e.message) return e.message;
    }
    return t('exam.err_generic');
  }

  function eventLabel(type: string): string {
    const key = `exam.evt_${proctorEventKey(type)}`;
    const label = t(key);
    return label === key ? t('exam.evt_other') : label;
  }

  function clearTimers(): void {
    if (tickTimer !== null) { clearInterval(tickTimer); tickTimer = null; }
    if (heartbeatTimer !== null) { clearInterval(heartbeatTimer); heartbeatTimer = null; }
  }

  function stopProctor(): void {
    try { proctor?.stop(); } catch { /* ignore */ }
    proctor = null;
  }

  function recalcRemaining(): void {
    if (!attempt?.expiresAt) return;
    const endMs = Date.parse(attempt.expiresAt);
    remaining = Math.max(0, Math.ceil((endMs - (Date.now() + serverOffsetMs)) / 1000));
  }

  function applyServerClock(serverTime: string, expiresAt: string): void {
    const st = Date.parse(serverTime);
    if (Number.isFinite(st)) serverOffsetMs = st - Date.now();
    if (expiresAt) {
      remaining = Math.max(0, Math.ceil((Date.parse(expiresAt) - (Date.now() + serverOffsetMs)) / 1000));
    }
  }

  function startClock(): void {
    clearTimers();
    tickTimer = setInterval(() => {
      if (!attempt || phase !== 'taking') return;
      const endMs = Date.parse(attempt.expiresAt);
      remaining = Math.max(0, Math.ceil((endMs - (Date.now() + serverOffsetMs)) / 1000));
      if (remaining <= 0 && !timeUpTriggered && attempt.status === 'in_progress' && !submitting) {
        timeUpTriggered = true;
        void doSubmit();
      }
    }, 500);
  }

  function startHeartbeat(): void {
    if (!attempt) return;
    if (heartbeatTimer !== null) { clearInterval(heartbeatTimer); heartbeatTimer = null; }
    const ms = Math.max(5, attempt.heartbeatSeconds ?? 15) * 1000;
    heartbeatTimer = setInterval(() => {
      if (phase === 'taking' && attempt?.status === 'in_progress') void syncStatus();
    }, ms);
  }

  function finishWithStatus(st: ExamAttemptStatus): void {
    status = st;
    if (attempt) attempt.status = st.status;
    clearTimers();
    stopProctor();
    phase = 'result';
    submitting = false;
    starting = false;
    warning = null;
    showSubmitConfirm = false;
    fullscreenActive = isExamFullscreen();
    if (st.status !== 'in_progress') {
      void exitExamFullscreen();
      void getExamAttempt(st.attemptId)
        .then((full) => {
          if (!disposed) resultAttempt = full;
        })
        .catch(() => {});
    }
  }

  function resultFromProctor(res: ExamProctorResult): void {
    const st: ExamAttemptStatus = {
      attemptId: res.attemptId,
      status: res.status,
      remainingSeconds: res.remainingSeconds,
      expiresAt: attempt?.expiresAt ?? '',
      serverTime: res.serverTime,
      answeredCount: answeredCount,
      questionCount: questionCount,
      violationCount: res.violationCount,
      maxViolations: res.maxViolations,
      autoSubmitted: res.autoSubmitted || res.status === 'auto_submitted',
      submitReason: res.status === 'auto_submitted' ? 'violation_limit' : null,
      score: null,
      maxScore: null,
    };
    finishWithStatus(st);
  }

  async function completeFromServer(): Promise<void> {
    if (!attempt) return;
    try {
      const st = await getExamAttemptStatus(attempt.id);
      applyServerClock(st.serverTime, st.expiresAt);
      if (st.status !== 'in_progress') {
        finishWithStatus(st);
      } else if (attempt) {
        attempt.violationCount = st.violationCount;
      }
    } catch {
      /* biarkan heartbeat berikutnya mencoba lagi */
    }
  }

  function handleProctorResult(res: ExamProctorResult): void {
    if (!attempt || disposed) return;
    applyServerClock(res.serverTime, attempt.expiresAt);
    attempt.violationCount = res.violationCount;
    if (res.status !== 'in_progress' || res.autoSubmitted) {
      if (res.autoSubmitted || res.status === 'auto_submitted') {
        // ambil status lengkap (skor dsb) dari server; fallback konstruksi lokal
        void getExamAttemptStatus(attempt.id)
          .then((st) => finishWithStatus(st))
          .catch(() => resultFromProctor(res));
      } else {
        void completeFromServer();
      }
      return;
    }
    if (res.counted) {
      warning = {
        reason: res.eventType,
        message: res.message,
        violationCount: res.violationCount,
        maxViolations: res.maxViolations,
        remainingWarnings: res.remainingWarnings,
        needFullscreen: Boolean(attempt.fullscreenRequired) && !isExamFullscreen(),
      };
    }
  }

  function startProctorFor(att: ExamAttempt): void {
    stopProctor();
    proctor = startExamProctor({
      attemptId: att.id,
      proctoringEnabled: att.proctoringEnabled,
      tabSwitchDetection: att.tabSwitchDetection,
      fullscreenRequired: att.fullscreenRequired,
      blockCopyPaste: att.blockCopyPaste,
      armDelayMs: att.armDelayMs,
      getQuestionId: () => currentQuestion?.id ?? null,
      onResult: handleProctorResult,
      onFullscreenChange: (fs) => {
        fullscreenActive = fs;
        if (fs && warning?.needFullscreen) {
          warning = { ...warning, needFullscreen: false };
        }
      },
      onReturnVisible: () => void syncStatus(),
      send: (type, payload) => recordExamProctorEvent(att.id, type, payload),
      sendKeepalive: (type, payload) => recordExamProctorEventKeepalive(att.id, type, payload),
    });
  }

  async function beginAttempt(att: ExamAttempt): Promise<void> {
    attempt = att;
    errorMsg = '';
    const map: Record<string, string | null> = {};
    for (const q of att.questions) map[q.id] = q.selectedOptionId;
    selected = map;
    const firstUnanswered = att.questions.findIndex((q) => !q.selectedOptionId);
    currentIndex = firstUnanswered >= 0 ? firstUnanswered : 0;
    serverOffsetMs = Date.parse(att.serverTime) - Date.now();
    remaining = Math.max(0, Math.ceil((Date.parse(att.expiresAt) - Date.parse(att.serverTime)) / 1000));
    fullscreenActive = isExamFullscreen();
    if (att.status !== 'in_progress') {
      phase = 'result';
      await completeFromServer();
      return;
    }
    phase = 'taking';
    timeUpTriggered = false;
    saveState = 'idle';
    saveError = '';
    warning = null;
    startClock();
    startProctorFor(att);
    startHeartbeat();
    if (remaining <= 0) {
      timeUpTriggered = true;
      void doSubmit();
    }
  }

  async function load(): Promise<void> {
    loading = true;
    failed = false;
    errorMsg = '';
    try {
      if (!eid) throw new Error(t('exam.err_generic'));
      const ex = await getMyExam(eid);
      exam = ex;
      if (ex.attemptId) {
        const st = await getExamAttemptStatus(ex.attemptId);
        if (st.status !== 'in_progress') {
          finishWithStatus(st);
        } else {
          const att = await getExamAttempt(ex.attemptId);
          await beginAttempt(att);
        }
      }
    } catch (e) {
      failed = true;
      errorMsg = examError(e);
    }
    loading = false;
  }

  async function startExam(): Promise<void> {
    if (starting || !exam || !exam.canStart) return;
    starting = true;
    errorMsg = '';
    try {
      if (exam.fullscreenRequired) {
        await requestExamFullscreen();
        fullscreenActive = isExamFullscreen();
      }
      const att = await startExamAttempt(exam.id);
      await beginAttempt(att);
    } catch (e) {
      errorMsg = examError(e);
    }
    starting = false;
  }

  async function enableFullscreen(): Promise<void> {
    await requestExamFullscreen();
    fullscreenActive = isExamFullscreen();
    if (fullscreenActive && warning?.needFullscreen) {
      warning = { ...warning, needFullscreen: false };
    }
  }

  async function selectOption(optionId: string): Promise<void> {
    if (!attempt || !currentQuestion || phase !== 'taking' || saveState === 'saving' || submitting) return;
    if (attempt.status !== 'in_progress') return;
    const qid = currentQuestion.id;
    selected = { ...selected, [qid]: optionId };
    saveState = 'saving';
    saveError = '';
    try {
      const res = await saveExamAnswer(attempt.id, qid, optionId);
      if (disposed) return;
      if (res.status !== 'in_progress') {
        finishWithStatus(res);
        return;
      }
      if (res.autoSubmitted) {
        finishWithStatus(res);
        return;
      }
      applyServerClock(res.serverTime, res.expiresAt);
      attempt.violationCount = res.violationCount;
      saveState = 'saved';
    } catch (e) {
      if (disposed) return;
      // Offline/gagal jaringan: jawaban tetap tersimpan di perangkat (antrean),
      // dikirim ulang otomatis saat online — tidak hilang.
      try {
        await examAnswerQueue.putForQuestion({
          id: crypto.randomUUID(), kind: 'exam_answer',
          attemptId: attempt.id, questionId: qid, optionId,
          submittedAt: Date.now(), attempts: 0,
        });
        saveState = 'queued';
        saveError = t('exam.answer_queued');
      } catch {
        saveState = 'error';
        saveError = examError(e);
      }
    }
  }

  /** Kirim jawaban antrean offline attempt ini (best-effort; dipanggil saat online & sebelum submit). */
  async function flushQueuedAnswers(attemptId: string): Promise<number> {
    if (typeof navigator !== 'undefined' && !navigator.onLine) return 0;
    const items = (await examAnswerQueue.list().catch(() => [])).filter((i) => i.attemptId === attemptId);
    let synced = 0;
    for (const item of items) {
      if (!canRetry(item)) continue;
      try {
        const res = await saveExamAnswer(item.attemptId, item.questionId, item.optionId);
        await examAnswerQueue.remove(item.id);
        synced++;
        if (res.status !== 'in_progress' || res.autoSubmitted) { finishWithStatus(res); break; }
      } catch {
        const attempts = item.attempts + 1;
        await examAnswerQueue.add({ ...item, attempts, lastError: 'Gagal terkirim', nextAttemptAt: Date.now() + retryBackoffMs(attempts) }).catch(() => {});
      }
    }
    return synced;
  }

  async function syncStatus(): Promise<void> {
    if (!attempt || phase !== 'taking' || syncBusy || submitting) return;
    syncBusy = true;
    await flushQueuedAnswers(attempt.id).catch(() => 0);
    try {
      const st = await getExamAttemptStatus(attempt.id);
      if (disposed) return;
      applyServerClock(st.serverTime, st.expiresAt);
      if (st.status !== 'in_progress') {
        finishWithStatus(st);
        return;
      }
      attempt.violationCount = st.violationCount;
      if (st.remainingSeconds <= 0 && !timeUpTriggered && !submitting) {
        timeUpTriggered = true;
        void doSubmit();
      }
    } catch {
      /* heartbeat berikutnya */
    }
    syncBusy = false;
  }

  async function doSubmit(): Promise<void> {
    if (!attempt || submitting || phase !== 'taking') return;
    submitting = true;
    errorMsg = '';
    try {
      await flushQueuedAnswers(attempt.id).catch(() => 0);
      const st = await submitExamAttempt(attempt.id);
      if (disposed) return;
      finishWithStatus(st);
    } catch (e) {
      if (disposed) return;
      submitting = false;
      errorMsg = examError(e);
    }
  }

  function confirmSubmit(): void {
    showSubmitConfirm = false;
    void doSubmit();
  }

  function goTo(index: number): void {
    if (index < 0 || index >= questionCount) return;
    currentIndex = index;
    saveState = 'idle';
    saveError = '';
  }

  function optionLabel(questionId: string, optionId: string | null | undefined): string {
    if (!optionId) return t('exam.result_unanswered');
    const q = questions.find((x) => x.id === questionId) ?? resultAttempt?.questions.find((x) => x.id === questionId);
    return q?.options.find((o) => o.id === optionId)?.label ?? '—';
  }

  function onOnlineEvent(): void {
    if (attempt && phase === 'taking') {
      void flushQueuedAnswers(attempt.id).then(() => void syncStatus());
    }
  }
  onMount(() => {
    window.addEventListener('online', onOnlineEvent);
    void load();
  });
  onDestroy(() => {
    window.removeEventListener('online', onOnlineEvent);
    disposed = true;
    clearTimers();
    stopProctor();
  });
</script>

<Page>
  {#if phase === 'taking' && attempt}
    <div class="exam-take-shell">
      <header class="exam-topbar">
        <div class="exam-topbar-title">
          <strong>{attempt.examTitle}</strong>
          <span>{attempt.className}{attempt.subjectName ? ` · ${attempt.subjectName}` : ''}</span>
        </div>
        <div class="exam-topbar-chips">
          <span class={`exam-timer-chip ${timerUrgent ? 'urgent' : ''}`} role="timer" aria-live="off">
            <svg viewBox="0 0 24 24" width="15" height="15" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" aria-hidden="true"><circle cx="12" cy="12" r="9"/><path d="M12 7v5l3 2"/></svg>
            {timerText}
          </span>
          {#if attempt.proctoringEnabled}
            <span class={`dash-chip ${attempt.violationCount > 0 ? 'dash-chip-warn' : 'dash-chip-neutral'}`}>
              {t('exam.violation_chip', { count: attempt.violationCount, max: attempt.maxViolations })}
            </span>
          {/if}
        </div>
      </header>

      {#if showFullscreenPrompt}
        <div class="exam-fullscreen-bar" role="status">
          <span>{t('exam.fullscreen_hint')}</span>
          <button type="button" class="edu-btn-outline exam-small-btn" onclick={() => void enableFullscreen()}>{t('exam.fullscreen_enable')}</button>
        </div>
      {/if}

      {#if errorMsg}
        <div class="edu-banner edu-banner-error exam-inline-banner" role="alert"><span class="edu-banner-dot" aria-hidden="true"></span><span>{errorMsg}</span></div>
      {/if}
      {#if saveState === 'error' && saveError}
        <div class="edu-banner edu-banner-error exam-inline-banner" role="alert"><span class="edu-banner-dot" aria-hidden="true"></span><span>{saveError}</span></div>
      {:else if saveState === 'queued'}
        <div class="edu-banner exam-inline-banner" role="status"><span class="edu-banner-dot" aria-hidden="true"></span><span>{t('exam.answer_queued')}</span></div>
      {/if}

      <div class="exam-progress" aria-hidden="true"><span style={`width:${progressPct}%`}></span></div>

      {#if currentQuestion}
        <section class="exam-question-card" aria-live="polite">
          <div class="exam-question-head">
            <span class="exam-q-counter">{t('exam.question_of', { current: currentIndex + 1, total: questionCount })}</span>
            <span class="dash-chip">{currentQuestion.points} {t('exam.point_unit')}</span>
          </div>
          <h2 class="exam-q-prompt">{currentQuestion.prompt}</h2>
          <div class="exam-opt-list" role="radiogroup" aria-label={t('exam.answer_label')}>
            {#each currentQuestion.options as opt, idx (opt.id)}
              <button
                type="button"
                class="exam-opt"
                class:active={selectedOptionId === opt.id}
                role="radio"
                aria-checked={selectedOptionId === opt.id}
                disabled={saveState === 'saving' || submitting}
                onclick={() => void selectOption(opt.id)}
              >
                <span class="exam-opt-mark" aria-hidden="true">{String.fromCharCode(65 + idx)}</span>
                <span class="exam-opt-label">{opt.label}</span>
              </button>
            {/each}
          </div>
          <p class="exam-save-state" role="status" aria-live="polite">
            {#if saveState === 'saving'}{t('exam.saving')}{:else if saveState === 'saved'}{t('exam.saved')}{:else}&nbsp;{/if}
          </p>
        </section>

        <div class="exam-nav-row">
          <button type="button" class="edu-btn-outline" disabled={currentIndex === 0} onclick={() => goTo(currentIndex - 1)}>{t('exam.prev')}</button>
          <button type="button" class="edu-btn-outline" disabled={currentIndex >= questionCount - 1} onclick={() => goTo(currentIndex + 1)}>{t('exam.next')}</button>
        </div>

        <section class="exam-palette-card" aria-label={t('exam.palette_title')}>
          <div class="exam-palette-head">
            <span>{t('exam.palette_title')}</span>
            <span>{t('exam.answered_count', { count: answeredCount, total: questionCount })}</span>
          </div>
          <div class="exam-palette">
            {#each questions as q, idx (q.id)}
              <button
                type="button"
                class="exam-palette-btn"
                class:answered={Boolean(selected[q.id])}
                class:current={idx === currentIndex}
                aria-label={`${t('exam.palette_item', { n: idx + 1 })}${selected[q.id] ? ` — ${t('exam.saved')}` : ''}`}
                aria-current={idx === currentIndex ? 'true' : undefined}
                onclick={() => goTo(idx)}
              >{idx + 1}</button>
            {/each}
          </div>
        </section>

        <div class="exam-bottom-bar">
          <button type="button" class="edu-btn-primary exam-submit-btn" disabled={submitting} onclick={() => (showSubmitConfirm = true)}>
            {submitting ? t('exam.submitting') : t('exam.submit')}
          </button>
        </div>
      {/if}
    </div>
  {:else}
    <PageHeader
      title={exam?.title ?? t('exam.title')}
      subtitle={exam ? `${exam.className}${exam.subjectName ? ` · ${exam.subjectName}` : ''}` : t('exam.subtitle_student')}
      backHref="/exams"
    />
    <div class="page-body exam-page" style="padding-bottom:48px">
      {#if loading}
        <div class="list-gap" aria-busy="true" aria-label={t('common.loading')}>
          <div class="edu-skeleton" style="height:160px"></div>
          <div class="edu-skeleton" style="height:200px"></div>
        </div>
      {:else if failed || !exam}
        <LoadError message={errorMsg || t('exam.load_failed')} onRetry={() => void load()} />
      {:else if phase === 'result' && status}
        <section class="exam-result-card">
          <div class={`checkin-result-icon ${status.autoSubmitted ? 'checkin-error' : ''}`} aria-hidden="true">
            <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
              {#if status.autoSubmitted}
                <path d="M12 9v4M12 17h.01M10.3 3.9 1.8 18a2 2 0 0 0 1.7 3h17a2 2 0 0 0 1.7-3L13.7 3.9a2 2 0 0 0-3.4 0z"/>
              {:else}
                <path d="M20 6 9 17l-5-5"/>
              {/if}
            </svg>
          </div>
          <h2>{status.autoSubmitted ? t('exam.result_auto_title') : t('exam.result_title')}</h2>
          <p>
            {#if status.autoSubmitted}
              {status.submitReason === 'violation_limit' ? t('exam.result_reason_violation_limit') : t('exam.result_reason_time_expired')}
            {:else}
              {t('exam.result_manual_body')}
            {/if}
          </p>
          {#if exam.showResult && status.score !== null && status.maxScore !== null}
            <div class="exam-result-score">
              <span>{t('exam.result_score')}</span>
              <strong>{status.score} / {status.maxScore}</strong>
            </div>
          {:else if !exam.showResult}
            <p class="edu-form-hint">{t('exam.result_hidden')}</p>
          {/if}
          <div class="checkin-detail-card">
            <div class="checkin-detail-row"><span>{t('exam.result_answered')}</span><span>{answeredCount} / {questionCount}</span></div>
            {#if attempt?.proctoringEnabled || status.violationCount > 0}
              <div class="checkin-detail-row"><span>{t('exam.result_violations')}</span><span>{status.violationCount} / {status.maxViolations}</span></div>
            {/if}
            <div class="checkin-detail-row"><span>{t('exam.result_submitted_at')}</span><span>{fmtDateTime(status.serverTime)}</span></div>
          </div>
          <div class="checkin-result-actions">
            <a class="edu-btn-primary prevent-router" href="/exams" onclick={(e: Event) => tabLink(e, '/exams')}>{t('exam.result_back')}</a>
          </div>
        </section>

        {#if exam.showResult && resultAttempt && resultAttempt.questions.length > 0}
          <h2 class="page-section">{t('exam.result_review_title')}</h2>
          <div class="list-gap">
            {#each resultAttempt.questions as q (q.id)}
              <div class="simple-card exam-review-card">
                <div class="dash-card-head">
                  <span class="dash-card-title" style="font-size:13.5px">{q.position}. {q.prompt}</span>
                  <span class={`dash-chip ${q.isCorrect ? 'dash-chip-success' : q.selectedOptionId ? 'dash-chip-danger' : 'dash-chip-neutral'}`}>
                    {q.isCorrect ? t('exam.result_correct') : q.selectedOptionId ? t('exam.result_wrong') : t('exam.result_unanswered')}
                  </span>
                </div>
                <p class="exam-review-line"><span>{t('exam.result_your_answer')}:</span> {optionLabel(q.id, q.selectedOptionId)}</p>
                {#if !q.isCorrect && q.correctOptionId}
                  <p class="exam-review-line"><span>{t('exam.result_correct_answer')}:</span> {optionLabel(q.id, q.correctOptionId)}</p>
                {/if}
              </div>
            {/each}
          </div>
        {/if}
      {:else if phase === 'intro'}
        {#if errorMsg}
          <div class="edu-banner edu-banner-error" role="alert"><span class="edu-banner-dot" aria-hidden="true"></span><span>{errorMsg}</span></div>
        {/if}
        <section class="exam-info-card">
          <div class="exam-info-head">
            <span class={`dash-chip ${exam.phase === 'open' ? 'dash-chip-success' : exam.phase === 'upcoming' ? 'dash-chip-warn' : 'dash-chip-neutral'}`}>
              {exam.phase === 'open' ? t('exam.phase_open') : exam.phase === 'upcoming' ? t('exam.phase_upcoming') : t('exam.phase_closed')}
            </span>
            <span class="dash-chip">{exam.durationMinutes} {t('exam.minute_unit')}</span>
            {#if exam.proctoringEnabled}<span class="dash-chip">{t('exam.proctor_badge')}</span>{/if}
          </div>
          {#if exam.description}<p class="exam-desc">{exam.description}</p>{/if}
          <dl class="sched-detail-list">
            <div><dt>{t('exam.field_start')}</dt><dd>{fmtDateTime(exam.startAt)}</dd></div>
            <div><dt>{t('exam.field_end')}</dt><dd>{fmtDateTime(exam.endAt)}</dd></div>
            <div><dt>{t('exam.field_duration')}</dt><dd>{exam.durationMinutes} {t('exam.minute_unit')}</dd></div>
            <div><dt>{t('exam.field_max_violations_short')}</dt><dd>{exam.maxViolations === 0 ? t('exam.log_only') : exam.maxViolations}</dd></div>
          </dl>
        </section>

        <h2 class="page-section">{t('exam.intro_rules_title')}</h2>
        <section class="exam-rules-card">
          <ul class="exam-rules-list">
            <li>{t('exam.rule_timer')}</li>
            <li>{t('exam.rule_saved')}</li>
            {#if exam.proctoringEnabled}
              {#if exam.tabSwitchDetection}<li>{t('exam.rule_tab')}</li>{/if}
              {#if exam.fullscreenRequired}<li>{t('exam.rule_fullscreen')}</li>{/if}
              {#if exam.blockCopyPaste}<li>{t('exam.rule_copy')}</li>{/if}
              <li>{exam.maxViolations > 0 ? t('exam.rule_violation_limit', { max: exam.maxViolations }) : t('exam.rule_violation_log')}</li>
            {:else}
              <li>{t('exam.rule_no_proctor')}</li>
            {/if}
          </ul>
        </section>

        <div class="exam-intro-actions">
          {#if exam.phase === 'upcoming'}
            <button type="button" class="edu-btn-primary" disabled>{t('exam.upcoming_at', { time: fmtDateTime(exam.startAt) })}</button>
          {:else if exam.phase === 'closed'}
            <button type="button" class="edu-btn-primary" disabled>{t('exam.closed')}</button>
            <a class="edu-btn-outline prevent-router" href="/exams" onclick={(e: Event) => tabLink(e, '/exams')}>{t('exam.result_back')}</a>
          {:else if exam.attemptStatus && exam.attemptStatus !== 'in_progress'}
            <a class="edu-btn-primary prevent-router" href="/exams" onclick={(e: Event) => tabLink(e, '/exams')}>{t('exam.result_back')}</a>
          {:else if exam.canStart}
            <button type="button" class="edu-btn-primary" disabled={starting} onclick={() => void startExam()}>
              {starting ? t('exam.starting') : exam.attemptStatus === 'in_progress' ? t('exam.continue_exam') : t('exam.start')}
            </button>
          {:else}
            <button type="button" class="edu-btn-primary" disabled>{t('exam.enter_exam')}</button>
          {/if}
        </div>
      {/if}
    </div>
  {/if}

  {#if showSubmitConfirm && attempt}
    <div class="att-sheet-backdrop exam-modal-backdrop" role="presentation" use:portalToBody onclick={(e: MouseEvent) => { if (e.target === e.currentTarget && !submitting) showSubmitConfirm = false; }}>
      <div class="att-sheet exam-modal" role="dialog" aria-modal="true" aria-labelledby="exam-submit-title">
        <h2 id="exam-submit-title" class="att-sheet-title">{t('exam.submit_confirm_title')}</h2>
        <p class="att-sheet-sub">{t('exam.submit_confirm_body')}</p>
        {#if unansweredCount > 0}
          <p class="voice-inline-warn">{t('exam.submit_confirm_unanswered', { count: unansweredCount })}</p>
        {/if}
        <div class="att-sheet-actions">
          <button type="button" class="edu-btn-outline" disabled={submitting} onclick={() => (showSubmitConfirm = false)}>{t('exam.cancel')}</button>
          <button type="button" class="edu-btn-primary" disabled={submitting} onclick={confirmSubmit}>
            {submitting ? t('exam.submitting') : t('exam.confirm_submit')}
          </button>
        </div>
      </div>
    </div>
  {/if}

  {#if warning}
    <div class="att-sheet-backdrop exam-modal-backdrop" role="presentation" use:portalToBody>
      <div class="att-sheet exam-modal" role="alertdialog" aria-modal="true" aria-labelledby="exam-warning-title">
        <div class="exam-warning-head">
          <span class="exam-warning-icon" aria-hidden="true">!</span>
          <h2 id="exam-warning-title" class="att-sheet-title">{t('exam.warning_title')}</h2>
        </div>
        <p class="att-sheet-sub">{t('exam.warning_event', { event: eventLabel(warning.reason) })}</p>
        <p class="exam-warning-text">{t('exam.warning_body', {
          count: warning.violationCount,
          max: warning.maxViolations,
          remaining: warning.remainingWarnings,
        })}</p>
        {#if warning.maxViolations > 0}
          <p class="voice-inline-warn">{t('exam.warning_remaining', { remaining: warning.remainingWarnings })}</p>
        {/if}
        <div class="att-sheet-actions">
          {#if warning.needFullscreen}
            <button type="button" class="edu-btn-outline" onclick={() => void enableFullscreen()}>{t('exam.warning_fullscreen_btn')}</button>
          {/if}
          <button type="button" class="edu-btn-primary" onclick={() => (warning = null)}>{t('exam.warning_continue')}</button>
        </div>
      </div>
    </div>
  {/if}
</Page>
