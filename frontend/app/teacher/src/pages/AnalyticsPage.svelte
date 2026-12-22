<script lang="ts">
  import { onMount } from 'svelte';
  import { Page } from 'framework7-svelte';
  import { gql } from '@edulink/mobile-core';
  import PageHeader from '@edulink/mobile-core/ui/molecules/PageHeader.svelte';
  import EmptyState from '@edulink/mobile-core/ui/atoms/EmptyState.svelte';
  import LoadError from '@edulink/mobile-core/ui/molecules/LoadError.svelte';
  import { CONFIG } from '../lib/config';
  import { getClasses, getDefaultPassingGrade, type ClassItem } from '../lib/data';
  import { t } from '../lib/i18n.svelte';

  interface Assessment { id: string; title: string; maxScore: number; category?: string | null }

  const BUCKETS = [
    { label: '<60', min: 0, max: 59.999 },
    { label: '60–69', min: 60, max: 69.999 },
    { label: '70–79', min: 70, max: 79.999 },
    { label: '80–89', min: 80, max: 89.999 },
    { label: '90–100', min: 90, max: 100.001 },
  ];

  let classes = $state<ClassItem[]>([]);
  let classId = $state('');
  let assessments = $state<Array<{ title: string; avg: number | null; count: number }>>([]);
  let scoresAll = $state<number[]>([]);
  let attendance = $state({ hadir: 0, terlambat: 0, sakit: 0, izin: 0, alpa: 0 });
  let kkm = $state(70);
  let loaded = $state(false);
  let failed = $state(false);

  const now = new Date();
  const avg = $derived(scoresAll.length ? scoresAll.reduce((a, b) => a + b, 0) / scoresAll.length : null);
  const passing = $derived(scoresAll.filter((s) => s >= kkm).length);
  const passingPct = $derived(scoresAll.length ? Math.round((passing / scoresAll.length) * 100) : 0);

  const buckets = $derived(
    BUCKETS.map((b) => ({
      label: b.label,
      count: scoresAll.filter((s) => s >= b.min && s < b.max).length,
    })),
  );
  const maxBucket = $derived(Math.max(1, ...buckets.map((b) => b.count)));

  async function loadClass(): Promise<void> {
    if (!classId) return;
    failed = false;
    loaded = false;
    try {
      const [passing, aRes] = await Promise.all([
        getDefaultPassingGrade(kkm),
        gql<{ assessments: Assessment[] }>(
          CONFIG as never,
          `query($c: ID!) { assessments(classId: $c) { id title maxScore category } }`,
          { c: classId },
        ),
      ]);
      kkm = passing;

      const list = aRes.assessments ?? [];
      const all: number[] = [];
      const perAssessment = await Promise.all(
        list.map(async (a) => {
          const g = await gql<{ grades: Array<{ score: number }> }>(
            CONFIG as never,
            `query($a: ID!) { grades(assessmentId: $a) { score } }`,
            { a: a.id },
          ).catch(() => ({ grades: [] as Array<{ score: number }> }));
          const vals = (g.grades ?? []).map((x) => Number(x.score)).filter((n) => Number.isFinite(n));
          all.push(...vals);
          return {
            title: a.title,
            avg: vals.length ? vals.reduce((x, y) => x + y, 0) / vals.length : null,
            count: vals.length,
          };
        }),
      );
      scoresAll = all;
      assessments = perAssessment;

      const att = await gql<{ attendanceRecap: string[] }>(
        CONFIG as never,
        `query($c: ID!, $y: Int!, $m: Int!) { attendanceRecap(classId: $c, year: $y, month: $m) }`,
        { c: classId, y: now.getFullYear(), m: now.getMonth() + 1 },
      ).catch(() => ({ attendanceRecap: [] as string[] }));
      const sum = { hadir: 0, terlambat: 0, sakit: 0, izin: 0, alpa: 0 };
      for (const raw of att.attendanceRecap ?? []) {
        try {
          const r = JSON.parse(raw) as Record<string, number>;
          sum.hadir += Number(r.hadir) || 0;
          sum.terlambat += Number(r.terlambat) || 0;
          sum.sakit += Number(r.sakit) || 0;
          sum.izin += Number(r.izin) || 0;
          sum.alpa += Number(r.alpa) || 0;
        } catch {
          /* lewati baris rusak */
        }
      }
      attendance = sum;
    } catch {
      failed = true;
    }
    loaded = true;
  }

  async function init(): Promise<void> {
    failed = false;
    try {
      classes = await getClasses();
      if (!classes.some((c) => c.id === classId)) classId = classes[0]?.id ?? '';
      if (classId) await loadClass();
      else loaded = true;
    } catch {
      failed = true;
      loaded = true;
    }
  }

  function exportCsv(): void {
    const lines = [
      ['Penilaian', 'Rata-rata', 'Jumlah nilai'].join(';'),
      ...assessments.map((a) => [a.title, a.avg !== null ? a.avg.toFixed(1) : '', a.count].join(';')),
      '',
      ['Distribusi', 'Jumlah'].join(';'),
      ...buckets.map((b) => [b.label, b.count].join(';')),
    ];
    const blob = new Blob([lines.join('\n')], { type: 'text/csv;charset=utf-8' });
    const url = URL.createObjectURL(blob);
    const a = document.createElement('a');
    a.href = url;
    a.download = `analitik-nilai-${classId}.csv`;
    a.click();
    URL.revokeObjectURL(url);
  }

  onMount(() => void init());
</script>

<Page>
  <PageHeader title={t('analytics.title')} subtitle={t('analytics.subtitle')} backHref="/" notifyHref="/notifications" />

  <div style="padding-bottom:132px">
    {#if failed}
      <LoadError message={t('analytics.err_load')} onRetry={init} />
    {/if}

    <div class="edu-form-card">
      <div class="edu-field-label"><span class="edu-field-label-text">{t('analytics.class')}</span>
<select aria-label={t('analytics.class')} class="edu-field" bind:value={classId} onchange={() => void loadClass()}>
          {#each classes as c (c.id)}<option value={c.id}>{c.name}</option>{/each}
        </select></div>
    </div>

    {#if !loaded}
      <div class="list-gap" aria-busy="true"><div class="edu-skeleton" style="height:110px"></div><div class="edu-skeleton" style="height:140px"></div></div>
    {:else}
      <h2 class="page-section">{t('analytics.summary')}</h2>
      <div class="dash-stats" style="margin:0 16px">
        <div class="dash-stat">
          <div class="dash-stat-top"><span class="dash-stat-label">{t('analytics.avg')}</span></div>
          <p class="dash-stat-value">{avg !== null ? avg.toFixed(1) : '—'}</p>
        </div>
        <div class="dash-stat">
          <div class="dash-stat-top"><span class="dash-stat-label">{t('analytics.passing_kkm')}</span></div>
          <p class="dash-stat-value">{passingPct}<span>%</span></p>
        </div>
        <div class="dash-stat">
          <div class="dash-stat-top"><span class="dash-stat-label">{t('analytics.scores')}</span></div>
          <p class="dash-stat-value">{scoresAll.length}<span>{t('analytics.data_unit')}</span></p>
        </div>
      </div>
      <p class="muted-note">{t('analytics.kkm_note', { kkm, passing, total: scoresAll.length })}</p>

      <h2 class="page-section">{t('analytics.distribution')}</h2>
      <div class="list-gap">
        <div class="simple-card">
          <div class="bar-row" role="img" aria-label={t('analytics.distribution_label')}>
            {#each buckets as b (b.label)}
              <div class="bar-col">
                <span>{b.count}</span>
                <div class="bar-fill" data-tone={b.label === '70–79' || b.label === '60–69' ? 'warn' : b.label === '80–89' || b.label === '90–100' ? 'success' : undefined} style={`height:${Math.round((b.count / maxBucket) * 100)}%`}></div>
                <span>{b.label}</span>
              </div>
            {/each}
          </div>
        </div>
      </div>

      <h2 class="page-section">{t('analytics.per_assessment')}</h2>
      {#if assessments.length === 0}
        <div class="page-pad-x"><EmptyState title={t('analytics.empty_title')} body={t('analytics.empty_body')} icon="M4 20V11M10 20V5M16 20v-7M21 20H3" /></div>
      {:else}
        <div class="list-gap">
          {#each assessments as a (a.title)}
            <div class="simple-card">
              <div class="dash-card-head">
                <span class="dash-card-title" style="font-size:14px">{a.title}</span>
                <span class={`dash-chip ${a.avg === null ? 'dash-chip-neutral' : a.avg >= kkm ? 'dash-chip-success' : 'dash-chip-warn'}`}>
                  {a.avg !== null ? t('analytics.avg_chip', { avg: a.avg.toFixed(1) }) : t('analytics.no_scores')}
                </span>
              </div>
              <div class="dash-card-meta"><span class="dash-meta-item">{t('analytics.filled', { count: a.count })}</span></div>
            </div>
          {/each}
        </div>
      {/if}

      <h2 class="page-section">{t('analytics.attendance_month')}</h2>
      <div class="list-gap">
        <div class="recap-card">
          <div class="recap-counts" style="margin-top:0">
            <div class="recap-count"><b>{attendance.hadir}</b><span>{t('student.att_hadir')}</span></div>
            <div class="recap-count"><b>{attendance.terlambat}</b><span>{t('student.att_terlambat')}</span></div>
            <div class="recap-count"><b>{attendance.sakit}</b><span>{t('student.att_sakit')}</span></div>
            <div class="recap-count"><b>{attendance.izin}</b><span>{t('student.att_izin')}</span></div>
            <div class="recap-count"><b>{attendance.alpa}</b><span>{t('student.att_alpa')}</span></div>
          </div>
        </div>
      </div>

      <div class="form-actions page-actions">
        <button type="button" class="edu-btn-outline" onclick={exportCsv}>{t('analytics.export_csv')}</button>
      </div>
    {/if}
  </div>
</Page>
