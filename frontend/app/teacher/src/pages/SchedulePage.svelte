<script lang="ts">
  import { onMount } from 'svelte';
  import { Page } from 'framework7-svelte';
  import { gql } from '@edulink/mobile-core';
  import { fly } from 'svelte/transition';
  import PageHeader from '@edulink/mobile-core/ui/molecules/PageHeader.svelte';
  import EmptyState from '@edulink/mobile-core/ui/atoms/EmptyState.svelte';
  import { t } from '../lib/i18n.svelte';
  import { tabLink } from '@edulink/mobile-core';
  import { CONFIG } from '../lib/config';
  import { dayLabel, getClasses, getMe, getSubjects, getTimetableSlots, type SlotItem } from '../lib/data';

  interface SlotRow extends SlotItem {
    className: string;
    subjectName: string;
  }

  const DAY_SHORT = ['Sen', 'Sel', 'Rab', 'Kam', 'Jum', 'Sab', 'Min'];
  const DAY_FULL = ['Senin', 'Selasa', 'Rabu', 'Kamis', 'Jumat', 'Sabtu', 'Minggu'];
  const MIN_ROWS = 7;

  let slots = $state<SlotRow[]>([]);
  let loaded = $state(false);
  let failed = $state(false);
  let fullName = $state('');
  let view = $state<'grid' | 'list'>('grid');
  let slideDir = $state(1);
  const reducedMotion = typeof window !== 'undefined' && typeof window.matchMedia === 'function' && window.matchMedia('(prefers-reduced-motion: reduce)').matches;

  // Grid ↔ List: arah slide mengikuti sakelar (ke kiri saat ke daftar, ke kanan saat balik).
  function setView(next: 'grid' | 'list'): void {
    if (next === view) return;
    slideDir = next === 'list' ? 1 : -1;
    view = next;
  }

  const firstName = $derived(fullName.trim().split(/\s+/)[0] ?? '');
  const now = new Date();
  const todayDow = (now.getDay() + 6) % 7;
  const monday = new Date(now.getFullYear(), now.getMonth(), now.getDate() - todayDow);

  function dateForDow(dow: number): number {
    const d = new Date(monday);
    d.setDate(monday.getDate() + dow);
    return d.getDate();
  }

  const days = $derived.by(() => {
    const present = new Set(slots.map((s) => Number(s.dayOfWeek)).filter((d) => d >= 0 && d <= 6));
    const list = present.size > 0 ? [...present].sort((a, b) => a - b) : [0, 1, 2, 3, 4];
    return list.map((dow) => ({ dow, short: DAY_SHORT[dow] ?? '?', date: dateForDow(dow) }));
  });

  const rows = $derived.by(() => {
    const map = new Map<string, { start: string; end: string }>();
    for (const s of slots) {
      const key = `${s.startTime ?? '—'}|${s.endTime ?? '—'}`;
      if (!map.has(key)) map.set(key, { start: s.startTime ?? '—', end: s.endTime ?? '—' });
    }
    const list = [...map.values()].sort((a, b) => a.start.localeCompare(b.start));
    // Grid selalu 7 baris seperti buku jadwal; baris tanpa slot tetap kosong.
    while (list.length < MIN_ROWS) list.push({ start: '', end: '' });
    return list;
  });

  const nextSlot = $derived.by(() => {
    const nowMin = now.getHours() * 60 + now.getMinutes();
    let best: { slot: SlotRow; offset: number } | null = null;
    let bestScore = Number.POSITIVE_INFINITY;
    for (const s of slots) {
      const dow = Number(s.dayOfWeek);
      const [h, m] = String(s.startTime ?? '').split(':').map(Number);
      if (Number.isNaN(h)) continue;
      const startMin = h * 60 + (m || 0);
      let offset = (dow - todayDow + 7) % 7;
      if (offset === 0 && startMin < nowMin) offset = 7;
      const score = offset * 10000 + startMin;
      if (score < bestScore) {
        bestScore = score;
        best = { slot: s, offset };
      }
    }
    return best;
  });

  const whenLabel = (offset: number, dow: number): string =>
    offset === 0 ? 'Hari ini' : offset === 1 ? 'Besok' : DAY_FULL[dow] ?? dayLabel(dow);

  const sortedSlots = $derived.by(() =>
    [...slots].sort(
      (a, b) =>
        Number(a.dayOfWeek) - Number(b.dayOfWeek) ||
        String(a.startTime).localeCompare(String(b.startTime)),
    ),
  );

  function cellSlot(dow: number, start: string, end: string): SlotRow | undefined {
    if (!start) return undefined;
    return slots.find(
      (s) => Number(s.dayOfWeek) === dow && (s.startTime ?? '—') === start && (s.endTime ?? '—') === end,
    );
  }

  onMount(async () => {
    const [me, all, classes] = await Promise.all([
      getMe().catch(() => null),
      getTimetableSlots().catch(() => []),
      getClasses().catch(() => []),
    ]);
    fullName = me?.fullName ?? '';
    const subjects = await getSubjects().catch(() => []);
    const classNames = new Map(classes.map((c) => [c.id, c.name]));
    const subjectNames = new Map(subjects.map((s) => [s.id, s.name]));
    slots = all
      .filter((s) => !s.teacherId || !me?.userId || s.teacherId === me.userId)
      .sort(
        (a, b) =>
          Number(a.dayOfWeek) - Number(b.dayOfWeek) ||
          String(a.startTime).localeCompare(String(b.startTime)),
      )
      .map((s) => ({
        ...s,
        className: classNames.get(s.classId) ?? 'Kelas',
        subjectName: s.subjectId ? (subjectNames.get(s.subjectId) ?? '') : '',
      }));
    failed = slots.length === 0 && all.length === 0;
    loaded = true;
  });
</script>

<Page>
  <PageHeader title={t('schedule.title')} subtitle={t('schedule.subtitle')} notifyHref="/notifications" />

  <div class="tt-page">
    {#if loaded && !failed}
      <div class="tt-welcome">
        <span class="tt-welcome-icon" aria-hidden="true">
          <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M3 21h18"/><path d="M5 21V7l7-4 7 4v14"/><path d="M9 21v-5h6v5"/><path d="M9 10h1M14 10h1M9 13h1M14 13h1"/></svg>
        </span>
        <span style="min-width:0;flex:1">
          <span class="tt-welcome-title">{t('schedule.welcome', { name: firstName || 'Guru' })}</span>
          <span class="tt-welcome-sub">{t('schedule.welcome_sub')}</span>
        </span>
      </div>
    {/if}

    {#if !loaded}
      <div style="margin:12px 16px" aria-busy="true" aria-label="Memuat jadwal">
        <div class="edu-skeleton" style="height:280px"></div>
      </div>
    {:else if failed}
      <div class="edu-banner edu-banner-error" role="alert">
        <span class="edu-banner-dot" aria-hidden="true"></span>
        <span>Jadwal belum bisa dimuat. Periksa koneksi lalu muat ulang halaman.</span>
      </div>
    {:else if slots.length === 0}
      <div style="margin:12px 16px">
        <EmptyState title={t('schedule.empty_title')} body={t('schedule.empty_body')} icon="M4 5h16v14H4zM8 3v4M16 3v4M4 10h16" />
      </div>
    {:else}
      <div class="tt-toolbar">
        <div class="tt-toggle" role="group" aria-label="Tampilan jadwal">
          <button
            type="button"
            class="tt-toggle-btn"
            class:active={view === 'grid'}
            aria-pressed={view === 'grid'}
            aria-label={t('schedule.grid')}
            onclick={() => setView('grid')}
          >
            <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" aria-hidden="true"><rect x="3" y="4" width="18" height="17" rx="2"/><path d="M3 9h18M9 9v12M15 9v12M8 2v4M16 2v4"/></svg>
          </button>
          <button
            type="button"
            class="tt-toggle-btn"
            class:active={view === 'list'}
            aria-pressed={view === 'list'}
            aria-label={t('schedule.list')}
            onclick={() => setView('list')}
          >
            <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" aria-hidden="true"><path d="M8 6h13M8 12h13M8 18h13M3 6h.01M3 12h.01M3 18h.01"/></svg>
          </button>
        </div>
        {#if nextSlot}
          <div class="tt-next-chip" title={t('schedule.next_lesson_title')}>
            <svg viewBox="0 0 24 24" fill="currentColor" aria-hidden="true"><path d="M2 21l21-9L2 3v7l15 2-15 2z"/></svg>
            <span>
              {whenLabel(nextSlot.offset, Number(nextSlot.slot.dayOfWeek))} {nextSlot.slot.startTime ?? ''} · {nextSlot.slot.className}{nextSlot.slot.subjectName ? ` · ${nextSlot.slot.subjectName}` : ''}
            </span>
          </div>
        {/if}
      </div>

      {#key view}
        <div
          class="tt-panel"
          in:fly={{ x: slideDir * 70, duration: reducedMotion ? 0 : 240, opacity: 0 }}
          out:fly={{ x: -slideDir * 50, duration: reducedMotion ? 0 : 140, opacity: 0 }}
        >
        {#if view === 'grid'}
          <div class="tt-wrap">
            <div class="tt-grid" style={`grid-template-columns: 44px repeat(${days.length}, minmax(122px, 1fr)); min-width: ${44 + days.length * 122}px;`}>
              <div class="tt-corner" aria-hidden="true">#</div>
              {#each days as d (d.dow)}
                <div class="tt-day" class:today={d.dow === todayDow}>
                  <span class="tt-day-name">{d.short}</span>
                  <span class="tt-day-date">
                    <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" aria-hidden="true"><rect x="3" y="5" width="18" height="16" rx="2"/><path d="M8 3v4M16 3v4M3 10h18"/></svg>
                    {d.date}
                  </span>
                </div>
              {/each}

              {#each rows as row, i (i)}
                <div class="tt-rowhead">
                  <span class="tt-row-num">{i + 1}</span>
                  {#if row.start}
                    <span class="tt-row-time">{row.start}<br />{row.end}</span>
                  {/if}
                </div>
                {#each days as d (d.dow)}
                  {@const slot = cellSlot(d.dow, row.start, row.end)}
                  {#if slot}
                    <a
                      class="prevent-router tt-cell tt-cell-filled"
                      href={`/schedule/${slot.id}`}
                      onclick={(e: Event) => tabLink(e, `/schedule/${slot.id}`)}
                      aria-label={`${slot.className} ${slot.subjectName || ''} ${row.start}–${row.end} ${d.short}`}
                    >
                      <span class="tt-cell-class">{slot.className}</span>
                      <span class="tt-cell-subject">{slot.subjectName || slot.room || '—'}</span>
                    </a>
                  {:else}
                    <div class="tt-cell tt-cell-empty" aria-hidden="true">–</div>
                  {/if}
                {/each}
              {/each}
            </div>
          </div>
          <p class="tt-hint">{t('schedule.hint')}</p>
        {:else}
          <div class="tt-list">
            {#each sortedSlots as s (s.id)}
              <a class="prevent-router dash-card" href={`/schedule/${s.id}`} onclick={(e: Event) => tabLink(e, `/schedule/${s.id}`)}>
                <div class="dash-card-head">
                  <span class="dash-card-title">{s.subjectName || s.className}</span>
                  <span class="dash-chip dash-chip-neutral">{s.startTime ?? '—'}–{s.endTime ?? '—'}</span>
                </div>
                <div class="dash-card-meta">
                  <span class="dash-meta-item">{dayLabel(s.dayOfWeek)}</span>
                  <span class="dash-meta-item">{s.className}</span>
                  {#if s.room}<span class="dash-meta-item">Ruang {s.room}</span>{/if}
                </div>
              </a>
            {/each}
          </div>
        {/if}
        </div>
      {/key}
    {/if}
  </div>
</Page>
