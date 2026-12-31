<!-- ORGANISM · VoiceAttendanceSheet — rekam presensi suara, review wajib, Terapkan ke grid (guru). -->
<script lang="ts">
  import { onDestroy, onMount } from 'svelte';
  import {
    ApiError,
    transcribeAttendanceVoice,
    type VoiceAmbiguous,
    type VoiceApplyItem,
    type VoiceConflict,
    type VoiceParseResult,
    type VoiceStatus,
  } from '../../attendance-voice';
  import { portalToBody } from '../../navigation/portal';

  interface Labels {
    title: string;
    subtitle: string;
    record: string;
    stop: string;
    starting: string;
    recording: string;
    remaining: string;
    uploading: string;
    uploadingHint: string;
    cancel: string;
    retry: string;
    rerecord: string;
    transcript: string;
    proposalsTitle: string;
    ambiguousTitle: string;
    ambiguousHint: string;
    conflictsTitle: string;
    conflictsHint: string;
    unrecognizedTitle: string;
    ignoredTitle: string;
    noProposals: string;
    apply: string;
    applyHint: string;
    remove: string;
    undoRemove: string;
    skip: string;
    skipped: string;
    confidence: string;
    notePlaceholder: string;
    statusField: string;
    noteRequired: string;
    applyBlocked: string;
    exceptionOnly: string;
    unsupported: string;
    offline: string;
    micDenied: string;
    micMissing: string;
    micError: string;
    errBadAudio: string;
    errTooLong: string;
    errTooLarge: string;
    errUnavailable: string;
    errTimeout: string;
    errRate: string;
    errNetwork: string;
    errGeneric: string;
    statusHadir: string;
    statusTerlambat: string;
    statusSakit: string;
    statusIzin: string;
    statusAlpa: string;
  }

  interface Props {
    classId: string;
    date: string;
    className?: string;
    sessionId?: string | null;
    maxSeconds?: number;
    offline?: boolean;
    labels?: Partial<Labels>;
    onClose: () => void;
    onApply: (items: VoiceApplyItem[]) => void;
  }

  let {
    classId,
    date,
    className = '',
    sessionId = null,
    maxSeconds = 30,
    offline = false,
    labels = {},
    onClose,
    onApply,
  }: Props = $props();

  const DEFAULTS: Labels = {
    title: 'Isi dengan suara',
    subtitle: 'Ucapkan pengecualian presensi, lalu periksa sebelum diterapkan',
    record: 'Mulai rekam',
    stop: 'Hentikan',
    starting: 'Menyiapkan mikrofon…',
    recording: 'Merekam…',
    remaining: 'Sisa {seconds} dtk',
    uploading: 'Mengirim & mengenali suara…',
    uploadingHint: 'Audio diproses di server lalu langsung dihapus.',
    cancel: 'Batal',
    retry: 'Coba lagi',
    rerecord: 'Rekam ulang',
    transcript: 'Transkrip',
    proposalsTitle: 'Usulan presensi',
    ambiguousTitle: 'Nama ambigu — pilih siswa',
    ambiguousHint: 'Nama berikut cocok dengan lebih dari satu siswa. Pilih salah satu atau lewati.',
    conflictsTitle: 'Status ganda — pilih salah satu',
    conflictsHint: 'Siswa disebut dengan status berbeda. Pilih status yang benar atau lewati.',
    unrecognizedTitle: 'Nama tidak dikenali',
    ignoredTitle: 'Diabaikan',
    noProposals: 'Tidak ada usulan presensi dari rekaman ini.',
    apply: 'Terapkan',
    applyHint: 'Perubahan baru masuk ke daftar presensi — belum dikirim ke server.',
    remove: 'Hapus usulan',
    undoRemove: 'Batalkan hapus',
    skip: 'Lewati',
    skipped: 'Dilewati',
    confidence: 'Keyakinan {percent}%',
    notePlaceholder: 'Catatan (opsional)',
    statusField: 'Status',
    noteRequired: 'Keterangan wajib untuk izin/alpa',
    applyBlocked: 'Lengkapi keterangan wajib untuk izin/alpa sebelum menerapkan.',
    exceptionOnly: 'Dikecualikan tanpa status',
    unsupported: 'Browser ini tidak mendukung rekaman suara. Gunakan input manual.',
    offline: 'Offline — input suara butuh koneksi. Gunakan input manual.',
    micDenied: 'Izin mikrofon ditolak. Izinkan mikrofon atau gunakan input manual.',
    micMissing: 'Mikrofon tidak ditemukan. Gunakan input manual.',
    micError: 'Mikrofon tidak dapat digunakan. Coba lagi atau gunakan input manual.',
    errBadAudio: 'Audio tidak valid / tidak dapat dibaca.',
    errTooLong: 'Rekaman terlalu panjang. Coba rekam lebih singkat.',
    errTooLarge: 'Ukuran audio terlalu besar. Coba rekam lebih singkat.',
    errUnavailable: 'Mesin pengenal suara sedang tidak tersedia. Coba lagi atau isi manual.',
    errTimeout: 'Pengenalan suara melebihi batas waktu. Coba lagi.',
    errRate: 'Terlalu banyak permintaan suara. Tunggu sebentar lalu coba lagi.',
    errNetwork: 'Tidak dapat terhubung ke server. Periksa koneksi lalu coba lagi.',
    errGeneric: 'Gagal memproses rekaman suara. Coba lagi atau isi manual.',
    statusHadir: 'Hadir',
    statusTerlambat: 'Terlambat',
    statusSakit: 'Sakit',
    statusIzin: 'Izin',
    statusAlpa: 'Alpa',
  };
  const l = $derived({ ...DEFAULTS, ...labels });
  const STATUS_VALUES: VoiceStatus[] = ['hadir', 'terlambat', 'sakit', 'izin', 'alpa'];
  const STATUS_LABEL_KEYS: Record<string, keyof Labels> = {
    hadir: 'statusHadir',
    terlambat: 'statusTerlambat',
    sakit: 'statusSakit',
    izin: 'statusIzin',
    alpa: 'statusAlpa',
  };
  const MIME_CANDIDATES = ['audio/webm;codecs=opus', 'audio/webm', 'audio/mp4', 'audio/ogg;codecs=opus'];

  type Phase = 'idle' | 'starting' | 'recording' | 'uploading' | 'review' | 'error' | 'unsupported';

  interface EditableProposal {
    key: string;
    studentId: string;
    studentName: string;
    status: VoiceStatus;
    note: string;
    confidence: number;
    sourceText: string;
    removed: boolean;
  }
  interface AmbiguousState {
    id: string;
    item: VoiceAmbiguous;
    chosen: string | null;
    note: string;
    skipped: boolean;
  }
  interface ConflictState {
    id: string;
    item: VoiceConflict;
    chosen: number | null;
    note: string;
    skipped: boolean;
  }

  let phase = $state<Phase>('idle');
  let errorMsg = $state('');
  let result = $state<VoiceParseResult | null>(null);
  let proposals = $state<EditableProposal[]>([]);
  let ambiguousCases = $state<AmbiguousState[]>([]);
  let conflictCases = $state<ConflictState[]>([]);
  let unrecognized = $state<string[]>([]);
  let ignored = $state<string[]>([]);
  let remaining = $state(maxSeconds);

  // Non-reactive recorder resources
  let mediaRecorder: MediaRecorder | null = null;
  let mediaStream: MediaStream | null = null;
  let chunks: Blob[] = [];
  let timerId: number | null = null;
  let startedAt = 0;
  let discardRecording = false;
  let lastBlob: Blob | null = null;
  let lastFilename = 'voice.webm';
  let disposed = false;

  const isBusy = $derived(phase === 'starting' || phase === 'recording' || phase === 'uploading');
  const activeProposals = $derived(proposals.filter((p) => !p.removed));
  const hasRequiredNoteMissing = $derived.by(() => {
    const needs = (s: string, n: string) => (s === 'izin' || s === 'alpa') && !n.trim();
    if (proposals.some((p) => !p.removed && needs(p.status, p.note))) return true;
    for (const a of ambiguousCases) {
      if (a.chosen && a.item.status && needs(String(a.item.status), a.note)) return true;
    }
    for (const c of conflictCases) {
      if (c.chosen !== null) {
        const opt = c.item.options[c.chosen];
        if (opt && needs(String(opt.status), c.note)) return true;
      }
    }
    return false;
  });
  const hasAnyChoice = $derived(
    activeProposals.length > 0 ||
    ambiguousCases.some((a) => a.chosen !== null) ||
    conflictCases.some((c) => c.chosen !== null),
  );

  function normStatus(raw: string | null | undefined): VoiceStatus {
    const s = String(raw ?? '').toLowerCase();
    return (STATUS_VALUES as string[]).includes(s) ? (s as VoiceStatus) : 'hadir';
  }

  function statusLabel(raw: string | null | undefined): string {
    const key = STATUS_LABEL_KEYS[String(raw ?? '').toLowerCase()];
    return key ? l[key] : String(raw ?? '');
  }

  function stopTimer(): void {
    if (timerId !== null) {
      window.clearInterval(timerId);
      timerId = null;
    }
  }

  function releaseStream(): void {
    if (mediaStream) {
      for (const track of mediaStream.getTracks()) {
        try { track.stop(); } catch { /* ignore */ }
      }
    }
    mediaStream = null;
  }

  function cleanupRecorder(): void {
    stopTimer();
    releaseStream();
    mediaRecorder = null;
    chunks = [];
  }

  function chooseMime(): string {
    if (typeof MediaRecorder === 'undefined' || typeof MediaRecorder.isTypeSupported !== 'function') return '';
    for (const m of MIME_CANDIDATES) {
      if (MediaRecorder.isTypeSupported(m)) return m;
    }
    return '';
  }

  function filenameFor(mime: string): string {
    if (mime.includes('mp4')) return 'voice.m4a';
    if (mime.includes('ogg')) return 'voice.ogg';
    return 'voice.webm';
  }

  function mapError(e: unknown): string {
    if (e instanceof ApiError) {
      if (e.code === 'BAD_AUDIO') return l.errBadAudio;
      if (e.code === 'AUDIO_TOO_LONG') return l.errTooLong;
      if (e.code === 'AUDIO_TOO_LARGE') return l.errTooLarge;
      if (e.code === 'STT_UNAVAILABLE') return l.errUnavailable;
      if (e.code === 'STT_TIMEOUT') return l.errTimeout;
      if (e.code === 'RATE_LIMITED') return l.errRate;
      if (e.code === 'NETWORK') return l.errNetwork;
      if (e.code === 'PERMISSION_DENIED') return l.micError;
    }
    return l.errGeneric;
  }

  function resetReview(): void {
    result = null;
    proposals = [];
    ambiguousCases = [];
    conflictCases = [];
    unrecognized = [];
    ignored = [];
    errorMsg = '';
  }

  function initReview(data: VoiceParseResult): void {
    result = data;
    proposals = (data.proposals ?? []).map((p, i) => ({
      key: `p-${i}-${p.studentId}`,
      studentId: p.studentId,
      studentName: p.studentName,
      status: normStatus(p.status),
      note: p.note ?? '',
      confidence: Number(p.confidence ?? 0),
      sourceText: p.sourceText ?? '',
      removed: false,
    }));
    ambiguousCases = (data.ambiguous ?? []).map((item, i) => ({
      id: `a-${i}`,
      item,
      chosen: null,
      note: item.note ?? '',
      skipped: false,
    }));
    conflictCases = (data.conflicts ?? []).map((item, i) => ({
      id: `c-${i}`,
      item,
      chosen: null,
      note: '',
      skipped: false,
    }));
    unrecognized = data.unrecognized ?? [];
    ignored = data.ignored ?? [];
  }

  async function upload(blob: Blob, filename: string): Promise<void> {
    phase = 'uploading';
    errorMsg = '';
    try {
      const data = await transcribeAttendanceVoice({ classId, date, sessionId, audio: blob, filename });
      if (disposed) return;
      initReview(data);
      phase = 'review';
    } catch (e) {
      if (disposed) return;
      errorMsg = mapError(e);
      phase = 'error';
    }
  }

  function stopRecording(): void {
    if (phase !== 'recording') return;
    stopTimer();
    if (mediaRecorder && mediaRecorder.state !== 'inactive') {
      try { mediaRecorder.stop(); } catch { cleanupRecorder(); }
    } else {
      cleanupRecorder();
      phase = 'idle';
    }
  }

  async function startRecording(): Promise<void> {
    if (offline || typeof navigator === 'undefined' || !navigator.onLine) {
      errorMsg = l.offline;
      phase = 'error';
      return;
    }
    if (!navigator.mediaDevices?.getUserMedia || typeof MediaRecorder === 'undefined') {
      phase = 'unsupported';
      return;
    }
    resetReview();
    lastBlob = null;
    phase = 'starting';
    try {
      const stream = await navigator.mediaDevices.getUserMedia({
        audio: { echoCancellation: true, noiseSuppression: true, autoGainControl: true },
      });
      if (disposed) {
        for (const t of stream.getTracks()) t.stop();
        return;
      }
      mediaStream = stream;
      const mime = chooseMime();
      const rec = mime
        ? new MediaRecorder(stream, { mimeType: mime, audioBitsPerSecond: 64000 })
        : new MediaRecorder(stream);
      mediaRecorder = rec;
      chunks = [];
      discardRecording = false;
      rec.ondataavailable = (ev: BlobEvent) => {
        if (ev.data && ev.data.size > 0) chunks.push(ev.data);
      };
      rec.onerror = () => {
        cleanupRecorder();
        errorMsg = l.micError;
        phase = 'error';
      };
      rec.onstop = () => {
        const type = rec.mimeType || mime || 'audio/webm';
        const parts = chunks.slice();
        cleanupRecorder();
        if (discardRecording) {
          discardRecording = false;
          phase = 'idle';
          return;
        }
        const blob = new Blob(parts, { type });
        if (!blob.size) {
          errorMsg = l.errBadAudio;
          phase = 'error';
          return;
        }
        lastBlob = blob;
        lastFilename = filenameFor(type);
        void upload(blob, lastFilename);
      };
      rec.start();
      startedAt = Date.now();
      remaining = Math.max(1, maxSeconds);
      phase = 'recording';
      timerId = window.setInterval(() => {
        const elapsed = (Date.now() - startedAt) / 1000;
        remaining = Math.max(0, Math.ceil(Math.max(1, maxSeconds) - elapsed));
        if (elapsed >= Math.max(1, maxSeconds)) stopRecording();
      }, 100);
    } catch (e) {
      cleanupRecorder();
      const name = (e as { name?: string } | null)?.name ?? '';
      errorMsg = name === 'NotAllowedError' || name === 'SecurityError'
        ? l.micDenied
        : name === 'NotFoundError' || name === 'OverconstrainedError'
          ? l.micMissing
          : l.micError;
      phase = 'error';
    }
  }

  function cancelRecording(): void {
    discardRecording = true;
    stopTimer();
    if (mediaRecorder && mediaRecorder.state !== 'inactive') {
      try { mediaRecorder.stop(); } catch { cleanupRecorder(); phase = 'idle'; }
    } else {
      cleanupRecorder();
      phase = 'idle';
    }
  }

  function retryUpload(): void {
    if (offline || (typeof navigator !== 'undefined' && !navigator.onLine)) {
      errorMsg = l.offline;
      return;
    }
    if (lastBlob) void upload(lastBlob, lastFilename);
    else void startRecording();
  }

  function rerecord(): void {
    resetReview();
    lastBlob = null;
    phase = 'idle';
  }

  function chooseAmbiguous(a: AmbiguousState, studentId: string): void {
    a.chosen = a.chosen === studentId ? null : studentId;
    a.skipped = false;
  }

  function chooseConflict(c: ConflictState, index: number): void {
    if (c.chosen === index) {
      c.chosen = null;
      c.note = '';
      return;
    }
    c.chosen = index;
    c.note = c.item.options[index]?.note ?? '';
    c.skipped = false;
  }

  function apply(): void {
    if (hasRequiredNoteMissing || !hasAnyChoice) return;
    const items: VoiceApplyItem[] = [];
    const excluded = new Set<string>();
    const add = (studentId: string, studentName: string, status: string, note: string, sourceText: string) => {
      items.push({
        studentId,
        studentName,
        status: normStatus(status),
        note: note.trim(),
        sourceText,
      });
    };
    for (const p of proposals) {
      if (p.removed) continue;
      add(p.studentId, p.studentName, p.status, p.note, p.sourceText);
    }
    for (const a of ambiguousCases) {
      if (!a.chosen) continue;
      const cand = a.item.candidates.find((c) => c.studentId === a.chosen);
      if (!cand) continue;
      if (a.item.status === null || a.item.exceptionOnly) {
        excluded.add(cand.studentId);
        continue;
      }
      add(cand.studentId, cand.studentName, String(a.item.status), a.note, a.item.sourceText || a.item.mention);
    }
    for (const c of conflictCases) {
      if (c.chosen === null) continue;
      const opt = c.item.options[c.chosen];
      if (!opt) continue;
      add(c.item.studentId, c.item.studentName, String(opt.status), c.note, opt.sourceText);
    }
    const finalItems = items.filter((it) => !excluded.has(it.studentId));
    onApply(finalItems);
    onClose();
  }

  function close(): void {
    if (phase === 'recording' || phase === 'starting') {
      discardRecording = true;
      stopTimer();
      if (mediaRecorder && mediaRecorder.state !== 'inactive') {
        try { mediaRecorder.stop(); } catch { /* ignore */ }
      }
      cleanupRecorder();
    }
    onClose();
  }

  onMount(() => {
    if (typeof navigator !== 'undefined' && (!navigator.mediaDevices?.getUserMedia || typeof MediaRecorder === 'undefined')) {
      phase = 'unsupported';
    }
  });

  onDestroy(() => {
    disposed = true;
    discardRecording = true;
    stopTimer();
    if (mediaRecorder && mediaRecorder.state !== 'inactive') {
      try { mediaRecorder.stop(); } catch { /* ignore */ }
    }
    cleanupRecorder();
  });
</script>

<div
  class="att-sheet-backdrop"
  role="presentation"
  use:portalToBody
  onclick={(e: MouseEvent) => { if (e.target === e.currentTarget && !isBusy) close(); }}
>
  <div class="att-sheet voice-sheet" role="dialog" aria-modal="true" aria-labelledby="att-voice-title">
    <div class="att-sheet-head">
      <div style="min-width:0;flex:1">
        <h2 id="att-voice-title" class="att-sheet-title">{l.title}</h2>
        <p class="att-sheet-sub">{className}{date ? ` · ${date}` : ''} · {l.subtitle}</p>
      </div>
      <button
        type="button"
        class="att-sheet-close"
        aria-label={l.cancel}
        title={l.cancel}
        disabled={isBusy}
        onclick={close}
      >
        <svg viewBox="0 0 24 24" width="20" height="20" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" aria-hidden="true"><path d="M18 6L6 18M6 6l12 12"/></svg>
      </button>
    </div>

    {#if phase === 'unsupported'}
      <div class="voice-state" role="alert">
        <p class="voice-state-text">{l.unsupported}</p>
        <div class="att-sheet-actions">
          <button type="button" class="edu-btn-outline" onclick={close}>{l.cancel}</button>
        </div>
      </div>
    {:else if phase === 'idle' || phase === 'starting'}
      <div class="voice-record-box">
        <button
          type="button"
          class="voice-mic-btn"
          class:recording={false}
          disabled={phase === 'starting' || offline}
          aria-label={l.record}
          onclick={() => void startRecording()}
        >
          <svg viewBox="0 0 24 24" width="34" height="34" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
            <rect x="9" y="2" width="6" height="12" rx="3" />
            <path d="M5 10a7 7 0 0 0 14 0M12 17v5M8 22h8" />
          </svg>
        </button>
        <p class="voice-timer" role="status">
          {phase === 'starting' ? l.starting : l.record}
        </p>
        <p class="voice-record-hint">{offline ? l.offline : l.remaining.replace('{seconds}', String(maxSeconds))}</p>
      </div>
      <div class="att-sheet-actions">
        <button type="button" class="edu-btn-outline" onclick={close}>{l.cancel}</button>
        <button
          type="button"
          class="edu-btn-primary"
          disabled={offline || phase === 'starting'}
          onclick={() => void startRecording()}
        >{phase === 'starting' ? l.starting : l.record}</button>
      </div>
    {:else if phase === 'recording'}
      <div class="voice-record-box">
        <button
          type="button"
          class="voice-mic-btn recording"
          aria-label={l.stop}
          onclick={stopRecording}
        >
          <span class="voice-pulse" aria-hidden="true"></span>
          <svg viewBox="0 0 24 24" width="28" height="28" fill="currentColor" aria-hidden="true">
            <rect x="7" y="7" width="10" height="10" rx="2" />
          </svg>
        </button>
        <p class="voice-timer" role="status">{l.recording} · {l.remaining.replace('{seconds}', String(remaining))}</p>
      </div>
      <div class="att-sheet-actions">
        <button type="button" class="edu-btn-outline" onclick={cancelRecording}>{l.cancel}</button>
        <button type="button" class="edu-btn-primary" onclick={stopRecording}>{l.stop}</button>
      </div>
    {:else if phase === 'uploading'}
      <div class="voice-state" aria-busy="true" role="status">
        <span class="voice-spinner" aria-hidden="true"></span>
        <p class="voice-state-title">{l.uploading}</p>
        <p class="voice-state-text">{l.uploadingHint}</p>
      </div>
    {:else if phase === 'error'}
      <div class="voice-state" role="alert">
        <p class="voice-state-text">{errorMsg || l.errGeneric}</p>
        <div class="att-sheet-actions">
          <button type="button" class="edu-btn-outline" onclick={close}>{l.cancel}</button>
          {#if lastBlob}
            <button type="button" class="edu-btn-primary" onclick={retryUpload}>{l.retry}</button>
          {/if}
          <button type="button" class="edu-btn-outline" onclick={rerecord}>{l.rerecord}</button>
        </div>
      </div>
    {:else if phase === 'review' && result}
      <div class="voice-transcript" aria-label={l.transcript}>
        <span class="voice-section-label">{l.transcript}</span>
        <p class="voice-transcript-text">{result.transcript || '—'}</p>
      </div>

      {#if activeProposals.length > 0}
        <h3 class="voice-section-title">{l.proposalsTitle}</h3>
        <ul class="voice-list">
          {#each proposals as p (p.key)}
            <li class="voice-card" class:removed={p.removed}>
              <div class="voice-card-head">
                <div class="voice-card-who">
                  <strong>{p.studentName}</strong>
                  <span class="voice-quote">“{p.sourceText}”</span>
                  <span class="voice-confidence">{l.confidence.replace('{percent}', String(Math.round(p.confidence * 100)))}</span>
                </div>
                <button
                  type="button"
                  class="voice-remove-btn"
                  aria-label={p.removed ? l.undoRemove : l.remove}
                  title={p.removed ? l.undoRemove : l.remove}
                  onclick={() => (p.removed = !p.removed)}
                >{p.removed ? l.undoRemove : l.remove}</button>
              </div>
              {#if !p.removed}
                <div class="voice-card-fields">
                  <label class="voice-field">
                    <span class="voice-field-label">{l.statusField}</span>
                    <select
                      class="edu-field voice-select"
                      aria-label={`Status ${p.studentName}`}
                      value={p.status}
                      onchange={(e: Event) => (p.status = normStatus((e.target as HTMLSelectElement).value))}
                    >
                      {#each STATUS_VALUES as st (st)}
                        <option value={st} selected={p.status === st}>{statusLabel(st)}</option>
                      {/each}
                    </select>
                  </label>
                  <label class="voice-field" style="flex:1">
                    <span class="voice-field-label">{l.notePlaceholder}</span>
                    <input
                      type="text"
                      class="edu-field voice-note"
                      placeholder={l.notePlaceholder}
                      aria-label={`${l.notePlaceholder} ${p.studentName}`}
                      bind:value={p.note}
                    />
                  </label>
                </div>
                {#if (p.status === 'izin' || p.status === 'alpa') && !p.note.trim()}
                  <p class="voice-inline-warn">{l.noteRequired}</p>
                {/if}
              {/if}
            </li>
          {/each}
        </ul>
      {/if}

      {#if ambiguousCases.length > 0}
        <h3 class="voice-section-title">{l.ambiguousTitle}</h3>
        <p class="voice-section-hint">{l.ambiguousHint}</p>
        <div class="voice-list">
          {#each ambiguousCases as a (a.id)}
            <div class="voice-card" class:skipped={a.skipped}>
              <div class="voice-card-head">
                <div class="voice-card-who">
                  <strong>“{a.item.mention}”</strong>
                  <span class="voice-quote">{a.item.status ? statusLabel(a.item.status) : l.exceptionOnly}</span>
                </div>
                <button
                  type="button"
                  class="voice-remove-btn"
                  aria-pressed={a.skipped}
                  onclick={() => { a.skipped = !a.skipped; a.chosen = null; }}
                >{a.skipped ? l.skipped : l.skip}</button>
              </div>
              {#if !a.skipped}
                <div class="voice-candidates">
                  {#each a.item.candidates as c (c.studentId)}
                    <button
                      type="button"
                      class="voice-candidate"
                      class:active={a.chosen === c.studentId}
                      aria-pressed={a.chosen === c.studentId}
                      onclick={() => chooseAmbiguous(a, c.studentId)}
                    >
                      <strong>{c.studentName}</strong>
                      <span>{l.confidence.replace('{percent}', String(Math.round(Number(c.score ?? 0) * 100)))}</span>
                    </button>
                  {/each}
                </div>
                {#if a.chosen && a.item.status && (a.item.status === 'izin' || a.item.status === 'alpa')}
                  <input
                    type="text"
                    class="edu-field voice-note"
                    placeholder={l.notePlaceholder}
                    aria-label={l.notePlaceholder}
                    bind:value={a.note}
                  />
                  {#if !a.note.trim()}<p class="voice-inline-warn">{l.noteRequired}</p>{/if}
                {/if}
              {/if}
            </div>
          {/each}
        </div>
      {/if}

      {#if conflictCases.length > 0}
        <h3 class="voice-section-title">{l.conflictsTitle}</h3>
        <p class="voice-section-hint">{l.conflictsHint}</p>
        <div class="voice-list">
          {#each conflictCases as c (c.id)}
            <div class="voice-card" class:skipped={c.skipped}>
              <div class="voice-card-head">
                <div class="voice-card-who">
                  <strong>{c.item.studentName}</strong>
                </div>
                <button
                  type="button"
                  class="voice-remove-btn"
                  aria-pressed={c.skipped}
                  onclick={() => { c.skipped = !c.skipped; c.chosen = null; c.note = ''; }}
                >{c.skipped ? l.skipped : l.skip}</button>
              </div>
              {#if !c.skipped}
                <div class="voice-candidates">
                  {#each c.item.options as opt, idx (idx)}
                    <button
                      type="button"
                      class="voice-candidate"
                      class:active={c.chosen === idx}
                      aria-pressed={c.chosen === idx}
                      onclick={() => chooseConflict(c, idx)}
                    >
                      <strong>{statusLabel(opt.status)}</strong>
                      <span>{opt.sourceText}</span>
                    </button>
                  {/each}
                </div>
                {#if c.chosen !== null && (c.item.options[c.chosen]?.status === 'izin' || c.item.options[c.chosen]?.status === 'alpa')}
                  <input
                    type="text"
                    class="edu-field voice-note"
                    placeholder={l.notePlaceholder}
                    aria-label={l.notePlaceholder}
                    bind:value={c.note}
                  />
                  {#if !c.note.trim()}<p class="voice-inline-warn">{l.noteRequired}</p>{/if}
                {/if}
              {/if}
            </div>
          {/each}
        </div>
      {/if}

      {#if activeProposals.length === 0 && ambiguousCases.length === 0 && conflictCases.length === 0}
        <p class="voice-empty">{l.noProposals}</p>
      {/if}

      {#if unrecognized.length > 0}
        <h3 class="voice-section-title">{l.unrecognizedTitle}</h3>
        <div class="voice-chips">
          {#each unrecognized as u (u)}
            <span class="voice-chip">{u}</span>
          {/each}
        </div>
      {/if}
      {#if ignored.length > 0}
        <h3 class="voice-section-title">{l.ignoredTitle}</h3>
        <div class="voice-chips">
          {#each ignored as g (g)}
            <span class="voice-chip">{g}</span>
          {/each}
        </div>
      {/if}

      {#if hasRequiredNoteMissing}
        <p class="voice-inline-warn" role="alert">{l.applyBlocked}</p>
      {/if}
      <p class="voice-apply-hint">{l.applyHint}</p>

      <div class="att-sheet-actions">
        <button type="button" class="edu-btn-outline" onclick={close}>{l.cancel}</button>
        <button type="button" class="edu-btn-outline" onclick={rerecord}>{l.rerecord}</button>
        <button
          type="button"
          class="edu-btn-primary"
          disabled={hasRequiredNoteMissing || !hasAnyChoice}
          onclick={apply}
        >{l.apply}</button>
      </div>
    {/if}
  </div>
</div>
