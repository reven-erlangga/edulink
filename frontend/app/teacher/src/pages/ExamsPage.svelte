<script lang="ts">
  import { onMount } from 'svelte';
  import { Page } from 'framework7-svelte';
  import PageHeader from '@edulink/mobile-core/ui/molecules/PageHeader.svelte';
  import EmptyState from '@edulink/mobile-core/ui/atoms/EmptyState.svelte';
  import LoadError from '@edulink/mobile-core/ui/molecules/LoadError.svelte';
  import { fmtDateTime, tabLink } from '@edulink/mobile-core';
  import {
    createExam,
    getExamConfigDefaults,
    getExams,
    type ExamDefaults,
    type ExamItem,
  } from '@edulink/mobile-core';
  import { getClasses, getSubjects, type ClassItem, type Subject } from '../lib/data';
  import { t } from '../lib/i18n.svelte';

  let classes = $state<ClassItem[]>([]);
  let subjects = $state<Subject[]>([]);
  let exams = $state<ExamItem[]>([]);
  let defaults = $state<ExamDefaults | null>(null);
  let loaded = $state(false);
  let failed = $state(false);
  let busy = $state(false);
  let msg = $state('');
  let msgKind = $state<'ok' | 'err'>('ok');

  // Form ujian baru
  let fClass = $state('');
  let fSubject = $state('');
  let fTitle = $state('');
  let fDescription = $state('');
  let fStart = $state('');
  let fEnd = $state('');
  let fDuration = $state('');
  let fShuffleQ = $state(false);
  let fShuffleO = $state(false);
  let fShowResult = $state(true);
  let fProctoring = $state(true);
  let fTabSwitch = $state(true);
  let fFullscreen = $state(false);
  let fCopyPaste = $state(true);
  let fMaxViolations = $state('');

  function toLocalInput(d: Date): string {
    const pad = (n: number) => String(n).padStart(2, '0');
    return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}T${pad(d.getHours())}:${pad(d.getMinutes())}`;
  }

  function statusLabel(status: string): string {
    if (status === 'published') return t('exam.status_published');
    if (status === 'closed') return t('exam.status_closed');
    return t('exam.status_draft');
  }

  async function load(): Promise<void> {
    failed = false;
    loaded = false;
    try {
      const [cls, subj, list, cfg] = await Promise.all([
        getClasses().catch(() => [] as ClassItem[]),
        getSubjects().catch(() => [] as Subject[]),
        getExams(),
        getExamConfigDefaults().catch(() => null),
      ]);
      classes = cls;
      subjects = subj;
      exams = list;
      defaults = cfg;
      if (!fClass && cls.length > 0) fClass = cls[0].id;
      if (cfg) {
        fProctoring = cfg.proctoringEnabled;
        fTabSwitch = cfg.tabSwitchDetection;
        fFullscreen = cfg.fullscreenRequired;
        fCopyPaste = cfg.blockCopyPaste;
        if (!fStart) {
          const now = new Date();
          now.setSeconds(0, 0);
          fStart = toLocalInput(now);
          fEnd = toLocalInput(new Date(now.getTime() + 60 * 60 * 1000));
        }
      }
    } catch {
      failed = true;
    }
    loaded = true;
  }

  async function submitCreate(): Promise<void> {
    if (busy) return;
    msg = '';
    if (!fClass || !fTitle.trim()) {
      msg = t('exam.err_required');
      msgKind = 'err';
      return;
    }
    const startDate = new Date(fStart);
    const endDate = new Date(fEnd);
    const dur = Number.parseInt(fDuration, 10);
    if (Number.isNaN(startDate.getTime()) || Number.isNaN(endDate.getTime())) {
      msg = t('exam.err_datetime');
      msgKind = 'err';
      return;
    }
    if (endDate <= startDate) {
      msg = t('exam.err_window');
      msgKind = 'err';
      return;
    }
    if (!Number.isFinite(dur) || dur < 1) {
      msg = t('exam.err_duration');
      msgKind = 'err';
      return;
    }
    let mv: number | null = null;
    if (fMaxViolations.trim() !== '') {
      const parsed = Number.parseInt(fMaxViolations, 10);
      if (!Number.isFinite(parsed) || parsed < 0) {
        msg = t('exam.err_max_violations');
        msgKind = 'err';
        return;
      }
      mv = parsed;
    }
    busy = true;
    try {
      await createExam({
        classId: fClass,
        subjectId: fSubject || null,
        title: fTitle.trim(),
        description: fDescription.trim() || null,
        startAt: startDate.toISOString(),
        endAt: endDate.toISOString(),
        durationMinutes: dur,
        shuffleQuestions: fShuffleQ,
        shuffleOptions: fShuffleO,
        showResult: fShowResult,
        proctoringEnabled: fProctoring,
        tabSwitchDetection: fTabSwitch,
        fullscreenRequired: fFullscreen,
        blockCopyPaste: fCopyPaste,
        maxViolations: mv,
      });
      msg = t('exam.created');
      msgKind = 'ok';
      fTitle = '';
      fDescription = '';
      fDuration = '';
      await load();
    } catch (e) {
      msg = e instanceof Error && e.message ? e.message : t('exam.create_failed');
      msgKind = 'err';
    }
    busy = false;
  }

  onMount(() => void load());
</script>

<Page>
  <PageHeader title={t('exam.title')} subtitle={t('exam.subtitle')} backHref="/" />

  <div class="page-body exam-page">
    {#if msg}
      <div class={`edu-banner ${msgKind === 'err' ? 'edu-banner-error' : ''}`} role={msgKind === 'err' ? 'alert' : 'status'}>
        <span class="edu-banner-dot" aria-hidden="true"></span><span>{msg}</span>
      </div>
    {/if}

    <h2 class="page-section">{t('exam.list_title')}</h2>
    {#if !loaded}
      <div class="list-gap" aria-busy="true" aria-label={t('common.loading')}>
        <div class="edu-skeleton" style="height:96px"></div>
        <div class="edu-skeleton" style="height:96px"></div>
      </div>
    {:else if failed}
      <LoadError message={t('exam.load_failed')} onRetry={() => void load()} />
    {:else if exams.length === 0}
      <div class="page-pad-x">
        <EmptyState title={t('exam.empty_title')} body={t('exam.empty_body')} icon="M9 11l3 3 8-8M20 12v6a2 2 0 0 1-2 2H6a2 2 0 0 1-2-2V6a2 2 0 0 1 2-2h9" />
      </div>
    {:else}
      <div class="list-gap">
        {#each exams as ex (ex.id)}
          <a
            class="prevent-router edu-card exam-card"
            href={`/exams/${ex.id}`}
            onclick={(e: Event) => tabLink(e, `/exams/${ex.id}`)}
          >
            <span class="edu-card-head">
              <span class="edu-card-title">{ex.title}</span>
              <span class={`dash-chip ${ex.status === 'published' ? 'dash-chip-success' : ex.status === 'closed' ? 'dash-chip-neutral' : 'dash-chip-warn'}`}>
                {statusLabel(ex.status)}
              </span>
            </span>
            <span class="edu-card-meta">
              <span class="edu-meta-item">{ex.className}</span>
              {#if ex.subjectName}<span class="edu-meta-item">{ex.subjectName}</span>{/if}
              <span class="edu-meta-item">{fmtDateTime(ex.startAt)} – {fmtDateTime(ex.endAt)}</span>
            </span>
            <span class="exam-card-stats">
              <span class="dash-chip">{t('exam.q_count', { count: ex.questionCount })}</span>
              <span class="dash-chip">{t('exam.points', { points: ex.totalPoints })}</span>
              <span class="dash-chip">{t('exam.attempts_count', { count: ex.attemptCount })}</span>
              {#if ex.proctoringEnabled}<span class="dash-chip dash-chip-success">{t('exam.proctor_active')}</span>{/if}
            </span>
          </a>
        {/each}
      </div>
    {/if}

    <h2 class="page-section">{t('exam.new_title')}</h2>
    <div class="edu-form-card edu-form-stack exam-form">
      <div class="edu-field-label">
        <span class="edu-field-label-text">{t('exam.field_class')}</span>
        <select class="edu-field" aria-label={t('exam.field_class')} bind:value={fClass}>
          {#each classes as c (c.id)}<option value={c.id}>{c.name}</option>{/each}
        </select>
      </div>
      <div class="edu-field-label">
        <span class="edu-field-label-text">{t('exam.field_subject')}</span>
        <select class="edu-field" aria-label={t('exam.field_subject')} bind:value={fSubject}>
          <option value="">—</option>
          {#each subjects as s (s.id)}<option value={s.id}>{s.name}</option>{/each}
        </select>
      </div>
      <label class="edu-field-label">{t('exam.field_title')}
        <input class="edu-field" type="text" maxlength="200" bind:value={fTitle} placeholder={t('exam.field_title')} />
      </label>
      <label class="edu-field-label">{t('exam.field_description')}
        <textarea class="edu-field" rows="2" bind:value={fDescription} placeholder={t('exam.field_description')}></textarea>
      </label>
      <div class="exam-form-grid">
        <label class="edu-field-label">{t('exam.field_start')}
          <input class="edu-field" type="datetime-local" bind:value={fStart} />
        </label>
        <label class="edu-field-label">{t('exam.field_end')}
          <input class="edu-field" type="datetime-local" bind:value={fEnd} />
        </label>
        <label class="edu-field-label">{t('exam.field_duration')}
          <input class="edu-field" type="number" min="1" max="1440" bind:value={fDuration} placeholder="30" />
        </label>
      </div>

      <div class="exam-toggle-list">
        <label class="exam-check"><input type="checkbox" bind:checked={fShuffleQ} /><span>{t('exam.field_shuffle_q')}</span></label>
        <label class="exam-check"><input type="checkbox" bind:checked={fShuffleO} /><span>{t('exam.field_shuffle_o')}</span></label>
        <label class="exam-check"><input type="checkbox" bind:checked={fShowResult} /><span>{t('exam.field_show_result')}</span></label>
      </div>

      <h3 class="exam-subtitle">{t('exam.section_proctor')}</h3>
      <p class="edu-form-hint">{t('exam.section_proctor_hint')}</p>
      <div class="exam-toggle-list">
        <label class="exam-check"><input type="checkbox" bind:checked={fProctoring} /><span>{t('exam.field_proctoring')}</span></label>
        <label class="exam-check"><input type="checkbox" bind:checked={fTabSwitch} disabled={!fProctoring} /><span>{t('exam.field_tab')}</span></label>
        <label class="exam-check"><input type="checkbox" bind:checked={fFullscreen} disabled={!fProctoring} /><span>{t('exam.field_fullscreen')}</span></label>
        <label class="exam-check"><input type="checkbox" bind:checked={fCopyPaste} disabled={!fProctoring} /><span>{t('exam.field_copy')}</span></label>
      </div>
      <label class="edu-field-label">{t('exam.field_max_violations')}
        <input class="edu-field" type="number" min="0" max="20" bind:value={fMaxViolations} placeholder={defaults ? String(defaults.maxViolations) : '3'} />
      </label>
      <p class="edu-form-hint">{t('exam.field_max_violations_hint')}</p>
      <button type="button" class="edu-btn-primary" disabled={busy} onclick={() => void submitCreate()}>
        {busy ? t('exam.creating') : t('exam.create')}
      </button>
    </div>
  </div>
</Page>
