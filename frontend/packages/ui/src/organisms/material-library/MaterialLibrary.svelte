<!--
  COMPONENT · MaterialLibrary (Svelte 5 Runes)
  Materi pembelajaran dengan lampiran file di MinIO + tautan video pembelajaran.
-->
<script lang="ts">
  import type { MaterialLibraryStrings } from './material-library.types';

  interface Attachment {
    id: string;
    key: string;
    name: string;
    mime: string;
    sizeBytes: number;
    url: string;
  }
  interface MaterialItem {
    id: string;
    classId: string;
    title: string;
    description: string | null;
    url: string | null;
    videoId: string | null;
    createdAt: string;
    attachments: Attachment[];
  }
  interface Option {
    id: string;
    name: string;
    code?: string;
  }
  interface Props {
    initialMaterials: MaterialItem[];
    classes: Option[];
    subjects: Option[];
    videos: Array<{ id: string; title: string; status: string }>;
    canUpload: boolean;
    /** Bahasa UI komponen ('id' default — seluruh label dari kamus ini). */
    /** Label UI dari pemanggil (kamus i18n app). */
    strings: MaterialLibraryStrings;
  }
  let { initialMaterials, classes, subjects, videos, canUpload, strings: STR }: Props = $props();

  let materials = $state<MaterialItem[]>([...initialMaterials]);
  let formClass = $state(classes[0]?.id ?? '');
  let formSubject = $state('');
  let formTitle = $state('');
  let formDescription = $state('');
  let formUrl = $state('');
  let formVideo = $state('');
  let file = $state<File | null>(null);
  let saving = $state(false);
  let error = $state('');
  let notice = $state('');

  function className(id: string) {
    return classes.find((c) => c.id === id)?.name ?? STR.classFallback;
  }
  function videoTitle(id: string | null) {
    if (!id) return '';
    return videos.find((v) => v.id === id)?.title ?? 'Video';
  }
  function fmtSize(bytes: number) {
    if (!bytes) return '—';
    if (bytes >= 1024 * 1024) return `${(bytes / (1024 * 1024)).toFixed(1)} MB`;
    return `${Math.max(1, Math.round(bytes / 1024))} KB`;
  }
  function onFile(e: Event) {
    file = (e.currentTarget as HTMLInputElement).files?.[0] ?? null;
  }

  async function handleSave(e: SubmitEvent) {
    e.preventDefault();
    error = '';
    notice = '';
    if (!formTitle.trim()) {
      error = STR.errTitleRequired;
      return;
    }
    if (!formClass) {
      error = STR.errClassRequired;
      return;
    }
    if (!formUrl.trim() && !formVideo && !file) {
      error = STR.errContentRequired;
      return;
    }
    saving = true;
    try {
      const attachments: Array<{ key: string; name: string; mime: string; size: number; url: string }> = [];
      if (file) {
        const fd = new FormData();
        fd.append('file', file);
        const up = await fetch('/api/materials/upload', { method: 'POST', body: fd });
        const upBody = await up.json();
        if (!up.ok) throw new Error(upBody?.detail || STR.errUploadAttachment);
        attachments.push({
          key: upBody.key,
          name: upBody.name,
          mime: upBody.mime,
          size: upBody.size,
          url: upBody.url,
        });
      }
      const res = await fetch('/api/materials/create', {
        method: 'POST',
        headers: { 'content-type': 'application/json' },
        body: JSON.stringify({
          classId: formClass,
          subjectId: formSubject || null,
          title: formTitle.trim(),
          description: formDescription.trim() || null,
          url: formUrl.trim() || null,
          videoId: formVideo || null,
          attachments: attachments.map((a) => ({
            key: a.key,
            name: a.name,
            mime: a.mime,
            size: a.size,
          })),
        }),
      });
      const created = await res.json();
      if (!res.ok) throw new Error(created?.detail || STR.errSaveFailed);
      materials = [
        {
          id: created.id,
          classId: formClass,
          title: created.title,
          description: created.description ?? null,
          url: created.url ?? null,
          videoId: created.videoId ?? null,
          createdAt: created.createdAt ?? new Date().toISOString(),
          attachments: (created.attachments ?? []).map((a: any, i: number) => ({
            id: a.id,
            key: a.key,
            name: a.name,
            mime: a.mime,
            sizeBytes: a.sizeBytes,
            url: a.url ?? attachments[i]?.url ?? '',
          })),
        },
        ...materials,
      ];
      formTitle = '';
      formDescription = '';
      formUrl = '';
      formVideo = '';
      formSubject = '';
      file = null;
      notice = STR.noticeSaved;
    } catch (err) {
      error = err instanceof Error ? err.message : STR.errSaveFailedPeriod;
    } finally {
      saving = false;
    }
  }
</script>

<div class="space-y-6">
  {#if canUpload}
    <section class="rounded-xl border border-neutral-200 bg-neutral-0 p-5 shadow-xs">
      <h2 class="text-base font-bold text-neutral-900">{STR.addTitle}</h2>
      <p class="mt-1 text-xs text-neutral-500">
        {STR.addHint}
      </p>
      <form class="mt-4 grid gap-3 sm:grid-cols-2" onsubmit={handleSave}>
        <label class="flex flex-col gap-1 text-xs font-semibold text-neutral-700">
          {STR.fieldTitle}
          <input
            type="text"
            bind:value={formTitle}
            required
            maxlength="200"
            class="h-10 rounded-lg border border-neutral-200 bg-neutral-0 px-3 text-sm font-normal text-neutral-900 focus:border-brand-500 focus:outline-hidden focus:ring-3 focus:ring-brand-500/20"
          />
        </label>
        <label class="flex flex-col gap-1 text-xs font-semibold text-neutral-700">
          {STR.fieldClass}
          <select
            bind:value={formClass}
            class="h-10 rounded-lg border border-neutral-200 bg-neutral-0 px-3 text-sm font-normal text-neutral-900 focus:border-brand-500 focus:outline-hidden focus:ring-3 focus:ring-brand-500/20"
          >
            {#each classes as c}
              <option value={c.id}>{c.name}</option>
            {/each}
          </select>
        </label>
        <label class="flex flex-col gap-1 text-xs font-semibold text-neutral-700">
          {STR.fieldSubject}
          <select
            bind:value={formSubject}
            class="h-10 rounded-lg border border-neutral-200 bg-neutral-0 px-3 text-sm font-normal text-neutral-900 focus:border-brand-500 focus:outline-hidden focus:ring-3 focus:ring-brand-500/20"
          >
            <option value="">{STR.noSubject}</option>
            {#each subjects as s}
              <option value={s.id}>{s.code ? `${s.code} · ` : ''}{s.name}</option>
            {/each}
          </select>
        </label>
        <label class="flex flex-col gap-1 text-xs font-semibold text-neutral-700">
          {STR.fieldVideo}
          <select
            bind:value={formVideo}
            class="h-10 rounded-lg border border-neutral-200 bg-neutral-0 px-3 text-sm font-normal text-neutral-900 focus:border-brand-500 focus:outline-hidden focus:ring-3 focus:ring-brand-500/20"
          >
            <option value="">{STR.noVideo}</option>
            {#each videos.filter((v) => v.status === 'ready') as v}
              <option value={v.id}>{v.title}</option>
            {/each}
          </select>
        </label>
        <label class="flex flex-col gap-1 text-xs font-semibold text-neutral-700">
          {STR.fieldUrl}
          <input
            type="url"
            bind:value={formUrl}
            placeholder="https://..."
            class="h-10 rounded-lg border border-neutral-200 bg-neutral-0 px-3 text-sm font-normal text-neutral-900 focus:border-brand-500 focus:outline-hidden focus:ring-3 focus:ring-brand-500/20"
          />
        </label>
        <label class="flex flex-col gap-1 text-xs font-semibold text-neutral-700">
          {STR.fieldFile}
          <input
            type="file"
            accept=".pdf,.doc,.docx,.xls,.xlsx,.ppt,.pptx,.zip,.txt,.csv,image/png,image/jpeg,image/webp,image/gif"
            onchange={onFile}
            class="h-10 rounded-lg border border-neutral-200 bg-neutral-0 px-2 py-1.5 text-sm font-normal text-neutral-900 file:mr-2 file:rounded file:border-0 file:bg-neutral-100 file:px-2 file:py-1 file:text-xs file:font-semibold file:text-neutral-700"
          />
        </label>
        <label class="flex flex-col gap-1 text-xs font-semibold text-neutral-700 sm:col-span-2">
          {STR.fieldDescription}
          <textarea
            bind:value={formDescription}
            rows="2"
            class="rounded-lg border border-neutral-200 bg-neutral-0 px-3 py-2 text-sm font-normal text-neutral-900 focus:border-brand-500 focus:outline-hidden focus:ring-3 focus:ring-brand-500/20"
          ></textarea>
        </label>
        {#if error}
          <p role="alert" class="rounded-lg border border-danger-200 bg-danger-50 px-3 py-2 text-xs font-medium text-danger-700 sm:col-span-2">{error}</p>
        {/if}
        {#if notice}
          <p role="status" class="rounded-lg border border-success-200 bg-success-50 px-3 py-2 text-xs font-medium text-success-700 sm:col-span-2">{notice}</p>
        {/if}
        <div class="sm:col-span-2">
          <button
            type="submit"
            disabled={saving}
            class="inline-flex h-10 items-center rounded-lg bg-brand-600 px-4 text-xs font-semibold text-white hover:bg-brand-700 disabled:opacity-60"
          >
            {saving ? STR.saving : STR.saveButton}
          </button>
        </div>
      </form>
    </section>
  {/if}

  <section class="space-y-4">
    <h2 class="text-base font-bold text-neutral-900">{STR.listTitle} ({materials.length})</h2>
    {#if materials.length === 0}
      <div class="rounded-xl border border-dashed border-neutral-300 bg-neutral-0 p-8 text-center">
        <p class="text-sm font-semibold text-neutral-800">{STR.emptyTitle}</p>
        <p class="mt-1 text-xs text-neutral-500">{STR.emptyBody}</p>
      </div>
    {:else}
      <div class="space-y-3">
        {#each materials as m (m.id)}
          <article class="rounded-xl border border-neutral-200 bg-neutral-0 p-4 shadow-xs">
            <div class="flex flex-wrap items-center gap-2">
              <span class="rounded-full bg-neutral-100 px-2 py-0.5 text-[11px] font-medium text-neutral-700">{className(m.classId)}</span>
              {#if m.videoId}
                <span class="rounded-full bg-info-100 px-2 py-0.5 text-[11px] font-semibold text-info-800">{STR.videoBadgePrefix} {videoTitle(m.videoId)}</span>
              {/if}
            </div>
            <h3 class="mt-1.5 text-sm font-bold text-neutral-900">{m.title}</h3>
            {#if m.description}
              <p class="mt-1 text-xs text-neutral-600">{m.description}</p>
            {/if}
            <div class="mt-2 flex flex-wrap gap-2">
              {#if m.videoId}
                <a href={`/videos/${m.videoId}`} class="inline-flex h-8 items-center rounded-md bg-brand-600 px-2.5 text-xs font-semibold text-white hover:bg-brand-700">
                  {STR.watchVideo}
                </a>
              {/if}
              {#if m.url}
                <a href={m.url} target="_blank" rel="noopener noreferrer" class="inline-flex h-8 items-center rounded-md border border-neutral-200 px-2.5 text-xs font-medium text-neutral-700 hover:bg-neutral-50">
                  {STR.openReference}
                </a>
              {/if}
              {#each m.attachments as a (a.id)}
                <a href={a.url} target="_blank" rel="noopener noreferrer" class="inline-flex h-8 items-center gap-1 rounded-md border border-neutral-200 px-2.5 text-xs font-medium text-neutral-700 hover:bg-neutral-50">
                  {a.name} · {fmtSize(a.sizeBytes)}
                </a>
              {/each}
            </div>
          </article>
        {/each}
      </div>
    {/if}
  </section>
</div>
