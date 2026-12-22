<script lang="ts">
  import { onMount } from 'svelte';
  import { Page } from 'framework7-svelte';
  import { assignmentQueue, canRetry, fmtShortDateTime, getAccessToken, gql, refreshTokens, retryBackoffMs, type AssignmentCreatePayload } from '@edulink/mobile-core';
  import PageHeader from '@edulink/mobile-core/ui/molecules/PageHeader.svelte';
  import EmptyState from '@edulink/mobile-core/ui/atoms/EmptyState.svelte';
  import LoadError from '@edulink/mobile-core/ui/molecules/LoadError.svelte';
  import { tabLink } from '@edulink/mobile-core';
  import { CONFIG } from '../lib/config';
  import { getAssignments, getClasses, getSubjects, type AssignmentItem, type ClassItem, type Subject } from '../lib/data';
  import { t } from '../lib/i18n.svelte';

  interface Material { id: string; classId: string; title: string; description: string | null; url: string | null; createdAt: string }

  let classes = $state<ClassItem[]>([]);
  let subjects = $state<Subject[]>([]);
  let assignments = $state<AssignmentItem[]>([]);
  let materials = $state<Material[]>([]);
  let loaded = $state(false);
  let failed = $state(false);
  let tab = $state<'tugas' | 'materi'>('tugas');
  let msg = $state('');
  let msgKind = $state<'ok' | 'err'>('ok');
  let busy = $state(false);

  // form tugas
  let aClassId = $state('');
  let aSubjectId = $state('');
  let aTitle = $state('');
  let aDescription = $state('');
  let aDue = $state('');
  let aMax = $state('100');
  let aFile = $state<File | null>(null);
  let pendingAssignments = $state(0);

  // form materi
  let mClassId = $state('');
  let mTitle = $state('');
  let mDescription = $state('');
  let mUrl = $state('');

  const className = (id: string) => classes.find((c) => c.id === id)?.name ?? t('asg.class_fallback');
  const subjectName = (id: string | null) => (id ? subjects.find((s) => s.id === id)?.name ?? '' : '');

  async function load(): Promise<void> {
    failed = false;
    loaded = false;
    try {
      const [cls, sub, asg, mat] = await Promise.all([
        getClasses(),
        getSubjects().catch(() => [] as Subject[]),
        getAssignments(),
        gql<{ materials: Material[] }>(CONFIG as never, `query { materials { id classId title description url createdAt } }`).catch(() => ({ materials: [] as Material[] })),
      ]);
      classes = cls;
      subjects = sub;
      assignments = asg;
      materials = mat.materials ?? [];
      if (!aClassId) aClassId = classes[0]?.id ?? '';
      if (!mClassId) mClassId = classes[0]?.id ?? '';
    } catch {
      failed = true;
    }
    loaded = true;
  }

  async function postAssignment(payload: AssignmentCreatePayload): Promise<void> {
    await gql(
      CONFIG as never,
      `mutation($sid: ID, $cid: ID!, $sub: ID, $t: String!, $d: String, $due: String, $ms: Float, $att: String) {
        createAssignment(schoolId: $sid, classId: $cid, subjectId: $sub, title: $t, description: $d, dueAt: $due, maxScore: $ms, attachmentUrl: $att) { id }
      }`,
      { sid: payload.schoolId, cid: payload.classId, sub: payload.subjectId, t: payload.title, d: payload.description, due: payload.dueAt, ms: payload.maxScore, att: payload.attachmentUrl },
    );
  }

  async function uploadAttachment(file: File): Promise<string> {
    const form = new FormData();
    form.set('file', file, file.name);
    const origin = CONFIG.apiUrl.replace(/\/graphql$/, '');
    const post = (token: string | null) =>
      fetch(`${origin}/uploads/material`, { method: 'POST', headers: token ? { authorization: `Bearer ${token}` } : {}, body: form });
    let res = await post(await getAccessToken(CONFIG));
    if (res.status === 401) res = await post((await refreshTokens(CONFIG)).accessToken);
    const body = await res.json().catch(() => null);
    if (!res.ok) throw new Error(body?.detail || 'Upload lampiran gagal.');
    return String(body.url);
  }

  async function refreshPendingAssignments(): Promise<void> {
    pendingAssignments = await assignmentQueue.list().then((l) => l.length).catch(() => 0);
  }

  async function syncAssignmentQueue(): Promise<void> {
    const items = await assignmentQueue.list().catch(() => []);
    let synced = 0;
    for (const item of items) {
      if (!canRetry(item)) continue;
      try {
        await postAssignment(item.payload);
        await assignmentQueue.remove(item.id);
        synced++;
      } catch {
        const attempts = item.attempts + 1;
        await assignmentQueue.add({ ...item, attempts, lastError: 'Gagal terkirim', nextAttemptAt: Date.now() + retryBackoffMs(attempts) });
      }
    }
    await refreshPendingAssignments();
    if (synced > 0) {
      msg = t('asg.offline_synced', { count: synced });
      msgKind = 'ok';
      await load();
    }
  }

  async function createAssignment(): Promise<void> {
    msg = '';
    if (!aClassId || !aTitle.trim()) {
      msg = t('asg.err_required');
      msgKind = 'err';
      return;
    }
    const ms = Number(aMax);
    if (!Number.isFinite(ms) || ms <= 0 || ms > 1000) {
      msg = t('asg.err_max');
      msgKind = 'err';
      return;
    }
    busy = true;
    try {
      const dueIso = aDue ? new Date(aDue).toISOString() : null;
      // Lampiran butuh online (upload dulu); payload offline tanpa lampiran.
      const attachmentUrl = aFile && navigator.onLine ? await uploadAttachment(aFile) : null;
      const payload: AssignmentCreatePayload = {
        schoolId: null, classId: aClassId, subjectId: aSubjectId || null,
        title: aTitle.trim(), description: aDescription.trim() || null,
        dueAt: dueIso, maxScore: ms, attachmentUrl,
      };
      if (navigator.onLine) {
        await postAssignment(payload);
        aTitle = ''; aDescription = ''; aDue = ''; aFile = null;
        msg = t('asg.notice_created');
        msgKind = 'ok';
        await load();
      } else {
        await assignmentQueue.add({
          id: crypto.randomUUID(), kind: 'assignment_create', payload,
          submittedAt: Date.now(), attempts: 0,
        });
        await refreshPendingAssignments();
        aTitle = ''; aDescription = ''; aDue = ''; aFile = null;
        msg = t('asg.offline_queued');
        msgKind = 'ok';
      }
    } catch (e) {
      msg = e instanceof Error ? e.message : t('asg.err_create');
      msgKind = 'err';
    }
    busy = false;
  }

  async function createMaterial(): Promise<void> {
    msg = '';
    if (!mClassId || !mTitle.trim()) {
      msg = t('asg.err_material_required');
      msgKind = 'err';
      return;
    }
    busy = true;
    try {
      await gql(
        CONFIG as never,
        `mutation($cid: ID!, $t: String!, $d: String, $u: String) { createMaterial(classId: $cid, title: $t, description: $d, url: $u) { id } }`,
        { cid: mClassId, t: mTitle.trim(), d: mDescription.trim() || null, u: mUrl.trim() || null },
      );
      mTitle = '';
      mDescription = '';
      mUrl = '';
      msg = t('asg.notice_material');
      msgKind = 'ok';
      await load();
    } catch (e) {
      msg = e instanceof Error ? e.message : t('asg.err_material');
      msgKind = 'err';
    }
    busy = false;
  }

  async function removeMaterial(id: string): Promise<void> {
    try {
      await gql(CONFIG as never, `mutation($id: ID!) { deleteMaterial(materialId: $id) }`, { id });
      materials = materials.filter((m) => m.id !== id);
      msg = t('asg.notice_deleted');
      msgKind = 'ok';
    } catch {
      msg = t('asg.err_delete');
      msgKind = 'err';
    }
  }

  onMount(() => {
    void load();
    void refreshPendingAssignments().then(() => void syncAssignmentQueue());
    const onOnline = () => void syncAssignmentQueue();
    window.addEventListener('online', onOnline);
    return () => window.removeEventListener('online', onOnline);
  });
</script>

<Page>
  <PageHeader title={t('asg.title')} subtitle={t('asg.subtitle')} backHref="/" />

  <div style="padding-bottom:132px">
    {#if failed}
      <LoadError message={t('asg.err_load')} onRetry={load} />
    {/if}

    {#if msg}
      <div class="edu-banner {msgKind === 'err' ? 'edu-banner-error' : 'edu-banner-ok'}" role="status">
        <span class="edu-banner-dot" aria-hidden="true"></span><span>{msg}</span>
      </div>
    {/if}

    <div class="tab-pill-row" role="tablist" aria-label="Jenis konten">
      <button type="button" class="tab-pill" class:active={tab === 'tugas'} aria-pressed={tab === 'tugas'} onclick={() => (tab = 'tugas')}>{t('asg.tab_assignments', { count: assignments.length })}</button>
      <button type="button" class="tab-pill" class:active={tab === 'materi'} aria-pressed={tab === 'materi'} onclick={() => (tab = 'materi')}>{t('asg.tab_materials', { count: materials.length })}</button>
    </div>

    {#if tab === 'tugas'}
      <div class="inline-form">
        <div class="edu-field-label"><span class="edu-field-label-text">{t('asg.class')}</span>
<select aria-label={t('asg.class')} class="edu-field" bind:value={aClassId}>
            {#each classes as c (c.id)}<option value={c.id}>{c.name}</option>{/each}
          </select></div>
        <div class="edu-field-label"><span class="edu-field-label-text">{t('asg.subject_optional')}</span>
<select aria-label={t('asg.subject_optional')} class="edu-field" bind:value={aSubjectId}>
            <option value="">{t('asg.subject_general')}</option>
            {#each subjects as s (s.id)}<option value={s.id}>{s.name}</option>{/each}
          </select></div>
        <label class="edu-field-label">{t('asg.title_label')}
          <input class="edu-field" type="text" bind:value={aTitle} placeholder={t('asg.title_ph')} />
        </label>
        <label class="edu-field-label">{t('asg.description')}
          <textarea class="edu-field" rows="2" bind:value={aDescription} placeholder={t('asg.description_ph')}></textarea>
        </label>
        <div class="inline-form-row">
          <label class="edu-field-label">{t('asg.due')}
            <input class="edu-field" type="datetime-local" bind:value={aDue} />
          </label>
          <label class="edu-field-label">{t('asg.max_score')}
            <input class="edu-field" type="number" min="1" bind:value={aMax} />
          </label>
        </div>
        <label class="edu-field-label">{t('asg.attachment')}
          <input class="edu-field" type="file" accept=".pdf,.doc,.docx,.xls,.xlsx,.ppt,.pptx,.png,.jpg,.jpeg,.webp,.gif,.zip,.txt,.csv"
            onchange={(e) => (aFile = (e.currentTarget as HTMLInputElement).files?.[0] ?? null)} />
        </label>
        <p class="muted-note">{t('asg.attachment_hint')}</p>
        {#if pendingAssignments > 0}
          <p class="muted-note" role="status">{t('asg.offline_pending', { count: pendingAssignments })}</p>
        {/if}
        <div class="form-actions">
          <button type="button" class="edu-btn-primary" disabled={busy} onclick={() => void createAssignment()}>{busy ? t('asg.saving') : t('asg.create')}</button>
        </div>
      </div>

      {#if !loaded}
        <div class="list-gap"><div class="edu-skeleton" style="height:74px"></div></div>
      {:else if assignments.length === 0}
        <div class="page-pad-x"><EmptyState title={t('asg.empty_title')} body={t('asg.empty_body')} icon="M9 11l3 3 8-8M20 12v6a2 2 0 0 1-2 2H6a2 2 0 0 1-2-2V6a2 2 0 0 1 2-2h9" /></div>
      {:else}
        <div class="list-gap">
          {#each assignments as a (a.id)}
            <a class="prevent-router edu-card" href={`/assignments/${a.id}`} onclick={(e: Event) => tabLink(e, `/assignments/${a.id}`)}>
              <span class="edu-card-row">
                <span class="edu-card-icon" aria-hidden="true"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M9 11l3 3 8-8M20 12v6a2 2 0 0 1-2 2H6a2 2 0 0 1-2-2V6a2 2 0 0 1 2-2h9"/></svg></span>
                <span class="edu-card-body">
                  <span class="edu-card-head">
                    <span class="edu-card-title">{a.title}</span>
                    <span class="dash-chip">{t('asg.max_chip', { max: a.maxScore })}</span>
                  </span>
                  <span class="edu-card-meta">
                    <span class="edu-meta-item">{className(a.classId)}</span>
                    {#if subjectName(a.subjectId)}<span class="edu-meta-item">{subjectName(a.subjectId)}</span>{/if}
                    <span class="edu-meta-item">{fmtShortDateTime(a.dueAt)}</span>
                    {#if a.attachmentUrl}<a class="edu-meta-item" href={a.attachmentUrl} target="_blank" rel="noopener" onclick={(e: Event) => e.stopPropagation()}>{t('asg.attachment')}</a>{/if}
                  </span>
                </span>
              </span>
            </a>
          {/each}
        </div>
      {/if}
    {:else}
      <div class="inline-form">
        <div class="edu-field-label"><span class="edu-field-label-text">{t('asg.class')}</span>
<select aria-label={t('asg.class')} class="edu-field" bind:value={mClassId}>
            {#each classes as c (c.id)}<option value={c.id}>{c.name}</option>{/each}
          </select></div>
        <label class="edu-field-label">{t('asg.material_title')}
          <input class="edu-field" type="text" bind:value={mTitle} placeholder={t('asg.material_title_ph')} />
        </label>
        <label class="edu-field-label">{t('asg.description')}
          <textarea class="edu-field" rows="2" bind:value={mDescription} placeholder={t('asg.material_desc_ph')}></textarea>
        </label>
        <label class="edu-field-label">{t('asg.material_url')}
          <input class="edu-field" type="url" bind:value={mUrl} placeholder="https://..." />
        </label>
        <div class="form-actions">
          <button type="button" class="edu-btn-primary" disabled={busy} onclick={() => void createMaterial()}>{busy ? t('asg.saving') : t('asg.add_material')}</button>
        </div>
      </div>

      {#if !loaded}
        <div class="list-gap"><div class="edu-skeleton" style="height:74px"></div></div>
      {:else if materials.length === 0}
        <div class="page-pad-x"><EmptyState title={t('asg.materials_empty_title')} body={t('asg.materials_empty_body')} icon="M4 19.5A2.5 2.5 0 0 1 6.5 17H20M4 19.5V5a2 2 0 0 1 2-2h12v14H6.5A2.5 2.5 0 0 0 4 19.5z" /></div>
      {:else}
        <div class="list-gap">
          {#each materials as m (m.id)}
            <div class="edu-card">
              <span class="edu-card-row">
                <span class="edu-card-icon" aria-hidden="true"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M4 19.5A2.5 2.5 0 0 1 6.5 17H20M4 19.5V5a2 2 0 0 1 2-2h12v14H6.5A2.5 2.5 0 0 0 4 19.5z"/></svg></span>
                <span class="edu-card-body">
                  <span class="edu-card-head">
                    <span class="edu-card-title">{m.title}</span>
                    <span class="dash-chip">{className(m.classId)}</span>
                  </span>
                  {#if m.description}<span class="edu-card-text">{m.description}</span>{/if}
                  <span class="form-actions" style="margin-top:8px">
                    {#if m.url}<a class="edu-btn-outline" href={m.url} target="_blank" rel="noopener">{t('asg.open_material')}</a>{/if}
                    <button type="button" class="edu-btn-outline-danger" onclick={() => void removeMaterial(m.id)}>{t('asg.delete')}</button>
                  </span>
                </span>
              </span>
            </div>
          {/each}
        </div>
      {/if}
    {/if}
  </div>
</Page>
