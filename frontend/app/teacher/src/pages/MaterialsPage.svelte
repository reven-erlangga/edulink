<script lang="ts">
  import { onMount } from 'svelte';
  import { Page } from 'framework7-svelte';
  import { fmtDateTime, fmtFileSize, getAccessToken, gql, refreshTokens } from '@edulink/mobile-core';
  import PageHeader from '@edulink/mobile-core/ui/molecules/PageHeader.svelte';
  import EmptyState from '@edulink/mobile-core/ui/atoms/EmptyState.svelte';
  import LoadError from '@edulink/mobile-core/ui/molecules/LoadError.svelte';
  import { CONFIG } from '../lib/config';
  import { getClasses, getSubjects, type ClassItem, type Subject } from '../lib/data';
  import { t } from '../lib/i18n.svelte';

  interface Attachment { id: string; url: string; name: string; mime: string; sizeBytes: number }
  interface MaterialItem {
    id: string;
    classId: string;
    subjectId: string | null;
    title: string;
    description: string | null;
    url: string | null;
    videoId: string | null;
    createdAt: string;
    attachments: Attachment[];
  }
  interface VideoOption { id: string; title: string; embedUrl: string }

  const MATERIALS_QUERY = `query($cid: ID) {
    materials(classId: $cid) {
      id classId subjectId title description url videoId createdAt
      attachments { id url name mime sizeBytes }
    }
  }`;
  const VIDEOS_QUERY = `query { learningVideos(status: "ready") { id title embedUrl } }`;

  let items = $state<MaterialItem[]>([]);
  let classes = $state<ClassItem[]>([]);
  let subjects = $state<Subject[]>([]);
  let videos = $state<VideoOption[]>([]);
  let loaded = $state(false);
  let failed = $state(false);
  let busy = $state(false);
  let msg = $state('');
  let msgKind = $state<'ok' | 'err'>('ok');
  let title = $state('');
  let description = $state('');
  let url = $state('');
  let classId = $state('');
  let subjectId = $state('');
  let videoId = $state('');
  let file = $state<File | null>(null);

  const className = (id: string) => classes.find((c) => c.id === id)?.name ?? t('materials.class_fallback');
  const subjectName = (id: string | null) => (id ? subjects.find((s) => s.id === id)?.name ?? '' : '');
  const videoOf = (id: string | null) => (id ? videos.find((v) => v.id === id) : undefined);

  async function load(): Promise<void> {
    failed = false;
    loaded = false;
    try {
      const [res, fetchedClasses, fetchedSubjects, vidRes] = await Promise.all([
        gql<{ materials: MaterialItem[] }>(CONFIG as never, MATERIALS_QUERY, {}),
        getClasses(),
        getSubjects(),
        gql<{ learningVideos: VideoOption[] }>(CONFIG as never, VIDEOS_QUERY).catch(() => null),
      ]);
      items = (res.materials ?? []).slice().sort((a, b) => b.createdAt.localeCompare(a.createdAt));
      classes = fetchedClasses;
      subjects = fetchedSubjects;
      videos = vidRes?.learningVideos ?? [];
      if (!classId && classes.length > 0) classId = classes[0].id;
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

  async function uploadFile(f: File): Promise<{ key: string; url: string; name: string; mime: string; size: number }> {
    const form = new FormData();
    form.set('file', f, f.name);
    let token = await getAccessToken(CONFIG);
    let res = await postMultipart('/uploads/material', form, token);
    if (res.status === 401) {
      token = (await refreshTokens(CONFIG)).accessToken;
      res = await postMultipart('/uploads/material', form, token);
    }
    const body = await res.json().catch(() => null);
    if (!res.ok) throw new Error(body?.detail || t('materials.err_upload_file'));
    return body;
  }

  async function create(): Promise<void> {
    msg = '';
    if (!title.trim()) {
      msg = t('materials.err_title_required');
      msgKind = 'err';
      return;
    }
    if (!classId) {
      msg = t('materials.err_class_required');
      msgKind = 'err';
      return;
    }
    if (!file && !url.trim() && !videoId) {
      msg = t('materials.err_content_required');
      msgKind = 'err';
      return;
    }
    busy = true;
    try {
      const attachments = file
        ? [await uploadFile(file)]
        : [];
      await gql(
        CONFIG as never,
        `mutation($cid: ID!, $t: String!, $d: String, $u: String, $sid: ID, $vid: ID, $atts: [MaterialAttachmentInput!]) {
          createMaterial(classId: $cid, title: $t, description: $d, url: $u, subjectId: $sid, videoId: $vid, attachments: $atts) { id }
        }`,
        {
          cid: classId,
          t: title.trim(),
          d: description.trim() || null,
          u: url.trim() || null,
          sid: subjectId || null,
          vid: videoId || null,
          atts: attachments.map((a) => ({ key: a.key, name: a.name, mime: a.mime, size: a.size })),
        },
      );
      title = '';
      description = '';
      url = '';
      subjectId = '';
      videoId = '';
      file = null;
      msg = t('materials.notice_saved');
      msgKind = 'ok';
      await load();
    } catch (e) {
      msg = e instanceof Error ? e.message : t('materials.err_save_failed');
      msgKind = 'err';
    }
    busy = false;
  }

  async function remove(id: string): Promise<void> {
    if (!confirm(t('materials.confirm_delete'))) return;
    try {
      await gql(CONFIG as never, `mutation($id: ID!) { deleteMaterial(materialId: $id) }`, { id });
      items = items.filter((i) => i.id !== id);
    } catch (e) {
      msg = e instanceof Error ? e.message : t('materials.err_delete_failed');
      msgKind = 'err';
    }
  }

  onMount(() => void load());
</script>

<Page>
  <PageHeader title={t('materials.title')} subtitle={t('materials.subtitle')} backHref="/" />

  <div style="padding-bottom:132px">
    {#if failed}
      <LoadError message={t('materials.load_failed')} onRetry={() => void load()} />
    {/if}
    {#if msg}
      <div class="edu-banner {msgKind === 'err' ? 'edu-banner-error' : 'edu-banner-ok'}" role="status">
        <span class="edu-banner-dot" aria-hidden="true"></span><span>{msg}</span>
      </div>
    {/if}

    <div class="inline-form">
      <label class="edu-field-label">{t('materials.field_title')}
        <input class="edu-field" type="text" bind:value={title} maxlength="200" placeholder={t('materials.field_title_ph')} />
      </label>
      <div class="edu-field-label"><span class="edu-field-label-text">{t('materials.field_class')}</span>
        <select aria-label={t('materials.field_class')} class="edu-field" bind:value={classId}>
          {#each classes as c (c.id)}
            <option value={c.id}>{c.name}</option>
          {/each}
        </select>
      </div>
      <div class="edu-field-label"><span class="edu-field-label-text">{t('materials.field_subject')}</span>
        <select aria-label={t('materials.field_subject')} class="edu-field" bind:value={subjectId}>
          <option value="">{t('materials.no_subject')}</option>
          {#each subjects as s (s.id)}
            <option value={s.id}>{s.name}</option>
          {/each}
        </select>
      </div>
      <label class="edu-field-label">{t('materials.field_file')}
        <input
          class="edu-field"
          type="file"
          onchange={(e) => (file = (e.currentTarget as HTMLInputElement).files?.[0] ?? null)}
        />
      </label>
      {#if file}
        <p class="muted-note">{file.name} · {fmtFileSize(file.size)}</p>
      {/if}
      <label class="edu-field-label">{t('materials.field_url')}
        <input class="edu-field" type="url" bind:value={url} placeholder="https://…" />
      </label>
      <div class="edu-field-label"><span class="edu-field-label-text">{t('materials.field_video')}</span>
        <select aria-label={t('materials.field_video')} class="edu-field" bind:value={videoId}>
          <option value="">{t('materials.no_video')}</option>
          {#each videos as v (v.id)}
            <option value={v.id}>{v.title}</option>
          {/each}
        </select>
      </div>
      <label class="edu-field-label">{t('materials.field_description')}
        <textarea class="edu-field" rows="2" bind:value={description} placeholder={t('materials.field_description_ph')}></textarea>
      </label>
      <div class="form-actions">
        <button type="button" class="edu-btn-primary" disabled={busy} onclick={() => void create()}>
          {busy ? t('materials.saving') : t('materials.save_button')}
        </button>
      </div>
    </div>

    <h2 class="page-section">{t('materials.list_title')}</h2>
    {#if !loaded}
      <div class="list-gap"><div class="edu-skeleton" style="height:140px"></div></div>
    {:else if items.length === 0}
      <div class="page-pad-x"><EmptyState title={t('materials.empty_title')} body={t('materials.empty_body')} icon="M11 5H6a2 2 0 0 0-2 2v11a2 2 0 0 0 2 2h11a2 2 0 0 0 2-2v-5m-1.4-9.4a2 2 0 1 1 2.8 2.8L12 15l-4 1 1-4 8.6-8.4Z" /></div>
    {:else}
      <div class="list-gap">
        {#each items as m (m.id)}
          <div class="dash-card dash-card-plain">
            <div class="dash-card-head">
              <span class="dash-card-title">{m.title}</span>
              <button type="button" class="dash-chip" onclick={() => void remove(m.id)} aria-label={`${t('materials.delete_label')} ${m.title}`}>{t('materials.delete_label')}</button>
            </div>
            <p class="muted-note">
              {className(m.classId)}{subjectName(m.subjectId) ? ` · ${subjectName(m.subjectId)}` : ''} · {fmtDateTime(m.createdAt, '')}
            </p>
            {#if m.description}<p class="muted-note">{m.description}</p>{/if}
            {#each m.attachments as a (a.id)}
              <p class="muted-note">
                <a href={a.url} target="_blank" rel="noopener noreferrer">{a.name}</a> · {fmtFileSize(a.sizeBytes)}
              </p>
            {/each}
            {#if m.url}
              <p class="muted-note"><a href={m.url} target="_blank" rel="noopener noreferrer">{m.url}</a></p>
            {/if}
            {#if videoOf(m.videoId)}
              <p class="muted-note">
                <a href={videoOf(m.videoId)!.embedUrl} target="_blank" rel="noopener noreferrer">{t('materials.watch_video')}: {videoOf(m.videoId)!.title}</a>
              </p>
            {/if}
          </div>
        {/each}
      </div>
    {/if}
  </div>
</Page>
