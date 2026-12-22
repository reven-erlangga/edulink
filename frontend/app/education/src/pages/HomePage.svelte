<script lang="ts">
  import { onMount } from 'svelte';
  import PageHeader from '@edulink/mobile-core/ui/molecules/PageHeader.svelte';
  import EmptyState from '@edulink/mobile-core/ui/atoms/EmptyState.svelte';
  import ActivityBarChart from '@edulink/mobile-core/ui/charts/ActivityBarChart.svelte';
  import { Page } from 'framework7-svelte';
  import { getChatRooms, getChatUnread, goTab, initialsOf, tabLink, type ChatRoomItem } from '@edulink/mobile-core';
  import PeriodChip from '../components/PeriodChip.svelte';
  import { getMe, getMyChildren, getStudentAnalytics, getStudentDashboard, resolveEducationRole, type ChildItem, type StudentAnalytics, type StudentDash } from '../lib/data';
  import { t } from '../lib/i18n.svelte';

  let isParent = $state(false);
  let children = $state<ChildItem[]>([]);
  let selectedChildId = $state('');
  let student = $state<StudentDash | null>(null);
  let loaded = $state(false);
  let loadError = $state(false);
  let fullName = $state('');
  let analytics = $state<StudentAnalytics | null>(null);
  let chatRooms = $state<ChatRoomItem[]>([]);
  let chatUnread = $state(0);

  const selectedChild = $derived(children.find((c) => c.id === selectedChildId) ?? null);
  // Siswa dengan satu kelas langsung menuju ruang grupnya (tanpa mampir /groups
  // yang akan push riwayat lalu membuat tombol back terasa kembali ke chat).
  const chatHref = $derived(!isParent && chatRooms.length === 1 ? `/groups/${chatRooms[0].id}` : '/groups');
  const attendanceChart = $derived(
    analytics
      ? [
          { label: 'Hadir', value: analytics.attendance.hadir ?? 0 },
          { label: 'Telat', value: analytics.attendance.terlambat ?? 0 },
          { label: 'Sakit', value: analytics.attendance.sakit ?? 0 },
          { label: 'Izin', value: analytics.attendance.izin ?? 0 },
          { label: 'Alpa', value: analytics.attendance.alpa ?? 0 },
        ]
      : [],
  );
  const gradeChart = $derived(analytics?.grades ?? []);
  const chartMode = $derived(gradeChart.length > 0 ? 'grades' : 'attendance');
  const chartData = $derived(chartMode === 'grades' ? gradeChart : attendanceChart);
  const hasChartData = $derived(chartMode === 'grades' ? gradeChart.length > 0 : attendanceChart.some((x) => x.value > 0));
  const initials = $derived(initialsOf(fullName) || 'S');
  const firstName = $derived(fullName.trim().split(/\s+/)[0] ?? '');
  const unpaidTotal = $derived(
    (student?.unpaid_bills ?? []).reduce((sum, b) => sum + b.due, 0),
  );
  const dateLabel = $derived(
    new Intl.DateTimeFormat('id-ID', {
      weekday: 'long',
      day: 'numeric',
      month: 'long',
      timeZone: 'Asia/Jakarta',
    }).format(new Date()),
  );

  async function loadAnalytics(): Promise<void> {
    try {
      analytics = isParent
        ? (selectedChildId ? await getStudentAnalytics(selectedChildId) : null)
        : await getStudentAnalytics();
    } catch {
      analytics = null;
    }
  }

  function selectChild(id: string): void {
    selectedChildId = id;
    void loadAnalytics();
  }

  async function loadChatBadge(): Promise<void> {
    try {
      const [rooms] = await Promise.all([getChatRooms(), getChatUnread()]);
      chatRooms = rooms;
      chatUnread = rooms.reduce((s, r) => s + r.unreadCount, 0);
    } catch {
      chatUnread = 0;
    }
  }

  async function loadHome(): Promise<void> {
    const me = await getMe().catch(() => null);
    fullName = me?.fullName ?? '';
    isParent = resolveEducationRole(me) === 'parent';
    try {
      if (isParent) {
        children = await getMyChildren().catch(() => []);
        if (!children.some((c) => c.id === selectedChildId)) selectedChildId = children[0]?.id ?? '';
      } else {
        student = await getStudentDashboard().catch(() => null);
      }
      await Promise.all([loadAnalytics(), loadChatBadge()]);
      loadError = false;
    } catch {
      loadError = true;
    }
    loaded = true;
  }

  onMount(() => void loadHome());
</script>

<Page ptr onPtrRefresh={(done: () => void) => void loadHome().finally(done)}>
  <PageHeader
    title={t(isParent ? 'home.greeting_parent' : 'home.greeting_student', { name: firstName || (isParent ? 'Orang Tua' : 'Siswa') })}
    subtitle={dateLabel}
    notifyHref="/notifications"
    rightHref="/profile"
    rightLabel={initials}
  />
  <PeriodChip />

  <div class="dash" class:edu-parent-home={isParent} class:edu-student-home={!isParent}>

    {#if loadError}
      <div class="edu-banner edu-banner-error" role="alert">
        <span class="edu-banner-dot" aria-hidden="true"></span>
        <span>{t('home.load_failed_body')}</span>
      </div>
    {/if}

    {#if isParent}
      <h2 class="dash-section">{t('home.parent_pick')}</h2>
      {#if children.length > 0}
        <div class="dash-chips">
          {#each children as c (c.id)}
            <button
              type="button"
              class="dash-pick"
              class:active={selectedChildId === c.id}
              aria-pressed={selectedChildId === c.id}
              onclick={() => selectChild(c.id)}
            >{c.fullName}</button>
          {/each}
        </div>
      {/if}
      {#if selectedChild}
        <div class="dash-list" style="margin-top:10px">
          <div class="dash-card dash-card-plain">
            <div style="display:flex;align-items:center;gap:12px">
              <span class="dash-child-avatar" aria-hidden="true">{initialsOf(selectedChild.fullName) || 'A'}</span>
              <span style="min-width:0">
                <span class="dash-card-title" style="display:block;margin:0">{selectedChild.fullName}</span>
                <span class="dash-card-meta" style="display:block;margin-top:2px">NIS {selectedChild.nis}</span>
              </span>
            </div>
          </div>
        </div>
        <h2 class="dash-section">{t('home.parent_menu')}</h2>
        <nav class="dash-quick" aria-label={t('home.parent_menu')}>
          <a class="prevent-router dash-quick-card" href={`/attendance?child=${selectedChild.id}`} onclick={(e: Event) => tabLink(e, `/attendance?child=${selectedChild.id}`)}>
            <span class="dash-quick-icon" aria-hidden="true"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round"><path d="M9 11l3 3 8-8"/><path d="M20 12v6a2 2 0 0 1-2 2H6a2 2 0 0 1-2-2V6a2 2 0 0 1 2-2h9"/></svg></span>
            {t('home.quick_attendance')}
          </a>
          <a class="prevent-router dash-quick-card" href={`/grades?child=${selectedChild.id}`} onclick={(e: Event) => tabLink(e, `/grades?child=${selectedChild.id}`)}>
            <span class="dash-quick-icon" aria-hidden="true"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round"><path d="M4 20V11M10 20V5M16 20v-7M21 20H3"/></svg></span>
            {t('home.quick_grades')}
          </a>
          <a class="prevent-router dash-quick-card" href={`/bills?child=${selectedChild.id}`} onclick={(e: Event) => tabLink(e, `/bills?child=${selectedChild.id}`)}>
            <span class="dash-quick-icon" aria-hidden="true"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round"><rect x="3" y="6" width="18" height="13" rx="2"/><path d="M3 10h18"/></svg></span>
            {t('home.quick_bills')}
          </a>
          <a class="prevent-router dash-quick-card" href={`/assignments?child=${selectedChild.id}`} onclick={(e: Event) => tabLink(e, `/assignments?child=${selectedChild.id}`)}>
            <span class="dash-quick-icon" aria-hidden="true"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round"><path d="M9 11l3 3 8-8M20 12v6a2 2 0 0 1-2 2H6a2 2 0 0 1-2-2V6a2 2 0 0 1 2-2h9"/></svg></span>
            {t('home.menu_assignments')}
          </a>
          <a class="prevent-router dash-quick-card" href={`/videos?child=${selectedChild.id}`} onclick={(e: Event) => tabLink(e, `/videos?child=${selectedChild.id}`)}>
            <span class="dash-quick-icon" aria-hidden="true"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round"><path d="M10 8.5v7l6-3.5-6-3.5ZM21 8H3v8h18V8Z"/></svg></span>
            {t('home.menu_videos')}
          </a>
          <a class="prevent-router dash-quick-card" href={`/materials?child=${selectedChild.id}`} onclick={(e: Event) => tabLink(e, `/materials?child=${selectedChild.id}`)}>
            <span class="dash-quick-icon" aria-hidden="true"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round"><path d="M11 5H6a2 2 0 0 0-2 2v11a2 2 0 0 0 2 2h11a2 2 0 0 0 2-2v-5m-1.4-9.4a2 2 0 1 1 2.8 2.8L12 15l-4 1 1-4 8.6-8.4Z"/></svg></span>
            {t('home.menu_materials')}
          </a>
          <a class="prevent-router dash-quick-card" href={`/extracurriculars?child=${selectedChild.id}`} onclick={(e: Event) => tabLink(e, `/extracurriculars?child=${selectedChild.id}`)}>
            <span class="dash-quick-icon" aria-hidden="true"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round"><circle cx="12" cy="12" r="9"/><path d="M12 7v5l3 2"/></svg></span>
            {t('home.menu_extracurriculars')}
          </a>
          <a class="prevent-router dash-quick-card" href={`/announcements?child=${selectedChild.id}`} onclick={(e: Event) => tabLink(e, `/announcements?child=${selectedChild.id}`)}>
            <span class="dash-quick-icon" aria-hidden="true"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round"><path d="M18 8a6 6 0 1 0-12 0c0 7-3 8-3 8h18s-3-1-3-8M13.7 21a2 2 0 0 1-3.4 0"/></svg></span>
            {t('home.menu_announcements')}
          </a>
          <a class="prevent-router dash-quick-card" href={chatHref} onclick={(e: Event) => tabLink(e, chatHref)}>
            <span class="dash-quick-icon" aria-hidden="true"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M21 15a2 2 0 0 1-2 2H7l-4 4V5a2 2 0 0 1 2-2h14a2 2 0 0 1 2 2z"/></svg></span>
            {t('home.quick_groups')}{#if chatUnread > 0} ({chatUnread}){/if}
          </a>
        </nav>
        <h2 class="dash-section">{t('home.chart_section')}</h2>
        {#if !loaded}
          <div class="dash-chart-card" aria-busy="true"><div class="edu-skeleton" style="height:14px;width:180px;border-radius:999px"></div><div class="edu-skeleton" style="height:170px;margin-top:8px"></div></div>
        {:else if hasChartData}
          <div class="dash-chart-card">
            <div class="dash-chart-head">
              <span class="dash-chart-sub">{chartMode === 'grades' ? t('home.chart_grades') : t('home.chart_attendance')}</span>
            </div>
            <ActivityBarChart data={chartData} unit={chartMode === 'grades' ? t('home.chart_unit') : ''} ariaLabel={t('home.chart_section')} height={176} />
          </div>
        {:else}
          <EmptyState title={t('home.chart_empty_title')} body={t('home.chart_empty_body')} icon="M4 20V11M10 20V5M16 20v-7M21 20H3" />
        {/if}
      {:else if loaded && !loadError}
        <EmptyState title={t('home.parent_no_child_title')} body={t('home.parent_no_child_body')} icon="M17 20h5v-2a4 4 0 0 0-3-3.87M9 20H4v-2a4 4 0 0 1 3-3.87m6-1.13a4 4 0 1 0-4-8 4 4 0 0 0 4 8z" />
      {/if}
    {:else if student}
      <h2 class="dash-section">{t('home.summary')}</h2>
      <div class="dash-stats">
        <div class="dash-stat">
          <div class="dash-stat-top">
            <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" aria-hidden="true"><rect x="3" y="5" width="18" height="16" rx="2"/><path d="M8 3v4M16 3v4M3 10h18"/></svg>
            <span class="dash-stat-label">{t('home.lessons')}</span>
          </div>
          <p class="dash-stat-value">{student.schedule_today.length}<span>{t('home.today')}</span></p>
        </div>
        <div class="dash-stat">
          <div class="dash-stat-top">
            <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" aria-hidden="true"><path d="M4 20V11M10 20V5M16 20v-7M21 20H3"/></svg>
            <span class="dash-stat-label">{t('home.grades')}</span>
          </div>
          <p class="dash-stat-value">{student.recent_grades.length}<span>{t('home.latest')}</span></p>
        </div>
        <div class="dash-stat">
          <div class="dash-stat-top">
            <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" aria-hidden="true"><rect x="3" y="6" width="18" height="13" rx="2"/><path d="M3 10h18"/></svg>
            <span class="dash-stat-label">{t('home.bills')}</span>
          </div>
          <p class="dash-stat-value">{student.unpaid_bills.length}<span>{t('home.unpaid')}</span></p>
        </div>
      </div>

      <h2 class="dash-section">{t('home.chart_section')}</h2>
      {#if !loaded}
        <div class="dash-chart-card" aria-busy="true"><div class="edu-skeleton" style="height:14px;width:180px;border-radius:999px"></div><div class="edu-skeleton" style="height:170px;margin-top:8px"></div></div>
      {:else if hasChartData}
        <div class="dash-chart-card">
          <div class="dash-chart-head">
            <span class="dash-chart-sub">{chartMode === 'grades' ? t('home.chart_grades') : t('home.chart_attendance')}</span>
          </div>
          <ActivityBarChart data={chartData} unit={chartMode === 'grades' ? t('home.chart_unit') : ''} ariaLabel={t('home.chart_section')} height={176} />
        </div>
      {:else}
        <EmptyState title={t('home.chart_empty_title')} body={t('home.chart_empty_body')} icon="M4 20V11M10 20V5M16 20v-7M21 20H3" />
      {/if}

      <h2 class="dash-section">{t('home.exams_section')}</h2>
      <div class="dash-list">
        <a class="prevent-router edu-card exam-card" href="/exams" onclick={(e: Event) => tabLink(e, '/exams')}>
          <span class="edu-card-head">
            <span class="edu-card-title">{t('exam.title')}</span>
            <span class="dash-chip dash-chip-primary">{t('home.exams_badge')}</span>
          </span>
          <span class="edu-card-meta"><span class="edu-meta-item">{t('exam.subtitle_student')}</span></span>
        </a>
      </div>

      <h2 class="dash-section">{t('home.learn_section')}</h2>
      <div class="dash-list">
        <a class="prevent-router edu-card" href="/assignments" onclick={(e: Event) => tabLink(e, '/assignments')}>
          <span class="edu-card-head">
            <span class="edu-card-title">{t('home.menu_assignments')}</span>
          </span>
          <span class="edu-card-meta"><span class="edu-meta-item">{t('assignments.subtitle')}</span></span>
        </a>
        <a class="prevent-router edu-card" href="/videos" onclick={(e: Event) => tabLink(e, '/videos')}>
          <span class="edu-card-head">
            <span class="edu-card-title">{t('home.menu_videos')}</span>
          </span>
          <span class="edu-card-meta"><span class="edu-meta-item">{t('videos.subtitle')}</span></span>
        </a>
        <a class="prevent-router edu-card" href="/materials" onclick={(e: Event) => tabLink(e, '/materials')}>
          <span class="edu-card-head">
            <span class="edu-card-title">{t('home.menu_materials')}</span>
          </span>
          <span class="edu-card-meta"><span class="edu-meta-item">{t('materials.subtitle')}</span></span>
        </a>
        <a class="prevent-router edu-card" href="/extracurriculars" onclick={(e: Event) => tabLink(e, '/extracurriculars')}>
          <span class="edu-card-head">
            <span class="edu-card-title">{t('home.menu_extracurriculars')}</span>
          </span>
          <span class="edu-card-meta"><span class="edu-meta-item">{t('extracurriculars.subtitle')}</span></span>
        </a>
        <a class="prevent-router edu-card" href="/announcements" onclick={(e: Event) => tabLink(e, '/announcements')}>
          <span class="edu-card-head">
            <span class="edu-card-title">{t('home.menu_announcements')}</span>
          </span>
          <span class="edu-card-meta"><span class="edu-meta-item">{t('announcements.subtitle')}</span></span>
        </a>
      </div>

      <h2 class="dash-section">{t('home.quick_groups')}</h2>
      <div class="dash-list">
        <a class="prevent-router edu-card group-card" href={chatHref} onclick={(e: Event) => tabLink(e, chatHref)}>
          <span class="edu-card-icon" aria-hidden="true"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M21 15a2 2 0 0 1-2 2H7l-4 4V5a2 2 0 0 1 2-2h14a2 2 0 0 1 2 2z"/></svg></span>
          <span class="edu-card-body"><span class="edu-card-title" style="display:block;margin:0">{t('groups.title')}</span><span class="edu-card-text" style="margin:2px 0 0">{t('groups.subtitle')}</span></span>
          {#if chatUnread > 0}<span class="group-unread">{chatUnread}</span>{/if}
        </a>
      </div>

      <h2 class="dash-section">{t('home.schedule_today')}</h2>
      {#if student.schedule_today.length > 0}
        <div class="dash-list">
          {#each student.schedule_today as c (c.start + c.subject)}
            <div class="dash-card dash-card-plain">
              <div class="dash-card-head">
                <span class="dash-card-title">{c.subject}</span>
                <span class="dash-chip dash-chip-neutral">{c.start}–{c.end}</span>
              </div>
              <div class="dash-card-meta">
                <span class="dash-meta-item"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" aria-hidden="true"><path d="M12 21s7-5.5 7-11a7 7 0 1 0-14 0c0 5.5 7 11 7 11z"/><circle cx="12" cy="10" r="2.5"/></svg>{c.room ? `Ruang ${c.room}` : 'Di kelas'}</span>
              </div>
            </div>
          {/each}
        </div>
      {:else}
        <EmptyState title={t('home.no_schedule_title')} body={t('home.no_schedule_body')} icon="M4 5h16v14H4zM8 3v4M16 3v4M4 10h16" />
      {/if}

      <h2 class="dash-section">{t('home.latest_grades')}</h2>
      {#if student.recent_grades.length > 0}
        <div class="dash-list">
          {#each student.recent_grades as g (g.title)}
            <div class="dash-card dash-card-plain">
              <div class="dash-card-head">
                <span class="dash-card-title">{g.title}</span>
                <span class="dash-chip dash-chip-success">Nilai {g.score}</span>
              </div>
            </div>
          {/each}
        </div>
      {:else}
        <EmptyState title={t('home.no_grades_title')} body={t('home.no_grades_body')} icon="M4 20V11M10 20V5M16 20v-7M21 20H3" />
      {/if}

      {#if student.unpaid_bills.length > 0}
        <h2 class="dash-section">{t('home.unpaid_bills')}</h2>
        <div class="dash-list">
          {#each student.unpaid_bills as b (b.title)}
            <a class="prevent-router dash-card" href="/bills" onclick={() => goTab('/bills')}>
              <div class="dash-card-head">
                <span class="dash-card-title">{b.title}</span>
                <span class="dash-chip dash-chip-warn">Rp {b.due.toLocaleString('id-ID')}</span>
              </div>
              {#if b.due_date}
                <div class="dash-card-meta"><span class="dash-meta-item">{t('home.due_date')} {b.due_date}</span></div>
              {/if}
            </a>
          {/each}
        </div>
      {/if}
    {:else if loaded}
      <EmptyState
        title={loadError ? t('common.load_failed') : t('home.no_data_title')}
        body={loadError ? t('home.no_data_error_body') : t('home.no_data_body')}
        icon="M4 6h16M4 12h16M4 18h10"
      />
    {:else}
      <div class="list-gap" style="margin-top:16px" aria-busy="true" aria-label={t('common.loading')}>
        <div class="edu-skeleton"></div>
        <div class="edu-skeleton"></div>
      </div>
    {/if}
  </div>
</Page>
