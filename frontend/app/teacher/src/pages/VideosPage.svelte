<script lang="ts">
  import { onMount } from 'svelte';
  import { Page } from 'framework7-svelte';
  import { fmtDateTime, fmtFileSize, getAccessToken, gql, refreshTokens } from '@edulink/mobile-core';
  import PageHeader from '@edulink/mobile-core/ui/molecules/PageHeader.svelte';
  import EmptyState from '@edulink/mobile-core/ui/atoms/EmptyState.svelte';
  import LoadError from '@edulink/mobile-core/ui/molecules/LoadError.svelte';
  import VideoPlayer from '@edulink/mobile-core/ui/organisms/VideoPlayer.svelte';
  import { CONFIG } from '../lib/config';
  import { getClasses, type ClassItem } from '../lib/data';
  import { t } from '../lib/i18n.svelte';

  interface VideoItem {
    id: string;
    classId: string;
    title: string;
    description: string | null;
    status: 'processing' | 'ready' | 'failed';
    errorMessage: string | null;
    durationSeconds: number | null;
    sizeBytes: number;
    segmentsCount: number;
    segmentSeconds: number;
    thumbnailUrl: string | null;
    embedUrl: string;
    renditions: Array<{ name: string }>;
    createdAt: string;
  }

  const VIDEO_QUERY = `query {
    learningVideos {
      id classId title description status errorMessage durationSeconds sizeBytes
      segmentsCount segmentSeconds thumbnailUrl embedUrl renditions { name } createdAt
    }
  }`;

  let items = $state<VideoItem[]>([]);
  let classes = $state<ClassItem[]>([]);
  let loaded = $state(false);
  let failed = $state(false);
  let busy = $state(false);
  let msg = $state('');
  let msgKind = $state<'ok' | 'err'>('ok');
  let title = $state('');
  let description = $state('');
  let classId = $state('');
  let file = $state<File | null>(null);

  const className = $derived((id: string) => classes.find((c) => c.id === id)?.name ?? 'Kelas');

  function durationLabel(sec: number | null): string {
    if (!sec || sec <= 0) return '—';
    const m = Math.floor(sec / 60);
    const s = Math.round(sec % 60);
    return `${m}:${String(s).padStart(2, '0')}`;
  }

  async function load(silent = false): Promise<void> {
    if (!silent) {
      failed = false;
      loaded = false;
    }
    try {
      const [res, fetchedClasses] = await Promise.all([
        gql<{ learningVideos: VideoItem[] }>(CONFIG as never, VIDEO_QUERY),
        getClasses(),
      ]);
      items = res.learningVideos ?? [];
      classes = fetchedClasses;
      if (!classId && classes.length > 0) classId = classes[0].id;
    } catch {
      if (!silent) failed = true;
    }
    loaded = true;
  }

  async function postUpload(form: FormData, token: string | null): Promise<Response> {
    const headers: Record<string, string> = {};
    if (token) headers.authorization = `Bearer ${token}`;
    const origin = CONFIG.apiUrl.replace(/\/graphql$/, '');
    return fetch(`${origin}/videos`, { method: 'POST', headers, body: form });
  }

  async function upload(): Promise<void> {
    msg = '';
    if (!title.trim()) {
      msg = t('videos.err_title');
      msgKind = 'err';
      return;
    }
    if (!classId) {
      msg = t('videos.err_class');
      msgKind = 'err';
      return;
    }
    if (!file) {
      msg = t('videos.err_file');
      msgKind = 'err';
      return;
    }
    busy = true;
    try {
      const form = new FormData();
      form.set('classId', classId);
      form.set('title', title.trim());
      if (description.trim()) form.set('description', description.trim());
      form.set('file', file, file.name);

      let token = await getAccessToken(CONFIG);
      let res = await postUpload(form, token);
      if (res.status === 401) {
        token = (await refreshTokens(CONFIG)).accessToken;
        res = await postUpload(form, token);
      }
      const body = await res.json().catch(() => null);
      if (!res.ok) {
        throw new Error(body?.detail || `Upload gagal (HTTP ${res.status}). Coba lagi.`);
      }
      title = '';
      description = '';
      file = null;
      msg = t('videos.notice_uploaded');
      msgKind = 'ok';
      await load(true);
    } catch (e) {
      msg = e instanceof Error ? e.message : t('videos.err_upload');
      msgKind = 'err';
    }
    busy = false;
  }

  onMount(() => {
    void load();
    const timer = setInterval(() => {
      if (items.some((v) => v.status === 'processing')) void load(true);
    }, 3000);
    return () => clearInterval(timer);
  });
</script>

<Page>
  <PageHeader title={t('videos.title')} subtitle={t('videos.subtitle')} backHref="/" />

  <div style="padding-bottom:132px">
    {#if failed}
      <LoadError message={t('videos.err_load')} onRetry={() => void load()} />
    {/if}
    {#if msg}
      <div class="edu-banner {msgKind === 'err' ? 'edu-banner-error' : 'edu-banner-ok'}" role="status">
        <span class="edu-banner-dot" aria-hidden="true"></span><span>{msg}</span>
      </div>
    {/if}

    <div class="inline-form">
      <label class="edu-field-label">{t('videos.form_title')}
        <input class="edu-field" type="text" bind:value={title} maxlength="200" placeholder={t('videos.form_title_ph')} />
      </label>
      <div class="edu-field-label"><span class="edu-field-label-text">{t('videos.class')}</span>
        <select aria-label={t('videos.class')} class="edu-field" bind:value={classId}>
          {#each classes as c (c.id)}
            <option value={c.id}>{c.name}</option>
          {/each}
        </select>
      </div>
      <label class="edu-field-label">{t('videos.file')}
        <input
          class="edu-field"
          type="file"
          accept="video/mp4,video/webm,video/quicktime,video/x-matroska,video/x-msvideo,video/mpeg"
          onchange={(e) => (file = (e.currentTarget as HTMLInputElement).files?.[0] ?? null)}
        />
      </label>
      {#if file}
        <p class="muted-note">{file.name} · {(file.size / (1024 * 1024)).toFixed(1)} MB</p>
      {/if}
      <label class="edu-field-label">{t('videos.description')}
        <textarea class="edu-field" rows="2" bind:value={description} placeholder={t('videos.description_ph')}></textarea>
      </label>
      <div class="form-actions">
        <button type="button" class="edu-btn-primary" disabled={busy} onclick={() => void upload()}>
          {busy ? t('videos.uploading') : t('videos.upload')}
        </button>
      </div>
    </div>

    <h2 class="page-section">{t('videos.list')}</h2>
    {#if !loaded}
      <div class="list-gap"><div class="edu-skeleton" style="height:180px"></div></div>
    {:else if items.length === 0}
      <div class="page-pad-x"><EmptyState title={t('videos.empty_title')} body={t('videos.empty_body')} icon="M10 8.5v7l6-3.5-6-3.5ZM21 8H3v8h18V8Z" /></div>
    {:else}
      <div class="list-gap">
        {#each items as v (v.id)}
          <div class="dash-card dash-card-plain">
            {#if v.status === 'ready'}
              <VideoPlayer
                src={v.embedUrl}
                title={v.title}
                poster={v.thumbnailUrl}
                labels={{ play: t('videos.play'), close: t('videos.close'), openExternal: t('videos.open_external') }}
              />
            {:else if v.thumbnailUrl}
              <img src={v.thumbnailUrl} alt={`Thumbnail ${v.title}`} style="width:100%;aspect-ratio:16/9;object-fit:cover;border-radius:12px" loading="lazy" />
            {:else}
              <div style="width:100%;aspect-ratio:16/9;border-radius:12px;background:var(--edu-card-alt, #1c1c22);display:flex;align-items:center;justify-content:center;color:var(--edu-ink-soft, #9a9aa5);font-size:13px">
                {v.status === 'processing' ? t('videos.processing') : t('videos.no_thumbnail')}
              </div>
            {/if}
            <div class="dash-card-head" style="margin-top:10px">
              <span class="dash-card-title">{v.title}</span>
              {#if v.status === 'ready'}<span class="dash-chip dash-chip-success">{t('videos.status_ready')}</span>
              {:else if v.status === 'processing'}<span class="dash-chip dash-chip-neutral">{t('videos.status_processing')}</span>
              {:else}<span class="dash-chip dash-chip-warn">{t('videos.status_failed')}</span>{/if}
            </div>
            <p class="muted-note">
              {className(v.classId)} · {durationLabel(v.durationSeconds)} · {fmtFileSize(v.sizeBytes)}
              {#if v.status === 'ready'} · {t('videos.parts', { count: v.segmentsCount, seconds: v.segmentSeconds, renditions: v.renditions.length })}{/if}
            </p>
            {#if v.description}<p class="muted-note">{v.description}</p>{/if}
            {#if v.status === 'failed' && v.errorMessage}<p class="muted-note" role="alert">{v.errorMessage}</p>{/if}
            <div class="dash-card-meta">
              <span class="dash-meta-item">{fmtDateTime(v.createdAt, '')}</span>
            </div>
          </div>
        {/each}
      </div>
    {/if}
  </div>
</Page>
