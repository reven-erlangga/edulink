<script lang="ts">
  import { onMount } from 'svelte';
  import { Page, Progressbar } from 'framework7-svelte';
  import { gql } from '@edulink/mobile-core';
  import PageHeader from '@edulink/mobile-core/ui/molecules/PageHeader.svelte';
  import EmptyState from '@edulink/mobile-core/ui/atoms/EmptyState.svelte';
  import LoadError from '@edulink/mobile-core/ui/molecules/LoadError.svelte';
  import { tabLink } from '@edulink/mobile-core';
  import { CONFIG } from '../lib/config';
  import { getClasses, type ClassItem } from '../lib/data';

  interface Assessment { id: string; title: string; maxScore: number }

  interface ClassGradeSummary {
    id: string;
    name: string;
    students: number;
    assessments: number;
    avg: number | null;
    filled: number;
    total: number;
  }

  let summaries = $state<ClassGradeSummary[]>([]);
  let loaded = $state(false);
  let failed = $state(false);

  async function load(): Promise<void> {
    failed = false;
    loaded = false;
    try {
      await fetchSummaries();
    } catch {
      failed = true;
    }
    loaded = true;
  }

  async function fetchSummaries(): Promise<void> {
    const classes: ClassItem[] = await getClasses();
    const result = await Promise.all(
      classes.map(async (c): Promise<ClassGradeSummary> => {
        const [aRes, eRes] = await Promise.all([
          gql<{ assessments: Assessment[] }>(
            CONFIG as never,
            `query($c: ID!) { assessments(classId: $c) { id title maxScore } }`,
            { c: c.id },
          ),
          gql<{ enrollments: Array<{ studentId: string }> }>(
            CONFIG as never,
            `query($c: ID!) { enrollments(classId: $c) { studentId } }`,
            { c: c.id },
          ),
        ]);
        const assessments = aRes.assessments ?? [];
        const students = eRes.enrollments?.length ?? 0;
        let sum = 0;
        let count = 0;
        await Promise.all(
          assessments.map(async (a) => {
            const g = await gql<{ grades: Array<{ studentId: string; score: number }> }>(
              CONFIG as never,
              `query($a: ID!) { grades(assessmentId: $a) { studentId score } }`,
              { a: a.id },
            );
            for (const row of g.grades ?? []) {
              sum += Number(row.score);
              count += 1;
            }
          }),
        );
        return {
          id: c.id,
          name: c.name,
          students,
          assessments: assessments.length,
          avg: count ? sum / count : null,
          filled: count,
          total: students * assessments.length,
        };
      }),
    );
    summaries = result;
  }

  onMount(() => void load());

  const pct = (s: ClassGradeSummary) => (s.total > 0 ? Math.min(100, Math.round((s.filled / s.total) * 100)) : 0);
</script>

<Page>
  <PageHeader title="Nilai" subtitle="Dashboard nilai tiap kelas" notifyHref="/notifications" />

  <div style="padding-bottom:132px">
    <div class="form-actions page-actions">
      <a class="prevent-router edu-btn-outline" href="/grades/new" onclick={(e: Event) => tabLink(e, '/grades/new')}>+ Buat penilaian</a>
      <a class="prevent-router edu-btn-outline" href="/analytics" onclick={(e: Event) => tabLink(e, '/analytics')}>Analitik nilai</a>
    </div>
    <h2 class="page-section">Pilih Kelas</h2>

    {#if !loaded}
      <div class="dash-list" style="margin:0 16px" aria-busy="true" aria-label="Memuat kelas">
        <div class="edu-skeleton" style="height:92px"></div>
        <div class="edu-skeleton" style="height:92px"></div>
      </div>
    {:else if failed}
      <LoadError message="Data nilai belum bisa dimuat. Periksa koneksi lalu coba lagi." onRetry={load} />
    {:else if summaries.length === 0}
      <div class="page-pad-x"><EmptyState title="Belum ada kelas" body="Kelas yang Anda ajar akan tampil di sini." icon="M3 21h18M5 21V7l7-4 7 4v14M9 21v-5h6v5" /></div>
    {:else}
      <div class="dash-list" style="margin:0 16px">
        {#each summaries as s (s.id)}
          <a class="prevent-router dash-card grade-class-card" href={`/grades/${s.id}`} onclick={(e: Event) => tabLink(e, `/grades/${s.id}`)}>
            <div class="dash-card-head">
              <span class="dash-card-title">{s.name}</span>
              <span class={`dash-chip ${s.avg === null ? 'dash-chip-warn' : 'dash-chip-success'}`}>
                {s.avg === null ? 'Belum ada nilai' : `Rata-rata ${s.avg.toFixed(1)}`}
              </span>
            </div>
            <div class="dash-card-meta">
              <span class="dash-meta-item">{s.students} siswa</span>
              <span class="dash-meta-item">{s.assessments} penilaian</span>
              <span class="dash-meta-item">{s.filled} dari {s.total} nilai terisi</span>
            </div>
            <Progressbar progress={pct(s)} style="margin-top:10px" aria-label={`Progres nilai ${s.name}`} />
          </a>
        {/each}
      </div>
    {/if}
  </div>
</Page>
