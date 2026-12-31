<!-- ORGANISM · AttendanceQrSheet — tampilkan QR presensi berputar + daftar live + tombol Sync (guru). -->
<script lang="ts">
  import { onMount } from 'svelte';
  import QRCode from 'qrcode';
  import {
    getAttendanceLive,
    getAttendanceQrToken,
    type AttendanceLive,
    type AttendanceLiveStudent,
    type AttendanceQrToken,
    type AttendanceSessionInfo,
  } from '../../attendance-checkin';
  import { portalToBody } from '../../navigation/portal';

  interface Labels {
    title: string;
    subtitle: string;
    hint: string;
    rotate: string;
    loading: string;
    retry: string;
    error: string;
    sync: string;
    syncing: string;
    close: string;
    checkedCount: string;
    noCheckins: string;
    syncFailed: string;
    pushTitle?: string;
    pushHint?: string;
    pushInline?: string;
  }

  interface Props {
    sessionId: string;
    className?: string;
    sessionDate?: string;
    mode?: 'qr' | 'push' | 'both';
    labels?: Partial<Labels>;
    onClose: () => void;
    onSync: (students: AttendanceLiveStudent[], session: AttendanceSessionInfo) => void;
  }

  let {
    sessionId,
    className = '',
    sessionDate = '',
    mode = 'qr',
    labels = {},
    onClose,
    onSync,
  }: Props = $props();

  const DEFAULTS: Labels = {
    title: 'Check-in QR',
    subtitle: 'Tampilkan QR untuk siswa di kelas',
    hint: 'Siswa scan QR ini dari aplikasi belajar',
    rotate: 'QR berganti dalam {seconds} dtk',
    loading: 'Menyiapkan QR…',
    retry: 'Coba lagi',
    error: 'QR belum bisa dimuat.',
    sync: 'Sync check-in',
    syncing: 'Menarik check-in…',
    close: 'Tutup',
    checkedCount: '{count} siswa check-in',
    noCheckins: 'Belum ada siswa check-in',
    syncFailed: 'Gagal menarik daftar check-in. Coba lagi.',
    pushTitle: 'Check-in via Push',
    pushHint: 'Notifikasi push dikirim ke siswa terdaftar di kelas ini. Siswa tap notifikasi lalu tekan Saya Hadir.',
    pushInline: 'Notifikasi push juga dikirim ke siswa kelas ini.',
  };
  const l = $derived({ ...DEFAULTS, ...labels });
  const checked = $derived((live?.students ?? []).filter((s) => Boolean(s.checkedInAt)));
  const qrShown = $derived(mode === 'qr' || mode === 'both');
  const pushShown = $derived(mode === 'push' || mode === 'both');

  let tokenInfo = $state<AttendanceQrToken | null>(null);
  let qrDataUrl = $state('');
  let rotateAt = $state(0);
  let now = $state(Date.now());
  let live = $state<AttendanceLive | null>(null);
  let loading = $state(true);
  let failed = $state(false);
  let syncing = $state(false);
  let syncError = $state('');
  let disposed = false;
  let loadingToken = false;

  const rotateIn = $derived(Math.max(0, Math.ceil((rotateAt - now) / 1000)));

  async function loadToken(initial: boolean): Promise<void> {
    if (disposed || loadingToken || !qrShown) return;
    loadingToken = true;
    if (initial) {
      loading = true;
      failed = false;
    }
    try {
      const t = await getAttendanceQrToken(sessionId);
      const url = await QRCode.toDataURL(t.token, { width: 260, margin: 1, errorCorrectionLevel: 'M' });
      if (disposed) return;
      tokenInfo = t;
      qrDataUrl = url;
      rotateAt = Date.now() + Math.max(1, t.rotationSeconds) * 1000;
      loading = false;
      failed = false;
    } catch {
      if (initial || !tokenInfo) failed = true;
      loading = false;
    }
    loadingToken = false;
  }

  async function refreshLive(manual = false): Promise<void> {
    if (disposed) return;
    try {
      const data = await getAttendanceLive(sessionId);
      if (!disposed) live = data;
      if (manual) {
        syncError = '';
        onSync(data.students, data.session);
      }
    } catch {
      if (manual) syncError = l.syncFailed;
    }
  }

  function sync(): void {
    if (syncing) return;
    syncing = true;
    syncError = '';
    void refreshLive(true).finally(() => {
      syncing = false;
    });
  }

  function retry(): void {
    syncError = '';
    failed = false;
    void loadToken(true);
    void refreshLive();
  }

  onMount(() => {
    if (qrShown) void loadToken(true);
    void refreshLive();
    const clock = window.setInterval(() => {
      now = Date.now();
      if (qrShown && tokenInfo && now >= rotateAt) void loadToken(false);
    }, 500);
    const liveTimer = window.setInterval(() => void refreshLive(), 3000);
    return () => {
      disposed = true;
      window.clearInterval(clock);
      window.clearInterval(liveTimer);
    };
  });
</script>

<div
  class="att-sheet-backdrop"
  role="presentation"
  use:portalToBody
  onclick={(e: MouseEvent) => { if (e.target === e.currentTarget) onClose(); }}
>
  <div class="att-sheet" role="dialog" aria-modal="true" aria-labelledby="att-qr-title">
    <div class="att-sheet-head">
      <div style="min-width:0;flex:1">
        <h2 id="att-qr-title" class="att-sheet-title">{l.title}</h2>
        <p class="att-sheet-sub">{className}{sessionDate ? ` · ${sessionDate}` : ''} · {l.subtitle}</p>
      </div>
      <button type="button" class="att-sheet-close" aria-label={l.close} title={l.close} onclick={onClose}>
        <svg viewBox="0 0 24 24" width="20" height="20" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" aria-hidden="true"><path d="M18 6L6 18M6 6l12 12"/></svg>
      </button>
    </div>

    {#if qrShown}
      {#if loading && !tokenInfo}
        <div class="att-qr-frame" aria-busy="true" aria-label={l.loading}>
          <div class="edu-skeleton" style="width:220px;height:220px;border-radius:18px"></div>
        </div>
        <p class="att-qr-hint">{l.loading}</p>
      {:else if failed && !tokenInfo}
        <div class="att-qr-frame">
          <p class="chat-error" role="alert">{l.error}</p>
          <button type="button" class="edu-btn-outline" onclick={retry}>{l.retry}</button>
        </div>
      {:else if tokenInfo}
        <div class="att-qr-frame">
          <img class="att-qr-img" src={qrDataUrl} alt={l.title} width="260" height="260" />
        </div>
        <p class="att-qr-hint">{l.hint}</p>
        <p class="att-qr-meta" role="status">{l.rotate.replace('{seconds}', String(rotateIn))}</p>
      {/if}
    {/if}

    {#if pushShown}
      <div class="att-push-box" class:att-push-inline={qrShown}>
        <span class="att-push-icon" aria-hidden="true">
          <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M18 8a6 6 0 1 0-12 0c0 7-3 8-3 8h18s-3-1-3-8"/><path d="M13.7 21a2 2 0 0 1-3.4 0"/></svg>
        </span>
        <span class="att-push-text">
          {#if !qrShown}<strong>{l.pushTitle}</strong>{/if}
          <span>{qrShown ? l.pushInline : l.pushHint}</span>
        </span>
      </div>
    {/if}

    <div class="att-qr-live">
      <strong class="att-qr-live-title">{l.checkedCount.replace('{count}', String(live?.checkinCount ?? 0))}</strong>
      {#if checked.length === 0}
        <p class="edu-form-hint" style="margin:4px 0 0">{l.noCheckins}</p>
      {:else}
        <div class="att-qr-live-chips">
          {#each checked as s (s.studentId)}
            <span class="dash-chip dash-chip-success">{s.studentName}</span>
          {/each}
        </div>
      {/if}
    </div>

    {#if syncError}<p class="chat-error" role="alert">{syncError}</p>{/if}
    <div class="att-sheet-actions">
      <button type="button" class="edu-btn-outline" onclick={onClose}>{l.close}</button>
      <button type="button" class="edu-btn-primary" disabled={syncing} onclick={sync}>
        {syncing ? l.syncing : l.sync}
      </button>
    </div>
  </div>
</div>
