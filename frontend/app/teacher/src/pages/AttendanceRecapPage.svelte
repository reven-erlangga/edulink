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
  <PageHeader title="Rekap Presensi" subtitle="Rekap bulanan per siswa" backHref="/attendance" />

  <div style="padding-bottom:132px">
    {#if failed}
      <LoadError message="Data rekap belum bisa dimuat." onRetry={init} />
    {/if}

    <div class="edu-form-card">
      <div class="edu-field-label"><span class="edu-field-label-text">Kelas</span>
<select aria-label="Kelas" class="edu-field" bind:value={classId} onchange={() => void loadRecap()}>
          {#each classes as c (c.id)}
            <option value={c.id}>{c.name}</option>
          {/each}
        </select></div>
      <label class="edu-field-label">Bulan
        <input class="edu-field" type="month" bind:value={monthValue} onchange={() => void loadRecap()} />
      </label>
    </div>

    {#if loaded && rows.length > 0}
      <p class="recap-total">
        Total kelas — Hadir {total('hadir')} · Terlambat {total('terlambat')} · Sakit {total('sakit')} · Izin {total('izin')} · Alpa {total('alpa')}
      </p>
      <div class="form-actions page-actions">
        <button type="button" class="edu-btn-outline" onclick={exportCsv}>Ekspor CSV</button>
      </div>
    {/if}

    {#if !loaded}
      <div class="list-gap" aria-busy="true" aria-label="Memuat rekap">
        <div class="edu-skeleton" style="height:96px"></div>
        <div class="edu-skeleton" style="height:96px"></div>
      </div>
    {:else if !failed && rows.length === 0}
      <div class="page-pad-x"><EmptyState title="Belum ada data presensi" body="Belum ada presensi tercatat untuk kelas dan bulan ini." icon="M4 6h16M4 12h16M4 18h10" /></div>
    {:else if rows.length > 0}
      <div class="edu-summary-chips">
        <span class="edu-summary-chip"><strong>{rows.length}</strong> siswa</span>
        <span class="edu-summary-chip"><strong>{presencePct()}%</strong> kehadiran</span>
        <span class="edu-summary-chip"><strong>{total('alpa')}</strong> alpa</span>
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
            <div class="recap-progress" role="img" aria-label={`Kehadiran ${rowPct(r)} persen`}><span class="recap-bar" style={`width:${rowPct(r)}%`}></span></div>
            <div class="recap-counts">
              <div class="recap-count"><b>{r.hadir}</b><span>Hadir</span></div>
              <div class="recap-count"><b>{r.terlambat}</b><span>Terlambat</span></div>
              <div class="recap-count"><b>{r.sakit}</b><span>Sakit</span></div>
              <div class="recap-count"><b>{r.izin}</b><span>Izin</span></div>
              <div class="recap-count"><b>{r.alpa}</b><span>Alpa</span></div>
            </div>
          </div>
        {/each}
      </div>
    {/if}
  </div>
</Page>
