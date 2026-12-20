<script lang="ts">
  import { onMount } from 'svelte';
  import { Page } from 'framework7-svelte';
  import { gql, initialsOf } from '@edulink/mobile-core';
  import PageHeader from '@edulink/mobile-core/ui/molecules/PageHeader.svelte';
  import EmptyState from '@edulink/mobile-core/ui/atoms/EmptyState.svelte';
  import LoadError from '@edulink/mobile-core/ui/molecules/LoadError.svelte';
  import { tabLink } from '@edulink/mobile-core';
  import { CONFIG } from '../lib/config';

  interface Props { id?: string }
  let { id = '' }: Props = $props();

  interface Enrollment { id: string; studentId: string; studentNis: string; studentName: string; classId: string; className: string; academicYearId: string; status: string }
  interface Guardian { id: string; fullName: string; phone: string | null; relationship: string | null }
  interface StudentDetail {
    id: string; nis: string; nisn: string | null; fullName: string;
    gender: string | null; birthDate: string | null; currentSchoolId: string | null;
    enrollments: Enrollment[]; guardians: Guardian[];
  }
  interface ReportCard { id: string; status: string; finalAverage: number | null; publishedAt: string | null; academicYearId: string }

  let student = $state<StudentDetail | null>(null);
  let reports = $state<ReportCard[]>([]);
  let attendance = $state<{ hadir: number; terlambat: number; sakit: number; izin: number; alpa: number } | null>(null);
  let loaded = $state(false);
  let failed = $state(false);

  function waLink(phone: string | null): string {
    const digits = String(phone ?? '').replace(/\D/g, '');
    const intl = digits.startsWith('0') ? `62${digits.slice(1)}` : digits;
    return `https://wa.me/${intl}`;
  }

  async function load(): Promise<void> {
    failed = false;
    loaded = false;
    try {
      const res = await gql<{ studentDetail: StudentDetail | null }>(
        CONFIG as never,
        `query($id: ID!) {
          studentDetail(studentId: $id) {
            id nis nisn fullName gender birthDate currentSchoolId
            enrollments { id studentId studentNis studentName classId className academicYearId status }
            guardians { id fullName phone relationship }
          }
        }`,
        { id },
      );
      if (!res.studentDetail) throw new Error('not found');
      student = res.studentDetail;
      const active = student.enrollments.find((e) => e.status === 'active') ?? student.enrollments[0] ?? null;
      const now = new Date();
      const [rep, att] = await Promise.all([
        gql<{ reportCards: ReportCard[] }>(
          CONFIG as never,
          `query($id: ID!) { reportCards(studentId: $id) { id status finalAverage publishedAt academicYearId } }`,
          { id },
        ).catch(() => ({ reportCards: [] as ReportCard[] })),
        active
          ? gql<{ attendanceRecap: string[] }>(
              CONFIG as never,
              `query($c: ID!, $y: Int!, $m: Int!) { attendanceRecap(classId: $c, year: $y, month: $m) }`,
              { c: active.classId, y: now.getFullYear(), m: now.getMonth() + 1 },
            ).catch(() => ({ attendanceRecap: [] as string[] }))
          : Promise.resolve({ attendanceRecap: [] as string[] }),
      ]);
      reports = rep.reportCards ?? [];
      try {
        const rows = (att.attendanceRecap ?? []).map((r) => JSON.parse(r) as { nis: string; hadir: number; terlambat: number; sakit: number; izin: number; alpa: number });
        const mine = rows.find((r) => r.nis === student?.nis);
        attendance = mine
          ? { hadir: mine.hadir ?? 0, terlambat: mine.terlambat ?? 0, sakit: mine.sakit ?? 0, izin: mine.izin ?? 0, alpa: mine.alpa ?? 0 }
          : null;
      } catch {
        attendance = null;
      }
    } catch {
      failed = true;
    }
    loaded = true;
  }

  onMount(() => void load());
</script>

<Page>
  <PageHeader title="Profil Siswa" subtitle={student ? `NIS ${student.nis}` : 'Data siswa'} backHref="/classes" />

  <div style="padding-bottom:132px">
    {#if failed}
      <LoadError message="Data siswa belum bisa dimuat." onRetry={load} />
    {:else if !loaded}
      <div style="margin:16px" aria-busy="true"><div class="edu-skeleton" style="height:110px"></div></div>
    {:else if student}
      <section class="student-hero" aria-label="Biodata siswa">
        <span class="student-avatar" aria-hidden="true">{initialsOf(student.fullName)}</span>
        <span style="min-width:0;flex:1">
          <span class="dash-card-title" style="display:block;margin:0">{student.fullName}</span>
          <span class="dash-card-meta" style="display:block;margin-top:3px">NIS {student.nis}{student.nisn ? ` · NISN ${student.nisn}` : ''}</span>
        </span>
      </section>

      <div class="detail-rows">
        <div class="detail-row"><span>Jenis kelamin</span><strong>{student.gender === 'L' ? 'Laki-laki' : student.gender === 'P' ? 'Perempuan' : '—'}</strong></div>
        <div class="detail-row"><span>Tanggal lahir</span><strong>{student.birthDate ?? '—'}</strong></div>
        <div class="detail-row"><span>Kelas aktif</span><strong>{student.enrollments.find((e) => e.status === 'active')?.className ?? '—'}</strong></div>
      </div>

      <h2 class="page-section">Kontak Wali</h2>
      {#if student.guardians.length === 0}
        <div class="page-pad-x"><EmptyState title="Belum ada wali tertaut" body="Hubungi admin sekolah untuk menautkan data wali." icon="M4 6h16M4 12h16M4 18h10" /></div>
      {:else}
        <div class="list-gap">
          {#each student.guardians as g (g.id)}
            <div class="simple-card">
              <div class="dash-card-head">
                <span class="dash-card-title" style="font-size:14px">{g.fullName}</span>
                {#if g.relationship}<span class="dash-chip">{g.relationship}</span>{/if}
              </div>
              <div class="dash-card-meta">
                <span class="dash-meta-item">{g.phone ?? 'Nomor HP belum diisi'}</span>
              </div>
              {#if g.phone}
                <div class="contact-actions">
                  <a class="edu-btn-outline" href={`tel:${g.phone}`}>Telepon</a>
                  <a class="edu-btn-outline" href={waLink(g.phone)} target="_blank" rel="noopener">WhatsApp</a>
                </div>
              {/if}
            </div>
          {/each}
        </div>
      {/if}

      <h2 class="page-section">Rekap Presensi Bulan Ini</h2>
      {#if attendance}
        <div class="recap-list">
          <div class="recap-card">
            <div class="recap-counts" style="margin-top:0">
              <div class="recap-count"><b>{attendance.hadir}</b><span>Hadir</span></div>
              <div class="recap-count"><b>{attendance.terlambat}</b><span>Terlambat</span></div>
              <div class="recap-count"><b>{attendance.sakit}</b><span>Sakit</span></div>
              <div class="recap-count"><b>{attendance.izin}</b><span>Izin</span></div>
              <div class="recap-count"><b>{attendance.alpa}</b><span>Alpa</span></div>
            </div>
          </div>
        </div>
      {:else}
        <div class="page-pad-x"><EmptyState title="Belum ada presensi" body="Rekap presensi bulan ini belum tersedia untuk siswa ini." icon="M4 6h16M4 12h16M4 18h10" /></div>
      {/if}

      <h2 class="page-section">Rapor</h2>
      {#if reports.length === 0}
        <div class="page-pad-x"><EmptyState title="Belum ada rapor" body="Rapor akan muncul setelah dibuat guru di menu Rapor." icon="M4 6h16M4 12h16M4 18h10" /></div>
      {:else}
        <div class="list-gap">
          {#each reports as r (r.id)}
            <div class="simple-card">
              <div class="dash-card-head">
                <span class="dash-card-title" style="font-size:14px">Rapor {r.status === 'published' ? 'terbit' : r.status === 'blocked' ? 'tertunda' : 'draf'}</span>
                <span class={`dash-chip ${r.status === 'published' ? 'dash-chip-success' : 'dash-chip-warn'}`}>{r.finalAverage !== null ? `Rata-rata ${r.finalAverage.toFixed(1)}` : 'Belum lengkap'}</span>
              </div>
            </div>
          {/each}
        </div>
      {/if}

      {#if student.enrollments.length > 0}
        <div class="form-actions page-actions">
          {#each student.enrollments.slice(0, 1) as e (e.id)}
            <a class="prevent-router edu-btn-outline" href={`/grades/${e.classId}`} onclick={(ev: Event) => tabLink(ev, `/grades/${e.classId}`)}>Lihat nilai kelas</a>
          {/each}
        </div>
      {/if}
    {:else}
      <div class="page-pad-x"><EmptyState title="Siswa tidak ditemukan" body="Data siswa mungkin sudah dipindahkan atau dihapus." icon="M4 6h16M4 12h16M4 18h10" /></div>
    {/if}
  </div>
</Page>
