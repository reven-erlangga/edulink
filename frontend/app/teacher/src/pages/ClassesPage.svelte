<script lang="ts">
  import { onMount } from 'svelte';
  import { Page } from 'framework7-svelte';
  import { initialsOf } from '@edulink/mobile-core';
  import PageHeader from '@edulink/mobile-core/ui/molecules/PageHeader.svelte';
  import LoadError from '@edulink/mobile-core/ui/molecules/LoadError.svelte';
  import EmptyState from '@edulink/mobile-core/ui/atoms/EmptyState.svelte';
  import { tabLink } from '@edulink/mobile-core';
  import { gql } from '@edulink/mobile-core';
  import { CONFIG } from '../lib/config';
  import { dayLabel, getClasses, getRoster, type ClassItem, type RosterItem, type SlotItem } from '../lib/data';

  let classes = $state<ClassItem[]>([]);
  let selectedId = $state('');
  let roster = $state<RosterItem[]>([]);
  let slots = $state<SlotItem[]>([]);
  let loaded = $state(false);
  let failed = $state(false);
  let loadingClass = $state(false);

  const selectedClass = $derived(classes.find((c) => c.id === selectedId) ?? null);

  async function loadClass(id: string): Promise<void> {
    selectedId = id;
    loadingClass = true;
    try {
      const [r, data] = await Promise.all([
        getRoster(id).catch(() => [] as RosterItem[]),
        gql<{ timetableSlots: SlotItem[] }>(
          CONFIG as never,
          `query($c: ID!) { timetableSlots(classId: $c) { id dayOfWeek startTime endTime room } }`,
          { c: id },
        ).catch(() => ({ timetableSlots: [] as SlotItem[] })),
      ]);
      roster = r;
      slots = data.timetableSlots ?? [];
    } finally {
      loadingClass = false;
    }
    loaded = true;
  }

  async function init(): Promise<void> {
    failed = false;
    loaded = false;
    try {
      classes = await getClasses();
      if (classes[0]) await loadClass(classes[0].id);
      else loaded = true;
    } catch {
      failed = true;
      loaded = true;
    }
  }

  onMount(() => void init());
</script>

<Page>
  <PageHeader title="Kelas" subtitle="Roster dan jadwal kelas Anda" backHref="/" />
  {#if failed}<LoadError message="Data kelas belum bisa dimuat." onRetry={init} />{/if}

  <div class="page-body" style="padding-bottom:132px">
    <h2 class="page-section">Pilih kelas {#if classes.length > 0}<span class="section-count">{classes.length}</span>{/if}</h2>
    {#if !loaded && !failed}
      <div class="page-pad-x" aria-busy="true"><div class="edu-skeleton" style="height:80px"></div></div>
    {:else if loaded && classes.length === 0 && !failed}
      <div class="page-pad-x">
        <EmptyState title="Belum ada kelas" body="Belum ada kelas yang terdaftar untuk Anda." icon="M3 21h18M5 21V7l7-4 7 4v14M9 21v-5h6v5" />
      </div>
    {:else if classes.length > 0}
      <div class="dash-chips" style="margin:0 16px 6px">
        {#each classes as c (c.id)}
          <button type="button" class="dash-pick" class:active={c.id === selectedId} aria-pressed={c.id === selectedId} onclick={() => void loadClass(c.id)}>{c.name}</button>
        {/each}
      </div>
    {/if}

    {#if selectedId}
      <h2 class="page-section">
        {selectedClass ? `Roster ${selectedClass.name}` : 'Roster'}
        {#if !loadingClass}<span class="section-count">{roster.length}</span>{/if}
      </h2>
      {#if loadingClass}
        <div class="list-gap" aria-busy="true" aria-label="Memuat kelas">
          <div class="edu-skeleton" style="height:64px"></div>
          <div class="edu-skeleton" style="height:64px"></div>
          <div class="edu-skeleton" style="height:64px"></div>
        </div>
      {:else if roster.length > 0}
        <div class="list-gap">
          {#each roster as s (s.id)}
            <a class="prevent-router edu-card roster-card" href={`/students/${s.id}`} onclick={(e: Event) => tabLink(e, `/students/${s.id}`)}>
              <span class="roster-avatar" aria-hidden="true">{initialsOf(s.fullName)}</span>
              <span class="roster-body">
                <span class="edu-card-title">{s.fullName}</span>
                <span class="roster-sub">NIS {s.nis}</span>
              </span>
              <span class="roster-chevron" aria-hidden="true">›</span>
            </a>
          {/each}
        </div>
      {:else}
        <div class="page-pad-x">
          <EmptyState title="Roster kosong" body="Belum ada siswa aktif di kelas ini." icon="M16 11a4 4 0 1 0-4-4 4 4 0 0 0 4 4zm-8 0a4 4 0 1 0-4-4 4 4 0 0 0 4 4zm0 2c-2.7 0-8 1.3-8 4v3h8v-3c0-1.2.6-2.2 1.6-3-.5-.1-1.1-.1-1.6-.1zm8 0c-2.7 0-8 1.3-8 4v3h16v-3c0-2.7-5.3-4-8-4z" />
        </div>
      {/if}

      <h2 class="page-section">Jadwal kelas {#if slots.length > 0}<span class="section-count">{slots.length}</span>{/if}</h2>
      {#if loadingClass}
        <div class="list-gap"><div class="edu-skeleton" style="height:64px"></div></div>
      {:else if slots.length > 0}
        <div class="list-gap">
          {#each slots as s (s.id)}
            <div class="edu-card class-schedule-card">
              <div class="edu-card-head">
                <span class="edu-card-title">{dayLabel(s.dayOfWeek)}</span>
                <span class="dash-chip">{s.startTime ?? '—'}{s.endTime ? `–${s.endTime}` : ''}</span>
              </div>
              {#if s.room}<div class="edu-card-meta"><span class="edu-meta-item">Ruang {s.room}</span></div>{/if}
            </div>
          {/each}
        </div>
      {:else}
        <div class="page-pad-x">
          <EmptyState title="Jadwal belum diatur" body="Jadwal kelas ini belum diatur." icon="M4 5h16v14H4zM8 3v4M16 3v4M4 10h16" />
        </div>
      {/if}
    {/if}
  </div>
</Page>
