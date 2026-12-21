<script lang="ts">
  import { onMount } from 'svelte';
  import { Page } from 'framework7-svelte';
  import PageHeader from '@edulink/mobile-core/ui/molecules/PageHeader.svelte';
  import EmptyState from '@edulink/mobile-core/ui/atoms/EmptyState.svelte';
  import LoadError from '@edulink/mobile-core/ui/molecules/LoadError.svelte';
  import { fmtDateTime, getAccessToken, gql, refreshTokens } from '@edulink/mobile-core';
  import { CONFIG } from '../lib/config';
  import { getMe, getMyChildren, getStudentDashboard, resolveEducationRole, type ChildItem } from '../lib/data';
  import { t } from '../lib/i18n.svelte';

  interface Assignment { id: string; classId: string; title: string; description: string | null; dueAt: string | null; maxScore: number }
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
      const enr = await gql<{ enrollments: Array<{ studentId: string; classId: string }> }>(
        CONFIG as never,
        'query { enrollments { studentId classId } }',
      ).catch(() => ({ enrollments: [] as Array<{ studentId: string; classId: string }> }));
      let myEnr = isParent ? enr.enrollments.find((e) => e.studentId === selectedChildId) : undefined;
      if (!isParent && !myEnr) {
        const dash = await getStudentDashboard().catch(() => null);
        const ownStudentId = dash?.student?.id;
        myEnr = ownStudentId ? enr.enrollments.find((e) => e.studentId === ownStudentId) : undefined;
      }
      const list = await gql<{ assignments: Assignment[] }>(
        CONFIG as never,
        'query($cid: ID) { assignments(classId: $cid) { id classId title description dueAt maxScore } }',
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

  async function submit(): Promise<void> {
    msg = '';
    if (!content.trim() && !file) {
      msg = t('assignments.err_content_required');
      msgKind = 'err';
      return;
    }
    busy = true;
    try {
      let attachmentUrl: string | null = null;
      if (file) {
        const form = new FormData();
        form.set('file', file, file.name);
        let token = await getAccessToken(CONFIG);
        let res = await postMultipart('/uploads/material', form, token);
        if (res.status === 401) {
          token = (await refreshTokens(CONFIG)).accessToken;
          res = await postMultipart('/uploads/material', form, token);
        }
        const body = await res.json().catch(() => null);
        if (!res.ok) throw new Error(body?.detail || t('assignments.err_submit_failed'));
        attachmentUrl = body.url;
      }
      await gql(
        CONFIG as never,
        `mutation($id: ID!, $c: String, $u: String) { submitAssignment(assignmentId: $id, content: $c, attachmentUrl: $u) { id } }`,
        { id: aid, c: content.trim() || null, u: attachmentUrl },
      );
      content = '';
      file = null;
      msg = t('assignments.notice_submitted');
      msgKind = 'ok';
      await load();
    } catch (e) {
      msg = e instanceof Error ? e.message : t('assignments.err_submit_failed');
      msgKind = 'err';
    }
    busy = false;
  }

  async function pickChild(id: string): Promise<void> {
    selectedChildId = id;
    await load();
  }

  onMount(() => void load());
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
