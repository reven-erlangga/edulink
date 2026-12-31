<script lang="ts">
  import { onMount } from 'svelte';
  import { Page } from 'framework7-svelte';
  import {
    fmtDateNumeric,
    fmtDateTimeNumeric,
    getChatUnread,
    initialsOf,
    pendingCounts,
    ripple,
    selectionFromContext,
    tabLink,
    type AcademicContext,
    type AcademicContextSelection,
    type NextLesson,
    type TeacherDashboardConfig,
  } from '@edulink/mobile-core';
  import PageHeader from '@edulink/mobile-core/ui/molecules/PageHeader.svelte';
  import AlertBanner from '@edulink/mobile-core/ui/molecules/AlertBanner.svelte';
  import EduCard from '@edulink/mobile-core/ui/molecules/EduCard.svelte';
  import EmptyState from '@edulink/mobile-core/ui/atoms/EmptyState.svelte';
  import Sheet from '@edulink/mobile-core/ui/molecules/Sheet.svelte';
  import AcademicContextBar from '@edulink/mobile-core/ui/molecules/AcademicContextBar.svelte';
  import ActivityBarChart from '@edulink/mobile-core/ui/charts/ActivityBarChart.svelte';
  import { t } from '../lib/i18n.svelte';
  import {
    dayShortLabel,
    getMe,
    getTeacherDashboard,
    getTimetableSlots,
    isAuthError,
    type AttendanceStatus,
    type DraftSessionItem,
    type MeInfo,
    type SlotItem,
    type School,
    type AcademicYear,
    type Semester,
    type TeacherDashboardPayload,
    type TodayClassItem,
  } from '../lib/data';
  import { loadAcademicContextBundle, type AcademicContextBundle } from '../lib/academic-context';
  import { MENUS, VIEW_ALL_ICON, MAX_HOME_MENUS, loadHomeMenuIds, saveHomeMenuIds } from '../lib/menus';
  import {
    HOME_SECTIONS,
    loadHomeSectionOrder,
    moveHomeSection,
    saveHomeSectionOrder,
    type HomeSectionId,
  } from '../lib/home-layout';

  let dash = $state<TeacherDashboardPayload | null>(null);
  let isOffline = $state(typeof navigator !== 'undefined' ? !navigator.onLine : false);
  let queueAttendance = $state(0);
  let queueGrades = $state(0);
  let loadError = $state(false);
  let authError = $state(false);
  let fullName = $state('');
  let context = $state<AcademicContext | null>(null);
  let schools = $state<School[]>([]);
  let years = $state<AcademicYear[]>([]);
  let semesters = $state<Semester[]>([]);
  let dashConfig = $state<TeacherDashboardConfig | null>(null);
  let contextBusy = $state(false);
  let teacherId = $state('');
  let weeklyChart = $state<Array<{ label: string; value: number }>>([]);
  let chartLoaded = $state(false);
  let chartOpen = $state(false);
  let chatUnread = $state(0);
  let contextLoaded = $state(false);
  let reminderLoaded = $state(false);
  let homeMenuIds = $state<string[]>(loadHomeMenuIds());
  let menuFilterOpen = $state(false);
  let menuDraft = $state<string[]>([]);
  let sectionOrder = $state<HomeSectionId[]>(loadHomeSectionOrder());
  let orderOpen = $state(false);
  let orderDraft = $state<HomeSectionId[]>([]);

  const homeMenus = $derived(MENUS.filter((m) => homeMenuIds.includes(m.id)));
  const nextLesson = $derived(dash?.next_lesson ?? null);
  const pendingTotal = $derived(queueAttendance + queueGrades);
  const sortedPending = $derived(
    [...(dash?.pending_grading ?? [])].sort((a, b) => {
      if (a.percent !== b.percent) return a.percent - b.percent;
      const aTime = a.created_at ? Date.parse(a.created_at) : Number.MAX_SAFE_INTEGER;
      const bTime = b.created_at ? Date.parse(b.created_at) : Number.MAX_SAFE_INTEGER;
      const aSort = Number.isFinite(aTime) ? aTime : Number.MAX_SAFE_INTEGER;
      const bSort = Number.isFinite(bTime) ? bTime : Number.MAX_SAFE_INTEGER;
      return aSort - bSort;
    }),
  );
  const offlineVisible = $derived(isOffline || Boolean(dash?.fromCache));
  const staleData = $derived(
    Boolean(
      dash?.fromCache &&
        dash.syncedAt &&
        dash.config.refresh_seconds > 0 &&
        Date.now() - dash.syncedAt > dash.config.refresh_seconds * 1000,
    ),
  );
  const lastSyncedLabel = $derived(dash?.syncedAt ? fmtDateTimeNumeric(dash.syncedAt) : '');
  const todoDrafts = $derived((dash?.draft_sessions ?? []).filter((s) => !draftCoveredByToday(s)));

  function draftCoveredByToday(s: DraftSessionItem): boolean {
    if (!dash) return false;
    return dash.today_classes.some(
      (c) => c.class_id === s.class_id && (!context?.today || s.date === context.today),
    );
  }

  function openMenuFilter(): void {
    menuDraft = [...homeMenuIds];
    menuFilterOpen = true;
  }

  function closeMenuFilter(): void {
    menuFilterOpen = false;
  }

  function toggleMenuDraft(id: string): void {
    if (menuDraft.includes(id)) {
      menuDraft = menuDraft.filter((x) => x !== id);
      return;
    }
    if (menuDraft.length >= MAX_HOME_MENUS) return;
    menuDraft = [...menuDraft, id];
  }

  function saveMenuFilter(): void {
    if (menuDraft.length === 0) return;
    homeMenuIds = MENUS.filter((m) => menuDraft.includes(m.id)).map((m) => m.id);
    saveHomeMenuIds(homeMenuIds);
    menuFilterOpen = false;
  }

  function sectionLabel(id: HomeSectionId): string {
    const def = HOME_SECTIONS.find((s) => s.id === id);
    return def ? t(def.labelKey) : id;
  }

  function openOrder(): void {
    orderDraft = [...sectionOrder];
    orderOpen = true;
  }

  function closeOrder(): void {
    orderOpen = false;
  }

  function moveOrder(id: HomeSectionId, direction: -1 | 1): void {
    orderDraft = moveHomeSection(orderDraft, id, direction);
  }

  function saveOrder(): void {
    sectionOrder = saveHomeSectionOrder(orderDraft);
    orderOpen = false;
  }

  function attendanceStatus(c: TodayClassItem): AttendanceStatus {
    return c.attendance_status ?? 'no_session';
  }

  function attendanceLabel(c: TodayClassItem): string {
    const status = attendanceStatus(c);
    if (status === 'draft') return t('home.att_status_draft');
    if (status === 'done') return t('home.att_status_done');
    return t('home.att_status_none');
  }

  function attendanceChipClass(c: TodayClassItem): string {
    const status = attendanceStatus(c);
    if (status === 'draft') return 'dash-chip dash-chip-warn';
    if (status === 'done') return 'dash-chip dash-chip-success';
    return 'dash-chip dash-chip-neutral';
  }

  function attendanceAction(c: TodayClassItem): string {
    return attendanceStatus(c) === 'done' ? t('home.att_view') : t('home.att_fill');
  }

  function attendanceHref(c: TodayClassItem): string {
    return c.attendance_href ?? `/attendance?classId=${encodeURIComponent(c.class_id)}`;
  }

  function draftHref(s: DraftSessionItem): string {
    return `/attendance?classId=${encodeURIComponent(s.class_id)}&sessionId=${encodeURIComponent(s.id)}&date=${encodeURIComponent(s.date)}`;
  }

  function formatScore(value: number): string {
    return Number.isInteger(value) ? String(value) : String(Math.round(value * 10) / 10);
  }

  const firstName = $derived(fullName.trim().split(/\s+/)[0] ?? '');
  const initials = $derived(initialsOf(fullName));
  const dateLabel = $derived(context ? formatContextDate(context.today) : '');
  const weeklyTotal = $derived(Math.round(weeklyChart.reduce((sum, d) => sum + d.value, 0) * 10) / 10);
  const contextLabels = $derived({
    school: t('context.school'),
    year: t('context.year'),
    semester: t('context.semester'),
  });

  /** Tanggal header dari tanggal lokal sekolah yang dikirim server (bukan zona hardcode). */
  function formatContextDate(iso: string): string {
    const parts = iso.split('-').map(Number);
    if (parts.length !== 3 || parts.some((n) => !Number.isFinite(n))) return '';
    const local = new Date(parts[0], parts[1] - 1, parts[2]);
    if (Number.isNaN(local.getTime())) return '';
    return new Intl.DateTimeFormat('id-ID', { weekday: 'long', day: 'numeric', month: 'long' }).format(local);
  }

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

  function nextDayLabel(lesson: NextLesson): string {
    if (lesson.day_offset === 0) return t('common.today');
    if (lesson.day_offset === 1) return t('common.tomorrow');
    return t(`common.weekday.${lesson.day_of_week}`);
  }

  function nextHint(lesson: NextLesson): string {
    if (lesson.state === 'ongoing') return t('home.next_ongoing_hint', { minutes: lesson.minutes_left });
    if (lesson.starting_soon) return t('home.next_soon_hint', { minutes: lesson.minutes_until });
    if (lesson.day_offset === 0) return t('home.next_minutes_hint', { minutes: lesson.minutes_until });
    return '';
  }

  function nextAria(lesson: NextLesson): string {
    const subject = lesson.subject_name ? ` · ${lesson.subject_name}` : '';
    return `${t('home.next_lesson')}: ${nextDayLabel(lesson)} ${lesson.start}–${lesson.end} · ${lesson.class_name}${subject} · ${t('home.next_cta')}`;
  }

  /** Notifikasi lokal hanya dipicu status & lead dari payload server (config engine). */
  function notifyIfStartingSoon(lesson: NextLesson | null): void {
    if (!lesson || lesson.state !== 'upcoming' || !lesson.starting_soon) return;
    if (lesson.minutes_until < 0 || lesson.minutes_until > lesson.lead_minutes) return;
    const key = `edulink_lesson_notified_${lesson.slot_id}_${lesson.date}`;
    let done = false;
    try {
      done = localStorage.getItem(key) === '1';
    } catch {
      done = false;
    }
    if (done) return;
    if (typeof Notification === 'undefined' || Notification.permission !== 'granted') return;
    new Notification(t('home.notify_title'), {
      body: t('home.notify_body', {
        subject: lesson.subject_name || lesson.class_name,
        class: lesson.class_name,
        start: lesson.start,
        end: lesson.end,
      }),
      tag: key,
    });
    try {
      localStorage.setItem(key, '1');
    } catch {
      /* abaikan */
    }
  }

  async function refreshChart(): Promise<void> {
    try {
      const slots = await getTimetableSlots();
      const mine = slots.filter((s: SlotItem) => !s.teacherId || !teacherId || s.teacherId === teacherId);
      weeklyChart = buildWeeklyChart(mine);
    } catch {
      /* chart hanya informasi tambahan; kegagalan tidak boleh menjatuhkan beranda */
    } finally {
      chartLoaded = true;
    }
  }

  async function applyBundle(bundle: AcademicContextBundle): Promise<void> {
    context = bundle.context;
    schools = bundle.schools;
    years = bundle.years;
    semesters = bundle.semesters;
    const payload = await getTeacherDashboard(selectionFromContext(bundle.context));
    dash = payload;
    dashConfig = payload.config;
    context = payload.context ?? context;
    reminderLoaded = true;
    notifyIfStartingSoon(payload.next_lesson);
    await refreshChart();
  }

  async function changeContext(patch: AcademicContextSelection): Promise<void> {
    if (contextBusy) return;
    contextBusy = true;
    loadError = false;
    authError = false;
    try {
      const bundle = await loadAcademicContextBundle(patch);
      await applyBundle(bundle);
    } catch (err) {
      loadError = true;
      authError = isAuthError(err);
    } finally {
      contextBusy = false;
    }
  }

  async function refreshDashboard(): Promise<void> {
    try {
      const payload = await getTeacherDashboard();
      dash = payload;
      dashConfig = payload.config;
      context = payload.context ?? context;
      reminderLoaded = true;
      notifyIfStartingSoon(payload.next_lesson);
    } catch {
      /* pertahankan data terakhir saat refresh latar gagal */
    }
  }

  async function loadDashboard(): Promise<void> {
    loadError = false;
    authError = false;
    try {
      const me: MeInfo | null = await getMe();
      fullName = me?.fullName ?? '';
      teacherId = me?.userId ?? '';
      const bundle = await loadAcademicContextBundle();
      await applyBundle(bundle);
      const counts = await pendingCounts().catch(() => null);
      if (counts) {
        queueAttendance = counts.attendance;
        queueGrades = counts.grades;
      }
      chatUnread = await getChatUnread().catch(() => 0);
    } catch (err) {
      loadError = true;
      authError = isAuthError(err);
    } finally {
      contextLoaded = true;
      reminderLoaded = true;
      chartLoaded = true;
    }
  }

  let onlineHandler: (() => void) | undefined;
  let offlineHandler: (() => void) | undefined;

  $effect(() => {
    const seconds = dashConfig?.refresh_seconds ?? 0;
    if (!seconds || seconds < 1) return;
    const timer = setInterval(() => void refreshDashboard(), seconds * 1000);
    return () => clearInterval(timer);
  });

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
    return () => {
      window.removeEventListener('online', onlineHandler!);
      window.removeEventListener('offline', offlineHandler!);
    };
  });
</script>

<Page ptr onPtrRefresh={(done: () => void) => void loadDashboard().finally(done)}>
  <PageHeader
    title={t('home.greeting', { name: firstName || t('home.teacher_fallback') })}
    subtitle={dateLabel}
    notifyHref="/notifications"
    notifyBadge={dash ? dash.unread_notifications : undefined}
    notifyLabel={t('home.notify_label')}
    notifyPollSeconds={dashConfig?.refresh_seconds}
    rightHref="/profile"
    rightLabel={initials || t('home.avatar_fallback')}
    rightAria={t('home.profile_aria')}
  />

  <div class="dash" use:ripple={'.dash-quick-card, .edu-card'}>
    {#if offlineVisible}
      <div class="edu-banner dash-sync-banner" role="status" style="margin-top:10px">
        <span class="edu-banner-dot" aria-hidden="true"></span>
        <span class="dash-sync-body">
          <span><strong>{isOffline ? t('home.offline_title') : t('home.cache_title')}</strong> {t('home.offline_banner')}</span>
          <span class="dash-sync-meta">
            {#if dash?.syncedAt}{t('home.offline_synced_at', { time: lastSyncedLabel })}{:else}{t('home.offline_never_synced')}{/if}
            {#if staleData} <span class="dash-stale-chip">{t('home.offline_stale')}</span>{/if}
          </span>
          <span class="dash-sync-meta">{t('home.queue_split', { attendance: queueAttendance, grades: queueGrades })}</span>
        </span>
      </div>
    {/if}

    {#if !contextLoaded}
      <div class="dash-context" aria-busy="true" aria-label={t('context.loading')}>
        <span class="edu-skeleton ctx-skeleton"></span>
        <span class="edu-skeleton ctx-skeleton" style="width:132px"></span>
      </div>
    {:else if context}
      <AcademicContextBar
        {schools}
        {years}
        {semesters}
        {context}
        labels={contextLabels}
        disabled={contextBusy}
        onSelect={(patch) => void changeContext(patch)}
      />
    {/if}

    {#if loadError}
      <AlertBanner
        title={t('home.err_load')}
        subtitle={authError ? t('home.login_prompt') : t('home.err_network')}
        tone="error"
        actionLabel={t('common.retry')}
        onAction={loadDashboard}
      />
    {/if}

    {#if !reminderLoaded}
      <div class="dash-reminder-skel" aria-busy="true" aria-label={t('home.next_loading')}>
        <div class="edu-skeleton" style="height:62px"></div>
      </div>
    {:else if nextLesson}
      <a
        class="prevent-router dash-reminder dash-next"
        href={nextLesson.href}
        onclick={(e: Event) => tabLink(e, nextLesson.href)}
        aria-label={nextAria(nextLesson)}
      >
        <span class="tt-next-icon" aria-hidden="true">
          <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round"><circle cx="12" cy="12" r="9"/><path d="M12 7v5l3 2"/></svg>
        </span>
        <span class="dash-next-body">
          <strong>{t('home.next_lesson')}</strong>
          <span class="dash-next-sub">
            {nextDayLabel(nextLesson)} {nextLesson.start}–{nextLesson.end} · {nextLesson.class_name}{#if nextLesson.subject_name} · {nextLesson.subject_name}{/if}
          </span>
          {#if nextHint(nextLesson)}
            <span class="dash-next-hint">{nextHint(nextLesson)}</span>
          {/if}
        </span>
        <span class="dash-next-cta">{t('home.next_cta')}</span>
      </a>
    {/if}

    {#if pendingTotal > 0}
      <div class="edu-banner" role="status">
        <span class="edu-banner-dot" aria-hidden="true"></span>
        <span><strong>{t('home.pending_title', { count: pendingTotal })}</strong> {t('home.pending_split', { attendance: queueAttendance, grades: queueGrades })}</span>
      </div>
    {/if}

    <div class="dash-stats">
      <div class="dash-stat">
        <div class="dash-stat-top">
          <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" aria-hidden="true"><rect x="3" y="5" width="18" height="16" rx="2"/><path d="M8 3v4M16 3v4M3 10h18"/></svg>
          <span class="dash-stat-label">{t('home.class_unit')}</span>
        </div>
        <p class="dash-stat-value">{#if dash}{dash.today_classes.length}<span>{t('home.today')}</span>{:else if loadError}—{:else}<span class="stat-skeleton" aria-hidden="true"><span class="edu-skeleton" style="width:32px;height:24px;border-radius:7px"></span><span class="edu-skeleton" style="width:34px;height:11px;border-radius:999px"></span></span>{/if}</p>
      </div>
      <div class="dash-stat">
        <div class="dash-stat-top">
          <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" aria-hidden="true"><path d="M4 20V11M10 20V5M16 20v-7M21 20H3"/></svg>
          <span class="dash-stat-label">{t('home.grade_unit')}</span>
        </div>
        <p class="dash-stat-value">{#if dash}{dash.pending_grading.length}<span>{t('home.open')}</span>{:else if loadError}—{:else}<span class="stat-skeleton" aria-hidden="true"><span class="edu-skeleton" style="width:32px;height:24px;border-radius:7px"></span><span class="edu-skeleton" style="width:34px;height:11px;border-radius:999px"></span></span>{/if}</p>
      </div>
      <div class="dash-stat">
        <div class="dash-stat-top">
          <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" aria-hidden="true"><path d="M9 11l3 3 8-8"/><path d="M20 12v6a2 2 0 0 1-2 2H6a2 2 0 0 1-2-2V6a2 2 0 0 1 2-2h9"/></svg>
          <span class="dash-stat-label">{t('home.draft_unit')}</span>
        </div>
        <p class="dash-stat-value">{#if dash}{dash.draft_sessions.length}<span>{t('home.attendance')}</span>{:else if loadError}—{:else}<span class="stat-skeleton" aria-hidden="true"><span class="edu-skeleton" style="width:32px;height:24px;border-radius:7px"></span><span class="edu-skeleton" style="width:34px;height:11px;border-radius:999px"></span></span>{/if}</p>
      </div>
    </div>

    <div class="dash-section-head">
      <h2 class="dash-section">{t('home.menu')}</h2>
      <button type="button" class="dash-section-action" aria-label={t('home.menu_filter')} title={t('home.menu_filter')} onclick={openMenuFilter}>
        <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" aria-hidden="true"><path d="M4 6h16M7 12h10M10 18h4"/></svg>
      </button>
    </div>
    <nav class="dash-quick dash-quick-4" aria-label={t('home.menu_label')}>
      {#each homeMenus as m (m.id)}
        <a class="prevent-router dash-quick-card" href={m.href} onclick={(e: Event) => tabLink(e, m.href)}>
          <span class="dash-quick-icon" aria-hidden="true">{@html m.icon}</span>
          {t(m.labelKey)}{#if m.id === 'groups' && chatUnread > 0} <span class="group-unread" style="margin-left:4px">{chatUnread > 99 ? '99+' : chatUnread}</span>{/if}
        </a>
      {/each}
      <a class="prevent-router dash-quick-card dash-quick-more" href="/services" onclick={(e: Event) => tabLink(e, '/services')}>
        <span class="dash-quick-icon" aria-hidden="true">{@html VIEW_ALL_ICON}</span>
        {t('home.view_all')}
      </a>
    </nav>

    <div class="dash-order-bar">
      <span class="dash-order-hint">{t('home.order_hint')}</span>
      <button type="button" class="dash-order-btn" onclick={openOrder}>{t('home.order_action')}</button>
    </div>

    {#each sectionOrder as section (section)}
      {#if section === 'todo'}
        <section class="dash-block">
          <h2 class="dash-section">{t('home.todo')}</h2>
          {#if dash}
            {#if dash.empty}
              <EmptyState compact title={t('home.empty_title')} body={t('home.empty_body')} icon="M4 5h16v14H4zM8 3v4M16 3v4M4 10h16" />
            {:else if todoDrafts.length === 0 && sortedPending.length === 0}
              <EmptyState compact title={t('home.done_title')} body={t('home.done_body')} icon="M9 11l3 3 8-8M20 12v6a2 2 0 0 1-2 2H6a2 2 0 0 1-2-2V6a2 2 0 0 1 2-2h9" />
            {:else}
              <div class="dash-list">
                {#each todoDrafts as s (s.id)}
                  {@const href = draftHref(s)}
                  <EduCard {href} onclick={(e: Event) => tabLink(e, href)}>
                    <span class="edu-card-head">
                      <span class="edu-card-title">{s.class}</span>
                      <span class="dash-chip dash-chip-warn">{t('home.chip_draft')}</span>
                    </span>
                    <span class="edu-card-meta">
                      <span class="dash-meta-item"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" aria-hidden="true"><rect x="3" y="5" width="18" height="16" rx="2"/><path d="M8 3v4M16 3v4M3 10h18"/></svg>{fmtDateNumeric(s.date)}</span>
                      <span class="dash-meta-item">{t('home.tap_continue_attendance')}</span>
                    </span>
                  </EduCard>
                {/each}
                {#each sortedPending as p (p.id)}
                  {@const href = `/grades/input?assessment=${p.id}`}
                  <EduCard {href} onclick={(e: Event) => tabLink(e, href)}>
                    <span class="edu-card-head">
                      <span class="edu-card-title">{p.title}</span>
                      <span class={`dash-chip ${p.percent >= 100 ? 'dash-chip-success' : 'dash-chip-warn'}`}>{t('home.graded_progress', { graded: p.graded, students: p.students })}</span>
                    </span>
                    <span
                      class="dash-progress"
                      role="progressbar"
                      aria-valuemin="0"
                      aria-valuemax="100"
                      aria-valuenow={p.percent}
                      aria-label={t('home.progress_aria', { title: p.title })}
                    >
                      <span class="dash-progress-fill" style={`width:${p.percent}%`}></span>
                    </span>
                    <span class="edu-card-meta">
                      <span class="dash-meta-item"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" aria-hidden="true"><path d="M4 20V11M10 20V5M16 20v-7M21 20H3"/></svg>{p.class}</span>
                      <span class="dash-meta-item">{t('home.remaining_count', { count: p.remaining })} · {t('home.continue_grading')}</span>
                    </span>
                  </EduCard>
                {/each}
              </div>
            {/if}
          {:else if !loadError}
            <div class="dash-list" aria-busy="true" aria-label={t('common.loading')}><div class="edu-skeleton" style="height:82px"></div></div>
          {/if}
        </section>
      {:else if section === 'today_classes'}
        <section class="dash-block">
          <h2 class="dash-section">{t('home.today_classes')}</h2>
          {#if dash}
            {#if dash.empty}
              <EmptyState compact title={t('home.empty_title')} body={t('home.empty_body')} icon="M4 5h16v14H4zM8 3v4M16 3v4M4 10h16" />
            {:else if dash.today_classes.length > 0}
              <div class="dash-list">
                {#each dash.today_classes as c (c.class_id + c.start + (c.subject_id ?? ''))}
                  {@const href = attendanceHref(c)}
                  <EduCard {href} onclick={(e: Event) => tabLink(e, href)}>
                    <span class="edu-card-head">
                      <span class="edu-card-title">{c.class}</span>
                      <span class={attendanceChipClass(c)}>{attendanceLabel(c)}</span>
                    </span>
                    <span class="edu-card-meta">
                      <span class="dash-meta-item"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" aria-hidden="true"><circle cx="12" cy="12" r="9"/><path d="M12 7v5l3 2"/></svg>{c.start}–{c.end}</span>
                      <span class="dash-meta-item"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" aria-hidden="true"><path d="M12 21s7-5.5 7-11a7 7 0 1 0-14 0c0 5.5 7 11 7 11z"/><circle cx="12" cy="10" r="2.5"/></svg>{c.room ? t('home.room', { room: c.room }) : t('home.room_class')}</span>
                      <span class="dash-meta-item dash-att-action">{attendanceAction(c)}</span>
                    </span>
                  </EduCard>
                {/each}
              </div>
            {:else}
              <EmptyState compact title={t('home.no_class_title')} body={t('home.no_class_body')} icon="M4 5h16v14H4zM8 3v4M16 3v4M4 10h16" />
            {/if}
          {:else if !loadError}
            <div class="dash-list" aria-busy="true" aria-label={t('common.loading')}><div class="edu-skeleton" style="height:82px"></div></div>
          {/if}
        </section>
      {:else if section === 'attention'}
        <section class="dash-block">
          <h2 class="dash-section">{t('home.attention')}</h2>
          {#if dash}
            {#if dash.empty}
              <EmptyState compact title={t('home.empty_title')} body={t('home.empty_body')} icon="M4 5h16v14H4zM8 3v4M16 3v4M4 10h16" />
            {:else if dash.attention_students.length === 0}
              <EmptyState compact title={t('home.attention_empty_title')} body={t('home.attention_empty_body')} icon="M9 11l3 3 8-8M20 12v6a2 2 0 0 1-2 2H6a2 2 0 0 1-2-2V6a2 2 0 0 1 2-2h9" />
            {:else}
              <div class="dash-list">
                {#each dash.attention_students as a (a.assessment_id + a.student_id)}
                  {@const href = `/grades/input?assessment=${a.assessment_id}`}
                  <EduCard {href} onclick={(e: Event) => tabLink(e, href)}>
                    <span class="edu-card-head">
                      <span class="edu-card-title">{a.student_name}</span>
                      <span class="dash-chip dash-chip-warn">{t('home.attention_below_kkm', { score: formatScore(a.score), kkm: formatScore(a.passing_grade) })}</span>
                    </span>
                    <span class="edu-card-meta">
                      <span class="dash-meta-item">{a.class_name}</span>
                      <span class="dash-meta-item">{a.assessment_title}</span>
                      <span class="dash-meta-item dash-att-action">{t('home.attention_action')}</span>
                    </span>
                  </EduCard>
                {/each}
              </div>
            {/if}
          {:else if !loadError}
            <div class="dash-list" aria-busy="true" aria-label={t('common.loading')}><div class="edu-skeleton" style="height:82px"></div></div>
          {/if}
        </section>
      {:else if section === 'chart'}
        <section class="dash-block">
          <div class="dash-section-head">
            <h2 class="dash-section">{t('home.chart_section')}</h2>
            <button
              type="button"
              class="dash-section-action"
              aria-expanded={chartOpen}
              aria-label={chartOpen ? t('home.chart_hide') : t('home.chart_show')}
              title={chartOpen ? t('home.chart_hide') : t('home.chart_show')}
              onclick={() => (chartOpen = !chartOpen)}
            >
              <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" aria-hidden="true">
                <path d={chartOpen ? 'M6 15l6-6 6 6' : 'M6 9l6 6 6-6'} />
              </svg>
            </button>
          </div>
          {#if chartOpen}
            {#if !chartLoaded}
              <div class="dash-chart-card" aria-busy="true" aria-label={t('common.loading')}>
                <div class="dash-chart-head">
                  <span class="edu-skeleton" style="width:190px;height:14px;border-radius:999px"></span>
                  <span class="edu-skeleton" style="width:88px;height:20px;border-radius:999px"></span>
                </div>
                <div class="edu-skeleton" style="height:156px;margin-top:4px"></div>
              </div>
            {:else if weeklyChart.length === 0}
              <EmptyState compact title={t('home.chart_empty_title')} body={t('home.chart_empty_body')} icon="M4 20V11M10 20V5M16 20v-7M21 20H3" />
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
                  height={156}
                />
              </div>
            {/if}
          {:else}
            <div class="dash-chart-collapsed">
              <span class="dash-chart-sub">{t('home.chart_sub')}</span>
              {#if chartLoaded && weeklyChart.length > 0}
                <span class="dash-chip dash-chip-primary">{t('home.chart_total', { total: weeklyTotal })}</span>
              {/if}
            </div>
          {/if}
        </section>
      {/if}
    {/each}
  </div>

  <Sheet
    open={menuFilterOpen}
    onClose={closeMenuFilter}
    title={t('home.menu_filter_title')}
    subtitle={t('home.menu_filter_sub', { max: MAX_HOME_MENUS })}
    closeLabel={t('home.menu_filter_close')}
  >
    <div class="menu-filter-list">
      {#each MENUS as m (m.id)}
        {@const checked = menuDraft.includes(m.id)}
        {@const disabled = !checked && menuDraft.length >= MAX_HOME_MENUS}
        <label class="menu-filter-row" class:menu-filter-row-disabled={disabled}>
          <span class="dash-quick-icon" aria-hidden="true">{@html m.icon}</span>
          <span class="menu-filter-label">{t(m.labelKey)}</span>
          <input type="checkbox" checked={checked} disabled={disabled} onchange={() => toggleMenuDraft(m.id)} />
          <span class="menu-filter-check" aria-hidden="true">
            <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="3" stroke-linecap="round" stroke-linejoin="round"><path d="M5 12l5 5L20 6"/></svg>
          </span>
        </label>
      {/each}
    </div>
    {#snippet footer()}
      <button type="button" class="edu-btn-outline" onclick={closeMenuFilter}>{t('common.cancel')}</button>
      <button type="button" class="edu-btn-primary" disabled={menuDraft.length === 0} onclick={saveMenuFilter}>{t('common.save')}</button>
    {/snippet}
  </Sheet>

  <Sheet
    open={orderOpen}
    onClose={closeOrder}
    title={t('home.order_title')}
    subtitle={t('home.order_sub')}
    closeLabel={t('home.order_close')}
  >
    <div class="menu-filter-list">
      {#each orderDraft as section, index (section)}
        <div class="dash-order-row">
          <span class="menu-filter-label">{sectionLabel(section)}</span>
          <span class="dash-order-steps">
            <button
              type="button"
              class="dash-order-step"
              aria-label={t('home.order_up', { name: sectionLabel(section) })}
              disabled={index === 0}
              onclick={() => moveOrder(section, -1)}
            >
              <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" aria-hidden="true"><path d="M6 15l6-6 6 6" /></svg>
            </button>
            <button
              type="button"
              class="dash-order-step"
              aria-label={t('home.order_down', { name: sectionLabel(section) })}
              disabled={index === orderDraft.length - 1}
              onclick={() => moveOrder(section, 1)}
            >
              <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" aria-hidden="true"><path d="M6 9l6 6 6-6" /></svg>
            </button>
          </span>
        </div>
      {/each}
    </div>
    {#snippet footer()}
      <button type="button" class="edu-btn-outline" onclick={closeOrder}>{t('common.cancel')}</button>
      <button type="button" class="edu-btn-primary" onclick={saveOrder}>{t('common.save')}</button>
    {/snippet}
  </Sheet>
</Page>
