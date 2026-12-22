<script lang="ts">
  import { onMount } from 'svelte';
  import { Page } from 'framework7-svelte';
  import PageHeader from '@edulink/mobile-core/ui/molecules/PageHeader.svelte';
  import EmptyState from '@edulink/mobile-core/ui/atoms/EmptyState.svelte';
  import LoadError from '@edulink/mobile-core/ui/molecules/LoadError.svelte';
  import { canRetry, fmtDateTime, getAccessToken, gql, refreshTokens, retryBackoffMs, submissionQueue, type SubmissionQueueItem } from '@edulink/mobile-core';
  import { CONFIG } from '../lib/config';
  import { getMe, getMyChildren, getMyEnrollments, getStudentDashboard, resolveEducationRole, type ChildItem } from '../lib/data';
  import { t } from '../lib/i18n.svelte';

  interface Assignment { id: string; classId: string; title: string; description: string | null; dueAt: string | null; maxScore: number; attachmentUrl?: string | null }
  interface Submission {
    id: string; studentId: string; studentName: string; content: string | null;
    attachmentUrl: string | null; score: number | null; feedback: string | null;
    late: boolean; submittedAt: string;
  }

  interface Props {
    assignmentId?: string;
    f7route?: { params?: Record<string, string>; query?: Record<string, string> };
  }
  let { assignmentId = '', f7route }: Props = $props();
  const aid = $derived(assignmentId || f7route?.params?.assignmentId || '');

  let assignment = $state<Assignment | null>(null);
  let mySub = $state<Submission | null>(null);
  let childSub = $state<Submission | null>(null);
  let children = $state<ChildItem[]>([]);
  let selectedChildId = $state('');
  let isParent = $state(false);
  let loaded = $state(false);
  let failed = $state(false);
  let busy = $state(false);
  let msg = $state('');
  let msgKind = $state<'ok' | 'err'>('ok');
  let content = $state('');
  let file = $state<File | null>(null);
  let pendingSubs = $state(0);

  async function load(): Promise<void> {
    failed = false;
    loaded = false;
    try {
      const me = await getMe().catch(() => null);
      isParent = resolveEducationRole(me) === 'parent';
      if (isParent) {
        children = await getMyChildren().catch(() => []);
        const fromQuery = f7route?.query?.child ?? '';
        selectedChildId = children.some((c) => c.id === fromQuery) ? fromQuery : (children[0]?.id ?? '');
      }
      const enr = await getMyEnrollments().then((rows) => ({ enrollments: rows })).catch(() => ({ enrollments: [] as Array<{ studentId: string; classId: string; academicYearId: string }> }));
      let myEnr = isParent ? enr.enrollments.find((e) => e.studentId === selectedChildId) : undefined;
      if (!isParent && !myEnr) {
        const dash = await getStudentDashboard().catch(() => null);
        const ownStudentId = dash?.student?.id;
        myEnr = ownStudentId ? enr.enrollments.find((e) => e.studentId === ownStudentId) : undefined;
      }
      const list = await gql<{ assignments: Assignment[] }>(
        CONFIG as never,
        'query($cid: ID) { assignments(classId: $cid) { id classId title description dueAt maxScore attachmentUrl } }',
        { cid: myEnr?.classId ?? null },
      );
      assignment = (list.assignments ?? []).find((a) => a.id === aid) ?? null;
      if (!assignment) {
        loaded = true;
        return;
      }
      if (isParent) {
        const res = await gql<{ assignmentSubmissions: Submission[] }>(
          CONFIG as never,
          'query($id: ID!) { assignmentSubmissions(assignmentId: $id) { id studentId studentName content attachmentUrl score feedback late submittedAt } }',
          { id: aid },
        ).catch(() => null);
        childSub = (res?.assignmentSubmissions ?? []).find((s) => s.studentId === selectedChildId) ?? null;
      } else {
        const mine = await gql<{ mySubmissions: Submission[] }>(
          CONFIG as never,
          'query($id: ID!) { mySubmissions(assignmentId: $id) { id studentId studentName content attachmentUrl score feedback late submittedAt } }',
          { id: aid },
        ).catch(() => null);
        mySub = mine?.mySubmissions?.[0] ?? null;
      }
    } catch {
      failed = true;
    }
    loaded = true;
  }

  async function postMultipart(path: string, form: FormData, token: string | null): Promise<Response> {
    const headers: Record<string, string> = {};
    if (token) headers.authorization = `Bearer ${token}`;
    const origin = CONFIG.apiUrl.replace(/\/graphql$/, '');
    return fetch(`${origin}${path}`, { method: 'POST', headers, body: form });
  }

  async function uploadFile(f: File): Promise<string> {
    const form = new FormData();
    form.set('file', f, f.name);
    let token = await getAccessToken(CONFIG);
    let res = await postMultipart('/uploads/material', form, token);
    if (res.status === 401) {
      token = (await refreshTokens(CONFIG)).accessToken;
      res = await postMultipart('/uploads/material', form, token);
    }
    const body = await res.json().catch(() => null);
    if (!res.ok) throw new Error(body?.detail || t('assignments.err_submit_failed'));
    return String(body.url);
  }

  async function postSubmission(item: SubmissionQueueItem): Promise<void> {
    let attachmentUrl = item.attachmentUrl;
    if (!attachmentUrl && item.file) {
      attachmentUrl = await uploadFile(new File([item.file], item.fileName ?? 'lampiran', { type: item.file.type }));
    }
    await gql(
      CONFIG as never,
      `mutation($id: ID!, $c: String, $u: String) { submitAssignment(assignmentId: $id, content: $c, attachmentUrl: $u) { id } }`,
      { id: item.assignmentId, c: item.content, u: attachmentUrl },
    );
  }

  async function refreshPendingSubs(): Promise<void> {
    pendingSubs = await submissionQueue.list().then((l) => l.filter((i) => i.assignmentId === aid).length).catch(() => 0);
  }

  async function syncSubmissionQueue(): Promise<void> {
    if (typeof navigator !== 'undefined' && !navigator.onLine) { await refreshPendingSubs(); return; }
    const items = (await submissionQueue.list().catch(() => [])).filter((i) => i.assignmentId === aid);
    let synced = 0;
    for (const item of items) {
      if (!canRetry(item)) continue;
      try {
        await postSubmission(item);
        await submissionQueue.remove(item.id);
        synced++;
      } catch {
        const attempts = item.attempts + 1;
        await submissionQueue.add({ ...item, attempts, lastError: 'Gagal terkirim', nextAttemptAt: Date.now() + retryBackoffMs(attempts) }).catch(() => {});
      }
    }
    await refreshPendingSubs();
    if (synced > 0) {
      msg = t('assignments.offline_synced', { count: synced });
      msgKind = 'ok';
      await load();
    }
  }

  async function submit(): Promise<void> {
    msg = '';
    if (!content.trim() && !file) {
      msg = t('assignments.err_content_required');
      msgKind = 'err';
      return;
    }
    busy = true;
    const item: SubmissionQueueItem = {
      id: crypto.randomUUID(), kind: 'assignment_submit', assignmentId: aid,
      content: content.trim() || null, attachmentUrl: null,
      file: file ?? undefined, fileName: file?.name,
      submittedAt: Date.now(), attempts: 0,
    };
    try {
      if (navigator.onLine) {
        await postSubmission(item);
        content = '';
        file = null;
        msg = t('assignments.notice_submitted');
        msgKind = 'ok';
        await load();
      } else {
        throw new Error('offline');
      }
    } catch (e) {
      if (!navigator.onLine || (e instanceof Error && e.message === 'offline')) {
        await submissionQueue.add(item).catch(() => {});
        await refreshPendingSubs();
        content = '';
        file = null;
        msg = t('assignments.offline_queued');
        msgKind = 'ok';
      } else {
        // Gagal lain (server menolak): tetap antrekan agar tidak hilang, pesan jujur.
        await submissionQueue.add(item).catch(() => {});
        await refreshPendingSubs();
        msg = e instanceof Error ? e.message : t('assignments.err_submit_failed');
        msgKind = 'err';
      }
    }
    busy = false;
  }

  async function pickChild(id: string): Promise<void> {
    selectedChildId = id;
    await load();
  }

  onMount(() => {
    void load();
    void refreshPendingSubs().then(() => void syncSubmissionQueue());
    const onOnline = () => void syncSubmissionQueue();
    window.addEventListener('online', onOnline);
    return () => window.removeEventListener('online', onOnline);
  });
</script>

<Page>
  <PageHeader title={assignment?.title ?? t('assignments.title')} subtitle={t('assignments.subtitle')} backHref="/assignments" />
  <div class="page-body" style="padding-bottom:132px">
    {#if msg}
      <div class="edu-banner {msgKind === 'err' ? 'edu-banner-error' : 'edu-banner-ok'}" role={msgKind === 'err' ? 'alert' : 'status'}>
        <span class="edu-banner-dot" aria-hidden="true"></span><span>{msg}</span>
      </div>
    {/if}

    {#if failed}
      <LoadError message={t('assignments.detail_load_failed')} onRetry={() => void load()} />
    {:else if !loaded}
      <div class="list-gap" aria-busy="true"><div class="edu-skeleton" style="height:160px"></div></div>
    {:else if !assignment}
      <EmptyState title={t('assignments.not_found')} body="" icon="M9 11l3 3 8-8M20 12v6a2 2 0 0 1-2 2H6a2 2 0 0 1-2-2V6a2 2 0 0 1 2-2h9" />
    {:else}
      <div class="dash-card dash-card-plain">
        <div class="dash-card-head">
          <span class="dash-card-title">{assignment.title}</span>
          {#if assignment.dueAt}<span class="dash-chip dash-chip-warn">{t('assignments.due')} {fmtDateTime(assignment.dueAt, '')}</span>{/if}
        </div>
        {#if assignment.description}<p class="muted-note" style="margin-top:8px">{assignment.description}</p>{/if}
        <p class="muted-note">{t('assignments.max_score')}: {assignment.maxScore}</p>
        {#if assignment.attachmentUrl}<p class="muted-note"><a href={assignment.attachmentUrl} target="_blank" rel="noopener noreferrer">{t('materials.open_link')}</a></p>{/if}
      </div>

      {#if isParent}
        {#if children.length > 1}
          <div class="dash-chips" style="margin:12px 0">
            {#each children as c (c.id)}
              <button type="button" class="dash-pick" class:active={selectedChildId === c.id} aria-pressed={selectedChildId === c.id} onclick={() => void pickChild(c.id)}>{c.fullName}</button>
            {/each}
          </div>
        {/if}
        {#if childSub}
          <div class="dash-card dash-card-plain">
            <div class="dash-card-head">
              <span class="dash-card-title">{childSub.studentName}</span>
              {#if childSub.score !== null}
                <span class="dash-chip dash-chip-success">{t('assignments.score_label')} {childSub.score}</span>
              {:else}
                <span class="dash-chip dash-chip-primary">{t('assignments.status_submitted')}</span>
              {/if}
              {#if childSub.late}<span class="dash-chip dash-chip-warn">{t('assignments.late')}</span>{/if}
            </div>
            {#if childSub.content}<p class="muted-note">{childSub.content}</p>{/if}
            {#if childSub.feedback}<p class="muted-note">{t('assignments.feedback_label')}: {childSub.feedback}</p>{/if}
            <p class="muted-note">{t('assignments.submitted_at')} {fmtDateTime(childSub.submittedAt, '')}</p>
          </div>
        {:else}
          <EmptyState title={t('assignments.child_not_submitted')} body="" icon="M12 8v4l2.5 2.5M21 12a9 9 0 1 1-18 0 9 9 0 0 1 18 0Z" />
        {/if}
      {:else if mySub}
        <div class="dash-card dash-card-plain" style="margin-top:12px">
          <div class="dash-card-head">
            <span class="dash-card-title">{t('assignments.status_submitted')}</span>
            {#if mySub.score !== null}
              <span class="dash-chip dash-chip-success">{t('assignments.score_label')} {mySub.score}</span>
            {/if}
            {#if mySub.late}<span class="dash-chip dash-chip-warn">{t('assignments.late')}</span>{/if}
          </div>
          {#if mySub.content}<p class="muted-note">{mySub.content}</p>{/if}
          {#if mySub.attachmentUrl}
            <p class="muted-note"><a href={mySub.attachmentUrl} target="_blank" rel="noopener noreferrer">{t('materials.open_link')}</a></p>
          {/if}
          {#if mySub.feedback}<p class="muted-note">{t('assignments.feedback_label')}: {mySub.feedback}</p>{/if}
          <p class="muted-note">{t('assignments.submitted_at')} {fmtDateTime(mySub.submittedAt, '')}</p>
        </div>
      {:else}
        <div class="inline-form" style="margin-top:12px">
          <h2 class="page-section" style="margin-top:0">{t('assignments.submit_title')}</h2>
          <label class="edu-field-label">{t('assignments.submit_title')}
            <textarea class="edu-field" rows="4" bind:value={content} placeholder={t('assignments.submit_content_ph')}></textarea>
          </label>
          <label class="edu-field-label">{t('assignments.submit_file')}
            <input class="edu-field" type="file" onchange={(e) => (file = (e.currentTarget as HTMLInputElement).files?.[0] ?? null)} />
          </label>
          {#if file}<p class="muted-note">{file.name}</p>{/if}
          {#if pendingSubs > 0}<p class="muted-note" role="status">{t('assignments.offline_pending', { count: pendingSubs })}</p>{/if}
          <div class="form-actions">
            <button type="button" class="edu-btn-primary" disabled={busy} onclick={() => void submit()}>
              {busy ? t('assignments.submitting') : t('assignments.submit_button')}
            </button>
          </div>
        </div>
      {/if}
    {/if}
  </div>
</Page>
