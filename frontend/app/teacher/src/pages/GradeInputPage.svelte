<script lang="ts">
  import { onMount } from 'svelte';
  import PageHeader from '@edulink/mobile-core/ui/molecules/PageHeader.svelte';
  import { Block, Button, Page } from 'framework7-svelte';
  import { canRetry, gradeQueue, gql, retryBackoffMs, type GradeQueueItem } from '@edulink/mobile-core';
  import { CONFIG } from '../lib/config';
  import { getClasses, getRoster, type ClassItem, type RosterItem } from '../lib/data';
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
  // Dibuka dari kartu penilaian beranda → halaman detail, tampilkan back.
  // Query dibaca dari prop f7route (bukan location.search: URL diperbarui
  // Framework7 sesudah komponen dipasang saat navigasi SPA).
  interface Props { f7route?: { query?: Record<string, string> } }
  let { f7route }: Props = $props();
  const hasDetailContext = $derived(Boolean(f7route?.query?.assessment));

  const maxScore = $derived(assessments.find((a) => a.id === assessmentId)?.maxScore ?? 100);
  const assessmentTitle = $derived(assessments.find((a) => a.id === assessmentId)?.title ?? '');
  const filledCount = $derived(roster.filter((s) => (scores[s.id] ?? '').trim() !== '').length);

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
    if (!assessments.some((a) => a.id === assessmentId)) assessmentId = assessments[0]?.id ?? '';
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

  <div style="padding-bottom:220px">
    <Block strong inset class="edu-form-card">
      <div class="edu-field-label"><span class="edu-field-label-text">{t('gradeinput.class')}</span>
<select aria-label={t('gradeinput.class')} class="edu-field" value={classId} onchange={(e: Event) => { classId = (e.target as HTMLSelectElement).value; assessmentId = ''; void loadBoard(); }}>
          {#each classes as c (c.id)}
            <option value={c.id} selected={c.id === classId}>{c.name}</option>
          {/each}
        </select></div>
      <div class="edu-field-label"><span class="edu-field-label-text">{t('gradeinput.assessment')}</span>
<select aria-label={t('gradeinput.assessment')} class="edu-field" value={assessmentId} onchange={(e: Event) => { assessmentId = (e.target as HTMLSelectElement).value; void loadBoard(); }}>
          {#each assessments as a (a.id)}
            <option value={a.id} selected={a.id === assessmentId}>{a.title}</option>
          {/each}
        </select></div>
    </Block>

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
        </p>
        <Button fill large disabled={busy || roster.length === 0} onclick={submit}>
          {busy ? t('gradeinput.saving') : t('gradeinput.save')}
        </Button>
      </div>
    {:else}
      <Block strong inset class="edu-empty"><strong>{t('gradeinput.empty_title')}</strong><span>{t('gradeinput.empty_body')}</span></Block>
    {/if}
  </div>
</Page>
