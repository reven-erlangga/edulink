<script lang="ts">
  import { onMount } from 'svelte';
  import PageHeader from '@edulink/mobile-core/ui/molecules/PageHeader.svelte';
  import ActivityBarChart from '@edulink/mobile-core/ui/charts/ActivityBarChart.svelte';
  import { Block, Button, Page } from 'framework7-svelte';
  import { canRetry, goTab, gradeQueue, gql, retryBackoffMs, tabLink, type GradeQueueItem } from '@edulink/mobile-core';
  import { CONFIG } from '../lib/config';
  import { getClasses, getDefaultPassingGrade, getRoster, type ClassItem, type RosterItem } from '../lib/data';
  import { t } from '../lib/i18n.svelte';

  interface Assessment {
    id: string;
    title: string;
    maxScore: number;
  }

  let classes = $state<ClassItem[]>([]);
  let classId = $state('');
  let assessments = $state<Assessment[]>([]);
  let assessmentId = $state('');
  let roster = $state<RosterItem[]>([]);
  let scores = $state<Record<string, string>>({});
  let msg = $state('');
  let msgKind = $state<'ok' | 'err' | 'info'>('info');
  let pending = $state(0);
  let busy = $state(false);
  let loaded = $state(false);
  let boardLoading = $state(true);
  // KKM dari config engine (assessment.default_passing_grade) — angka awal
  // hanya fallback bila config belum terbaca, sama seperti GradeClassPage.
  let passingGrade = $state(70);
  // Dibuka dari kartu penilaian beranda → halaman detail, tampilkan back.
  // Query dibaca dari prop f7route (bukan location.search: URL diperbarui
  // Framework7 sesudah komponen dipasang saat navigasi SPA).
  interface Props { f7route?: { query?: Record<string, string> } }
  let { f7route }: Props = $props();
  const hasDetailContext = $derived(Boolean(f7route?.query?.assessment));

  // Konteks halaman dikunci dari query (?classId&assessment=...) — dipilih di
  // dashboard / halaman Assessment / halaman kelas, jadi tidak ada select
  // Kelas/Penilaian lagi di sini. Tanpa konteks, pengguna diarahkan ke
  // halaman Assessment untuk memilih dulu (lihat onMount).
  const classLabel = $derived(classes.find((c) => c.id === classId)?.name ?? '');
  const maxScore = $derived(assessments.find((a) => a.id === assessmentId)?.maxScore ?? 100);
  const assessmentTitle = $derived(assessments.find((a) => a.id === assessmentId)?.title ?? '');
  const filledCount = $derived(roster.filter((s) => (scores[s.id] ?? '').trim() !== '').length);
  const filledPercent = $derived(roster.length > 0 ? Math.round((filledCount / roster.length) * 100) : 0);

  // Ringkasan kelas untuk kartu statistik + chart KKM (tampilan saja —
  // nilai lulus dibandingkan ke KKM config, bukan angka hardcode).
  const passCount = $derived(
    roster.filter((s) => {
      const v = Number((scores[s.id] ?? '').trim().replace(',', '.'));
      return (scores[s.id] ?? '').trim() !== '' && Number.isFinite(v) && v >= passingGrade;
    }).length,
  );
  const failCount = $derived(
    roster.filter((s) => {
      const raw = (scores[s.id] ?? '').trim();
      const v = Number(raw.replace(',', '.'));
      return raw !== '' && Number.isFinite(v) && v < passingGrade;
    }).length,
  );
  const unfilledCount = $derived(roster.length - filledCount);
  const kkmChartData = $derived([
    { label: t('gradeinput.chart_pass'), value: passCount, color: '--edu-success' },
    { label: t('gradeinput.chart_fail'), value: failCount, color: '--edu-danger' },
    { label: t('gradeinput.chart_unfilled'), value: unfilledCount, color: '--edu-muted' },
  ]);

  async function postGrades(entries: GradeQueueItem['entries']): Promise<boolean> {
    try {
      await gql(CONFIG as never, `mutation($a: ID!, $entries: [GradeEntryInput!]!) { recordGrades(assessmentId: $a, entries: $entries) }`, {
        a: assessmentId,
        entries,
      });
      return true;
    } catch {
      return false;
    }
  }

  async function refreshPending() {
    pending = await gradeQueue.list().then((l) => l.length).catch(() => 0);
  }

  async function syncQueue() {
    const items = await gradeQueue.list().catch(() => []);
    let synced = 0;
    for (const item of items) {
      if (!canRetry(item)) continue;
      const ok = await (async () => {
        try {
          await gql(CONFIG as never, `mutation($a: ID!, $entries: [GradeEntryInput!]!) { recordGrades(assessmentId: $a, entries: $entries) }`, {
            a: item.assessmentId,
            entries: item.entries,
          });
          return true;
        } catch {
          return false;
        }
      })();
      if (ok) {
        await gradeQueue.remove(item.id);
        synced++;
      } else {
        const attempts = item.attempts + 1;
        await gradeQueue.add({
          ...item,
          attempts,
          lastError: 'Gagal terkirim',
          nextAttemptAt: Date.now() + retryBackoffMs(attempts),
        });
      }
    }
    await refreshPending();
    if (synced > 0) {
      msg = t('gradeinput.notice_synced', { count: synced });
      msgKind = 'ok';
    }
  }

  async function loadBoard() {
    boardLoading = true;
    if (!classId) {
      boardLoading = false;
      return;
    }
    const data = await gql<{ assessments: Assessment[] }>(
      CONFIG as never,
      `query($c: ID!) { assessments(classId: $c) { id title maxScore } }`,
      { c: classId },
    ).catch(() => ({ assessments: [] as Assessment[] }));
    assessments = data.assessments ?? [];
    // Konteks terkunci: jangan diam-diam mengganti penilaian ke yang pertama.
    if (!assessments.some((a) => a.id === assessmentId)) assessmentId = '';
    roster = await getRoster(classId).catch(() => []);
    scores = Object.fromEntries(roster.map((s) => [s.id, '']));
    msg = '';
    if (assessmentId) {
      try {
        const grades = await gql<{ grades: Array<{ studentId: string; score: number }> }>(
          CONFIG as never,
          `query($a: ID!) { grades(assessmentId: $a) { studentId score } }`,
          { a: assessmentId },
        );
        for (const g of grades.grades ?? []) {
          if (scores[g.studentId] !== undefined) scores[g.studentId] = String(g.score);
        }
      } catch {
        /* penilaian baru — nilai awal kosong */
      }
    }
    boardLoading = false;
  }

  async function submit() {
    const entries: GradeQueueItem['entries'] = [];
    for (const s of roster) {
      const raw = (scores[s.id] ?? '').trim();
      if (raw === '') continue;
      const value = Number(raw.replace(',', '.'));
      if (Number.isNaN(value) || value < 0 || value > maxScore) {
        msg = t('gradeinput.err_range', { name: s.fullName, max: maxScore });
        msgKind = 'err';
        return;
      }
      entries.push({ studentId: s.id, score: value });
    }
    if (entries.length === 0) {
      msg = t('gradeinput.err_empty');
      msgKind = 'err';
      return;
    }
    busy = true;
    msg = '';
    const item: GradeQueueItem = {
      id: crypto.randomUUID(),
      kind: 'grades',
      assessmentId,
      entries,
      submittedAt: Date.now(),
      attempts: 0,
    };
    if (navigator.onLine && (await postGrades(entries))) {
      msg = t('gradeinput.notice_saved');
      msgKind = 'ok';
    } else {
      await gradeQueue.add(item);
      await refreshPending();
      msg = navigator.onLine ? t('gradeinput.notice_server') : t('gradeinput.notice_queued');
      msgKind = navigator.onLine ? 'err' : 'info';
    }
    busy = false;
  }

  onMount(() => {
    void (async () => {
      const wantedAssessment = f7route?.query?.assessment ?? '';
      const wantedClassId = f7route?.query?.classId ?? '';
      // Tanpa penilaian terpilih, pilih dulu di halaman Assessment.
      // Ditunda sebentar: goTab saat transisi halaman awal masih berjalan
      // masuk antrean yang menunggu routeChanged yang mungkin sudah lewat.
      if (!wantedAssessment) {
        setTimeout(() => goTab('/grades/assessments'), 350);
        return;
      }
      passingGrade = await getDefaultPassingGrade(passingGrade);
      classes = await getClasses().catch(() => []);
      classId = classes.some((c) => c.id === wantedClassId) ? wantedClassId : (classes[0]?.id ?? '');
      assessmentId = wantedAssessment;
      // Tautan beranda: cari kelas pemilik penilaian yang dimaksud.
      if (wantedAssessment) {
        for (const c of classes) {
          const data = await gql<{ assessments: Assessment[] }>(
            CONFIG as never,
            `query($c: ID!) { assessments(classId: $c) { id title maxScore } }`,
            { c: c.id },
          ).catch(() => ({ assessments: [] as Assessment[] }));
          if ((data.assessments ?? []).some((a) => a.id === wantedAssessment)) {
            classId = c.id;
            break;
          }
        }
      }
      await loadBoard();
      loaded = true;
      await refreshPending();
      void syncQueue();
    })();
    const onOnline = () => void syncQueue();
    window.addEventListener('online', onOnline);
    return () => window.removeEventListener('online', onOnline);
  });
</script>

<Page>
  <PageHeader
    title={t('gradeinput.title')}
    subtitle={f7route?.query?.classId ? t('gradeinput.subtitle_ctx') : t('gradeinput.subtitle')}
    backHref={f7route?.query?.classId ? `/grades/${f7route.query.classId}` : (hasDetailContext ? '/' : '/grades')}
  />

  <div style="padding-bottom:148px">
    {#if !loaded}
      <Block strong inset class="edu-form-card" aria-busy="true" aria-label={t('gradeinput.loading')}>
        <div class="edu-skeleton" style="height:16px;width:52%;border-radius:999px"></div>
        <div class="edu-skeleton" style="height:16px;width:38%;border-radius:999px;margin-top:8px"></div>
      </Block>
    {:else if assessmentId}
      <Block strong inset class="edu-form-card">
        <div class="grade-context">
          <span class="grade-context-item">
            <span class="grade-context-label">{t('gradeinput.class')}</span>
            <strong>{classLabel}</strong>
          </span>
          <span class="grade-context-item">
            <span class="grade-context-label">{t('gradeinput.assessment')}</span>
            <strong>{assessmentTitle}</strong>
          </span>
          <span class="dash-chip dash-chip-primary">{t('assessments.max', { max: maxScore })}</span>
        </div>
      </Block>
    {/if}

    {#if msg}
      <div class="edu-banner {msgKind === 'err' ? 'edu-banner-error' : ''}" role={msgKind === 'err' ? 'alert' : 'status'}>
        <span class="edu-banner-dot" aria-hidden="true"></span><span>{msg}</span>
      </div>
    {/if}

    {#if !loaded}
      <div class="grade-list" aria-busy="true" aria-label={t('gradeinput.loading')}>
        {#each Array(3) as _, i}
          <div class="grade-row">
            <div class="grade-who" style="flex:1">
              <div class="edu-skeleton" style="width:55%;height:15px;border-radius:8px"></div>
              <div class="edu-skeleton" style="width:32%;height:11px;border-radius:999px;margin-top:6px"></div>
            </div>
            <div class="edu-skeleton" style="width:72px;height:44px;border-radius:12px"></div>
          </div>
        {/each}
      </div>
    {:else if assessmentId}
      {#if roster.length > 0}
        <h2 class="dash-section grade-summary-title">{t('gradeinput.summary_title')}</h2>
        <div class="dash-stats grade-stats">
          <div class="dash-stat">
            <div class="dash-stat-top">
              <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M17 21v-2a4 4 0 0 0-4-4H5a4 4 0 0 0-4 4v2"/><circle cx="9" cy="7" r="4"/><path d="M23 21v-2a4 4 0 0 0-3-3.87M16 3.13a4 4 0 0 1 0 7.75"/></svg>
              <span class="dash-stat-label">{t('gradeinput.stat_total')}</span>
            </div>
            <p class="dash-stat-value">{roster.length}<span>{t('gradeinput.stat_students')}</span></p>
          </div>
          <div class="dash-stat">
            <div class="dash-stat-top">
              <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><circle cx="12" cy="12" r="9"/><path d="m8.5 12.5 2.5 2.5 4.5-5"/></svg>
              <span class="dash-stat-label">{t('gradeinput.stat_filled')}</span>
            </div>
            <p class="dash-stat-value">{filledCount}<span>/{roster.length}</span></p>
          </div>
          <div class="dash-stat">
            <div class="dash-stat-top">
              <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><circle cx="12" cy="12" r="9"/><path d="M12 7v5l3 2"/></svg>
              <span class="dash-stat-label">{t('gradeinput.stat_unfilled')}</span>
            </div>
            <p class="dash-stat-value">{unfilledCount}<span>/{roster.length}</span></p>
          </div>
          <div class="dash-stat">
            <div class="dash-stat-top">
              <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><circle cx="12" cy="8" r="6"/><path d="M8.5 13.5 7 22l5-3 5 3-1.5-8.5"/></svg>
              <span class="dash-stat-label">{t('gradeinput.stat_pass')}</span>
            </div>
            <p class="dash-stat-value">{passCount}<span>KKM {passingGrade}</span></p>
          </div>
        </div>
        <div class="dash-chart-card grade-chart-card">
          <div class="dash-chart-head">
            <span class="dash-chart-sub">{t('gradeinput.chart_title')}</span>
            <span class="dash-chip dash-chip-primary">{t('gradeinput.chart_kkm', { kkm: passingGrade })}</span>
          </div>
          <ActivityBarChart data={kkmChartData} height={150} ariaLabel={t('gradeinput.chart_title')} />
        </div>
        <div class="grade-list">
          {#each roster as student (student.id)}
            <div class="grade-row">
              <div class="grade-who">
                <span class="grade-name">{student.fullName}</span>
                <span class="grade-nis">NIS {student.nis}</span>
              </div>
              <div class="grade-input-wrap">
                <input
                  type="number"
                  inputmode="decimal"
                  min="0"
                  max={maxScore}
                  step="0.1"
                  bind:value={scores[student.id]}
                  aria-label={t('gradeinput.score_label', { name: student.fullName })}
                  placeholder="0"
                  class="edu-score-input"
                />
                <span class="grade-max">/{maxScore}</span>
              </div>
            </div>
          {/each}
        </div>
      {:else}
        <Block strong inset class="edu-empty"><strong>{t('gradeinput.no_students_title')}</strong><span>{t('gradeinput.no_students_body')}</span></Block>
      {/if}
      <div class="edu-statusbar">
        <p>
          {assessmentTitle}
          <span>
            {t('gradeinput.statusbar', { filled: filledCount, total: roster.length, max: maxScore })}
            {#if pending > 0} {t('gradeinput.pending', { count: pending })}{/if}
          </span>
          <span class="edu-statusbar-progress" aria-hidden="true"><span class="edu-statusbar-progress-fill" style="width:{filledPercent}%"></span></span>
        </p>
        <Button fill large disabled={busy || roster.length === 0} onclick={submit}>
          {busy ? t('gradeinput.saving') : t('gradeinput.save')}
        </Button>
      </div>
    {:else}
      <Block strong inset class="edu-empty">
        <strong>{t('gradeinput.empty_title')}</strong><span>{t('gradeinput.empty_body')}</span>
        <a class="prevent-router edu-btn-outline" style="margin-top:8px" href="/grades/assessments" onclick={(e: Event) => tabLink(e, '/grades/assessments')}>{t('assessments.title')}</a>
      </Block>
    {/if}
  </div>
</Page>
