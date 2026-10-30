<!--
  COMPONENT · SubjectAttendanceGrid (Svelte 5 Runes)
  Presensi Kehadiran Siswa per Jam Pelajaran (Mapel / KBM)
-->
<script lang="ts">
  import type { SubjectAttendanceSession, SubjectAttendanceStudent } from '@/lib/mock/academic-lms';

  interface Props {
    session: SubjectAttendanceSession;
    isTeacher?: boolean;
  }

  let { session: initialSession, isTeacher = true }: Props = $props();

  let session = $state<SubjectAttendanceSession>({ ...initialSession });
  let students = $state<SubjectAttendanceStudent[]>([...initialSession.students]);
  let isSaved = $state(true);
  let showSaveToast = $state(false);

  // Status definition
  const STATUSES: { key: 'H' | 'S' | 'I' | 'A' | 'T'; label: string; activeClass: string; textClass: string }[] = [
    { key: 'H', label: 'Hadir', activeClass: 'bg-emerald-600 text-white shadow-xs', textClass: 'text-emerald-700' },
    { key: 'S', label: 'Sakit', activeClass: 'bg-blue-600 text-white shadow-xs', textClass: 'text-blue-700' },
    { key: 'I', label: 'Izin', activeClass: 'bg-amber-600 text-white shadow-xs', textClass: 'text-amber-700' },
    { key: 'A', label: 'Alpa', activeClass: 'bg-red-600 text-white shadow-xs', textClass: 'text-red-700' },
    { key: 'T', label: 'Telat', activeClass: 'bg-purple-600 text-white shadow-xs', textClass: 'text-purple-700' },
  ];

  // Derived counters
  const countH = $derived(students.filter((s) => s.status === 'H').length);
  const countS = $derived(students.filter((s) => s.status === 'S').length);
  const countI = $derived(students.filter((s) => s.status === 'I').length);
  const countA = $derived(students.filter((s) => s.status === 'A').length);
  const countT = $derived(students.filter((s) => s.status === 'T').length);
  const total = $derived(students.length);
  const presentPct = $derived(Math.round(((countH + countT) / total) * 100));

  function setStatus(studentId: string, status: 'H' | 'S' | 'I' | 'A' | 'T') {
    students = students.map((s) => (s.studentId === studentId ? { ...s, status } : s));
    isSaved = false;
  }

  function updateNotes(studentId: string, notes: string) {
    students = students.map((s) => (s.studentId === studentId ? { ...s, notes } : s));
    isSaved = false;
  }

  function markAllPresent() {
    students = students.map((s) => ({ ...s, status: 'H' }));
    isSaved = false;
  }

  function saveAttendance() {
    isSaved = true;
    showSaveToast = true;
    setTimeout(() => {
      showSaveToast = false;
    }, 3000);
  }
</script>

<div class="space-y-5">
  <!-- Session Header Card -->
  <div class="rounded-xl border border-neutral-200 bg-neutral-0 p-5 shadow-xs">
    <div class="flex flex-col gap-4 md:flex-row md:items-start md:justify-between">
      <div class="space-y-1.5">
        <div class="flex flex-wrap items-center gap-2">
          <span class="rounded-md bg-blue-50 px-2 py-0.5 text-xs font-bold text-blue-700">
            {session.className}
          </span>
          <span class="text-xs text-neutral-400">•</span>
          <span class="text-xs font-semibold text-neutral-600">{session.period}</span>
          <span class="text-xs text-neutral-400">•</span>
          <span class="text-xs text-neutral-500">{session.date}</span>
        </div>

        <h2 class="text-lg font-bold text-neutral-900">{session.courseName} ({session.subjectCode})</h2>
        <p class="text-xs text-neutral-600 font-medium">{session.topicTitle}</p>
        <p class="text-[11px] text-neutral-400">Guru: {session.teacherName} · Lokasi: {session.room}</p>
      </div>

      <!-- Quick Actions & Save State -->
      <div class="flex flex-col items-start gap-2 sm:items-end">
        <div class="flex items-center gap-2">
          <span class={`inline-flex items-center gap-1.5 rounded-full px-2.5 py-1 text-xs font-semibold ${
            isSaved ? 'bg-emerald-100 text-emerald-800' : 'bg-amber-100 text-amber-800 animate-pulse'
          }`}>
            <span class={`size-1.5 rounded-full ${isSaved ? 'bg-emerald-600' : 'bg-amber-600'}`}></span>
            {isSaved ? 'Tersimpan & Terverifikasi' : 'Ada Perubahan Belum Disimpan'}
          </span>

          {#if isTeacher}
            <button
              onclick={markAllPresent}
              class="rounded-lg border border-neutral-200 bg-neutral-50 px-2.5 py-1.5 text-xs font-semibold text-neutral-700 hover:bg-neutral-100 cursor-pointer"
            >
              Semua Hadir
            </button>
            <button
              onclick={saveAttendance}
              class="rounded-lg bg-blue-600 px-3.5 py-1.5 text-xs font-semibold text-white shadow-xs hover:bg-blue-700 cursor-pointer"
            >
              Simpan Presensi Mapel
            </button>
          {/if}
        </div>

        <div class="text-[11px] text-neutral-400">
          Sync PWA: Otomatis tersimpan secara offline jika koneksi sekolah putus
        </div>
      </div>
    </div>

    <!-- Summary Counters Bar -->
    <div class="mt-5 grid grid-cols-2 gap-2 border-t border-neutral-100 pt-4 sm:grid-cols-6">
      <div class="rounded-lg bg-neutral-50 p-2.5 text-center">
        <p class="text-[10px] uppercase font-bold text-neutral-400">Total Siswa</p>
        <p class="text-base font-extrabold text-neutral-900">{total}</p>
      </div>
      <div class="rounded-lg bg-emerald-50 p-2.5 text-center border border-emerald-100">
        <p class="text-[10px] uppercase font-bold text-emerald-700">Hadir</p>
        <p class="text-base font-extrabold text-emerald-800">{countH}</p>
      </div>
      <div class="rounded-lg bg-blue-50 p-2.5 text-center border border-blue-100">
        <p class="text-[10px] uppercase font-bold text-blue-700">Sakit</p>
        <p class="text-base font-extrabold text-blue-800">{countS}</p>
      </div>
      <div class="rounded-lg bg-amber-50 p-2.5 text-center border border-amber-100">
        <p class="text-[10px] uppercase font-bold text-amber-700">Izin</p>
        <p class="text-base font-extrabold text-amber-800">{countI}</p>
      </div>
      <div class="rounded-lg bg-red-50 p-2.5 text-center border border-red-100">
        <p class="text-[10px] uppercase font-bold text-red-700">Alpa</p>
        <p class="text-base font-extrabold text-red-800">{countA}</p>
      </div>
      <div class="rounded-lg bg-purple-50 p-2.5 text-center border border-purple-100">
        <p class="text-[10px] uppercase font-bold text-purple-700">Telat</p>
        <p class="text-base font-extrabold text-purple-800">{countT}</p>
      </div>
    </div>
  </div>

  <!-- Student Attendance Roster Grid -->
  <div class="rounded-xl border border-neutral-200 bg-neutral-0 shadow-xs overflow-hidden">
    <div class="border-b border-neutral-100 bg-neutral-50/70 px-4 py-3">
      <h3 class="text-xs font-bold uppercase tracking-wider text-neutral-600">
        Daftar Presensi Siswa ({total} Peserta Didik)
      </h3>
    </div>

    <div class="divide-y divide-neutral-100">
      {#each students as student, idx}
        <div class="flex flex-col gap-3 p-4 sm:flex-row sm:items-center sm:justify-between hover:bg-neutral-50/50 transition-colors">
          <!-- Student Info -->
          <div class="flex items-center gap-3">
            <span class="text-xs font-bold text-neutral-400 w-5 text-right">{idx + 1}.</span>
            <div class="size-8 rounded-full bg-neutral-200 flex items-center justify-center text-xs font-bold text-neutral-700">
              {student.name.charAt(0)}
            </div>
            <div>
              <p class="text-sm font-bold text-neutral-900">{student.name}</p>
              <p class="text-[10px] text-neutral-400">NIS: {student.nis}</p>
            </div>
          </div>

          <!-- Status Selector Buttons & Reason Field -->
          <div class="flex flex-wrap items-center gap-3">
            <!-- Buttons Group -->
            <div class="inline-flex rounded-lg border border-neutral-200 bg-neutral-50 p-0.5">
              {#each STATUSES as st}
                <button
                  type="button"
                  onclick={() => setStatus(student.studentId, st.key)}
                  class={`px-2.5 py-1 text-xs font-bold rounded-md transition-all cursor-pointer ${
                    student.status === st.key
                      ? st.activeClass
                      : 'text-neutral-600 hover:text-neutral-900 hover:bg-neutral-100'
                  }`}
                >
                  {st.label}
                </button>
              {/each}
            </div>

            <!-- Catatan Siswa (Jika Tidak Hadir / Sakit / Telat) -->
            <input
              type="text"
              placeholder={student.status === 'H' ? 'Keterangan opsional...' : 'Wajib isi alasan ketidakhadiran...'}
              value={student.notes ?? ''}
              oninput={(e) => updateNotes(student.studentId, (e.target as HTMLInputElement).value)}
              class={`w-48 sm:w-56 rounded-md border px-2.5 py-1 text-xs focus:outline-hidden ${
                student.status !== 'H' && !student.notes
                  ? 'border-amber-400 bg-amber-50/30 placeholder:text-amber-600 focus:border-amber-500'
                  : 'border-neutral-200 bg-neutral-0 text-neutral-900 placeholder:text-neutral-400 focus:border-blue-500'
              }`}
            />
          </div>
        </div>
      {/each}
    </div>
  </div>

  <!-- Toast Notification -->
  {#if showSaveToast}
    <div class="fixed bottom-6 right-6 z-50 flex items-center gap-2 rounded-xl bg-neutral-900 px-4 py-3 text-xs font-semibold text-white shadow-xl animate-in slide-in-from-bottom-2">
      <svg class="size-4 text-emerald-400" fill="none" viewBox="0 0 24 24" stroke="currentColor">
        <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M5 13l4 4L19 7" />
      </svg>
      Presensi jam pelajaran berhasil disimpan ke database sekolah & diteruskan ke wali murid!
    </div>
  {/if}
</div>
