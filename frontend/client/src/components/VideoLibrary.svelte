<!--
  COMPONENT · VideoLibrary (Svelte 5 Runes)
  Upload video pembelajaran (ke MinIO → HLS tersegmentasi), daftar, status proses,
  dan kode embed iframe.
-->
<script lang="ts">
  interface VideoItem {
    id: string;
    classId: string;
    subjectId: string | null;
    title: string;
    description: string | null;
    status: 'processing' | 'ready' | 'failed';
    errorMessage: string | null;
    durationSeconds: number | null;
    sizeBytes: number;
    segmentsCount: number;
    segmentSeconds: number;
    thumbnailUrl: string | null;
    hlsUrl: string | null;
    embedUrl: string;
    watchUrl: string;
    embedCode: string;
    renditionCount: number;
    createdAt: string;
  }

  interface Option {
    id: string;
    name: string;
    code?: string;
  }

  interface Props {
    initialVideos: VideoItem[];
    classes: Option[];
    subjects: Option[];
    canUpload: boolean;
  }

  let { initialVideos, classes, subjects, canUpload }: Props = $props();

  let videos = $state<VideoItem[]>([...initialVideos]);
  let filterClass = $state('');
  let formClass = $state(classes[0]?.id ?? '');
  let formSubject = $state('');
  let formTitle = $state('');
  let formDescription = $state('');
  let selectedFile = $state<File | null>(null);
  let uploading = $state(false);
  let progress = $state(0);
  let uploadError = $state('');
  let notice = $state('');
  let copiedId = $state('');

  let filtered = $derived(
    filterClass ? videos.filter((v) => v.classId === filterClass) : videos,
  );
  let pendingKey = $derived(
    videos
      .filter((v) => v.status === 'processing')
      .map((v) => v.id)
      .sort()
      .join(','),
  );

  function className(id: string): string {
    return classes.find((c) => c.id === id)?.name ?? 'Kelas';
  }

  function fmtDuration(sec: number | null): string {
    if (!sec || sec <= 0) return '—';
    const m = Math.floor(sec / 60);
    const s = Math.round(sec % 60);
    return `${m}:${String(s).padStart(2, '0')}`;
  }

  function fmtSize(bytes: number): string {
    if (!bytes) return '—';
    if (bytes >= 1024 * 1024 * 1024) return `${(bytes / (1024 * 1024 * 1024)).toFixed(2)} GB`;
    if (bytes >= 1024 * 1024) return `${(bytes / (1024 * 1024)).toFixed(1)} MB`;
    return `${Math.max(1, Math.round(bytes / 1024))} KB`;
  }

  function fmtDate(iso: string): string {
    if (!iso) return '—';
    const d = new Date(iso);
    if (Number.isNaN(d.getTime())) return iso;
    return d.toLocaleDateString('id-ID', { day: '2-digit', month: '2-digit', year: 'numeric' });
  }

  function onFileChange(e: Event) {
    const input = e.currentTarget as HTMLInputElement;
    selectedFile = input.files?.[0] ?? null;
    uploadError = '';
  }

  function uploadWithProgress(form: FormData): Promise<any> {
    return new Promise((resolve, reject) => {
      const xhr = new XMLHttpRequest();
      xhr.open('POST', '/api/videos/upload');
      xhr.upload.onprogress = (ev) => {
        if (ev.lengthComputable) progress = Math.round((ev.loaded / ev.total) * 90);
      };
      xhr.onload = () => {
        let body: any = null;
        try {
          body = JSON.parse(xhr.responseText);
        } catch {
          body = null;
        }
        if (xhr.status >= 200 && xhr.status < 300 && body?.id) {
          resolve(body);
        } else {
          reject(new Error(body?.detail || body?.message || `Upload gagal (${xhr.status})`));
        }
      };
      xhr.onerror = () => reject(new Error('Koneksi terputus saat upload'));
      xhr.send(form);
    });
  }

  async function handleUpload(e: SubmitEvent) {
    e.preventDefault();
    uploadError = '';
    notice = '';
    if (!formTitle.trim()) {
      uploadError = 'Judul video wajib diisi.';
      return;
    }
    if (!formClass) {
      uploadError = 'Pilih kelas terlebih dahulu.';
      return;
    }
    if (!selectedFile) {
      uploadError = 'Pilih file video terlebih dahulu.';
      return;
    }
    uploading = true;
    progress = 0;
    const fd = new FormData();
    fd.append('classId', formClass);
    fd.append('title', formTitle.trim());
    fd.append('description', formDescription.trim());
    if (formSubject) fd.append('subjectId', formSubject);
    fd.append('file', selectedFile);
    try {
      const v = await uploadWithProgress(fd);
      progress = 100;
      const item: VideoItem = {
        id: v.id,
        classId: v.class_id,
        subjectId: v.subject_id ?? null,
        title: v.title,
        description: v.description ?? null,
        status: v.status,
        errorMessage: v.error_message ?? null,
        durationSeconds: v.duration_seconds ?? null,
        sizeBytes: v.size_bytes ?? 0,
        segmentsCount: v.segments_count ?? 0,
        segmentSeconds: v.segment_seconds ?? 6,
        thumbnailUrl: v.thumbnail_url ?? null,
        hlsUrl: v.hls_url ?? null,
        embedUrl: v.embed_url,
        watchUrl: v.watch_url,
        embedCode: v.embed_code,
        renditionCount: (v.renditions ?? []).length,
        createdAt: v.created_at ?? new Date().toISOString(),
      };
      videos = [item, ...videos];
      formTitle = '';
      formDescription = '';
      formSubject = '';
      selectedFile = null;
      notice =
        item.status === 'processing'
          ? 'Video terunggah ke MinIO. Transcode HLS berjalan di latar belakang — halaman akan memperbarui status otomatis.'
          : 'Video siap diputar.';
    } catch (err) {
      uploadError = err instanceof Error ? err.message : 'Upload video gagal.';
    } finally {
      uploading = false;
    }
  }

  async function copyEmbed(v: VideoItem) {
    try {
      await navigator.clipboard.writeText(v.embedCode);
      copiedId = v.id;
      setTimeout(() => {
        if (copiedId === v.id) copiedId = '';
      }, 2000);
    } catch {
      notice = 'Clipboard tidak tersedia — salin kode embed secara manual.';
    }
  }

  async function retryVideo(id: string) {
    notice = '';
    try {
      const res = await fetch(`/api/videos/${id}/retry`, { method: 'POST' });
      const body = await res.json();
      if (!res.ok) throw new Error(body?.detail || 'Gagal memproses ulang');
      videos = videos.map((v) =>
        v.id === id
          ? {
              ...v,
              status: body.status,
              errorMessage: body.error_message ?? null,
              hlsUrl: body.hls_url ?? v.hlsUrl,
              segmentsCount: body.segments_count ?? v.segmentsCount,
              renditionCount: (body.renditions ?? []).length || v.renditionCount,
            }
          : v,
      );
    } catch (err) {
      uploadError = err instanceof Error ? err.message : 'Gagal memproses ulang video.';
    }
  }

  $effect(() => {
    const key = pendingKey;
    if (!key) return;
    const ids = key.split(',');
    const timer = setInterval(async () => {
      for (const id of ids) {
        try {
          const res = await fetch(`/api/videos/${id}/status`);
          if (!res.ok) continue;
          const v = await res.json();
          if (!v?.id) continue;
          if (v.status !== 'processing' || v.hls_url) {
            videos = videos.map((item) =>
              item.id === id
                ? {
                    ...item,
                    status: v.status,
                    errorMessage: v.error_message ?? null,
                    durationSeconds: v.duration_seconds ?? item.durationSeconds,
                    segmentsCount: v.segments_count ?? item.segmentsCount,
                    thumbnailUrl: v.thumbnail_url ?? item.thumbnailUrl,
                    hlsUrl: v.hls_url ?? item.hlsUrl,
                    embedUrl: v.embed_url ?? item.embedUrl,
                    watchUrl: v.watch_url ?? item.watchUrl,
                    embedCode: v.embed_code ?? item.embedCode,
                    renditionCount: (v.renditions ?? []).length || item.renditionCount,
                  }
                : item,
            );
          }
        } catch {
          /* coba lagi pada tick berikutnya */
        }
      }
    }, 2500);
    return () => clearInterval(timer);
  });
</script>

<div class="space-y-6">
  {#if canUpload}
    <section class="rounded-xl border border-neutral-200 bg-neutral-0 p-5 shadow-xs" aria-labelledby="upload-video-title">
      <div class="mb-4">
        <h2 id="upload-video-title" class="text-base font-bold text-neutral-900">Unggah Video Pembelajaran</h2>
        <p class="mt-1 text-xs text-neutral-500">
          Video disimpan di MinIO lalu dipecah menjadi part HLS (segmen pendek + beberapa resolusi) agar pemutaran cepat dan hemat kuota.
        </p>
      </div>

      <form class="grid gap-3 sm:grid-cols-2" onsubmit={handleUpload}>
        <label class="flex flex-col gap-1 text-xs font-semibold text-neutral-700">
          Judul video
          <input
            type="text"
            bind:value={formTitle}
            maxlength="200"
            required
            placeholder="Contoh: Persamaan Linear Satu Variabel"
            class="h-10 rounded-lg border border-neutral-200 bg-neutral-0 px-3 text-sm font-normal text-neutral-900 focus:border-brand-500 focus:outline-hidden focus:ring-3 focus:ring-brand-500/20"
          />
        </label>

        <label class="flex flex-col gap-1 text-xs font-semibold text-neutral-700">
          Kelas
          <select
            bind:value={formClass}
            required
            class="h-10 rounded-lg border border-neutral-200 bg-neutral-0 px-3 text-sm font-normal text-neutral-900 focus:border-brand-500 focus:outline-hidden focus:ring-3 focus:ring-brand-500/20"
          >
            {#each classes as c}
              <option value={c.id}>{c.name}</option>
            {/each}
          </select>
        </label>

        <label class="flex flex-col gap-1 text-xs font-semibold text-neutral-700">
          Mata pelajaran (opsional)
          <select
            bind:value={formSubject}
            class="h-10 rounded-lg border border-neutral-200 bg-neutral-0 px-3 text-sm font-normal text-neutral-900 focus:border-brand-500 focus:outline-hidden focus:ring-3 focus:ring-brand-500/20"
          >
            <option value="">— Tanpa mapel —</option>
            {#each subjects as s}
              <option value={s.id}>{s.code ? `${s.code} · ` : ''}{s.name}</option>
            {/each}
          </select>
        </label>

        <label class="flex flex-col gap-1 text-xs font-semibold text-neutral-700">
          File video (MP4, WebM, MOV, MKV)
          <input
            type="file"
            accept="video/mp4,video/webm,video/quicktime,video/x-matroska,video/x-msvideo,video/mpeg"
            onchange={onFileChange}
            class="h-10 rounded-lg border border-neutral-200 bg-neutral-0 px-2 py-1.5 text-sm font-normal text-neutral-900 file:mr-2 file:rounded file:border-0 file:bg-neutral-100 file:px-2 file:py-1 file:text-xs file:font-semibold file:text-neutral-700"
          />
        </label>

        <label class="flex flex-col gap-1 text-xs font-semibold text-neutral-700 sm:col-span-2">
          Deskripsi (opsional)
          <textarea
            bind:value={formDescription}
            rows="2"
            placeholder="Ringkasan isi video"
            class="rounded-lg border border-neutral-200 bg-neutral-0 px-3 py-2 text-sm font-normal text-neutral-900 focus:border-brand-500 focus:outline-hidden focus:ring-3 focus:ring-brand-500/20"
          ></textarea>
        </label>

        {#if uploadError}
          <p class="rounded-lg border border-danger-200 bg-danger-50 px-3 py-2 text-xs font-medium text-danger-700 sm:col-span-2" role="alert">
            {uploadError}
          </p>
        {/if}
        {#if notice}
          <p class="rounded-lg border border-success-200 bg-success-50 px-3 py-2 text-xs font-medium text-success-700 sm:col-span-2" role="status">
            {notice}
          </p>
        {/if}

        <div class="flex flex-wrap items-center gap-3 sm:col-span-2">
          <button
            type="submit"
            disabled={uploading}
            class="inline-flex h-10 items-center gap-2 rounded-lg bg-brand-600 px-4 text-xs font-semibold text-white shadow-xs transition-colors hover:bg-brand-700 disabled:cursor-not-allowed disabled:opacity-60"
          >
            {uploading ? `Mengunggah… ${progress}%` : 'Unggah & Proses Video'}
          </button>
          {#if uploading}
            <div class="h-2 w-40 overflow-hidden rounded-full bg-neutral-100" role="progressbar" aria-valuenow={progress} aria-valuemin="0" aria-valuemax="100" aria-label="Progres upload video">
              <div class="h-full rounded-full bg-brand-600 transition-all" style={`width: ${progress}%`}></div>
            </div>
          {/if}
        </div>
      </form>
    </section>
  {/if}

  <section class="space-y-4" aria-labelledby="video-list-title">
    <div class="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
      <div>
        <h2 id="video-list-title" class="text-base font-bold text-neutral-900">Daftar Video ({filtered.length})</h2>
        <p class="text-xs text-neutral-500">Streaming HLS · multi-resolusi · embed iframe</p>
      </div>
      <label class="flex items-center gap-2 text-xs font-medium text-neutral-600">
        Filter kelas
        <select
          bind:value={filterClass}
          class="h-9 rounded-lg border border-neutral-200 bg-neutral-0 px-2.5 text-xs text-neutral-900 focus:border-brand-500 focus:outline-hidden"
        >
          <option value="">Semua kelas</option>
          {#each classes as c}
            <option value={c.id}>{c.name}</option>
          {/each}
        </select>
      </label>
    </div>

    {#if filtered.length === 0}
      <div class="rounded-xl border border-dashed border-neutral-300 bg-neutral-0 p-8 text-center">
        <p class="text-sm font-semibold text-neutral-800">Belum ada video pembelajaran</p>
        <p class="mt-1 text-xs text-neutral-500">
          {canUpload ? 'Unggah video pertama melalui formulir di atas.' : 'Guru belum mengunggah video untuk kelas ini.'}
        </p>
      </div>
    {:else}
      <div class="grid gap-4 sm:grid-cols-2 xl:grid-cols-3">
        {#each filtered as v (v.id)}
          <article class="overflow-hidden rounded-xl border border-neutral-200 bg-neutral-0 shadow-xs">
            <a href={v.watchUrl} class="block aspect-video bg-neutral-900">
              {#if v.thumbnailUrl}
                <img src={v.thumbnailUrl} alt={`Thumbnail ${v.title}`} class="size-full object-cover" loading="lazy" />
              {:else}
                <div class="flex size-full items-center justify-center text-xs font-medium text-neutral-300">
                  {v.status === 'processing' ? 'Sedang diproses…' : 'Belum ada thumbnail'}
                </div>
              {/if}
            </a>
            <div class="space-y-2 p-4">
              <div class="flex flex-wrap items-center gap-1.5">
                {#if v.status === 'ready'}
                  <span class="rounded-full bg-success-100 px-2 py-0.5 text-[11px] font-semibold text-success-800">Siap</span>
                {:else if v.status === 'processing'}
                  <span class="rounded-full bg-info-100 px-2 py-0.5 text-[11px] font-semibold text-info-800">Transcode…</span>
                {:else}
                  <span class="rounded-full bg-danger-100 px-2 py-0.5 text-[11px] font-semibold text-danger-800">Gagal</span>
                {/if}
                <span class="rounded-full bg-neutral-100 px-2 py-0.5 text-[11px] font-medium text-neutral-700">{className(v.classId)}</span>
              </div>
              <h3 class="line-clamp-2 text-sm font-bold text-neutral-900">{v.title}</h3>
              <p class="text-xs text-neutral-500">
                {fmtDuration(v.durationSeconds)} · {fmtSize(v.sizeBytes)}
                {#if v.status === 'ready'}
                  · {v.segmentsCount} part × {v.segmentSeconds} dtk · {v.renditionCount} resolusi
                {/if}
              </p>
              {#if v.description}
                <p class="line-clamp-2 text-xs text-neutral-600">{v.description}</p>
              {/if}
              {#if v.status === 'failed' && v.errorMessage}
                <p class="rounded-md bg-danger-50 px-2 py-1.5 text-[11px] text-danger-700" role="alert">{v.errorMessage}</p>
              {/if}
              <div class="flex flex-wrap items-center gap-2 pt-1">
                <a href={v.watchUrl} class="inline-flex h-8 items-center rounded-md bg-brand-600 px-2.5 text-xs font-semibold text-white hover:bg-brand-700">
                  Tonton
                </a>
                {#if v.status === 'ready'}
                  <button
                    type="button"
                    onclick={() => copyEmbed(v)}
                    class="inline-flex h-8 items-center rounded-md border border-neutral-200 px-2.5 text-xs font-medium text-neutral-700 hover:bg-neutral-50"
                  >
                    {copiedId === v.id ? 'Kode embed tersalin' : 'Salin embed'}
                  </button>
                {/if}
                {#if v.status === 'failed'}
                  <button
                    type="button"
                    onclick={() => retryVideo(v.id)}
                    class="inline-flex h-8 items-center rounded-md border border-neutral-200 px-2.5 text-xs font-medium text-neutral-700 hover:bg-neutral-50"
                  >
                    Proses ulang
                  </button>
                {/if}
              </div>
              <p class="text-[11px] text-neutral-400">Diunggah {fmtDate(v.createdAt)}</p>
            </div>
          </article>
        {/each}
      </div>
    {/if}
  </section>
</div>
