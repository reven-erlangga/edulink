<script lang="ts">
  import { onMount } from 'svelte';
  import PageHeader from '@edulink/mobile-core/ui/molecules/PageHeader.svelte';
  import LoadError from '@edulink/mobile-core/ui/molecules/LoadError.svelte';
  import { portalToBody, tabLink } from '@edulink/mobile-core';
  import AttendanceQrSheet from '@edulink/mobile-core/ui/organisms/AttendanceQrSheet.svelte';
  import VoiceAttendanceSheet from '@edulink/mobile-core/ui/organisms/VoiceAttendanceSheet.svelte';
  import { startAttendanceCheckin, uploadAttendancePhoto, type AttendanceCheckinMode, type AttendanceLiveStudent, type AttendanceSessionInfo, type VoiceApplyItem } from '@edulink/mobile-core';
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
  let attachments = $state<Record<string, AttachmentItem[]>>({});
  let uploadBusy = $state<Record<string, boolean>>({});
  let recordIds = $state<Record<string, string>>({});
  let periodStartAt = $state('');
  let periodEndAt = $state('');
  let editRequiresReason = $state(false);
  let editReason = $state('');
  // Populated from home links (?classId=&sessionId=&date=&slotId=) when present.
  let wantedSessionId = '';
  let wantedSlotId = '';

  interface AttachmentItem {
    id?: string;
    storageKey: string;
    url: string;
    fileName: string;
    mimeType: string;
    sizeBytes: number;
  }
  interface RecordRow {
    id: string;
    studentId: string;
    status: string;
    note: string | null;
    source: string;
    arrivedAt: string | null;
    attachments?: Array<{ id: string; storageKey: string; url: string; fileName: string | null; mimeType: string | null; sizeBytes: number | null }>;
  }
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

  function applySessionMeta(s: {
    id?: string;
    periodStartAt?: string | null;
    periodEndAt?: string | null;
    phase?: string;
    editRequiresReason?: boolean;
  }): void {
    if (s.periodStartAt) periodStartAt = s.periodStartAt;
    if (s.periodEndAt) periodEndAt = s.periodEndAt;
    if (typeof s.editRequiresReason === 'boolean') editRequiresReason = s.editRequiresReason;
  }

  const SESSION_FIELDS =
    'id classId subjectId sessionDate status timetableSlotId periodStartAt periodEndAt submittedAt phase editRequiresReason className subjectName';

  async function ensureSession(): Promise<string | null> {
    if (sessionId) return sessionId;
    const data = await gql<{ createAttendanceSession: { id: string; periodStartAt?: string | null; periodEndAt?: string | null; phase?: string; editRequiresReason?: boolean } }>(
      CONFIG as never,
      `mutation($c: ID!, $d: String!, $slot: ID) {
        createAttendanceSession(classId: $c, sessionDate: $d, timetableSlotId: $slot) { ${SESSION_FIELDS} }
      }`,
      { c: classId, d: date, slot: wantedSlotId || null },
    );
    sessionId = data.createAttendanceSession.id;
    applySessionMeta(data.createAttendanceSession);
    return sessionId;
  }

  function applyRecords(rows: RecordRow[]): void {
    for (const r of rows) {
      if (marks[r.studentId] !== undefined) marks[r.studentId] = r.status;
      if (notes[r.studentId] !== undefined) notes[r.studentId] = r.note ?? '';
      if (r.source && r.source !== 'manual') sources[r.studentId] = r.source;
      if (r.id) recordIds[r.studentId] = r.id;
      if (r.attachments) {
        const pendingLocal = (attachments[r.studentId] ?? []).filter((a) => !a.id);
        attachments[r.studentId] = [
          ...r.attachments.map((a) => ({
            id: a.id,
            storageKey: a.storageKey,
            url: a.url,
            fileName: a.fileName ?? 'Lampiran',
            mimeType: a.mimeType ?? 'image/jpeg',
            sizeBytes: a.sizeBytes ?? 0,
          })),
          ...pendingLocal,
        ];
      }
    }
  }

  async function fetchRecords(targetSessionId: string): Promise<RecordRow[]> {
    const recs = await gql<{ attendanceRecords: RecordRow[] }>(
      CONFIG as never,
      `query($s: ID!) { attendanceRecords(sessionId: $s) {
        id studentId status note source arrivedAt
        attachments { id storageKey url fileName mimeType sizeBytes }
      } }`,
      { s: targetSessionId },
    );
    return recs.attendanceRecords ?? [];
  }

  async function reloadSession(): Promise<void> {
    if (!sessionId) return;
    const res = await gql<{ attendanceSession: { id: string; periodStartAt?: string | null; periodEndAt?: string | null; phase?: string; editRequiresReason?: boolean } }>(
      CONFIG as never,
      `query($s: ID!) { attendanceSession(sessionId: $s) { ${SESSION_FIELDS} } }`,
      { s: sessionId },
    );
    applySessionMeta(res.attendanceSession);
    const rows = await fetchRecords(sessionId);
    applyRecords(rows);
  }

  async function attachPending(): Promise<void> {
    if (!sessionId) return;
    const pending: Array<{ studentId: string; item: AttachmentItem }> = [];
    for (const [studentId, list] of Object.entries(attachments)) {
      for (const item of list) {
        if (!item.id) pending.push({ studentId, item });
      }
    }
    if (pending.length === 0) return;
    const rows = await fetchRecords(sessionId);
    applyRecords(rows);
    for (const { studentId, item } of pending) {
      const rid = recordIds[studentId];
      if (!rid) continue;
      try {
        const res = await gql<{ addAttendanceAttachment: { id: string } }>(
          CONFIG as never,
          `mutation($r: ID!, $k: String!, $n: String, $m: String, $b: Int, $reason: String) {
            addAttendanceAttachment(recordId: $r, storageKey: $k, fileName: $n, mimeType: $m, sizeBytes: $b, reason: $reason) { id }
          }`,
          {
            r: rid, k: item.storageKey, n: item.fileName, m: item.mimeType, b: item.sizeBytes,
            reason: editRequiresReason ? editReason.trim() : null,
          },
        );
        item.id = res.addAttendanceAttachment.id;
      } catch (e) {
        msg = e instanceof Error ? e.message : t('att.attachment_failed');
        msgKind = 'err';
      }
    }
  }

  async function onPickAttachment(studentId: string, event: Event): Promise<void> {
    const input = event.target as HTMLInputElement;
    const file = input.files?.[0];
    input.value = '';
    if (!file) return;
    uploadBusy[studentId] = true;
    msg = '';
    try {
      const up = await uploadAttendancePhoto(file);
      const item: AttachmentItem = {
        storageKey: up.key,
        url: up.url,
        fileName: up.name || file.name,
        mimeType: up.mime,
        sizeBytes: up.size,
      };
      attachments[studentId] = [...(attachments[studentId] ?? []), item];
      // Attach immediately when the record exists; otherwise defer until save.
      const rid = recordIds[studentId];
      if (rid) {
        try {
          const res = await gql<{ addAttendanceAttachment: { id: string } }>(
            CONFIG as never,
            `mutation($r: ID!, $k: String!, $n: String, $m: String, $b: Int, $reason: String) {
              addAttendanceAttachment(recordId: $r, storageKey: $k, fileName: $n, mimeType: $m, sizeBytes: $b, reason: $reason) { id }
            }`,
            {
              r: rid, k: item.storageKey, n: item.fileName, m: item.mimeType, b: item.sizeBytes,
              reason: editRequiresReason ? editReason.trim() || null : null,
            },
          );
          item.id = res.addAttendanceAttachment.id;
        } catch (e) {
          // Save the record first if it does not exist — attach after save.
          if (!(e instanceof Error && /reason/i.test(e.message))) throw e;
        }
      }
      msg = t('att.attachment_added');
      msgKind = 'ok';
    } catch (e) {
      msg = e instanceof Error && e.message ? e.message : t('att.attachment_failed');
      msgKind = 'err';
    }
    uploadBusy[studentId] = false;
  }

  async function removeAttachment(studentId: string, index: number): Promise<void> {
    const list = attachments[studentId] ?? [];
    const item = list[index];
    if (!item) return;
    if (item.id) {
      try {
        await gql(
          CONFIG as never,
          `mutation($id: ID!, $reason: String) { deleteAttendanceAttachment(attachmentId: $id, reason: $reason) }`,
          { id: item.id, reason: editRequiresReason ? editReason.trim() : null },
        );
      } catch (e) {
        msg = e instanceof Error ? e.message : t('att.attachment_failed');
        msgKind = 'err';
        return;
      }
    }
    attachments[studentId] = list.filter((_, i) => i !== index);
  }

  async function postAttendance(item: AttendanceQueueItem, reasonArg?: string | null): Promise<boolean> {
    try {
      const sid = item.sessionId ?? (await ensureSession());
      if (!sid) return false;
      await gql(
        CONFIG as never,
        `mutation($s: ID!, $items: [AttendanceItemInput!]!, $reason: String) {
          submitAttendance(sessionId: $s, items: $items, reason: $reason)
        }`,
        { s: sid, items: item.items, reason: reasonArg ?? null },
      );
      return true;
    } catch (e) {
      if (e instanceof Error && /alasan|reason/i.test(e.message)) {
        msg = e.message;
        msgKind = 'err';
      }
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
      if (await postAttendance(item, editReason.trim() || null)) {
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
    attachments = {};
    recordIds = {};
    sessionId = null;
    periodStartAt = '';
    periodEndAt = '';
    editRequiresReason = false;
    editReason = '';
    msg = '';
    // Tautan beranda membawa sesi draf tertentu: muat tandanya langsung (sekali pakai).
    if (wantedSessionId) {
      const targetSessionId = wantedSessionId;
      wantedSessionId = '';
      try {
        sessionId = targetSessionId;
        await reloadSession();
      } catch {
        /* abaikan — sesi baru akan dibuat saat kirim pertama */
      }
      loaded = true;
      boardLoading = false;
      return;
    }
    // Load existing marks for today's session (prefer the timetable slot) when present
    try {
      const sessions = await gql<{ attendanceSessions: Array<{ id: string; sessionDate: string; timetableSlotId?: string | null; subjectId?: string | null }> }>(
        CONFIG as never,
        `query($c: ID!) { attendanceSessions(classId: $c) { id sessionDate timetableSlotId subjectId } }`,
        { c: classId },
      );
      const daySessions = (sessions.attendanceSessions ?? []).filter((s) => s.sessionDate === date);
      const found = (wantedSlotId ? daySessions.find((s) => s.timetableSlotId === wantedSlotId) : undefined) ?? daySessions[0];
      if (found) {
        sessionId = found.id;
        await reloadSession();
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
    if (editRequiresReason && !editReason.trim()) {
      msg = t('att.reason_required');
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
    if (navigator.onLine && (await postAttendance(item, editRequiresReason ? editReason.trim() : null))) {
      lastSyncAt = Date.now();
      syncState = 'synced';
      try {
        await attachPending();
        await reloadSession();
      } catch { /* attachments can be re-added later */ }
      msg = t('att.msg_saved');
      msgKind = 'ok';
      editReason = '';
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
    wantedSlotId = params.get('slotId') ?? '';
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
      {#if periodStartAt && periodEndAt}
        <p class="edu-form-hint" role="status">
          {t('att.period_info', { start: new Date(periodStartAt).toLocaleTimeString('id-ID', { hour: '2-digit', minute: '2-digit' }), end: new Date(periodEndAt).toLocaleTimeString('id-ID', { hour: '2-digit', minute: '2-digit' }) })}
        </p>
      {/if}
      {#if editRequiresReason}
        <label class="edu-field-label">{t('att.edit_reason_label')}
          <textarea
            class="edu-field"
            rows="2"
            placeholder={t('att.edit_reason_ph')}
            bind:value={editReason}
          ></textarea>
        </label>
        <p class="edu-form-hint">{t('att.edit_reason_hint')}</p>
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
            <div class="att-attach-row">
              {#each attachments[student.id] ?? [] as file, idx (file.storageKey)}
                <span class="att-attach-chip">
                  {#if file.mimeType.startsWith('image/')}
                    <a href={file.url} target="_blank" rel="noopener" aria-label={file.fileName}>
                      <img src={file.url} alt={file.fileName} class="att-attach-thumb" />
                    </a>
                  {:else}
                    <a href={file.url} target="_blank" rel="noopener">{file.fileName}</a>
                  {/if}
                  <button type="button" class="att-attach-remove" aria-label={t('att.attachment_remove')} onclick={() => void removeAttachment(student.id, idx)}>×</button>
                </span>
              {/each}
              <label class="att-attach-btn">
                <input
                  type="file"
                  accept="image/png,image/jpeg,image/webp"
                  capture="environment"
                  class="att-attach-input"
                  disabled={uploadBusy[student.id]}
                  onchange={(e: Event) => void onPickAttachment(student.id, e)}
                />
                {uploadBusy[student.id] ? t('att.attachment_uploading') : t('att.attachment_add')}
              </label>
            </div>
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
