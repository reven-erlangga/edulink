<!--
  COMPONENT · MaterialManager (Svelte 5 Runes)
  Materi & Bahan Ajar (Teks Rangkuman, Tautan Referensi, Lampiran Modul, & Status Publikasi)
-->
<script lang="ts">
  import type { LearningMaterial } from '@/lib/mock/academic-lms';
  import { pageStrings } from '@/lib/i18n';

  interface Props {
    courseId: string;
    courseName: string;
    materials: LearningMaterial[];
    isTeacher?: boolean;
    /** Bahasa UI komponen ('id' default — seluruh label dari kamus ini). */
    locale?: 'id' | 'en';
  }

  let { courseId, courseName, materials: initialMaterials, isTeacher = true, locale = 'id' }: Props = $props();

  const STR = $derived(pageStrings(locale, 'comp-material-manager'));

  let materialsList = $state<LearningMaterial[]>([...initialMaterials]);
  let activeFilter = $state<'all' | 'published' | 'scheduled' | 'draft'>('all');
  let showCreateModal = $state(false);

  // Form states for new material
  let formTitle = $state('');
  let formSession = $state(9);
  let formSummary = $state('');
  let formRefTitle = $state('');
  let formRefUrl = $state('');
  let formRefList = $state<{ title: string; url: string }[]>([]);
  let formPublishStatus = $state<'draft' | 'published' | 'scheduled'>('published');
  let formScheduledAt = $state('');
  let formAttachments = $state<{ fileName: string; fileSize: string; fileType: 'pdf' | 'docx' | 'slide' }[]>([
    { fileName: 'Modul-Bacaan-Pengayaan.pdf', fileSize: '1.4 MB', fileType: 'pdf' },
  ]);

  const filteredMaterials = $derived(
    materialsList.filter((m) => {
      if (activeFilter === 'all') return true;
      return m.publishStatus === activeFilter;
    })
  );

  function addReference() {
    if (formRefTitle.trim() && formRefUrl.trim()) {
      formRefList = [...formRefList, { title: formRefTitle.trim(), url: formRefUrl.trim() }];
      formRefTitle = '';
      formRefUrl = '';
    }
  }

  function removeReference(idx: number) {
    formRefList = formRefList.filter((_, i) => i !== idx);
  }

  function handleSaveMaterial() {
    if (!formTitle.trim()) return;

    const newMat: LearningMaterial = {
      id: `mat-${Date.now()}`,
      courseId,
      sessionNumber: formSession,
      title: formTitle,
      summaryText: formSummary,
      referenceLinks: [...formRefList],
      attachments: [...formAttachments],
      publishStatus: formPublishStatus,
      publishedAt: formPublishStatus === 'published' ? STR.todayJustNow : undefined,
      scheduledAt: formPublishStatus === 'scheduled' ? formScheduledAt || STR.scheduledFallback : undefined,
      authorName: 'Ratna Sari, M.Pd.',
    };

    materialsList = [newMat, ...materialsList];
    showCreateModal = false;

    // Reset
    formTitle = '';
    formSummary = '';
    formRefList = [];
  }
</script>

<div class="space-y-6">
  <!-- Header Bar -->
  <div class="flex flex-col gap-4 rounded-xl border border-neutral-200 bg-neutral-0 p-5 shadow-xs sm:flex-row sm:items-center sm:justify-between">
    <div>
      <h2 class="text-lg font-bold text-neutral-900">{STR.title}</h2>
      <p class="text-xs text-neutral-500">{courseName} · {STR.subtitle}</p>
    </div>

    <div class="flex items-center gap-2">
      {#if isTeacher}
        <button
          onclick={() => (showCreateModal = true)}
          class="inline-flex items-center gap-1.5 rounded-lg bg-blue-600 px-3.5 py-2 text-xs font-semibold text-white shadow-xs hover:bg-blue-700 cursor-pointer transition-colors"
        >
          <svg class="size-4" fill="none" viewBox="0 0 24 24" stroke="currentColor">
            <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M12 4v16m8-8H4" />
          </svg>
          {STR.uploadNew}
        </button>
      {/if}
    </div>
  </div>

  <!-- Filter Status Tabs -->
  <div class="flex items-center gap-2 border-b border-neutral-200 pb-2">
    <button
      onclick={() => (activeFilter = 'all')}
      class={`rounded-md px-3 py-1.5 text-xs font-medium cursor-pointer ${
        activeFilter === 'all' ? 'bg-neutral-900 text-white' : 'text-neutral-600 hover:bg-neutral-100'
      }`}
    >
      {STR.filterAll} ({materialsList.length})
    </button>
    <button
      onclick={() => (activeFilter = 'published')}
      class={`rounded-md px-3 py-1.5 text-xs font-medium cursor-pointer ${
        activeFilter === 'published' ? 'bg-emerald-700 text-white' : 'text-neutral-600 hover:bg-neutral-100'
      }`}
    >
      {STR.filterPublished} ({materialsList.filter((m) => m.publishStatus === 'published').length})
    </button>
    <button
      onclick={() => (activeFilter = 'scheduled')}
      class={`rounded-md px-3 py-1.5 text-xs font-medium cursor-pointer ${
        activeFilter === 'scheduled' ? 'bg-blue-700 text-white' : 'text-neutral-600 hover:bg-neutral-100'
      }`}
    >
      {STR.filterScheduled} ({materialsList.filter((m) => m.publishStatus === 'scheduled').length})
    </button>
    <button
      onclick={() => (activeFilter = 'draft')}
      class={`rounded-md px-3 py-1.5 text-xs font-medium cursor-pointer ${
        activeFilter === 'draft' ? 'bg-amber-700 text-white' : 'text-neutral-600 hover:bg-neutral-100'
      }`}
    >
      {STR.filterDraft} ({materialsList.filter((m) => m.publishStatus === 'draft').length})
    </button>
  </div>

  <!-- Cards List -->
  <div class="space-y-4">
    {#each filteredMaterials as mat}
      <div class="rounded-xl border border-neutral-200 bg-neutral-0 p-5 shadow-xs transition-all hover:border-neutral-300">
        <div class="flex flex-col gap-3 sm:flex-row sm:items-start sm:justify-between">
          <div class="space-y-1">
            <div class="flex items-center gap-2">
              <span class="rounded bg-neutral-100 px-2 py-0.5 text-[11px] font-bold text-neutral-700">
                {STR.session} #{mat.sessionNumber}
              </span>

              <!-- Status Badge -->
              {#if mat.publishStatus === 'published'}
                <span class="inline-flex items-center gap-1 rounded-full bg-emerald-100 px-2 py-0.5 text-[11px] font-semibold text-emerald-800">
                  <span class="size-1.5 rounded-full bg-emerald-500"></span>
                  {STR.statusPublished}
                </span>
              {:else if mat.publishStatus === 'scheduled'}
                <span class="inline-flex items-center gap-1 rounded-full bg-blue-100 px-2 py-0.5 text-[11px] font-semibold text-blue-800">
                  <span class="size-1.5 rounded-full bg-blue-500"></span>
                  {STR.statusScheduledPrefix} {mat.scheduledAt}
                </span>
              {:else}
                <span class="inline-flex items-center gap-1 rounded-full bg-amber-100 px-2 py-0.5 text-[11px] font-semibold text-amber-800">
                  <span class="size-1.5 rounded-full bg-amber-500"></span>
                  {STR.statusDraft}
                </span>
              {/if}
            </div>

            <h3 class="text-base font-bold text-neutral-900">{mat.title}</h3>
            <p class="text-xs text-neutral-500">
              {STR.by} {mat.authorName} {#if mat.publishedAt}· {STR.releasedOn} {mat.publishedAt}{/if}
            </p>
          </div>

          <div class="flex items-center gap-2">
            <a
              href={`/discussions/material/${mat.id}`}
              class="inline-flex items-center gap-1 rounded-md border border-neutral-200 px-2.5 py-1.5 text-xs font-medium text-neutral-700 hover:bg-neutral-50"
            >
              <svg class="size-3.5 text-neutral-500" fill="none" viewBox="0 0 24 24" stroke="currentColor">
                <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M8 12h.01M12 12h.01M16 12h.01M21 12c0 4.418-4.03 8-9 8a9.863 9.863 0 01-4.255-.949L3 20l1.395-3.72C3.512 15.042 3 13.574 3 12c0-4.418 4.03-8 9-8s9 3.582 9 8z" />
              </svg>
              {STR.discuss}
            </a>
          </div>
        </div>

        <!-- Teks Rangkuman Materi -->
        <div class="mt-4 rounded-lg bg-neutral-50 p-3.5 text-xs leading-relaxed text-neutral-700 border border-neutral-100">
          <p class="font-semibold text-neutral-900 mb-1">{STR.summaryTitle}</p>
          <p>{mat.summaryText}</p>
        </div>

        <!-- Tautan Referensi -->
        {#if mat.referenceLinks.length > 0}
          <div class="mt-3">
            <p class="text-[11px] font-semibold uppercase tracking-wider text-neutral-500">{STR.refsTitle}</p>
            <div class="mt-1.5 flex flex-wrap gap-2">
              {#each mat.referenceLinks as link}
                <a
                  href={link.url}
                  target="_blank"
                  rel="noopener noreferrer"
                  class="inline-flex items-center gap-1.5 rounded-md bg-blue-50/70 border border-blue-200 px-2.5 py-1 text-xs font-medium text-blue-700 hover:bg-blue-100 transition-colors"
                >
                  <svg class="size-3" fill="none" viewBox="0 0 24 24" stroke="currentColor">
                    <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M10 6H6a2 2 0 00-2 2v10a2 2 0 002 2h10a2 2 0 002-2v-4M14 4h6m0 0v6m0-6L10 14" />
                  </svg>
                  {link.title}
                </a>
              {/each}
            </div>
          </div>
        {/if}

        <!-- Lampiran Modul Bacaan -->
        {#if mat.attachments.length > 0}
          <div class="mt-4 border-t border-neutral-100 pt-3">
            <p class="text-[11px] font-semibold uppercase tracking-wider text-neutral-500">{STR.attachmentsTitle}</p>
            <div class="mt-2 grid grid-cols-1 gap-2 sm:grid-cols-2 md:grid-cols-3">
              {#each mat.attachments as file}
                <div class="flex items-center justify-between rounded-lg border border-neutral-200 bg-neutral-0 p-2.5 text-xs hover:border-neutral-300">
                  <div class="flex items-center gap-2 truncate">
                    <span
                      class={`flex size-7 shrink-0 items-center justify-center rounded text-[10px] font-bold uppercase ${
                        file.fileType === 'pdf'
                          ? 'bg-red-100 text-red-700'
                          : file.fileType === 'docx'
                          ? 'bg-blue-100 text-blue-700'
                          : 'bg-amber-100 text-amber-700'
                      }`}
                    >
                      {file.fileType}
                    </span>
                    <div class="truncate">
                      <p class="truncate font-medium text-neutral-800">{file.fileName}</p>
                      <p class="text-[10px] text-neutral-400">{file.fileSize}</p>
                    </div>
                  </div>

                  <button
                    title={STR.downloadTitle}
                    class="rounded-md p-1.5 text-neutral-400 hover:bg-neutral-100 hover:text-neutral-700 cursor-pointer"
                  >
                    <svg class="size-4" fill="none" viewBox="0 0 24 24" stroke="currentColor">
                      <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M4 16v1a3 3 0 003 3h10a3 3 0 003-3v-1m-4-4l-4 4m0 0l-4-4m4 4V4" />
                    </svg>
                  </button>
                </div>
              {/each}
            </div>
          </div>
        {/if}
      </div>
    {/each}
  </div>

  <!-- Modal Unggah Bahan Ajar Baru -->
  {#if showCreateModal}
    <div class="fixed inset-0 z-50 flex items-center justify-center bg-black/45 dark:bg-black/75 p-4 backdrop-blur-xs dark:backdrop-blur-sm transition-colors duration-200">
      <div class="w-full max-w-xl max-h-[90vh] overflow-y-auto rounded-2xl bg-neutral-0 p-6 shadow-xl animate-in fade-in zoom-in-95">
        <div class="flex items-center justify-between border-b border-neutral-100 pb-3">
          <h3 class="text-base font-bold text-neutral-900">{STR.modalTitle}</h3>
          <button
            onclick={() => (showCreateModal = false)}
            class="rounded-lg p-1 text-neutral-400 hover:bg-neutral-100 hover:text-neutral-600 cursor-pointer"
          >
            <svg class="size-5" fill="none" viewBox="0 0 24 24" stroke="currentColor">
              <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M6 18L18 6M6 6l12 12" />
            </svg>
          </button>
        </div>

        <div class="mt-4 space-y-4">
          <div class="grid grid-cols-3 gap-3">
            <div class="col-span-1">
              <label class="block text-xs font-semibold text-neutral-700">{STR.sessionLabel}</label>
              <select
                bind:value={formSession}
                class="mt-1 w-full rounded-lg border border-neutral-200 px-3 py-2 text-sm text-neutral-900 focus:border-blue-500 focus:outline-hidden"
              >
                {#each Array.from({ length: 16 }, (_, i) => i + 1) as s}
                  <option value={s}>{STR.session} #{s}</option>
                {/each}
              </select>
            </div>
            <div class="col-span-2">
              <label class="block text-xs font-semibold text-neutral-700">{STR.fieldMaterialTitle}</label>
              <input
                type="text"
                bind:value={formTitle}
                placeholder={STR.titlePh}
                class="mt-1 w-full rounded-lg border border-neutral-200 px-3 py-2 text-sm text-neutral-900 focus:border-blue-500 focus:outline-hidden"
              />
            </div>
          </div>

          <div>
            <label class="block text-xs font-semibold text-neutral-700">{STR.fieldSummary}</label>
            <textarea
              bind:value={formSummary}
              rows={3}
              placeholder={STR.summaryPh}
              class="mt-1 w-full rounded-lg border border-neutral-200 px-3 py-2 text-sm text-neutral-900 focus:border-blue-500 focus:outline-hidden"
            ></textarea>
          </div>

          <!-- Tambah Tautan Referensi -->
          <div class="rounded-lg bg-neutral-50 p-3 border border-neutral-200">
            <label class="block text-xs font-semibold text-neutral-800">{STR.fieldRef}</label>
            <div class="mt-2 flex gap-2">
              <input
                type="text"
                bind:value={formRefTitle}
                placeholder={STR.refTitlePh}
                class="w-1/2 rounded-md border border-neutral-200 bg-neutral-0 px-2.5 py-1.5 text-xs text-neutral-900 focus:border-blue-500 focus:outline-hidden"
              />
              <input
                type="url"
                bind:value={formRefUrl}
                placeholder="https://..."
                class="w-1/2 rounded-md border border-neutral-200 bg-neutral-0 px-2.5 py-1.5 text-xs text-neutral-900 focus:border-blue-500 focus:outline-hidden"
              />
              <button
                type="button"
                onclick={addReference}
                class="rounded-md bg-neutral-800 px-3 py-1.5 text-xs font-medium text-white hover:bg-neutral-900 cursor-pointer"
              >
                +
              </button>
            </div>

            {#if formRefList.length > 0}
              <div class="mt-2 space-y-1">
                {#each formRefList as ref, idx}
                  <div class="flex items-center justify-between rounded bg-neutral-0 px-2 py-1 text-xs border border-neutral-200">
                    <span class="truncate font-medium text-blue-700">{ref.title} ({ref.url})</span>
                    <button onclick={() => removeReference(idx)} class="text-red-500 hover:text-red-700 cursor-pointer">×</button>
                  </div>
                {/each}
              </div>
            {/if}
          </div>

          <!-- Upload Dropzone -->
          <div>
            <label class="block text-xs font-semibold text-neutral-700">{STR.fieldAttachments}</label>
            <div class="mt-1.5 flex flex-col items-center justify-center rounded-xl border-2 border-dashed border-neutral-200 bg-neutral-50/50 p-5 text-center hover:bg-neutral-50">
              <svg class="size-8 text-neutral-400" fill="none" viewBox="0 0 24 24" stroke="currentColor">
                <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M7 16a4 4 0 01-.88-7.903A5 5 0 1115.9 6L16 6a5 5 0 011 9.9M15 13l-3-3m0 0l-3 3m3-3v12" />
              </svg>
              <p class="mt-1 text-xs text-neutral-600">
                <span class="font-semibold text-blue-600 cursor-pointer">{STR.dropClick}</span> {STR.dropDrag}
              </p>
              <p class="text-[10px] text-neutral-400 mt-0.5">{STR.dropHint}</p>
            </div>
          </div>

          <!-- Status Publikasi -->
          <div class="rounded-lg border border-neutral-200 p-3.5 bg-neutral-50/40">
            <label class="block text-xs font-semibold text-neutral-800 mb-2">{STR.publishStatus}</label>
            <div class="grid grid-cols-3 gap-2">
              <label class={`flex cursor-pointer flex-col items-center rounded-lg border p-2 text-center text-xs transition-all ${
                formPublishStatus === 'published' ? 'border-emerald-500 bg-emerald-50/50 font-bold text-emerald-900' : 'border-neutral-200 bg-neutral-0 text-neutral-700'
              }`}>
                <input type="radio" name="pubStatus" value="published" bind:group={formPublishStatus} class="sr-only" />
                <span>{STR.pubNow}</span>
                <span class="text-[10px] font-normal text-neutral-500 mt-0.5">{STR.pubNowHint}</span>
              </label>

              <label class={`flex cursor-pointer flex-col items-center rounded-lg border p-2 text-center text-xs transition-all ${
                formPublishStatus === 'scheduled' ? 'border-blue-500 bg-blue-50/50 font-bold text-blue-900' : 'border-neutral-200 bg-neutral-0 text-neutral-700'
              }`}>
                <input type="radio" name="pubStatus" value="scheduled" bind:group={formPublishStatus} class="sr-only" />
                <span>{STR.pubScheduled}</span>
                <span class="text-[10px] font-normal text-neutral-500 mt-0.5">{STR.pubScheduledHint}</span>
              </label>

              <label class={`flex cursor-pointer flex-col items-center rounded-lg border p-2 text-center text-xs transition-all ${
                formPublishStatus === 'draft' ? 'border-amber-500 bg-amber-50/50 font-bold text-amber-900' : 'border-neutral-200 bg-neutral-0 text-neutral-700'
              }`}>
                <input type="radio" name="pubStatus" value="draft" bind:group={formPublishStatus} class="sr-only" />
                <span>{STR.pubDraft}</span>
                <span class="text-[10px] font-normal text-neutral-500 mt-0.5">{STR.pubDraftHint}</span>
              </label>
            </div>

            {#if formPublishStatus === 'scheduled'}
              <div class="mt-3">
                <label class="block text-[11px] font-medium text-neutral-700">{STR.scheduledAtLabel}</label>
                <input
                  type="datetime-local"
                  bind:value={formScheduledAt}
                  class="mt-1 w-full rounded-md border border-neutral-200 bg-neutral-0 px-3 py-1.5 text-xs text-neutral-900 focus:border-blue-500 focus:outline-hidden"
                />
              </div>
            {/if}
          </div>
        </div>

        <div class="mt-6 flex justify-end gap-2 border-t border-neutral-100 pt-4">
          <button
            onclick={() => (showCreateModal = false)}
            class="rounded-lg border border-neutral-200 px-4 py-2 text-xs font-medium text-neutral-700 hover:bg-neutral-50 cursor-pointer"
          >
            {STR.cancel}
          </button>
          <button
            onclick={handleSaveMaterial}
            class="rounded-lg bg-blue-600 px-4 py-2 text-xs font-semibold text-white hover:bg-blue-700 cursor-pointer"
          >
            {STR.saveMaterial}
          </button>
        </div>
      </div>
    </div>
  {/if}
</div>
