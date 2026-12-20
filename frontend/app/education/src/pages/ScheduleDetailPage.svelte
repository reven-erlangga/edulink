<script lang="ts">
  import { onMount } from 'svelte';
  import { Button, Page } from 'framework7-svelte';
  import { gql, initialsOf } from '@edulink/mobile-core';
  import PageHeader from '@edulink/mobile-core/ui/molecules/PageHeader.svelte';
  import EmptyState from '@edulink/mobile-core/ui/atoms/EmptyState.svelte';
  import { goTab } from '@edulink/mobile-core';
  import { t } from '../lib/i18n.svelte';
  import { CONFIG } from '../lib/config';
  import { dayLabel, getClasses, getRoster, getTimetableSlots, type RosterItem, type SlotItem } from '../lib/data';

  interface Props { id?: string }
  let { id = '' }: Props = $props();

  interface SlotDetail extends SlotItem {
    className: string;
    subjectName: string;
  }

  let slot = $state<SlotDetail | null>(null);
  let students = $state<RosterItem[]>([]);
  let studentsLoaded = $state(false);
  let loaded = $state(false);

  onMount(async () => {
    const [all, classes] = await Promise.all([
      getTimetableSlots().catch(() => [] as SlotItem[]),
      getClasses().catch(() => []),
    ]);
    let subjects: Array<{ id: string; name: string }> = [];
    try {
      const res = await gql<{ subjects: Array<{ id: string; name: string }> }>(
        CONFIG as never,
        `query { subjects { id name } }`,
      );
      subjects = res.subjects ?? [];
    } catch {
      subjects = [];
    }
    const classNames = new Map(classes.map((c) => [c.id, c.name]));
    const subjectNames = new Map(subjects.map((s) => [s.id, s.name]));
    const found = all.find((s) => s.id === id);
    if (found) {
      slot = {
        ...found,
        className: classNames.get(found.classId) ?? 'Kelas',
        subjectName: found.subjectId ? (subjectNames.get(found.subjectId) ?? '') : '',
      };
      students = await getRoster(found.classId).catch(() => []);
    }
    studentsLoaded = true;
    loaded = true;
  });
</script>

<Page>
  <PageHeader
    title={slot?.subjectName || slot?.className || t('sched_detail.title')}
    subtitle={slot ? `${dayLabel(slot.dayOfWeek)} · ${slot.startTime ?? '—'}–${slot.endTime ?? '—'}` : t('sched_detail.subtitle')}
    backHref="/schedule"
  />

  <div style="padding-bottom:132px">
    {#if !loaded}
      <div style="margin:16px" aria-busy="true" aria-label={t('common.loading')}>
        <div class="edu-skeleton" style="height:240px"></div>
      </div>
    {:else if slot}
      <section class="sched-detail" aria-label={t('sched_detail.info')}>
        <div class="sched-top">
          <span class="sched-icon" aria-hidden="true">
            <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M4 5a2 2 0 0 1 2-2h13v18H6a2 2 0 0 1-2-2V5z"/><path d="M4 17h15M8 7h7M8 11h5"/></svg>
          </span>
          <span style="min-width:0;flex:1">
            <span class="sched-detail-badge">{dayLabel(slot.dayOfWeek)}</span>
            <h2 class="sched-detail-title">{slot.subjectName || slot.className}</h2>
            <p class="sched-detail-sub">{slot.className}{slot.room ? ` · Ruang ${slot.room}` : ''}</p>
          </span>
        </div>

        <div class="sched-time-row">
          <div class="sched-time-cell"><span>{t('sched_detail.start')}</span><strong>{slot.startTime ?? '—'}</strong></div>
          <span class="sched-time-sep" aria-hidden="true">→</span>
          <div class="sched-time-cell"><span>{t('sched_detail.end')}</span><strong>{slot.endTime ?? '—'}</strong></div>
        </div>

        <dl class="sched-detail-list">
          <div><dt>{t('sched_detail.subject')}</dt><dd>{slot.subjectName || t('sched_detail.not_set')}</dd></div>
          <div><dt>{t('sched_detail.class')}</dt><dd>{slot.className}</dd></div>
          <div><dt>{t('sched_detail.day')}</dt><dd>{dayLabel(slot.dayOfWeek)}</dd></div>
          <div><dt>{t('sched_detail.time')}</dt><dd>{slot.startTime ?? '—'}–{slot.endTime ?? '—'}</dd></div>
          <div><dt>{t('sched_detail.room')}</dt><dd>{slot.room ? `${t('schedule.room')} ${slot.room}` : t('sched_detail.not_set')}</dd></div>
        </dl>

        <Button fill large onclick={() => goTab(`/attendance?classId=${slot?.classId ?? ''}`)}>{t('sched_detail.open_attendance')}</Button>
      </section>

      <h2 class="page-section">{t('sched_detail.students')} ({students.length})</h2>
      {#if !studentsLoaded}
        <div class="dash-list" style="margin:0 16px" aria-busy="true" aria-label={t('common.loading')}>
          <div class="edu-skeleton" style="height:62px"></div>
          <div class="edu-skeleton" style="height:62px"></div>
        </div>
      {:else if students.length === 0}
        <div class="page-pad-x">
          <EmptyState title={t('sched_detail.no_students_title')} body={t('sched_detail.no_students_body')} icon="M16 11a4 4 0 1 0-4-4 4 4 0 0 0 4 4zm-8 0a4 4 0 1 0-4-4 4 4 0 0 0 4 4z" />
        </div>
      {:else}
        <div class="sched-students">
          {#each students as st (st.id)}
            <div class="grade-student-card">
              <span class="grade-student-avatar" aria-hidden="true">{initialsOf(st.fullName)}</span>
              <span class="grade-student-who">
                <span class="grade-student-name">{st.fullName}</span>
                <span class="grade-student-nis">NIS {st.nis}</span>
              </span>
            </div>
          {/each}
        </div>
      {/if}
    {:else}
      <div class="page-pad-x" style="padding-top:16px">
        <EmptyState title={t('sched_detail.not_found_title')} body={t('sched_detail.not_found_body')} icon="M4 5h16v14H4zM8 3v4M16 3v4M4 10h16" />
      </div>
    {/if}
  </div>
</Page>
