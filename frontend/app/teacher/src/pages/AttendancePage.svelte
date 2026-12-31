<script lang="ts">
  import { onMount } from 'svelte';
  import PageHeader from '@edulink/mobile-core/ui/molecules/PageHeader.svelte';
  import LoadError from '@edulink/mobile-core/ui/molecules/LoadError.svelte';
  import { portalToBody, tabLink } from '@edulink/mobile-core';
  import AttendanceQrSheet from '@edulink/mobile-core/ui/organisms/AttendanceQrSheet.svelte';
  import VoiceAttendanceSheet from '@edulink/mobile-core/ui/organisms/VoiceAttendanceSheet.svelte';
  import { startAttendanceCheckin, type AttendanceCheckinMode, type AttendanceLiveStudent, type AttendanceSessionInfo, type VoiceApplyItem } from '@edulink/mobile-core';
  import { Block, Button, Page } from 'framework7-svelte';
  import { attendanceQueue, canRetry, gql, retryBackoffMs, type AttendanceQueueItem } from '@edulink/mobile-core';
  import { CONFIG } from '../lib/config';
  import { t } from '../lib/i18n.svelte';
  import {
    findCurrentClass,
    getAttendanceConfig,
    getClasses,
    getRoster,
    getTeacherTodayClasses,
    localDateIso,
    type ClassItem,
    type RosterItem,
    type TodayClassItem,
  } from '../lib/data';
  import { loadAcademicContextBundle } from '../lib/academic-context';

  const STATUSES = [
    { value: 'hadir', labelKey: 'att.status_hadir' },
    { value: 'terlambat', labelKey: 'att.status_terlambat' },
    { value: 'sakit', labelKey: 'att.status_sakit' },
    { value: 'izin', labelKey: 'att.status_izin' },
    { value: 'alpa', labelKey: 'att.status_alpa' },
  ] as const;
  const STATUS_VALUES = new Set<string>(STATUSES.map((s) => s.value));
  /** Retry antrean offline berkala saat aplikasi terbuka (selain event online/focus/visibility). */
  const SYNC_RETRY_INTERVAL_MS = 30_000;

  let classes = $state<ClassItem[]>([]);
  let classId = $state('');
  let date = $state('');
  let roster = $state<RosterItem[]>([]);
  let marks = $state<Record<string, string>>({});
  let notes = $state<Record<string, string>>({});
  let sessionId = $state<string | null>(null);
  let msg = $state('');
  let msgKind = $state<'ok' | 'err' | 'info'>('info');
  let pending = $state(0);
  let busy = $state(false);
  let loaded = $state(false);
  let boardLoading = $state(true);
  let loadFailed = $state(false);
  let defaultStatus = $state('hadir');
  let scheduleNote = $state('');
  let online = $state(true);
  let syncing = $state(false);
  let syncState = $state<'idle' | 'syncing' | 'synced' | 'pending' | 'offline' | 'error'>('idle');
  let checkinEnabled = $state(false);
  let pushCheckinEnabled = $state(false);
  let voiceEnabled = $state(false);
  let voiceMaxSeconds = $state(30);
  let voiceOpen = $state(false);
  let qrOpen = $state(false);
  let qrSessionId = $state('');
  let qrMode = $state<AttendanceCheckinMode>('qr');
  let qrBusy = $state(false);
  let modeOpen = $state(false);
  let sources = $state<Record<string, string>>({});
  let lastSyncAt = $state<number | null>(null);
  // Diisi dari tautan beranda (?classId=&sessionId=&date=) bila ada.
  let wantedSessionId = '';
  // Dibuka dari kartu kelas/tugas beranda → halaman detail, tampilkan back.
  // Query dibaca dari prop f7route (bukan location.search: URL diperbarui
  // Framework7 sesudah komponen dipasang saat navigasi SPA).
  interface Props { f7route?: { query?: Record<string, string> } }
  let { f7route }: Props = $props();
  const hasDetailContext = $derived(Boolean(f7route?.query?.classId || f7route?.query?.sessionId));

  const summary = $derived.by(() => {
    const counts = new Map<string, number>();
    for (const s of roster) {
      const v = marks[s.id] ?? defaultStatus;
      counts.set(v, (counts.get(v) ?? 0) + 1);
    }
    return STATUSES.map((st) => ({ label: t(st.labelKey), count: counts.get(st.value) ?? 0 })).filter((x) => x.count > 0);
  });
  const canResetToPresent = $derived(roster.some((s) => (marks[s.id] ?? defaultStatus) !== 'hadir'));
  const syncLabel = $derived.by(() => {
    if (syncing || syncState === 'syncing') return t('att.sync_sending');
    if (pending > 0) {
      if (!online) return t('att.sync_pending_offline', { count: pending });
      if (syncState === 'error') return t('att.sync_pending_error', { count: pending });
      return t('att.sync_pending', { count: pending });
    }
    if (!online) return t('att.sync_offline_new');
    if (syncState === 'synced' || lastSyncAt) return t('att.sync_all_done');
    return t('att.sync_auto');
  });

  async function ensureSession(): Promise<string | null> {
    if (sessionId) return sessionId;
    const data = await gql<{ createAttendanceSession: { id: string } }>(
      CONFIG as never,
      `mutation($c: ID!, $d: String!) { createAttendanceSession(classId: $c, sessionDate: $d) { id } }`,
      { c: classId, d: date },
    );
    sessionId = data.createAttendanceSession.id;
    return sessionId;
  }

  async function postAttendance(item: AttendanceQueueItem): Promise<boolean> {
    try {
      const sid = item.sessionId ?? (await ensureSession());
      if (!sid) return false;
      await gql(
        CONFIG as never,
        `mutation($s: ID!, $items: [AttendanceItemInput!]!) { submitAttendance(sessionId: $s, items: $items) }`,
        { s: sid, items: item.items },
      );
      return true;
    } catch {
      return false;
    }
  }

  async function refreshPending() {
    pending = await attendanceQueue.list().then((l) => l.length).catch(() => 0);
    if (syncing) return;
    if (pending > 0) {
      if (!online) syncState = 'offline';
      else if (syncState !== 'error') syncState = 'pending';
    } else if (syncState === 'pending' || syncState === 'offline') {
      syncState = online ? 'synced' : 'idle';
    }
  }

  async function syncQueue(manual = false) {
    if (syncing) return;
    const items = await attendanceQueue.list().catch(() => []);
    if (items.length === 0) {
      await refreshPending();
      if (online) syncState = 'synced';
      if (manual) {
        msg = t('att.msg_none_queued');
        msgKind = 'info';
      }
      return;
    }
    if (!online) {
      await refreshPending();
      syncState = 'offline';
      if (manual) {
        msg = t('att.msg_offline_auto');
        msgKind = 'info';
      }
      return;
    }
    syncing = true;
    syncState = 'syncing';
    let synced = 0;
    let failed = 0;
    for (const item of items) {
      if (!canRetry(item)) continue;
      if (await postAttendance(item)) {
        await attendanceQueue.remove(item.id);
        synced++;
      } else {
        failed++;
        const attempts = item.attempts + 1;
        await attendanceQueue.add({
          ...item,
          attempts,
          lastError: 'Gagal terkirim',
          nextAttemptAt: Date.now() + retryBackoffMs(attempts),
        });
      }
    }
    await attendanceQueue.list().then((l) => { pending = l.length; }).catch(() => {});
    syncing = false;
    if (synced > 0) {
      lastSyncAt = Date.now();
      msg = t('att.msg_synced_count', { count: synced });
      msgKind = 'ok';
    }
    if (pending === 0) {
      syncState = 'synced';
      if (manual && synced === 0) {
        msg = t('att.msg_all_sent');
        msgKind = 'ok';
      }
    } else {
      syncState = failed > 0 ? 'error' : 'pending';
      if (manual && synced === 0) {
        msg = failed > 0
          ? t('att.msg_still_pending', { count: pending })
          : t('att.msg_still_wait_backoff', { count: pending });
        msgKind = failed > 0 ? 'err' : 'info';
      }
    }
  }

  async function loadBoard() {
    if (!classId) {
      boardLoading = false;
      return;
    }
    boardLoading = true;
    loadFailed = false;
    try {
      roster = await getRoster(classId);
    } catch {
      loadFailed = true;
      roster = [];
    }
    const base = STATUS_VALUES.has(defaultStatus) ? defaultStatus : 'hadir';
    marks = Object.fromEntries(roster.map((s) => [s.id, base]));
    notes = Object.fromEntries(roster.map((s) => [s.id, '']));
    sources = {};
    sessionId = null;
    msg = '';
    // Tautan beranda membawa sesi draf tertentu: muat tandanya langsung (sekali pakai).
    if (wantedSessionId) {
      const targetSessionId = wantedSessionId;
      wantedSessionId = '';
      try {
        const recs = await gql<{ attendanceRecords: Array<{ studentId: string; status: string; note: string | null; source: string }> }>(
          CONFIG as never,
          `query($s: ID!) { attendanceRecords(sessionId: $s) { studentId status note source } }`,
          { s: targetSessionId },
        );
        for (const r of recs.attendanceRecords ?? []) {
          if (marks[r.studentId] !== undefined) marks[r.studentId] = r.status;
          if (notes[r.studentId] !== undefined) notes[r.studentId] = r.note ?? '';
          if (r.source && r.source !== 'manual') sources[r.studentId] = r.source;
        }
        sessionId = targetSessionId;
      } catch {
        /* abaikan — sesi baru akan dibuat saat kirim pertama */
      }
      loaded = true;
      boardLoading = false;
      return;
    }
    // Muat tanda yang sudah ada untuk sesi hari ini bila ada
    try {
      const sessions = await gql<{ attendanceSessions: Array<{ id: string; sessionDate: string }> }>(
        CONFIG as never,
        `query($c: ID!) { attendanceSessions(classId: $c) { id sessionDate } }`,
        { c: classId },
      );
      const found = (sessions.attendanceSessions ?? []).find((s) => s.sessionDate === date);
      if (found) {
        sessionId = found.id;
        const recs = await gql<{ attendanceRecords: Array<{ studentId: string; status: string; note: string | null; source: string }> }>(
          CONFIG as never,
          `query($s: ID!) { attendanceRecords(sessionId: $s) { studentId status note source } }`,
          { s: found.id },
        );
        for (const r of recs.attendanceRecords ?? []) {
          if (marks[r.studentId] !== undefined) marks[r.studentId] = r.status;
          if (notes[r.studentId] !== undefined) notes[r.studentId] = r.note ?? '';
          if (r.source && r.source !== 'manual') sources[r.studentId] = r.source;
        }
      }
    } catch {
      /* sesi baru akan dibuat saat kirim pertama */
    }
    loaded = true;
    boardLoading = false;
  }

  function markAllPresent(): void {
    const nextSources = { ...sources };
    for (const s of roster) {
      marks[s.id] = 'hadir';
      notes[s.id] = '';
      if (nextSources[s.id] === 'voice') delete nextSources[s.id];
    }
    sources = nextSources;
  }

  function clearVoiceSource(studentId: string): void {
    if (sources[studentId] !== 'voice') return;
    const next = { ...sources };
    delete next[studentId];
    sources = next;
  }

  function setStatus(studentId: string, value: string): void {
    if (marks[studentId] === value) return;
    marks[studentId] = value;
    clearVoiceSource(studentId);
  }

  function applyVoice(items: VoiceApplyItem[]): void {
    let changed = 0;
    const nextSources = { ...sources };
    for (const it of items) {
      if (marks[it.studentId] === undefined) continue;
      if (marks[it.studentId] !== it.status || (notes[it.studentId] ?? '') !== it.note) changed++;
      marks[it.studentId] = it.status;
      notes[it.studentId] = it.note;
      nextSources[it.studentId] = 'voice';
    }
    sources = nextSources;
    msg = t('att.voice_applied', { count: changed });
    msgKind = 'ok';
  }

  function openVoice(): void {
    if (!voiceEnabled) {
      msg = t('att.voice_not_enabled');
      msgKind = 'err';
      return;
    }
    if (!online || (typeof navigator !== 'undefined' && !navigator.onLine)) {
      msg = t('att.voice_offline');
      msgKind = 'err';
      return;
    }
    if (roster.length === 0) return;
    voiceOpen = true;
  }

  async function startCheckinMode(mode: AttendanceCheckinMode): Promise<void> {
    if (!checkinEnabled) {
      msg = t('att.qr_not_enabled');
      msgKind = 'err';
      return;
    }
    if (mode !== 'qr' && !pushCheckinEnabled) {
      msg = t('att.push_disabled');
      msgKind = 'err';
      return;
    }
    if (qrBusy || roster.length === 0) return;
    qrBusy = true;
    modeOpen = false;
    msg = '';
    try {
      const sid = await ensureSession();
      if (!sid) throw new Error(t('att.qr_open_failed'));
      await startAttendanceCheckin(sid, mode);
      qrSessionId = sid;
      qrMode = mode;
      qrOpen = true;
    } catch (e) {
      msg = e instanceof Error && e.message ? e.message : t('att.qr_open_failed');
      msgKind = 'err';
    }
    qrBusy = false;
  }

  async function openQrCheckin(): Promise<void> {
    await startCheckinMode('qr');
  }

  function openCheckinStart(): void {
    if (!checkinEnabled) {
      msg = t('att.qr_not_enabled');
      msgKind = 'err';
      return;
    }
    if (!pushCheckinEnabled) {
      void startCheckinMode('qr');
      return;
    }
    modeOpen = true;
  }

  function applyLiveSync(students: AttendanceLiveStudent[], _session: AttendanceSessionInfo): void {
    let changed = 0;
    for (const stu of students) {
      if (!stu.checkedInAt) continue;
      if (marks[stu.studentId] === undefined) continue;
      const nextStatus = stu.status && STATUS_VALUES.has(stu.status) ? stu.status : 'hadir';
      const nextNote = stu.note ?? '';
      if (marks[stu.studentId] !== nextStatus || (notes[stu.studentId] ?? '') !== nextNote) changed++;
      marks[stu.studentId] = nextStatus;
      notes[stu.studentId] = nextNote;
      if (stu.source && stu.source !== 'manual') sources[stu.studentId] = stu.source;
    }
    msg = changed > 0 ? t('att.qr_synced', { count: changed }) : t('att.qr_sync_ok');
    msgKind = 'ok';
  }

  function sourceLabel(source: string): string {
    if (source === 'qr') return t('att.source_qr');
    if (source === 'push') return t('att.source_push');
    if (source === 'voice') return t('att.source_voice');
    return source;
  }

  async function onClassChange(next: string): Promise<void> {
    if (next === classId) return;
    classId = next;
    scheduleNote = '';
    await loadBoard();
  }

  async function onDateChange(next: string): Promise<void> {
    date = next;
    scheduleNote = '';
    await loadBoard();
  }

  async function submit() {
    const missing = roster.find(
      (s) => (marks[s.id] === 'izin' || marks[s.id] === 'alpa') && !(notes[s.id] ?? '').trim(),
    );
    if (missing) {
      msg = t('att.msg_note_required', { name: missing.fullName, status: t(`att.status_${marks[missing.id]}`) });
      msgKind = 'err';
      return;
    }
    busy = true;
    msg = '';
    const base = STATUS_VALUES.has(defaultStatus) ? defaultStatus : 'hadir';
    const item: AttendanceQueueItem = {
      id: crypto.randomUUID(),
      kind: 'attendance',
      classId,
      date,
      sessionId,
      items: roster.map((s) => ({
        studentId: s.id,
        status: marks[s.id] ?? base,
        note: notes[s.id] ?? '',
        source: sources[s.id] === 'voice' ? ('voice' as const) : ('manual' as const),
      })),
      submittedAt: Date.now(),
      attempts: 0,
    };
    if (navigator.onLine && (await postAttendance(item))) {
      lastSyncAt = Date.now();
      syncState = 'synced';
      msg = t('att.msg_saved');
      msgKind = 'ok';
      void refreshPending();
    } else {
      await attendanceQueue.add(item);
      await refreshPending();
      syncState = navigator.onLine ? 'error' : 'offline';
      msg = navigator.onLine ? t('att.msg_server_rejected') : t('att.msg_offline_saved');
      msgKind = navigator.onLine ? 'err' : 'info';
    }
    busy = false;
  }

  onMount(() => {
    online = navigator.onLine;
    let disposed = false;
    const cleanups: Array<() => void> = [];
    const params = new URLSearchParams(window.location.search);
    const wantedClassId = params.get('classId') ?? '';
    wantedSessionId = params.get('sessionId') ?? params.get('id') ?? '';
    const wantedDate = params.get('date') ?? '';
    const hasWantedDate = /^\d{4}-\d{2}-\d{2}$/.test(wantedDate);
    if (hasWantedDate) date = wantedDate;

    void (async () => {
      const bundle = await loadAcademicContextBundle().catch(() => null);
      if (disposed) return;
      if (!hasWantedDate) date = bundle?.context.today || localDateIso();
      const [cls, today] = await Promise.all([
        getClasses().catch(() => [] as ClassItem[]),
        getTeacherTodayClasses(),
      ]);
      if (disposed) return;
      classes = cls;
      const wantedValid = classes.some((c) => c.id === wantedClassId) ? wantedClassId : '';
      const current = findCurrentClass(today);
      const currentValid = current && classes.some((c) => c.id === current.class_id) ? current : null;
      let tentative = wantedValid || (currentValid?.class_id ?? '') || classes[0]?.id || '';
      let usedSchool = classes.find((c) => c.id === tentative)?.schoolId;
      let cfg = await getAttendanceConfig(usedSchool);
      if (disposed) return;
      defaultStatus = STATUS_VALUES.has(cfg.defaultStatus) ? cfg.defaultStatus : 'hadir';
      checkinEnabled = Boolean(cfg.checkinEnabled);
      pushCheckinEnabled = Boolean(cfg.pushCheckinEnabled);
      voiceEnabled = Boolean(cfg.voiceEnabled);
      voiceMaxSeconds = cfg.voiceMaxAudioSeconds;
      let autoSlot: TodayClassItem | null = null;
      if (!wantedValid) {
        if (cfg.autoOpenFromSchedule && currentValid) {
          tentative = currentValid.class_id;
          autoSlot = currentValid;
        } else if (!cfg.autoOpenFromSchedule) {
          tentative = classes[0]?.id ?? '';
          const nextSchool = classes.find((c) => c.id === tentative)?.schoolId;
          if (nextSchool !== usedSchool) {
            usedSchool = nextSchool;
            cfg = await getAttendanceConfig(usedSchool);
            defaultStatus = STATUS_VALUES.has(cfg.defaultStatus) ? cfg.defaultStatus : 'hadir';
            checkinEnabled = Boolean(cfg.checkinEnabled);
            pushCheckinEnabled = Boolean(cfg.pushCheckinEnabled);
          }
        }
      }
      classId = tentative;
      if (autoSlot) {
        const start = autoSlot.start ? autoSlot.start.slice(0, 5) : '';
        const end = autoSlot.end ? autoSlot.end.slice(0, 5) : '';
        scheduleNote = start && end ? t('att.schedule_note', { class: autoSlot.class, time: `${start}–${end}`, status: t(`att.status_${defaultStatus}`) }) : t('att.schedule_note_notime', { class: autoSlot.class, status: t(`att.status_${defaultStatus}`) });
      }
      await loadBoard();
      if (disposed) return;
      // Sesi draft otomatis disiapkan untuk kelas dari jadwal saat online (idempotent).
      if (autoSlot && !sessionId && navigator.onLine) {
        try { await ensureSession(); } catch { /* sesi baru dibuat saat simpan */ }
      }
      await refreshPending();
      if (disposed) return;
      syncState = online ? (pending > 0 ? 'pending' : 'synced') : (pending > 0 ? 'offline' : 'idle');
      void syncQueue();

      const onOnline = () => {
        online = true;
        void refreshPending().then(() => void syncQueue());
      };
      const onOffline = () => {
        online = false;
        if (pending > 0) syncState = 'offline';
      };
      const onVisibility = () => {
        if (document.visibilityState === 'visible' && navigator.onLine) void syncQueue();
      };
      const onFocus = () => {
        if (navigator.onLine) void syncQueue();
      };
      window.addEventListener('online', onOnline);
      window.addEventListener('offline', onOffline);
      window.addEventListener('focus', onFocus);
      document.addEventListener('visibilitychange', onVisibility);
      const retryTimer = window.setInterval(() => {
        online = navigator.onLine;
        if (navigator.onLine) void syncQueue();
        else void refreshPending();
      }, SYNC_RETRY_INTERVAL_MS);
      cleanups.push(() => {
        window.removeEventListener('online', onOnline);
        window.removeEventListener('offline', onOffline);
        window.removeEventListener('focus', onFocus);
        document.removeEventListener('visibilitychange', onVisibility);
        window.clearInterval(retryTimer);
      });
    })();

    return () => {
      disposed = true;
      for (const fn of cleanups) fn();
    };
  });
</script>

<Page>
  <PageHeader
    title={t('att.title')}
    subtitle={hasDetailContext ? t('att.subtitle_detail') : t('att.subtitle_today')}
    backHref={hasDetailContext ? '/' : undefined}
  />

  {#if loadFailed}
    <LoadError message={t('att.err_students')} onRetry={() => void loadBoard()} />
  {/if}
  <div class="form-actions page-actions">
    <a class="prevent-router edu-btn-outline" href="/attendance/recap" onclick={(e: Event) => tabLink(e, '/attendance/recap')}>{t('att.monthly_recap')}</a>
    <button
      type="button"
      class="edu-btn-outline"
      disabled={!voiceEnabled || !online || roster.length === 0}
      title={!voiceEnabled ? t('att.voice_not_enabled') : (!online ? t('att.voice_offline') : t('att.voice_title'))}
      onclick={openVoice}
    >{t('att.voice_button')}</button>
    <button
      type="button"
      class="edu-btn-primary"
      disabled={!checkinEnabled || roster.length === 0 || qrBusy}
      title={!checkinEnabled ? t('att.qr_not_enabled') : t('att.checkin_start')}
      onclick={openCheckinStart}
    >{qrBusy ? t('att.qr_loading') : t('att.checkin_start')}</button>
  </div>

  <div style="padding-bottom:148px">
    <Block strong inset class="edu-form-card">
      <div class="edu-field-label"><span class="edu-field-label-text">{t('att.class')}</span>
        <select aria-label={t('att.class')} class="edu-field" value={classId} onchange={(e: Event) => void onClassChange((e.target as HTMLSelectElement).value)}>
          {#each classes as c (c.id)}
            <option value={c.id} selected={c.id === classId}>{c.name}</option>
          {/each}
        </select>
      </div>
      <label class="edu-field-label">{t('att.date')}
        <input class="edu-field" type="date" value={date} onchange={(e: Event) => void onDateChange((e.target as HTMLInputElement).value)} />
      </label>
      {#if scheduleNote}
        <p class="edu-form-hint" role="status">{scheduleNote}</p>
      {/if}
    </Block>

    {#if msg}
      <div class="edu-banner {msgKind === 'err' ? 'edu-banner-error' : ''}" role={msgKind === 'err' ? 'alert' : 'status'}>
        <span class="edu-banner-dot" aria-hidden="true"></span><span>{msg}</span>
      </div>
    {/if}

    {#if boardLoading}
      <div class="att-list" aria-busy="true" aria-label={t('att.loading_students')}>
        {#each Array(3) as _, i}
          <div class="att-card">
            <div class="edu-skeleton" style="width:48%;height:16px;border-radius:8px"></div>
            <div class="edu-skeleton" style="width:26%;height:11px;border-radius:999px;margin-top:7px"></div>
            <div class="edu-skeleton" style="height:38px;border-radius:10px;margin-top:12px"></div>
          </div>
        {/each}
      </div>
    {:else if roster.length > 0}
      <div class="edu-sync-bar" role="status" aria-live="polite">
        <span class="edu-sync-status" data-state={syncState}>{syncLabel}</span>
        <button
          type="button"
          class="edu-btn-outline edu-sync-btn"
          disabled={syncing || !online || pending === 0}
          onclick={() => void syncQueue(true)}
        >{syncing ? t('att.syncing_short') : t('att.sync_button')}</button>
      </div>

      <div class="edu-summary-chips" aria-label={t('att.summary_label')}>
        {#each summary as x (x.label)}
          <span class="edu-summary-chip">{x.label} <strong>{x.count}</strong></span>
        {/each}
        <button
          type="button"
          class="edu-quick-btn"
          disabled={!canResetToPresent}
          aria-label={t('att.all_present_label')}
          onclick={markAllPresent}
        >{t('att.all_present')}</button>
      </div>

      <div class="att-list">
        {#each roster as student (student.id)}
          <div class="att-card">
            <div class="att-head">
              <span class="att-name">
                {student.fullName}
                {#if sources[student.id]}
                  <span class="att-source-badge" data-source={sources[student.id]}>{sourceLabel(sources[student.id])}</span>
                {/if}
              </span>
              <span class="att-nis">NIS {student.nis}</span>
            </div>
            <div class="att-status" role="group" aria-label={t('att.status_label', { name: student.fullName })}>
              {#each STATUSES as st (st.value)}
                <button
                  type="button"
                  class="att-chip"
                  class:active={marks[student.id] === st.value}
                  aria-pressed={marks[student.id] === st.value}
                  onclick={() => setStatus(student.id, st.value)}
                >{t(st.labelKey)}</button>
              {/each}
            </div>
            {#if marks[student.id] === 'izin' || marks[student.id] === 'alpa'}
              <input
                type="text"
                placeholder={t('att.note_required_ph')}
                aria-label={t('att.note_label', { name: student.fullName })}
                bind:value={notes[student.id]}
                oninput={() => clearVoiceSource(student.id)}
                class="edu-field att-note"
              />
            {/if}
          </div>
        {/each}
      </div>
    {:else if loaded}
      <Block strong inset class="edu-empty"><strong>{t('att.no_students_title')}</strong><span>{t('att.no_students_body')}</span></Block>
    {/if}

    <div class="edu-statusbar">
      <p>
        {roster.length > 0 ? t('att.statusbar_count', { count: roster.length }) : t('att.statusbar_none')}
        {#if pending > 0}<span>{t('att.statusbar_pending', { count: pending })}</span>{:else if lastSyncAt}<span>{t('att.statusbar_synced')}</span>{/if}
      </p>
      <Button fill large disabled={busy || roster.length === 0} onclick={submit}>
        {busy ? t('att.sending') : t('att.submit')}
      </Button>
    </div>
  </div>

  {#if modeOpen}
    <div
      class="att-sheet-backdrop"
      role="presentation"
      use:portalToBody
      onclick={(e: MouseEvent) => { if (e.target === e.currentTarget) modeOpen = false; }}
    >
      <div class="att-sheet" role="dialog" aria-modal="true" aria-labelledby="att-mode-title">
        <div class="att-sheet-head">
          <div style="min-width:0;flex:1">
            <h2 id="att-mode-title" class="att-sheet-title">{t('att.checkin_mode_title')}</h2>
            <p class="att-sheet-sub">{t('att.checkin_mode_subtitle')}</p>
          </div>
          <button type="button" class="att-sheet-close" aria-label={t('att.checkin_mode_cancel')} title={t('att.checkin_mode_cancel')} onclick={() => (modeOpen = false)}>
            <svg viewBox="0 0 24 24" width="20" height="20" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" aria-hidden="true"><path d="M18 6L6 18M6 6l12 12"/></svg>
          </button>
        </div>
        <div class="att-mode-options">
          <button type="button" class="att-mode-option" onclick={() => void startCheckinMode('qr')}>
            <strong>{t('att.checkin_mode_qr')}</strong><span>{t('att.checkin_mode_qr_desc')}</span>
          </button>
          <button type="button" class="att-mode-option" onclick={() => void startCheckinMode('push')}>
            <strong>{t('att.checkin_mode_push')}</strong><span>{t('att.checkin_mode_push_desc')}</span>
          </button>
          <button type="button" class="att-mode-option" onclick={() => void startCheckinMode('both')}>
            <strong>{t('att.checkin_mode_both')}</strong><span>{t('att.checkin_mode_both_desc')}</span>
          </button>
        </div>
      </div>
    </div>
  {/if}

  {#if qrOpen && qrSessionId}
    <AttendanceQrSheet
      sessionId={qrSessionId}
      className={classes.find((c) => c.id === classId)?.name ?? ''}
      sessionDate={date}
      mode={qrMode}
      labels={{
        title: qrMode === 'push' ? t('att.push_title') : t('att.qr_title'),
        subtitle: t('att.qr_subtitle'),
        hint: t('att.qr_hint'),
        rotate: t('att.qr_rotate'),
        loading: t('att.qr_loading'),
        retry: t('att.qr_retry'),
        error: t('att.qr_error'),
        sync: t('att.qr_sync'),
        syncing: t('att.qr_syncing'),
        close: t('att.qr_close'),
        checkedCount: t('att.qr_checked_count'),
        noCheckins: t('att.qr_live_empty'),
        syncFailed: t('att.qr_sync_failed'),
        pushTitle: t('att.push_title'),
        pushHint: t('att.push_hint'),
        pushInline: t('att.push_inline'),
      }}
      onClose={() => (qrOpen = false)}
      onSync={applyLiveSync}
    />
  {/if}

  {#if voiceOpen}
    <VoiceAttendanceSheet
      classId={classId}
      date={date}
      className={classes.find((c) => c.id === classId)?.name ?? ''}
      sessionId={sessionId}
      maxSeconds={voiceMaxSeconds}
      offline={!online}
      labels={{
        title: t('att.voice_title'),
        subtitle: t('att.voice_subtitle'),
        record: t('att.voice_record'),
        stop: t('att.voice_stop'),
        starting: t('att.voice_starting'),
        recording: t('att.voice_recording'),
        remaining: t('att.voice_remaining'),
        uploading: t('att.voice_uploading'),
        uploadingHint: t('att.voice_uploading_hint'),
        cancel: t('att.voice_cancel'),
        retry: t('att.voice_retry'),
        rerecord: t('att.voice_rerecord'),
        transcript: t('att.voice_transcript'),
        proposalsTitle: t('att.voice_proposals'),
        ambiguousTitle: t('att.voice_ambiguous_title'),
        ambiguousHint: t('att.voice_ambiguous_hint'),
        conflictsTitle: t('att.voice_conflicts_title'),
        conflictsHint: t('att.voice_conflicts_hint'),
        unrecognizedTitle: t('att.voice_unrecognized'),
        ignoredTitle: t('att.voice_ignored'),
        noProposals: t('att.voice_no_proposals'),
        apply: t('att.voice_apply'),
        applyHint: t('att.voice_apply_hint'),
        remove: t('att.voice_remove'),
        undoRemove: t('att.voice_undo_remove'),
        skip: t('att.voice_skip'),
        skipped: t('att.voice_skipped'),
        confidence: t('att.voice_confidence'),
        notePlaceholder: t('att.voice_note_placeholder'),
        statusField: t('att.voice_status_field'),
        noteRequired: t('att.voice_note_required'),
        applyBlocked: t('att.voice_apply_blocked'),
        exceptionOnly: t('att.voice_exception_only'),
        unsupported: t('att.voice_unsupported'),
        offline: t('att.voice_offline'),
        micDenied: t('att.voice_mic_denied'),
        micMissing: t('att.voice_mic_missing'),
        micError: t('att.voice_mic_error'),
        errBadAudio: t('att.voice_err_bad_audio'),
        errTooLong: t('att.voice_err_too_long'),
        errTooLarge: t('att.voice_err_too_large'),
        errUnavailable: t('att.voice_err_unavailable'),
        errTimeout: t('att.voice_err_timeout'),
        errRate: t('att.voice_err_rate'),
        errNetwork: t('att.voice_err_network'),
        errGeneric: t('att.voice_err_generic'),
        statusHadir: t('att.voice_status_hadir'),
        statusTerlambat: t('att.voice_status_terlambat'),
        statusSakit: t('att.voice_status_sakit'),
        statusIzin: t('att.voice_status_izin'),
        statusAlpa: t('att.voice_status_alpa'),
      }}
      onClose={() => (voiceOpen = false)}
      onApply={applyVoice}
    />
  {/if}
</Page>
