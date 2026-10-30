<!--
  COMPONENT · ParentChildDashboard (Svelte 5 Runes)
  Portal Wali Murid (Coverage MVP: Presensi Hari Ini, Tugas Anak, & Rekap Nilai Akademik)
-->
<script lang="ts">
  import type { ParentChildSummary } from '@/lib/mock/academic-lms';

  interface Props {
    data: ParentChildSummary;
  }

  let { data }: Props = $props();

  let activeTab = $state<'overview' | 'assignments' | 'grades'>('overview');
</script>

<div class="space-y-6">
  <!-- Hero Card: Profil Anak & 1-Second Attendance Glance -->
  <div class="relative overflow-hidden rounded-2xl border border-neutral-200 bg-gradient-to-br from-white via-white to-neutral-50 p-6 shadow-xs">
    <div class="flex flex-col gap-5 sm:flex-row sm:items-center sm:justify-between">
      <!-- Child Identity -->
      <div class="flex items-center gap-4">
        <div class="size-16 rounded-2xl bg-blue-600 flex items-center justify-center text-xl font-bold text-white shadow-md">
          {data.childName.charAt(0)}
        </div>
        <div>
          <div class="flex items-center gap-2">
            <h2 class="text-xl font-extrabold text-neutral-900">{data.childName}</h2>
            <span class="rounded-full bg-blue-100 px-2.5 py-0.5 text-xs font-bold text-blue-800">
              {data.className}
            </span>
          </div>
          <p class="text-xs text-neutral-500 mt-0.5">
            NIS: {data.nis} · {data.schoolName}
          </p>
          <p class="text-[11px] text-neutral-400">
            Wali Kelas: <strong class="text-neutral-700">{data.homeroomTeacher}</strong>
          </p>
        </div>
      </div>

      <!-- 1-Second Status Presensi Hari Ini -->
      <div class="rounded-xl border border-emerald-200 bg-emerald-50/70 p-4 sm:text-right">
        <div class="flex items-center gap-2 sm:justify-end">
          <span class="relative flex size-2.5">
            <span class="absolute inline-flex h-full w-full animate-ping rounded-full bg-emerald-400 opacity-75"></span>
            <span class="relative inline-flex size-2.5 rounded-full bg-emerald-600"></span>
          </span>
          <span class="text-xs font-bold uppercase tracking-wider text-emerald-800">Status Kehadiran Hari Ini</span>
        </div>
        <p class="mt-1 text-lg font-extrabold text-emerald-900 capitalize">
          {data.todayAttendance.status} di Sekolah
        </p>
        <p class="text-xs text-emerald-700 font-medium">Check-in: {data.todayAttendance.checkInTime}</p>
        <p class="text-[10px] text-emerald-600 mt-0.5">Diverifikasi: {data.todayAttendance.verifiedBy}</p>
      </div>
    </div>

    <!-- Quick Stats Cards -->
    <div class="mt-6 grid grid-cols-2 gap-3 sm:grid-cols-4 border-t border-neutral-100 pt-5">
      <div class="rounded-xl bg-neutral-50 p-3 border border-neutral-100">
        <span class="text-[11px] font-medium text-neutral-500">Tingkat Kehadiran</span>
        <div class="mt-1 flex items-baseline gap-1">
          <span class="text-xl font-bold text-neutral-900">{data.attendanceStats.presentPercent}%</span>
          <span class="text-[10px] text-emerald-600 font-semibold">Semester Ini</span>
        </div>
        <span class="text-[10px] text-neutral-400">{data.attendanceStats.hadir} Hadir · {data.attendanceStats.sakit} Sakit</span>
      </div>

      <div class="rounded-xl bg-neutral-50 p-3 border border-neutral-100">
        <span class="text-[11px] font-medium text-neutral-500">Tugas Aktif (PR)</span>
        <div class="mt-1 flex items-baseline gap-1">
          <span class="text-xl font-bold text-neutral-900">{data.upcomingAssignments.length}</span>
          <span class="text-[10px] text-neutral-500">Penugasan</span>
        </div>
        <span class="text-[10px] text-amber-600 font-medium">
          {data.upcomingAssignments.filter(a => a.status === 'pending').length} Menunggu Dikerjakan
        </span>
      </div>

      <div class="rounded-xl bg-neutral-50 p-3 border border-neutral-100">
        <span class="text-[11px] font-medium text-neutral-500">Rata-rata Nilai Tugas</span>
        <div class="mt-1 flex items-baseline gap-1">
          <span class="text-xl font-bold text-neutral-900">91.6</span>
          <span class="text-[10px] text-neutral-400">/ 100</span>
        </div>
        <span class="text-[10px] text-emerald-600 font-medium">Sangat Memuaskan (A)</span>
      </div>

      <div class="rounded-xl bg-neutral-50 p-3 border border-neutral-100">
        <span class="text-[11px] font-medium text-neutral-500">Komunikasi Guru</span>
        <div class="mt-1 flex items-baseline gap-1">
          <a
            href="/messages"
            class="text-xs font-bold text-blue-600 hover:underline flex items-center gap-1 mt-1"
          >
            Hubungi Wali Kelas
            <svg class="size-3" fill="none" viewBox="0 0 24 24" stroke="currentColor">
              <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M9 5l7 7-7 7" />
            </svg>
          </a>
        </div>
        <span class="text-[10px] text-neutral-400">Konsultasi perkembangan siswa</span>
      </div>
    </div>
  </div>

  <!-- Tab Navigation -->
  <div class="flex items-center gap-2 border-b border-neutral-200 pb-2">
    <button
      onclick={() => (activeTab = 'overview')}
      class={`rounded-md px-3 py-1.5 text-xs font-bold transition-all cursor-pointer ${
        activeTab === 'overview' ? 'bg-neutral-900 text-white' : 'text-neutral-600 hover:bg-neutral-100'
      }`}
    >
      Ringkasan & Presensi
    </button>
    <button
      onclick={() => (activeTab = 'assignments')}
      class={`rounded-md px-3 py-1.5 text-xs font-bold transition-all cursor-pointer ${
        activeTab === 'assignments' ? 'bg-neutral-900 text-white' : 'text-neutral-600 hover:bg-neutral-100'
      }`}
    >
      Tugas & Batas Waktu ({data.upcomingAssignments.length})
    </button>
    <button
      onclick={() => (activeTab = 'grades')}
      class={`rounded-md px-3 py-1.5 text-xs font-bold transition-all cursor-pointer ${
        activeTab === 'grades' ? 'bg-neutral-900 text-white' : 'text-neutral-600 hover:bg-neutral-100'
      }`}
    >
      Nilai & Catatan Guru ({data.recentGrades.length})
    </button>
  </div>

  <!-- TAB 1: Ringkasan & Presensi Detail -->
  {#if activeTab === 'overview'}
    <div class="grid grid-cols-1 gap-6 md:grid-cols-2">
      <!-- Breakdown Presensi -->
      <div class="rounded-xl border border-neutral-200 bg-neutral-0 p-5 shadow-xs">
        <h3 class="text-sm font-bold text-neutral-900">Rekapitulasi Kehadiran Semester Ini</h3>
        <p class="text-xs text-neutral-500">Total 63 Pertemuan KBM Terjadwal</p>

        <div class="mt-4 space-y-3">
          <div>
            <div class="flex justify-between text-xs font-semibold">
              <span class="text-emerald-700">Hadir: {data.attendanceStats.hadir} Hari</span>
              <span class="text-neutral-600">{data.attendanceStats.presentPercent}%</span>
            </div>
            <div class="mt-1 h-2 rounded-full bg-neutral-100 overflow-hidden">
              <div class="h-full bg-emerald-500" style={`width: ${data.attendanceStats.presentPercent}%`}></div>
            </div>
          </div>

          <div class="grid grid-cols-3 gap-2 pt-2">
            <div class="rounded-lg bg-blue-50/60 p-2 text-center border border-blue-100">
              <span class="text-[10px] font-bold text-blue-700">Sakit</span>
              <p class="text-sm font-bold text-blue-900">{data.attendanceStats.sakit} Hari</p>
            </div>
            <div class="rounded-lg bg-amber-50/60 p-2 text-center border border-amber-100">
              <span class="text-[10px] font-bold text-amber-700">Izin</span>
              <p class="text-sm font-bold text-amber-900">{data.attendanceStats.izin} Hari</p>
            </div>
            <div class="rounded-lg bg-neutral-50 p-2 text-center border border-neutral-100">
              <span class="text-[10px] font-bold text-neutral-500">Alpa</span>
              <p class="text-sm font-bold text-neutral-800">{data.attendanceStats.alpa} Hari</p>
            </div>
          </div>
        </div>

        <div class="mt-5 rounded-lg bg-neutral-50 p-3 text-xs text-neutral-600 border border-neutral-100">
          <p class="font-semibold text-neutral-800">Catatan Sekolah untuk Orang Tua:</p>
          <p class="mt-1 text-[11px] leading-relaxed">
            Kehadiran ananda sangat baik dan selalu hadir sebelum pukul 07:00 WIB. Terima kasih atas dukungan Bapak/Ibu dalam menjaga kedisiplinan siswa.
          </p>
        </div>
      </div>

      <!-- Quick Assignment Watch -->
      <div class="rounded-xl border border-neutral-200 bg-neutral-0 p-5 shadow-xs">
        <div class="flex items-center justify-between">
          <h3 class="text-sm font-bold text-neutral-900">Tugas yang Perlu Didampingi</h3>
          <button onclick={() => (activeTab = 'assignments')} class="text-xs text-blue-600 font-semibold hover:underline">
            Lihat Semua
          </button>
        </div>
        <p class="text-xs text-neutral-500">Daftar pekerjaan rumah yang mendekati tenggat</p>

        <div class="mt-4 space-y-2.5">
          {#each data.upcomingAssignments as asg}
            <div class="flex items-center justify-between rounded-lg border border-neutral-200 bg-neutral-0 p-3 hover:border-neutral-300">
              <div>
                <span class="text-[10px] font-bold uppercase tracking-wider text-blue-700">{asg.courseName}</span>
                <p class="text-xs font-bold text-neutral-900">{asg.title}</p>
                <p class="text-[10px] text-neutral-400">Tenggat: {asg.dueDate}</p>
              </div>

              {#if asg.status === 'submitted'}
                <span class="rounded-full bg-emerald-100 px-2 py-0.5 text-[10px] font-bold text-emerald-800">
                  Sudah Dikumpul
                </span>
              {:else}
                <span class="rounded-full bg-amber-100 px-2 py-0.5 text-[10px] font-bold text-amber-800">
                  Perlu Dikerjakan
                </span>
              {/if}
            </div>
          {/each}
        </div>
      </div>
    </div>
  {/if}

  <!-- TAB 2: Daftar Tugas Lengkap -->
  {#if activeTab === 'assignments'}
    <div class="rounded-xl border border-neutral-200 bg-neutral-0 p-5 shadow-xs">
      <h3 class="text-sm font-bold text-neutral-900">Status Seluruh Tugas & Penugasan KBM</h3>
      <p class="text-xs text-neutral-500">Pantau apakah anak Anda sudah mengumpulkan tugas atau terlambat</p>

      <div class="mt-4 divide-y divide-neutral-100">
        {#each data.upcomingAssignments as asg}
          <div class="flex flex-col gap-2 py-3.5 sm:flex-row sm:items-center sm:justify-between">
            <div>
              <span class="rounded bg-neutral-100 px-1.5 py-0.5 text-[10px] font-bold text-neutral-700">{asg.courseName}</span>
              <h4 class="mt-1 text-sm font-bold text-neutral-900">{asg.title}</h4>
              <p class="text-xs text-neutral-500">Batas Waktu Pengumpulan: <strong>{asg.dueDate}</strong></p>
            </div>

            <div>
              {#if asg.status === 'submitted'}
                <div class="flex items-center gap-1.5 text-xs font-bold text-emerald-700 bg-emerald-50 border border-emerald-200 rounded-lg px-3 py-1.5">
                  <svg class="size-4 text-emerald-600" fill="none" viewBox="0 0 24 24" stroke="currentColor">
                    <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M5 13l4 4L19 7" />
                  </svg>
                  Terkumpul Tepat Waktu
                </div>
              {:else if asg.status === 'late'}
                <div class="flex items-center gap-1.5 text-xs font-bold text-red-700 bg-red-50 border border-red-200 rounded-lg px-3 py-1.5">
                  Terlambat Mengumpulkan
                </div>
              {:else}
                <div class="flex items-center gap-1.5 text-xs font-bold text-amber-800 bg-amber-50 border border-amber-200 rounded-lg px-3 py-1.5">
                  <svg class="size-4 text-amber-600" fill="none" viewBox="0 0 24 24" stroke="currentColor">
                    <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M12 8v4l3 3m6-3a9 9 0 11-18 0 9 9 0 0118 0z" />
                  </svg>
                  Belum Dikumpulkan
                </div>
              {/if}
            </div>
          </div>
        {/each}
      </div>
    </div>
  {/if}

  <!-- TAB 3: Nilai & Feedback Guru -->
  {#if activeTab === 'grades'}
    <div class="space-y-4">
      <div class="rounded-xl border border-neutral-200 bg-neutral-0 p-5 shadow-xs">
        <h3 class="text-sm font-bold text-neutral-900">Hasil Penilaian & Catatan Langsung Guru Pengampu</h3>
        <p class="text-xs text-neutral-500">Orang tua dapat melihat umpan balik spesifik yang diberikan guru pada setiap penugasan</p>
      </div>

      <div class="space-y-3">
        {#each data.recentGrades as grade}
          <div class="rounded-xl border border-neutral-200 bg-neutral-0 p-5 shadow-xs">
            <div class="flex items-start justify-between">
              <div>
                <span class="rounded bg-blue-50 px-2 py-0.5 text-[11px] font-bold text-blue-700">{grade.courseName}</span>
                <h4 class="mt-1.5 text-sm font-bold text-neutral-900">{grade.assignmentTitle}</h4>
                <p class="text-[11px] text-neutral-400">Dinilai pada {grade.gradedAt}</p>
              </div>

              <div class="rounded-xl bg-emerald-50 px-4 py-2 border border-emerald-200 text-right">
                <span class="text-[10px] font-bold uppercase tracking-wider text-emerald-700">Skor</span>
                <p class="text-lg font-extrabold text-emerald-800">{grade.score} <span class="text-xs text-emerald-600 font-normal">/ {grade.maxScore}</span></p>
              </div>
            </div>

            <!-- Guru Feedback Box -->
            <div class="mt-4 rounded-lg bg-neutral-50 p-3.5 border border-neutral-200/80">
              <div class="flex items-center gap-1.5 text-xs font-bold text-neutral-700">
                <svg class="size-3.5 text-blue-600" fill="none" viewBox="0 0 24 24" stroke="currentColor">
                  <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M7 8h10M7 12h4m1 8l-4-4H5a2 2 0 01-2-2V6a2 2 0 012-2h14a2 2 0 012 2v8a2 2 0 01-2 2h-3l-4 4z" />
                </svg>
                Umpan Balik & Catatan Guru:
              </div>
              <p class="mt-1.5 text-xs text-neutral-700 italic leading-relaxed">
                "{grade.teacherFeedback}"
              </p>
            </div>
          </div>
        {/each}
      </div>
    </div>
  {/if}
</div>
