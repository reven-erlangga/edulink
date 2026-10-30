<!--
  COMPONENT · AssignmentManager (Svelte 5 Runes)
  Tugas & Pengumpulan (Instruksi, Due Date, Form Pengumpulan, Status Telat, & Grading/Feedback)
-->
<script lang="ts">
  import type { AssignmentItem, Submission } from '@/lib/mock/academic-lms';

  interface Props {
    assignments: AssignmentItem[];
    currentRole?: 'teacher' | 'student';
    selectedAssignmentId?: string;
  }

  let { assignments: initialAssignments, currentRole = 'teacher', selectedAssignmentId }: Props = $props();

  let assignments = $state<AssignmentItem[]>([...initialAssignments]);
  let activeAssignment = $state<AssignmentItem>(
    assignments.find((a) => a.id === selectedAssignmentId) || assignments[0]
  );

  let showCreateModal = $state(false);
  let showGradingModal = $state(false);
  let selectedSubmission = $state<Submission | null>(null);

  // New assignment form states
  let formTitle = $state('');
  let formSession = $state(9);
  let formDueDate = $state('2026-09-25T23:59');
  let formInstructions = $state('');
  let formMaxScore = $state(100);
  let formAllowLate = $state(true);

  // Grading form states
  let gradingScore = $state<number>(85);
  let gradingFeedback = $state<string>('');

  // Student upload simulation state
  let studentFileUploaded = $state(false);
  let studentUploadedFileName = $state('Tugas_Mandiri_AhmadFauzi.pdf');

  function openGrading(sub: Submission) {
    selectedSubmission = sub;
    gradingScore = sub.score ?? 85;
    gradingFeedback = sub.feedback ?? '';
    showGradingModal = true;
  }

  function saveGrade() {
    if (!selectedSubmission) return;

    activeAssignment.submissions = activeAssignment.submissions.map((sub) => {
      if (sub.id === selectedSubmission?.id) {
        return {
          ...sub,
          score: gradingScore,
          feedback: gradingFeedback,
          status: 'graded',
        };
      }
      return sub;
    });

    activeAssignment.gradedCount = activeAssignment.submissions.filter((s) => s.status === 'graded').length;

    // update main list
    assignments = assignments.map((a) => (a.id === activeAssignment.id ? { ...activeAssignment } : a));
    showGradingModal = false;
  }

  function handleCreateAssignment() {
    if (!formTitle.trim()) return;

    const newAssignment: AssignmentItem = {
      id: `asg-${Date.now()}`,
      courseId: activeAssignment.courseId,
      courseName: activeAssignment.courseName,
      sessionNumber: formSession,
      title: formTitle,
      instructions: formInstructions,
      dueDate: formDueDate.replace('T', ' '),
      maxScore: formMaxScore,
      allowLateSubmission: formAllowLate,
      totalStudents: 32,
      submittedCount: 0,
      gradedCount: 0,
      submissions: [],
    };

    assignments = [newAssignment, ...assignments];
    activeAssignment = newAssignment;
    showCreateModal = false;

    // Reset form
    formTitle = '';
    formInstructions = '';
  }
</script>

<div class="space-y-6">
  <!-- Top Navigation & Actions -->
  <div class="flex flex-col gap-4 rounded-xl border border-neutral-200 bg-neutral-0 p-5 shadow-xs sm:flex-row sm:items-center sm:justify-between">
    <div>
      <div class="flex items-center gap-2">
        <h2 class="text-lg font-bold text-neutral-900">Tugas & Pengumpulan Siswa</h2>
        <span class="rounded bg-neutral-100 px-2 py-0.5 text-xs font-semibold text-neutral-700">
          {assignments.length} Tugas
        </span>
      </div>
      <p class="text-xs text-neutral-500 mt-0.5">
        Manajemen penugasan, batas waktu, pengumpulan berkas, dan evaluasi nilai/umpan balik guru
      </p>
    </div>

    <div class="flex items-center gap-2">
      <!-- Role Switcher for previewing both Teacher & Student perspectives -->
      <div class="inline-flex rounded-lg bg-neutral-100 p-1">
        <button
          onclick={() => (currentRole = 'teacher')}
          class={`rounded-md px-2.5 py-1 text-xs font-semibold transition-all ${
            currentRole === 'teacher' ? 'bg-neutral-0 text-neutral-900 shadow-xs' : 'text-neutral-500'
          }`}
        >
          View Guru
        </button>
        <button
          onclick={() => (currentRole = 'student')}
          class={`rounded-md px-2.5 py-1 text-xs font-semibold transition-all ${
            currentRole === 'student' ? 'bg-neutral-0 text-neutral-900 shadow-xs' : 'text-neutral-500'
          }`}
        >
          View Siswa
        </button>
      </div>

      {#if currentRole === 'teacher'}
        <button
          onclick={() => (showCreateModal = true)}
          class="inline-flex items-center gap-1.5 rounded-lg bg-blue-600 px-3.5 py-2 text-xs font-semibold text-white shadow-xs hover:bg-blue-700 cursor-pointer"
        >
          <svg class="size-4" fill="none" viewBox="0 0 24 24" stroke="currentColor">
            <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M12 4v16m8-8H4" />
          </svg>
          Buat Tugas Baru
        </button>
      {/if}
    </div>
  </div>

  <div class="grid grid-cols-12 gap-6">
    <!-- Sidebar / List of Assignments -->
    <div class="col-span-12 lg:col-span-4 space-y-3">
      <h3 class="text-xs font-bold uppercase tracking-wider text-neutral-500">Daftar Tugas KBM</h3>
      <div class="space-y-2">
        {#each assignments as asg}
          <button
            onclick={() => (activeAssignment = asg)}
            class={`w-full text-left rounded-xl border p-4 transition-all cursor-pointer ${
              activeAssignment.id === asg.id
                ? 'border-blue-600 bg-blue-50/40 ring-1 ring-blue-600 shadow-xs'
                : 'border-neutral-200 bg-neutral-0 hover:border-neutral-300'
            }`}
          >
            <div class="flex items-center justify-between text-[11px]">
              <span class="rounded bg-neutral-100 px-1.5 py-0.5 font-bold text-neutral-700">
                Sesi #{asg.sessionNumber}
              </span>
              <span class="font-medium text-amber-700">
                Deadline: {asg.dueDate}
              </span>
            </div>

            <h4 class="mt-2 text-sm font-bold text-neutral-900 line-clamp-1">{asg.title}</h4>

            <div class="mt-3 flex items-center justify-between text-xs text-neutral-500 border-t border-neutral-100 pt-2">
              <span>Terkumpul: <strong class="text-neutral-800">{asg.submittedCount}/{asg.totalStudents}</strong></span>
              <span class="rounded-full bg-emerald-100 px-2 py-0.5 text-[10px] font-bold text-emerald-800">
                {asg.gradedCount} Dinilai
              </span>
            </div>
          </button>
        {/each}
      </div>
    </div>

    <!-- Main Content Area: Assignment Details & Submissions / Student Upload -->
    <div class="col-span-12 lg:col-span-8 space-y-6">
      <!-- Assignment Detail Box -->
      <div class="rounded-xl border border-neutral-200 bg-neutral-0 p-5 shadow-xs">
        <div class="flex flex-col gap-2 sm:flex-row sm:items-start sm:justify-between border-b border-neutral-100 pb-4">
          <div>
            <div class="inline-flex items-center gap-2 rounded-md bg-blue-50 px-2 py-0.5 text-[11px] font-semibold text-blue-700">
              <span>{activeAssignment.courseName}</span>
              <span>•</span>
              <span>Pertemuan #{activeAssignment.sessionNumber}</span>
            </div>
            <h3 class="mt-2 text-lg font-bold text-neutral-900">{activeAssignment.title}</h3>
          </div>

          <div class="flex flex-col sm:items-end text-xs">
            <span class="font-bold text-red-600 flex items-center gap-1">
              <svg class="size-3.5" fill="none" viewBox="0 0 24 24" stroke="currentColor">
                <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M12 8v4l3 3m6-3a9 9 0 11-18 0 9 9 0 0118 0z" />
              </svg>
              Batas Waktu: {activeAssignment.dueDate}
            </span>
            <span class="text-neutral-400 text-[11px] mt-0.5">
              Nilai Maks: {activeAssignment.maxScore} Poin · {activeAssignment.allowLateSubmission ? 'Toleransi Telat Aktif' : 'Tutup Saat Deadline'}
            </span>
          </div>
        </div>

        <!-- Instruksi Pengerjaan -->
        <div class="mt-4">
          <h5 class="text-xs font-bold uppercase tracking-wider text-neutral-500">Instruksi Tugas:</h5>
          <div class="mt-2 rounded-lg bg-neutral-50 p-3.5 text-xs leading-relaxed text-neutral-700 border border-neutral-100">
            {activeAssignment.instructions}
          </div>
        </div>
      </div>

      <!-- TEACHER VIEW: Submissions & Grading Table -->
      {#if currentRole === 'teacher'}
        <div class="rounded-xl border border-neutral-200 bg-neutral-0 p-5 shadow-xs">
          <div class="flex flex-col gap-2 sm:flex-row sm:items-center sm:justify-between border-b border-neutral-100 pb-3">
            <div>
              <h4 class="text-sm font-bold text-neutral-900">Pengumpulan Siswa & Penilaian</h4>
              <p class="text-xs text-neutral-500">Periksa berkas jawaban, deteksi keterlambatan, dan beri umpan balik</p>
            </div>

            <div class="flex items-center gap-2">
              <span class="rounded-md bg-neutral-100 px-2.5 py-1 text-xs font-semibold text-neutral-700">
                {activeAssignment.submissions.length} Pengumpulan
              </span>
            </div>
          </div>

          <!-- Table of Submissions -->
          <div class="mt-4 overflow-x-auto">
            <table class="w-full text-left text-xs">
              <thead class="border-b border-neutral-200 bg-neutral-50 text-[11px] uppercase font-bold text-neutral-600">
                <tr>
                  <th class="py-2.5 px-3">Siswa</th>
                  <th class="py-2.5 px-3">Waktu Kumpul</th>
                  <th class="py-2.5 px-3">Status Pengumpulan</th>
                  <th class="py-2.5 px-3">Berkas</th>
                  <th class="py-2.5 px-3">Nilai</th>
                  <th class="py-2.5 px-3 text-right">Aksi</th>
                </tr>
              </thead>
              <tbody class="divide-y divide-neutral-100">
                {#each activeAssignment.submissions as sub}
                  <tr class="hover:bg-neutral-50/60">
                    <td class="py-3 px-3">
                      <div class="font-bold text-neutral-900">{sub.studentName}</div>
                      <div class="text-[10px] text-neutral-400">NIS: {sub.nis}</div>
                    </td>
                    <td class="py-3 px-3 text-neutral-600">{sub.submittedAt}</td>
                    <td class="py-3 px-3">
                      {#if sub.isLate}
                        <span class="inline-flex items-center gap-1 rounded-full bg-red-100 px-2 py-0.5 text-[10px] font-bold text-red-800">
                          <span class="size-1.5 rounded-full bg-red-600"></span>
                          Terlambat (Late)
                        </span>
                      {:else}
                        <span class="inline-flex items-center gap-1 rounded-full bg-emerald-100 px-2 py-0.5 text-[10px] font-bold text-emerald-800">
                          <span class="size-1.5 rounded-full bg-emerald-600"></span>
                          Tepat Waktu
                        </span>
                      {/if}
                    </td>
                    <td class="py-3 px-3">
                      <div class="flex items-center gap-1 text-blue-600 hover:underline cursor-pointer">
                        <svg class="size-3.5" fill="none" viewBox="0 0 24 24" stroke="currentColor">
                          <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M12 10v6m0 0l-3-3m3 3l3-3m2 8H7a2 2 0 01-2-2V5a2 2 0 012-2h5.586a1 1 0 01.707.293l5.414 5.414a1 1 0 01.293.707V19a2 2 0 01-2 2z" />
                        </svg>
                        <span class="truncate max-w-[120px]">{sub.fileName}</span>
                      </div>
                    </td>
                    <td class="py-3 px-3">
                      {#if sub.score !== undefined}
                        <span class="rounded bg-emerald-50 px-2 py-0.5 text-xs font-extrabold text-emerald-700 border border-emerald-200">
                          {sub.score} / 100
                        </span>
                      {:else}
                        <span class="text-neutral-400 italic">Belum dinilai</span>
                      {/if}
                    </td>
                    <td class="py-3 px-3 text-right">
                      <button
                        onclick={() => openGrading(sub)}
                        class="rounded-md bg-blue-50 border border-blue-200 px-2.5 py-1 text-xs font-semibold text-blue-700 hover:bg-blue-100 cursor-pointer"
                      >
                        {sub.score !== undefined ? 'Edit Nilai' : 'Beri Nilai'}
                      </button>
                    </td>
                  </tr>
                {/each}
              </tbody>
            </table>
          </div>
        </div>
      {/if}

      <!-- STUDENT VIEW: Submission Box -->
      {#if currentRole === 'student'}
        <div class="rounded-xl border border-neutral-200 bg-neutral-0 p-5 shadow-xs">
          <h4 class="text-sm font-bold text-neutral-900">Form Pengumpulan Berkas Jawaban</h4>
          <p class="text-xs text-neutral-500">Unggah berkas tugas Anda sebelum batas waktu berakhir</p>

          <div class="mt-4 rounded-xl border-2 border-dashed border-neutral-300 p-6 text-center bg-neutral-50/50">
            {#if studentFileUploaded}
              <div class="flex flex-col items-center">
                <div class="size-12 rounded-full bg-emerald-100 flex items-center justify-center text-emerald-700">
                  <svg class="size-6" fill="none" viewBox="0 0 24 24" stroke="currentColor">
                    <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M5 13l4 4L19 7" />
                  </svg>
                </div>
                <p class="mt-2 text-sm font-bold text-neutral-900">{studentUploadedFileName}</p>
                <p class="text-xs text-emerald-600 font-medium">Terkumpul tepat waktu pada 20 Sep 2026, 14:10 WIB</p>
                <div class="mt-3 flex gap-2">
                  <button
                    onclick={() => (studentFileUploaded = false)}
                    class="rounded-md border border-neutral-300 px-3 py-1 text-xs font-medium text-neutral-700 hover:bg-neutral-100 cursor-pointer"
                  >
                    Ganti Berkas
                  </button>
                </div>
              </div>
            {:else}
              <div class="flex flex-col items-center">
                <svg class="size-10 text-neutral-400" fill="none" viewBox="0 0 24 24" stroke="currentColor">
                  <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M7 16a4 4 0 01-.88-7.903A5 5 0 1115.9 6L16 6a5 5 0 011 9.9M15 13l-3-3m0 0l-3 3m3-3v12" />
                </svg>
                <p class="mt-2 text-xs font-semibold text-neutral-800">Seret berkas jawaban Anda atau klik tombol di bawah</p>
                <p class="text-[11px] text-neutral-400">Menerima format PDF, DOCX, ZIP (Maksimal 20 MB)</p>
                <button
                  onclick={() => (studentFileUploaded = true)}
                  class="mt-4 rounded-lg bg-blue-600 px-4 py-2 text-xs font-semibold text-white shadow-xs hover:bg-blue-700 cursor-pointer"
                >
                  Pilih Berkas & Kumpulkan Tugas
                </button>
              </div>
            {/if}
          </div>

          <!-- Feedback Guru jika sudah dinilai -->
          <div class="mt-4 rounded-lg bg-emerald-50/60 p-4 border border-emerald-200">
            <div class="flex items-center justify-between">
              <span class="text-xs font-bold text-emerald-900">Ulasan & Nilai Guru:</span>
              <span class="rounded bg-emerald-700 px-2 py-0.5 text-xs font-bold text-white">95 / 100</span>
            </div>
            <p class="mt-2 text-xs text-emerald-800 italic">
              "Langkah pengerjaan sangat terstruktur dan teliti. Pertahankan cara menulis penjabaran aljabar ini!"
            </p>
            <p class="mt-1 text-[10px] text-emerald-700">— Ratna Sari, M.Pd.</p>
          </div>
        </div>
      {/if}
    </div>
  </div>

  <!-- MODAL: Penilaian & Umpan Balik Guru (Grading & Feedback) -->
  {#if showGradingModal && selectedSubmission}
    <div class="fixed inset-0 z-50 flex items-center justify-center bg-black/45 dark:bg-black/75 p-4 backdrop-blur-xs dark:backdrop-blur-sm transition-colors duration-200">
      <div class="w-full max-w-lg rounded-2xl bg-neutral-0 p-6 shadow-xl animate-in fade-in zoom-in-95">
        <div class="flex items-center justify-between border-b border-neutral-100 pb-3">
          <div>
            <h3 class="text-base font-bold text-neutral-900">Penilaian Tugas Siswa</h3>
            <p class="text-xs text-neutral-500">{selectedSubmission.studentName} ({selectedSubmission.nis})</p>
          </div>
          <button
            onclick={() => (showGradingModal = false)}
            class="rounded-lg p-1 text-neutral-400 hover:bg-neutral-100 hover:text-neutral-600 cursor-pointer"
          >
            <svg class="size-5" fill="none" viewBox="0 0 24 24" stroke="currentColor">
              <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M6 18L18 6M6 6l12 12" />
            </svg>
          </button>
        </div>

        <div class="mt-4 space-y-4">
          <!-- Submission metadata -->
          <div class="flex items-center justify-between rounded-lg bg-neutral-50 p-3 border border-neutral-100 text-xs">
            <div>
              <span class="text-neutral-500">Berkas:</span>
              <span class="font-bold text-blue-600 ml-1">{selectedSubmission.fileName}</span>
            </div>
            {#if selectedSubmission.isLate}
              <span class="rounded bg-red-100 px-2 py-0.5 font-bold text-red-700 text-[10px]">Terlambat</span>
            {:else}
              <span class="rounded bg-emerald-100 px-2 py-0.5 font-bold text-emerald-700 text-[10px]">Tepat Waktu</span>
            {/if}
          </div>

          <div>
            <label class="block text-xs font-semibold text-neutral-700">Skor / Nilai (Maks 100)</label>
            <input
              type="number"
              min="0"
              max="100"
              bind:value={gradingScore}
              class="mt-1 w-full rounded-lg border border-neutral-200 px-3 py-2 text-sm text-neutral-900 font-bold focus:border-blue-500 focus:outline-hidden"
            />
          </div>

          <div>
            <label class="block text-xs font-semibold text-neutral-700">Umpan Balik Guru (Feedback) & Catatan Perbaikan</label>
            <textarea
              bind:value={gradingFeedback}
              rows={4}
              placeholder="Berikan apresiasi atau jelaskan nomor soal yang keliru agar siswa dan orang tua memahami evaluasinya..."
              class="mt-1 w-full rounded-lg border border-neutral-200 px-3 py-2 text-xs text-neutral-900 focus:border-blue-500 focus:outline-hidden"
            ></textarea>
          </div>
        </div>

        <div class="mt-6 flex justify-end gap-2 border-t border-neutral-100 pt-4">
          <button
            onclick={() => (showGradingModal = false)}
            class="rounded-lg border border-neutral-200 px-4 py-2 text-xs font-medium text-neutral-700 hover:bg-neutral-50 cursor-pointer"
          >
            Batal
          </button>
          <button
            onclick={saveGrade}
            class="rounded-lg bg-emerald-600 px-4 py-2 text-xs font-semibold text-white hover:bg-emerald-700 cursor-pointer"
          >
            Simpan Nilai & Kirim Feedback
          </button>
        </div>
      </div>
    </div>
  {/if}

  <!-- MODAL: Buat Tugas Baru (Guru) -->
  {#if showCreateModal}
    <div class="fixed inset-0 z-50 flex items-center justify-center bg-black/45 dark:bg-black/75 p-4 backdrop-blur-xs dark:backdrop-blur-sm transition-colors duration-200">
      <div class="w-full max-w-lg rounded-2xl bg-neutral-0 p-6 shadow-xl animate-in fade-in zoom-in-95">
        <div class="flex items-center justify-between border-b border-neutral-100 pb-3">
          <h3 class="text-base font-bold text-neutral-900">Buat Tugas / Penugasan Baru</h3>
          <button
            onclick={() => (showCreateModal = false)}
            class="rounded-lg p-1 text-neutral-400 hover:bg-neutral-100 hover:text-neutral-600 cursor-pointer"
          >
            <svg class="size-5" fill="none" viewBox="0 0 24 24" stroke="currentColor">
              <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M6 18L18 6M6 6l12 12" />
            </svg>
          </button>
        </div>

        <div class="mt-4 space-y-4">
          <div class="grid grid-cols-3 gap-3">
            <div class="col-span-1">
              <label class="block text-xs font-semibold text-neutral-700">Pertemuan Sesi</label>
              <select
                bind:value={formSession}
                class="mt-1 w-full rounded-lg border border-neutral-200 px-3 py-2 text-sm text-neutral-900 focus:border-blue-500 focus:outline-hidden"
              >
                {#each Array.from({ length: 16 }, (_, i) => i + 1) as s}
                  <option value={s}>Sesi #{s}</option>
                {/each}
              </select>
            </div>
            <div class="col-span-2">
              <label class="block text-xs font-semibold text-neutral-700">Judul Tugas</label>
              <input
                type="text"
                bind:value={formTitle}
                placeholder="Contoh: Tugas Mandiri 04 - Pemodelan PLSV"
                class="mt-1 w-full rounded-lg border border-neutral-200 px-3 py-2 text-sm text-neutral-900 focus:border-blue-500 focus:outline-hidden"
              />
            </div>
          </div>

          <div class="grid grid-cols-2 gap-3">
            <div>
              <label class="block text-xs font-semibold text-neutral-700">Batas Waktu (Due Date)</label>
              <input
                type="datetime-local"
                bind:value={formDueDate}
                class="mt-1 w-full rounded-lg border border-neutral-200 px-3 py-2 text-xs text-neutral-900 focus:border-blue-500 focus:outline-hidden"
              />
            </div>
            <div>
              <label class="block text-xs font-semibold text-neutral-700">Nilai Maksimal</label>
              <input
                type="number"
                bind:value={formMaxScore}
                class="mt-1 w-full rounded-lg border border-neutral-200 px-3 py-2 text-sm text-neutral-900 focus:border-blue-500 focus:outline-hidden"
              />
            </div>
          </div>

          <div>
            <label class="block text-xs font-semibold text-neutral-700">Petunjuk & Instruksi Pengerjaan</label>
            <textarea
              bind:value={formInstructions}
              rows={3}
              placeholder="Tuliskan petunjuk pengerjaan, format berkas yang diterima, dan ketentuan lainnya..."
              class="mt-1 w-full rounded-lg border border-neutral-200 px-3 py-2 text-xs text-neutral-900 focus:border-blue-500 focus:outline-hidden"
            ></textarea>
          </div>

          <div class="rounded-lg border border-neutral-200 bg-neutral-50 p-3">
            <label class="flex items-center gap-2 cursor-pointer">
              <input
                type="checkbox"
                bind:checked={formAllowLate}
                class="rounded border-neutral-300 text-blue-600 focus:ring-blue-500"
              />
              <span class="text-xs font-medium text-neutral-800">
                Izinkan Pengumpulan Terlambat (Late Submission)
              </span>
            </label>
            <p class="text-[10px] text-neutral-500 mt-1 pl-6">
              Siswa tetap dapat mengirim jawaban setelah deadline, namun akan ditandai dengan badge "Terlambat".
            </p>
          </div>
        </div>

        <div class="mt-6 flex justify-end gap-2 border-t border-neutral-100 pt-4">
          <button
            onclick={() => (showCreateModal = false)}
            class="rounded-lg border border-neutral-200 px-4 py-2 text-xs font-medium text-neutral-700 hover:bg-neutral-50 cursor-pointer"
          >
            Batal
          </button>
          <button
            onclick={handleCreateAssignment}
            class="rounded-lg bg-blue-600 px-4 py-2 text-xs font-semibold text-white hover:bg-blue-700 cursor-pointer"
          >
            Terbitkan Tugas
          </button>
        </div>
      </div>
    </div>
  {/if}
</div>
