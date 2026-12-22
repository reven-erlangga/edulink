<script lang="ts">
  import { onMount } from 'svelte';
  import { Page } from 'framework7-svelte';
  import { initialsOf } from '@edulink/mobile-core';
  import { gql } from '@edulink/mobile-core';
  import PageHeader from '@edulink/mobile-core/ui/molecules/PageHeader.svelte';
  import EmptyState from '@edulink/mobile-core/ui/atoms/EmptyState.svelte';
  import LoadError from '@edulink/mobile-core/ui/molecules/LoadError.svelte';
  import { CONFIG } from '../lib/config';
  import { getClasses, type ClassItem } from '../lib/data';
  import { t } from '../lib/i18n.svelte';

  interface RecapRow { nis: string; name: string; hadir: number; terlambat: number; sakit: number; izin: number; alpa: number }

  const now = new Date();
  const pad = (n: number) => String(n).padStart(2, '0');

  let classes = $state<ClassItem[]>([]);
  let classId = $state('');
  let monthValue = $state(`${now.getFullYear()}-${pad(now.getMonth() + 1)}`);
  let rows = $state<RecapRow[]>([]);
  let loaded = $state(false);
  let failed = $state(false);

  async function loadRecap(): Promise<void> {
    failed = false;
    loaded = false;
    if (!classId) {
      rows = [];
      loaded = true;
      return;
    }
    const [y, m] = monthValue.split('-').map(Number);
    try {
      const res = await gql<{ attendanceRecap: string[] }>(
        CONFIG as never,
        `query($c: ID!, $y: Int!, $m: Int!) { attendanceRecap(classId: $c, year: $y, month: $m) }`,
        { c: classId, y: y || now.getFullYear(), m: m || now.getMonth() + 1 },
      );
      rows = (res.attendanceRecap ?? []).map((r) => JSON.parse(r) as RecapRow);
    } catch {
      failed = true;
      rows = [];
    }
    loaded = true;
  }

  async function init(): Promise<void> {
    failed = false;
    try {
      classes = await getClasses();
      if (!classes.some((c) => c.id === classId)) classId = classes[0]?.id ?? '';
      await loadRecap();
    } catch {
      failed = true;
      loaded = true;
    }
  }

  onMount(() => void init());

  function exportCsv(): void {
    const header = 'NIS;Nama;Hadir;Terlambat;Sakit;Izin;Alpa';
    const lines = rows.map((r) => [r.nis, r.name, r.hadir, r.terlambat, r.sakit, r.izin, r.alpa].join(';'));
    const blob = new Blob([[header, ...lines].join('\n')], { type: 'text/csv;charset=utf-8' });
    const url = URL.createObjectURL(blob);
    const a = document.createElement('a');
    a.href = url;
    a.download = `rekap-presensi-${monthValue}.csv`;
    a.click();
    URL.revokeObjectURL(url);
  }

  const total = (key: keyof Pick<RecapRow, 'hadir' | 'terlambat' | 'sakit' | 'izin' | 'alpa'>) =>
    rows.reduce((sum, r) => sum + (Number(r[key]) || 0), 0);

  const grandTotal = () => total('hadir') + total('terlambat') + total('sakit') + total('izin') + total('alpa');
  const presencePct = () => {
    const all = grandTotal();
    return all > 0 ? Math.round(((total('hadir') + total('terlambat')) / all) * 100) : 0;
  };
  const rowPct = (r: RecapRow) => {
    const all = r.hadir + r.terlambat + r.sakit + r.izin + r.alpa;
    return all > 0 ? Math.round(((r.hadir + r.terlambat) / all) * 100) : 0;
  };
</script>

<Page>
  <PageHeader title={t('recap.title')} subtitle={t('recap.subtitle')} backHref="/attendance" />

  <div style="padding-bottom:132px">
    {#if failed}
      <LoadError message={t('recap.err_load')} onRetry={init} />
    {/if}

    <div class="edu-form-card">
      <div class="edu-field-label"><span class="edu-field-label-text">{t('recap.class')}</span>
<select aria-label={t('recap.class')} class="edu-field" bind:value={classId} onchange={() => void loadRecap()}>
          {#each classes as c (c.id)}
            <option value={c.id}>{c.name}</option>
          {/each}
        </select></div>
      <label class="edu-field-label">{t('recap.month')}
        <input class="edu-field" type="month" bind:value={monthValue} onchange={() => void loadRecap()} />
      </label>
    </div>

    {#if loaded && rows.length > 0}
      <p class="recap-total">
        {t('recap.total_line', { hadir: total('hadir'), terlambat: total('terlambat'), sakit: total('sakit'), izin: total('izin'), alpa: total('alpa') })}
      </p>
      <div class="form-actions page-actions">
        <button type="button" class="edu-btn-outline" onclick={exportCsv}>{t('recap.export_csv')}</button>
      </div>
    {/if}

    {#if !loaded}
      <div class="list-gap" aria-busy="true" aria-label={t('recap.loading')}>
        <div class="edu-skeleton" style="height:96px"></div>
        <div class="edu-skeleton" style="height:96px"></div>
      </div>
    {:else if !failed && rows.length === 0}
      <div class="page-pad-x"><EmptyState title={t('recap.empty_title')} body={t('recap.empty_body')} icon="M4 6h16M4 12h16M4 18h10" /></div>
    {:else if rows.length > 0}
      <div class="edu-summary-chips">
        <span class="edu-summary-chip">{t('recap.students_chip', { count: rows.length })}</span>
        <span class="edu-summary-chip">{t('recap.attendance_chip', { pct: presencePct() })}</span>
        <span class="edu-summary-chip">{t('recap.absent_chip', { count: total('alpa') })}</span>
      </div>
      <div class="recap-list" style="margin-top:10px">
        {#each rows as r (r.nis)}
          <div class="recap-card">
            <div class="recap-head">
              <span class="recap-avatar" aria-hidden="true">{initialsOf(r.name)}</span>
              <span class="recap-who">
                <span class="recap-name">{r.name}</span>
                <span class="recap-nis">NIS {r.nis}</span>
              </span>
              <span class={`dash-chip ${rowPct(r) >= 80 ? 'dash-chip-success' : rowPct(r) >= 60 ? 'dash-chip-warn' : 'dash-chip-neutral'}`}>{rowPct(r)}%</span>
            </div>
            <div class="recap-progress" role="img" aria-label={t('recap.presence_label', { pct: rowPct(r) })}><span class="recap-bar" style={`width:${rowPct(r)}%`}></span></div>
            <div class="recap-counts">
              <div class="recap-count"><b>{r.hadir}</b><span>{t('student.att_hadir')}</span></div>
              <div class="recap-count"><b>{r.terlambat}</b><span>{t('student.att_terlambat')}</span></div>
              <div class="recap-count"><b>{r.sakit}</b><span>{t('student.att_sakit')}</span></div>
              <div class="recap-count"><b>{r.izin}</b><span>{t('student.att_izin')}</span></div>
              <div class="recap-count"><b>{r.alpa}</b><span>{t('student.att_alpa')}</span></div>
            </div>
          </div>
        {/each}
      </div>
    {/if}
  </div>
</Page>
