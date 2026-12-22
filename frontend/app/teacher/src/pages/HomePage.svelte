<script lang="ts">
  import { onMount } from 'svelte';
  import { Page } from 'framework7-svelte';
  import { gql, getChatUnread, initialsOf } from '@edulink/mobile-core';
  import PageHeader from '@edulink/mobile-core/ui/molecules/PageHeader.svelte';
  import LoadError from '@edulink/mobile-core/ui/molecules/LoadError.svelte';
  import EduCard from '@edulink/mobile-core/ui/molecules/EduCard.svelte';
  import EmptyState from '@edulink/mobile-core/ui/atoms/EmptyState.svelte';
  import ActivityBarChart from '@edulink/mobile-core/ui/charts/ActivityBarChart.svelte';
  import { ripple } from '@edulink/mobile-core';
  import { t } from '../lib/i18n.svelte';
  import { goTab, tabLink } from '@edulink/mobile-core';
  import { CONFIG } from '../lib/config';
  import { dayLabel, dayShortLabel, getClasses, getMe, getTimetableSlots, getSchools, getSubjects, getAcademicYears, getSemesters, type MeInfo, type School, type SlotItem, type AcademicYear, type Semester } from '../lib/data';
  import { pendingCounts } from '@edulink/mobile-core';

  interface TeacherDash {
    today_classes: Array<{ class_id: string; class: string; start: string; end: string; room: string | null }>;
    draft_sessions: Array<{ id: string; class_id: string; class: string; date: string }>;
    pending_grading: Array<{ id: string; title: string; class: string; students: number; graded: number }>;
  }

  const SCHOOL_KEY = 'edulink_active_school';

  let dash = $state<TeacherDash | null>(null);
  let pending = $state(0);
  let loadError = $state(false);
  let fullName = $state('');
  let years = $state<AcademicYear[]>([]);
  let semesterName = $state('');
  let schools = $state<School[]>([]);
  let selectedSchoolId = $state('');
  let nextLesson = $state<{ label: string; className: string; subjectName: string; start: string; end: string; minutes: number | null } | null>(null);
  let teacherId = $state('');
  let weeklyChart = $state<Array<{ label: string; value: number }>>([]);
  let chartLoaded = $state(false);
  let chatUnread = $state(0);
  let contextLoaded = $state(false);
  let reminderLoaded = $state(false);

  const firstName = $derived(fullName.trim().split(/\s+/)[0] ?? '');
  const initials = $derived(initialsOf(fullName));
  const dateLabel = $derived(
    new Intl.DateTimeFormat('id-ID', { weekday: 'long', day: 'numeric', month: 'long', timeZone: 'Asia/Jakarta' }).format(new Date()),
  );
  const activeYear = $derived(years.find((y) => y.isActive) ?? years[0] ?? null);
  const selectedSchoolName = $derived(schools.find((s) => s.id === selectedSchoolId)?.name ?? '');
  const weeklyTotal = $derived(Math.round(weeklyChart.reduce((sum, d) => sum + d.value, 0) * 10) / 10);

  /** Durasi slot (jam) dari start–end; fallback 1 jam bila format tidak terbaca. */
  function slotHours(s: SlotItem): number {
    const [sh, sm] = String(s.startTime ?? '').split(':').map(Number);
    const [eh, em] = String(s.endTime ?? '').split(':').map(Number);
    if (!Number.isFinite(sh) || !Number.isFinite(eh)) return 1;
    const mins = eh * 60 + (em || 0) - (sh * 60 + (sm || 0));
    return mins > 0 ? mins / 60 : 1;
  }

  /** Data chart menyesuaikan isi jadwal guru dari database (dikelompokkan per hari). */
  function buildWeeklyChart(list: SlotItem[]): Array<{ label: string; value: number }> {
    const perDay = new Map<number, number>();
    for (const s of list) {
      const dow = Number(s.dayOfWeek);
      if (!Number.isFinite(dow)) continue;
      perDay.set(dow, (perDay.get(dow) ?? 0) + slotHours(s));
    }
    return [...perDay.entries()]
      .sort((a, b) => a[0] - b[0])
      .map(([dow, hours]) => ({ label: dayShortLabel(dow), value: Math.round(hours * 10) / 10 }));
  }
  let isOffline = $state(typeof navigator !== 'undefined' ? !navigator.onLine : false);

  function pickSchool(id: string): void {
    selectedSchoolId = id;
    try {
      localStorage.setItem(SCHOOL_KEY, id);
    } catch {
      /* abaikan */
    }
  }

  async function loadContext(me: MeInfo | null): Promise<void> {
    const [sc, yr] = await Promise.all([
      getSchools().catch(() => [] as School[]),
      getAcademicYears().catch(() => [] as AcademicYear[]),
    ]);
    schools = sc;
    years = yr;
    const roleSchool = me?.roles.find((r) => r.schoolId)?.schoolId ?? '';
    let saved = '';
    try {
      saved = localStorage.getItem(SCHOOL_KEY) ?? '';
    } catch {
      saved = '';
    }
    selectedSchoolId = schools.some((s) => s.id === saved)
      ? saved
      : schools.some((s) => s.id === roleSchool)
        ? roleSchool
        : schools[0]?.id ?? '';
    const ay = years.find((y) => y.isActive) ?? years[0];
    if (ay) {
      const sem = await getSemesters(ay.id).catch(() => [] as Semester[]);
      const activeSem = sem.find((s) => s.isActive) ?? sem[0];
      semesterName = activeSem ? `${ay.name} · ${activeSem.name}` : ay.name;
    }
    contextLoaded = true;
  }

  async function loadReminder(me: MeInfo | null): Promise<void> {
    try {
      const [slots, classes] = await Promise.all([getTimetableSlots(), getClasses()]);
      const mine = slots.filter((s: SlotItem) => !s.teacherId || !teacherId || s.teacherId === teacherId);
      weeklyChart = buildWeeklyChart(mine);
      chartLoaded = true;
      reminderLoaded = true;
      const now = new Date();
      const nowMin = now.getHours() * 60 + now.getMinutes();
      const todayDow = (now.getDay() + 6) % 7;
      let best: { slot: SlotItem; offset: number; startMin: number } | null = null;
      let bestScore = Number.POSITIVE_INFINITY;
      for (const s of mine) {
        const dow = Number(s.dayOfWeek);
        const [h, m] = String(s.startTime ?? '').split(':').map(Number);
        if (Number.isNaN(h)) continue;
        const startMin = h * 60 + (m || 0);
        let offset = (dow - todayDow + 7) % 7;
        if (offset === 0 && startMin + 90 < nowMin) offset = 7;
        const score = offset * 10000 + startMin;
        if (score < bestScore) {
          bestScore = score;
          best = { slot: s, offset, startMin };
        }
      }
      if (!best) {
        nextLesson = null;
        reminderLoaded = true;
        return;
      }
      const names = new Map(classes.map((c) => [c.id, c.name]));
      const subjects = await getSubjects().catch(() => []);
      const snames = new Map(subjects.map((s) => [s.id, s.name]));
      const offset = best.offset;
      const label = offset === 0 ? 'Hari ini' : offset === 1 ? 'Besok' : dayLabel(best.slot.dayOfWeek);
      const minutes = offset === 0 ? Math.max(0, best.startMin - nowMin) : null;
      nextLesson = {
        label,
        className: names.get(best.slot.classId) ?? 'Kelas',
        subjectName: best.slot.subjectId ? snames.get(best.slot.subjectId) ?? '' : '',
        start: best.slot.startTime ?? '',
        end: best.slot.endTime ?? '',
        minutes,
      };
      // Push lokal bila pelajaran berikutnya ≤ 5 menit lagi.
      if (minutes !== null && minutes <= 5) {
        const key = `edulink_lesson_notified_${best.slot.id}_${now.toDateString()}`;
        let done = false;
        try {
          done = localStorage.getItem(key) === '1';
        } catch {
          done = false;
        }
        if (!done && typeof Notification !== 'undefined' && Notification.permission === 'granted') {
          new Notification('Pelajaran segera dimulai', {
            body: `${nextLesson.subjectName || nextLesson.className} · ${nextLesson.className} · ${nextLesson.start}–${nextLesson.end}`,
            tag: key,
          });
          try {
            localStorage.setItem(key, '1');
          } catch {
            /* abaikan */
          }
        }
      }
      reminderLoaded = true;
    } catch {
      nextLesson = null;
      chartLoaded = true;
      reminderLoaded = true;
    }
  }

  async function loadDashboard(): Promise<void> {
    loadError = false;
    try {
      const me: MeInfo | null = await getMe();
      fullName = me?.fullName ?? '';
      teacherId = me?.userId ?? '';
      pending = await pendingCounts().then((c) => c.attendance + c.grades).catch(() => 0);
      const data = await gql<{ teacherDashboard?: string }>(CONFIG as never, `query { teacherDashboard }`);
      dash = JSON.parse(data.teacherDashboard ?? 'null') as TeacherDash | null;
      await Promise.all([loadContext(me), loadReminder(me), getChatUnread().then((v) => (chatUnread = v)).catch(() => 0)]);
    } catch {
      loadError = true;
      chartLoaded = true;
      reminderLoaded = true;
      contextLoaded = true;
    }
  }

  let onlineHandler: (() => void) | undefined;
  let offlineHandler: (() => void) | undefined;
  let reminderTimer: ReturnType<typeof setInterval> | undefined;

  onMount(() => {
    void loadDashboard();
    onlineHandler = () => {
      isOffline = false;
      void loadDashboard();
    };
    offlineHandler = () => {
      isOffline = true;
    };
    window.addEventListener('online', onlineHandler);
    window.addEventListener('offline', offlineHandler);
    reminderTimer = setInterval(() => void loadReminder(null), 60_000);
    return () => {
      window.removeEventListener('online', onlineHandler!);
      window.removeEventListener('offline', offlineHandler!);
      if (reminderTimer) clearInterval(reminderTimer);
    };
  });
</script>

<Page ptr onPtrRefresh={(done: () => void) => void loadDashboard().finally(done)}>
  <PageHeader
    title={t('home.greeting', { name: firstName || 'Guru' })}
    subtitle={dateLabel}
    notifyHref="/notifications"
    rightHref="/profile"
    rightLabel={initials || 'G'}
  />

  <div class="dash" use:ripple={'.dash-menu-card, .edu-card'}>
    {#if isOffline}
      <div class="edu-banner" role="status" style="margin-top:10px">
        <span class="edu-banner-dot" aria-hidden="true"></span>
        <span>Mode offline — data tersimpan di perangkat tetap bisa dibaca.</span>
      </div>
    {/if}

    {#if !contextLoaded}
      <div class="dash-context" aria-busy="true" aria-label="Memuat konteks sekolah">
        <span class="edu-skeleton ctx-skeleton"></span>
        <span class="edu-skeleton ctx-skeleton" style="width:132px"></span>
      </div>
    {:else if years.length > 0 || schools.length > 0}
      <div class="dash-context">
        {#if schools.length > 1}
          <span class="dash-context-chip">
            <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" aria-hidden="true"><path d="M3 21h18M5 21V7l7-4 7 4v14"/></svg>
            <select class="dash-select" aria-label="Pilih sekolah" value={selectedSchoolId} onchange={(e: Event) => pickSchool((e.target as HTMLSelectElement).value)}>
              {#each schools as s (s.id)}<option value={s.id}>{s.name}</option>{/each}
            </select>
          </span>
        {:else if selectedSchoolName}
          <span class="dash-context-chip">
            <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" aria-hidden="true"><path d="M3 21h18M5 21V7l7-4 7 4v14"/></svg>
            {selectedSchoolName}
          </span>
        {/if}
        {#if semesterName}
          <span class="dash-context-chip">
            <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" aria-hidden="true"><rect x="3" y="5" width="18" height="16" rx="2"/><path d="M8 3v4M16 3v4M3 10h18"/></svg>
            {semesterName}
          </span>
        {/if}
      </div>
    {/if}

    {#if loadError}
      <LoadError message={t('home.err_load')} onRetry={loadDashboard} />
    {/if}

    {#if !reminderLoaded}
      <div class="dash-reminder-skel" aria-busy="true" aria-label="Memuat pelajaran berikutnya">
        <div class="edu-skeleton" style="height:62px"></div>
      </div>
    {:else if nextLesson}
      <div class="dash-reminder" role="status">
        <span class="tt-next-icon" aria-hidden="true">
          <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round"><circle cx="12" cy="12" r="9"/><path d="M12 7v5l3 2"/></svg>
        </span>
        <span>
          <strong>Pelajaran berikutnya</strong>
          {nextLesson.label} {nextLesson.start}–{nextLesson.end} · {nextLesson.className}{nextLesson.subjectName ? ` · ${nextLesson.subjectName}` : ''}{nextLesson.minutes !== null ? ` · ${nextLesson.minutes === 0 ? 'segera dimulai' : `${nextLesson.minutes} menit lagi`}` : ''}
        </span>
      </div>
    {/if}

    {#if pending > 0}
      <div class="edu-banner" role="status">
        <span class="edu-banner-dot" aria-hidden="true"></span>
        <span><strong>{pending} item menunggu kirim</strong> dari perangkat ini. Buka Presensi untuk mengirim sekarang.</span>
      </div>
    {/if}

    <h2 class="dash-section">{t('home.summary')}</h2>
    <div class="dash-stats">
      <div class="dash-stat">
        <div class="dash-stat-top">
          <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" aria-hidden="true"><rect x="3" y="5" width="18" height="16" rx="2"/><path d="M8 3v4M16 3v4M3 10h18"/></svg>
          <span class="dash-stat-label">{t('home.class_unit')}</span>
        </div>
        <p class="dash-stat-value">{#if dash}{dash.today_classes.length}<span>{t('home.today')}</span>{:else}<span class="stat-skeleton" aria-hidden="true"><span class="edu-skeleton" style="width:32px;height:24px;border-radius:7px"></span><span class="edu-skeleton" style="width:34px;height:11px;border-radius:999px"></span></span>{/if}</p>
      </div>
      <div class="dash-stat">
        <div class="dash-stat-top">
          <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" aria-hidden="true"><path d="M4 20V11M10 20V5M16 20v-7M21 20H3"/></svg>
          <span class="dash-stat-label">{t('home.grade_unit')}</span>
        </div>
        <p class="dash-stat-value">{#if dash}{dash.pending_grading.length}<span>{t('home.open')}</span>{:else}<span class="stat-skeleton" aria-hidden="true"><span class="edu-skeleton" style="width:32px;height:24px;border-radius:7px"></span><span class="edu-skeleton" style="width:34px;height:11px;border-radius:999px"></span></span>{/if}</p>
      </div>
      <div class="dash-stat">
        <div class="dash-stat-top">
          <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" aria-hidden="true"><path d="M9 11l3 3 8-8"/><path d="M20 12v6a2 2 0 0 1-2 2H6a2 2 0 0 1-2-2V6a2 2 0 0 1 2-2h9"/></svg>
          <span class="dash-stat-label">{t('home.draft_unit')}</span>
        </div>
        <p class="dash-stat-value">{#if dash}{dash.draft_sessions.length}<span>{t('home.attendance')}</span>{:else}<span class="stat-skeleton" aria-hidden="true"><span class="edu-skeleton" style="width:32px;height:24px;border-radius:7px"></span><span class="edu-skeleton" style="width:34px;height:11px;border-radius:999px"></span></span>{/if}</p>
      </div>
    </div>

    <h2 class="dash-section">{t('home.chart_section')}</h2>
    {#if !chartLoaded}
      <div class="dash-chart-card" aria-busy="true" aria-label={t('common.loading')}>
        <div class="dash-chart-head">
          <span class="edu-skeleton" style="width:190px;height:14px;border-radius:999px"></span>
          <span class="edu-skeleton" style="width:88px;height:20px;border-radius:999px"></span>
        </div>
        <div class="edu-skeleton" style="height:188px;margin-top:4px"></div>
      </div>
    {:else if weeklyChart.length === 0}
      <EmptyState title={t('home.chart_empty_title')} body={t('home.chart_empty_body')} icon="M4 20V11M10 20V5M16 20v-7M21 20H3" />
    {:else}
      <div class="dash-chart-card">
        <div class="dash-chart-head">
          <span class="dash-chart-sub">{t('home.chart_sub')}</span>
          <span class="dash-chip dash-chip-primary">{t('home.chart_total', { total: weeklyTotal })}</span>
        </div>
        <ActivityBarChart
          data={weeklyChart}
          unit={t('home.chart_unit')}
          ariaLabel={t('home.chart_section')}
          height={188}
        />
      </div>
    {/if}

    <h2 class="dash-section">{t('home.todo')}</h2>
    {#if dash}
      {#if dash.draft_sessions.length === 0 && dash.pending_grading.length === 0}
        <EmptyState title={t('home.done_title')} body={t('home.done_body')} icon="M9 11l3 3 8-8M20 12v6a2 2 0 0 1-2 2H6a2 2 0 0 1-2-2V6a2 2 0 0 1 2-2h9" />
      {:else}
        <div class="dash-list">
          {#each dash.draft_sessions as s (s.id)}
            <EduCard href={`/attendance?classId=${s.class_id}&sessionId=${s.id}&date=${s.date}`} onclick={() => goTab(`/attendance?classId=${s.class_id}&sessionId=${s.id}&date=${s.date}`)}>
              <span class="edu-card-head">
                <span class="edu-card-title">{s.class}</span>
                <span class="dash-chip dash-chip-warn">Draf presensi</span>
              </span>
              <span class="edu-card-meta">
                <span class="dash-meta-item"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" aria-hidden="true"><rect x="3" y="5" width="18" height="16" rx="2"/><path d="M8 3v4M16 3v4M3 10h18"/></svg>{s.date}</span>
                <span class="dash-meta-item">Ketuk untuk lanjut mengisi</span>
              </span>
            </EduCard>
          {/each}
          {#each dash.pending_grading as p (p.id)}
            <EduCard href={`/grades/input?assessment=${p.id}`} onclick={(e: Event) => tabLink(e, `/grades/input?assessment=${p.id}`)}>
              <span class="edu-card-head">
                <span class="edu-card-title">{p.title}</span>
                <span class={`dash-chip ${p.graded >= p.students ? 'dash-chip-success' : 'dash-chip-warn'}`}>{p.graded} dari {p.students} terisi</span>
              </span>
              <span class="edu-card-meta">
                <span class="dash-meta-item"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" aria-hidden="true"><path d="M4 20V11M10 20V5M16 20v-7M21 20H3"/></svg>{p.class}</span>
                <span class="dash-meta-item">Lanjutkan penilaian</span>
              </span>
            </EduCard>
          {/each}
        </div>
      {/if}
    {:else if !loadError}
      <div class="dash-list" aria-busy="true" aria-label={t('common.loading')}><div class="edu-skeleton" style="height:82px"></div></div>
    {/if}

    <h2 class="dash-section">{t('home.today_classes')}</h2>
    {#if dash && dash.today_classes.length > 0}
      <div class="dash-list">
        {#each dash.today_classes as c (c.start + c.class)}
          <EduCard href={`/attendance?classId=${c.class_id}`} onclick={(e: Event) => tabLink(e, `/attendance?classId=${c.class_id}`)}>
            <span class="edu-card-head">
              <span class="edu-card-title">{c.class}</span>
              <span class="dash-chip dash-chip-neutral">{c.start}–{c.end}</span>
            </span>
            <span class="edu-card-meta">
              <span class="dash-meta-item"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" aria-hidden="true"><path d="M12 21s7-5.5 7-11a7 7 0 1 0-14 0c0 5.5 7 11 7 11z"/><circle cx="12" cy="10" r="2.5"/></svg>{c.room ? `Ruang ${c.room}` : 'Ruang kelas'}</span>
              <span class="dash-meta-item">Buka presensi</span>
            </span>
          </EduCard>
        {/each}
      </div>
    {:else if dash}
      <EmptyState title={t('home.no_class_title')} body={t('home.no_class_body')} icon="M4 5h16v14H4zM8 3v4M16 3v4M4 10h16" />
    {:else if !loadError}
      <div class="dash-list" aria-busy="true" aria-label={t('common.loading')}><div class="edu-skeleton" style="height:82px"></div></div>
    {/if}

    <h2 class="dash-section">{t('home.menu')}</h2>
    <nav class="dash-menu" aria-label="Menu guru">
      <a class="prevent-router dash-menu-card" href="/groups" onclick={(e: Event) => tabLink(e, '/groups')}>
        <span class="dash-menu-icon" aria-hidden="true"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M21 15a2 2 0 0 1-2 2H7l-4 4V5a2 2 0 0 1 2-2h14a2 2 0 0 1 2 2z"/></svg></span>
        Grup Kelas{#if chatUnread > 0} <span class="group-unread" style="margin-left:4px">{chatUnread}</span>{/if}
      </a>
      <a class="prevent-router dash-menu-card" href="/assignments" onclick={(e: Event) => tabLink(e, '/assignments')}>
        <span class="dash-menu-icon" aria-hidden="true"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round"><path d="M9 11l3 3 8-8M20 12v6a2 2 0 0 1-2 2H6a2 2 0 0 1-2-2V6a2 2 0 0 1 2-2h9"/></svg></span>
        {t('home.menu.assignments')}
      </a>
      <a class="prevent-router dash-menu-card" href="/exams" onclick={(e: Event) => tabLink(e, '/exams')}>
        <span class="dash-menu-icon" aria-hidden="true"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M9 11l3 3 8-8"/><path d="M20 12v6a2 2 0 0 1-2 2H6a2 2 0 0 1-2-2V6a2 2 0 0 1 2-2h9"/><path d="M12 7v6M9 10h6"/></svg></span>
        {t('home.menu.exams')}
      </a>
      <a class="prevent-router dash-menu-card" href="/attendance/recap" onclick={(e: Event) => tabLink(e, '/attendance/recap')}>
        <span class="dash-menu-icon" aria-hidden="true"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round"><rect x="3" y="5" width="18" height="16" rx="2"/><path d="M8 3v4M16 3v4M3 10h18"/></svg></span>
        {t('home.menu.recap')}
      </a>
      <a class="prevent-router dash-menu-card" href="/reports" onclick={(e: Event) => tabLink(e, '/reports')}>
        <span class="dash-menu-icon" aria-hidden="true"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round"><path d="M4 5a2 2 0 0 1 2-2h13v18H6a2 2 0 0 1-2-2V5z"/><path d="M4 17h15M8 7h7M8 11h5"/></svg></span>
        {t('home.menu.reports')}
      </a>
      <a class="prevent-router dash-menu-card" href="/analytics" onclick={(e: Event) => tabLink(e, '/analytics')}>
        <span class="dash-menu-icon" aria-hidden="true"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round"><path d="M4 20V11M10 20V5M16 20v-7M21 20H3"/></svg></span>
        {t('home.menu.analytics')}
      </a>
      <a class="prevent-router dash-menu-card" href="/announcements" onclick={(e: Event) => tabLink(e, '/announcements')}>
        <span class="dash-menu-icon" aria-hidden="true"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round"><path d="M18 8a6 6 0 1 0-12 0c0 7-3 8-3 8h18s-3-1-3-8M13.7 21a2 2 0 0 1-3.4 0"/></svg></span>
        {t('home.menu.announcements')}
      </a>
      <a class="prevent-router dash-menu-card" href="/leave" onclick={(e: Event) => tabLink(e, '/leave')}>
        <span class="dash-menu-icon" aria-hidden="true"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round"><rect x="3" y="5" width="18" height="16" rx="2"/><path d="M8 3v4M16 3v4M3 10h18M9 15h6"/></svg></span>
        {t('home.menu.leave')}
      </a>
      <a class="prevent-router dash-menu-card" href="/extracurriculars" onclick={(e: Event) => tabLink(e, '/extracurriculars')}>
        <span class="dash-menu-icon" aria-hidden="true"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round"><circle cx="12" cy="12" r="9"/><path d="M12 7v5l3 2"/></svg></span>
        {t('home.menu.extracurriculars')}
      </a>
      <a class="prevent-router dash-menu-card" href="/classes" onclick={(e: Event) => tabLink(e, '/classes')}>
        <span class="dash-menu-icon" aria-hidden="true"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round"><path d="M3 21h18M5 21V7l7-4 7 4v14"/><path d="M9 21v-5h6v5"/></svg></span>
        {t('home.menu.classes')}
      </a>
      <a class="prevent-router dash-menu-card" href="/videos" onclick={(e: Event) => tabLink(e, '/videos')}>
        <span class="dash-menu-icon" aria-hidden="true"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round"><path d="M10 8.5v7l6-3.5-6-3.5ZM21 8H3v8h18V8Z"/></svg></span>
        {t('home.menu.videos')}
      </a>
      <a class="prevent-router dash-menu-card" href="/materials" onclick={(e: Event) => tabLink(e, '/materials')}>
        <span class="dash-menu-icon" aria-hidden="true"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round"><path d="M11 5H6a2 2 0 0 0-2 2v11a2 2 0 0 0 2 2h11a2 2 0 0 0 2-2v-5m-1.4-9.4a2 2 0 1 1 2.8 2.8L12 15l-4 1 1-4 8.6-8.4Z"/></svg></span>
        {t('home.menu.materials')}
      </a>
      <a class="prevent-router dash-menu-card" href="/master-data" onclick={(e: Event) => tabLink(e, '/master-data')}>
        <span class="dash-menu-icon" aria-hidden="true"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M4 21v-7M4 10V3M12 21v-9M12 8V3M20 21v-5M20 12V3M1 14h6M9 8h6M17 16h6"/></svg></span>
        {t('home.menu.master')}
      </a>
    </nav>
  </div>
</Page>
