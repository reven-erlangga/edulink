<!--
  COMPONENT · SyllabusTimeline (Svelte 5 Runes)
  Perencanaan Kurikulum & Silabus (CP / ATP / RPP ringkas & Sesi 1 s.d. 16)
-->
<script lang="ts">
  import type { CourseSyllabus, SyllabusSession } from '@/lib/mock/academic-lms';
  import { pageStrings } from '@/lib/i18n';

  interface Props {
    syllabus: CourseSyllabus;
    isTeacher?: boolean;
    /** Bahasa UI komponen ('id' default — seluruh label dari kamus ini). */
    locale?: 'id' | 'en';
  }

  let { syllabus, isTeacher = true, locale = 'id' }: Props = $props();

  const STR = $derived(pageStrings(locale, 'comp-syllabus-timeline'));

  let activeTab = $state<'all' | 'part1' | 'part2'>('all');
  let selectedSession = $state<SyllabusSession | null>(null);
  let showEditModal = $state(false);

  // Editable session state in modal
  let formSessionNumber = $state<number>(1);
  let formTitle = $state<string>('');
  let formTargetCompetency = $state<string>('');
  let formLearningPlan = $state<string>('');
  let formDatePlanned = $state<string>('');
  let formStatus = $state<'completed' | 'ongoing' | 'planned'>('planned');

  // Local sessions list reactive
  let sessions = $state<SyllabusSession[]>([...syllabus.sessions]);

  const filteredSessions = $derived(
    sessions.filter((s) => {
      if (activeTab === 'part1') return s.sessionNumber <= 8;
      if (activeTab === 'part2') return s.sessionNumber > 8;
      return true;
    })
  );

  const completedCount = $derived(sessions.filter((s) => s.status === 'completed').length);
  const progressPercent = $derived(Math.round((completedCount / sessions.length) * 100));

  function openEdit(session: SyllabusSession) {
    formSessionNumber = session.sessionNumber;
    formTitle = session.title;
    formTargetCompetency = session.targetCompetency;
    formLearningPlan = session.learningPlan;
    formDatePlanned = session.datePlanned;
    formStatus = session.status;
    showEditModal = true;
  }

  function saveSession() {
    sessions = sessions.map((s) => {
      if (s.sessionNumber === formSessionNumber) {
        return {
          ...s,
          title: formTitle,
          targetCompetency: formTargetCompetency,
          learningPlan: formLearningPlan,
          datePlanned: formDatePlanned,
          status: formStatus,
        };
      }
      return s;
    });
    showEditModal = false;
  }
</script>

<div class="space-y-6">
  <!-- Card Capaian Pembelajaran (CP) & ATP -->
  <div class="rounded-xl border border-neutral-200 bg-neutral-0 p-5 shadow-xs">
    <div class="flex flex-col gap-4 md:flex-row md:items-start md:justify-between">
      <div class="space-y-2">
        <div class="inline-flex items-center gap-2 rounded-md bg-blue-50 px-2.5 py-1 text-xs font-semibold text-blue-700">
          <span>{syllabus.gradeLevel}</span>
          <span>•</span>
          <span>{syllabus.semester}</span>
        </div>
        <h2 class="text-xl font-bold text-neutral-900">{syllabus.courseName}</h2>
        <p class="text-xs text-neutral-500">{STR.codeLabel} {syllabus.subjectCode} · {STR.teacherLabel} {syllabus.teacherName}</p>
      </div>

      <!-- Progress KBM -->
      <div class="flex flex-col items-start rounded-lg bg-neutral-50 p-3 md:items-end">
        <span class="text-xs font-medium text-neutral-500">{STR.progressTitle}</span>
        <div class="mt-1 flex items-center gap-2">
          <span class="text-lg font-bold text-neutral-900">{completedCount} / {sessions.length} {STR.sessionsSuffix}</span>
          <span class="rounded-full bg-emerald-100 px-2 py-0.5 text-xs font-bold text-emerald-800">{progressPercent}%</span>
        </div>
        <div class="mt-2 h-1.5 w-36 rounded-full bg-neutral-200 overflow-hidden">
          <div class="h-full bg-emerald-600 transition-all duration-300" style={`width: ${progressPercent}%`}></div>
        </div>
      </div>
    </div>

    <!-- CP & ATP Box -->
    <div class="mt-5 grid grid-cols-1 gap-4 border-t border-neutral-100 pt-4 md:grid-cols-2">
      <div class="rounded-lg bg-neutral-50/70 p-3.5 border border-neutral-200/60">
        <div class="flex items-center gap-2 text-xs font-bold uppercase tracking-wider text-neutral-700">
          <svg class="size-4 text-blue-600" fill="none" viewBox="0 0 24 24" stroke="currentColor">
            <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M9 12l2 2 4-4m6 2a9 9 0 11-18 0 9 9 0 0118 0z" />
          </svg>
          {STR.cpTitle}
        </div>
        <p class="mt-1.5 text-xs leading-relaxed text-neutral-600">{syllabus.cpDescription}</p>
      </div>

      <div class="rounded-lg bg-neutral-50/70 p-3.5 border border-neutral-200/60">
        <div class="flex items-center gap-2 text-xs font-bold uppercase tracking-wider text-neutral-700">
          <svg class="size-4 text-emerald-600" fill="none" viewBox="0 0 24 24" stroke="currentColor">
            <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M13 10V3L4 14h7v7l9-11h-7z" />
          </svg>
          {STR.atpTitle}
        </div>
        <p class="mt-1.5 text-xs leading-relaxed text-neutral-600">{syllabus.atpSummary}</p>
      </div>
    </div>
  </div>

  <!-- Filter & Sub-Nav 16 Sesi -->
  <div class="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between border-b border-neutral-200 pb-3">
    <div class="inline-flex rounded-lg bg-neutral-100 p-1">
      <button
        onclick={() => (activeTab = 'all')}
        class={`rounded-md px-3 py-1.5 text-xs font-medium transition-colors ${
          activeTab === 'all' ? 'bg-neutral-0 text-neutral-900 shadow-xs' : 'text-neutral-600 hover:text-neutral-900'
        }`}
      >
        {STR.tabAll}
      </button>
      <button
        onclick={() => (activeTab = 'part1')}
        class={`rounded-md px-3 py-1.5 text-xs font-medium transition-colors ${
          activeTab === 'part1' ? 'bg-neutral-0 text-neutral-900 shadow-xs' : 'text-neutral-600 hover:text-neutral-900'
        }`}
      >
        {STR.tabPart1}
      </button>
      <button
        onclick={() => (activeTab = 'part2')}
        class={`rounded-md px-3 py-1.5 text-xs font-medium transition-colors ${
          activeTab === 'part2' ? 'bg-neutral-0 text-neutral-900 shadow-xs' : 'text-neutral-600 hover:text-neutral-900'
        }`}
      >
        {STR.tabPart2}
      </button>
    </div>

    <div class="flex items-center gap-2 text-xs text-neutral-500">
      <span class="inline-flex items-center gap-1.5"><span class="size-2 rounded-full bg-emerald-500"></span> {STR.legendCompleted}</span>
      <span class="inline-flex items-center gap-1.5"><span class="size-2 rounded-full bg-blue-500"></span> {STR.legendOngoing}</span>
      <span class="inline-flex items-center gap-1.5"><span class="size-2 rounded-full bg-neutral-300"></span> {STR.legendPlanned}</span>
    </div>
  </div>

  <!-- Grid Sesi 1 s.d. 16 -->
  <div class="grid grid-cols-1 gap-4 md:grid-cols-2">
    {#each filteredSessions as session}
      <div
        class={`group relative rounded-xl border p-4 transition-all hover:shadow-md ${
          session.status === 'completed'
            ? 'border-emerald-200 bg-emerald-50/20'
            : session.status === 'ongoing'
            ? 'border-blue-300 bg-blue-50/30 ring-1 ring-blue-300'
            : 'border-neutral-200 bg-neutral-0'
        }`}
      >
        <div class="flex items-start justify-between gap-3">
          <div class="flex items-center gap-2">
            <span
              class={`flex size-8 shrink-0 items-center justify-center rounded-lg text-xs font-bold ${
                session.status === 'completed'
                  ? 'bg-emerald-600 text-white'
                  : session.status === 'ongoing'
                  ? 'bg-blue-600 text-white'
                  : 'bg-neutral-100 text-neutral-700'
              }`}
            >
              #{session.sessionNumber}
            </span>
            <div>
              <span class="text-[11px] font-medium text-neutral-500">
                {session.datePlanned} · {session.durationMinutes} {STR.minutesSuffix}
              </span>
              <h3 class="text-sm font-semibold text-neutral-900 line-clamp-1 group-hover:text-blue-600">
                {session.title}
              </h3>
            </div>
          </div>

          <!-- Status Badge -->
          <span
            class={`shrink-0 rounded-full px-2 py-0.5 text-[11px] font-semibold ${
              session.status === 'completed'
                ? 'bg-emerald-100 text-emerald-800'
                : session.status === 'ongoing'
                ? 'bg-blue-100 text-blue-800'
                : 'bg-neutral-100 text-neutral-600'
            }`}
          >
            {session.status === 'completed' ? STR.badgeCompleted : session.status === 'ongoing' ? STR.badgeOngoing : STR.badgePlanned}
          </span>
        </div>

        <!-- Detail Target & RPP -->
        <div class="mt-3 space-y-1.5 text-xs text-neutral-600">
          <div class="rounded-md bg-neutral-100/70 p-2 border border-neutral-200">
            <span class="font-medium text-neutral-800">{STR.targetLabel}</span> {session.targetCompetency}
          </div>
          <div class="text-[11px] text-neutral-500">
            <span class="font-medium text-neutral-700">{STR.planLabel}</span> {session.learningPlan}
          </div>
        </div>

        <!-- Footer Actions -->
        <div class="mt-4 flex items-center justify-between border-t border-neutral-100 pt-3 text-xs">
          <div class="flex items-center gap-3 text-neutral-500">
            <span class="inline-flex items-center gap-1">
              <svg class="size-3.5" fill="none" viewBox="0 0 24 24" stroke="currentColor">
                <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M12 6.253v13m0-13C10.832 5.477 9.246 5 7.5 5S4.168 5.477 3 6.253v13C4.168 18.477 5.754 18 7.5 18s3.332.477 4.5 1.253m0-13C13.168 5.477 14.754 5 16.5 5c1.747 0 3.332.477 4.5 1.253v13C19.832 18.477 18.247 18 16.5 18c-1.746 0-3.332.477-4.5 1.253" />
              </svg>
              {session.materialsCount} {STR.materialsSuffix}
            </span>
            {#if session.hasAssignment}
              <span class="inline-flex items-center gap-1 text-amber-600 font-medium">
                <svg class="size-3.5" fill="none" viewBox="0 0 24 24" stroke="currentColor">
                  <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M9 5H7a2 2 0 00-2 2v12a2 2 0 002 2h10a2 2 0 002-2V7a2 2 0 00-2-2h-2M9 5a2 2 0 002 2h2a2 2 0 002-2M9 5a2 2 0 012-2h2a2 2 0 012 2" />
                </svg>
                {STR.hasAssignment}
              </span>
            {/if}
          </div>

          {#if isTeacher}
            <button
              onclick={() => openEdit(session)}
              class="inline-flex items-center gap-1 rounded-md px-2 py-1 text-xs font-medium text-neutral-600 hover:bg-neutral-100 hover:text-neutral-900 cursor-pointer"
            >
              <svg class="size-3.5" fill="none" viewBox="0 0 24 24" stroke="currentColor">
                <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M15.232 5.232l3.536 3.536m-2.036-5.036a2.5 2.5 0 113.536 3.536L6.5 21.036H3v-3.572L16.732 3.732z" />
              </svg>
              {STR.editRpp}
            </button>
          {/if}
        </div>
      </div>
    {/each}
  </div>

  <!-- Modal Edit RPP & Pertemuan -->
  {#if showEditModal}
    <div class="fixed inset-0 z-50 flex items-center justify-center bg-black/45 dark:bg-black/75 p-4 backdrop-blur-xs dark:backdrop-blur-sm transition-colors duration-200">
      <div class="w-full max-w-lg rounded-2xl bg-neutral-0 p-6 shadow-xl animate-in fade-in zoom-in-95">
        <div class="flex items-center justify-between border-b border-neutral-100 pb-3">
          <h3 class="text-base font-bold text-neutral-900">{STR.editSessionPrefix} #{formSessionNumber}</h3>
          <button
            onclick={() => (showEditModal = false)}
            class="rounded-lg p-1 text-neutral-400 hover:bg-neutral-100 hover:text-neutral-600 cursor-pointer"
          >
            <svg class="size-5" fill="none" viewBox="0 0 24 24" stroke="currentColor">
              <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M6 18L18 6M6 6l12 12" />
            </svg>
          </button>
        </div>

        <div class="mt-4 space-y-4">
          <div>
            <label class="block text-xs font-semibold text-neutral-700">{STR.fieldSessionTopic}</label>
            <input
              type="text"
              bind:value={formTitle}
              class="mt-1 w-full rounded-lg border border-neutral-200 px-3 py-2 text-sm text-neutral-900 focus:border-blue-500 focus:outline-hidden"
            />
          </div>

          <div>
            <label class="block text-xs font-semibold text-neutral-700">{STR.fieldTarget}</label>
            <textarea
              bind:value={formTargetCompetency}
              rows={2}
              class="mt-1 w-full rounded-lg border border-neutral-200 px-3 py-2 text-sm text-neutral-900 focus:border-blue-500 focus:outline-hidden"
            ></textarea>
          </div>

          <div>
            <label class="block text-xs font-semibold text-neutral-700">{STR.fieldPlan}</label>
            <textarea
              bind:value={formLearningPlan}
              rows={3}
              class="mt-1 w-full rounded-lg border border-neutral-200 px-3 py-2 text-sm text-neutral-900 focus:border-blue-500 focus:outline-hidden"
            ></textarea>
          </div>

          <div class="grid grid-cols-2 gap-3">
            <div>
              <label class="block text-xs font-semibold text-neutral-700">{STR.fieldDate}</label>
              <input
                type="date"
                bind:value={formDatePlanned}
                class="mt-1 w-full rounded-lg border border-neutral-200 px-3 py-2 text-sm text-neutral-900 focus:border-blue-500 focus:outline-hidden"
              />
            </div>
            <div>
              <label class="block text-xs font-semibold text-neutral-700">{STR.fieldStatus}</label>
              <select
                bind:value={formStatus}
                class="mt-1 w-full rounded-lg border border-neutral-200 px-3 py-2 text-sm text-neutral-900 focus:border-blue-500 focus:outline-hidden"
              >
                <option value="planned">{STR.legendPlanned}</option>
                <option value="ongoing">{STR.optOngoing}</option>
                <option value="completed">{STR.legendCompleted}</option>
              </select>
            </div>
          </div>
        </div>

        <div class="mt-6 flex justify-end gap-2 border-t border-neutral-100 pt-4">
          <button
            onclick={() => (showEditModal = false)}
            class="rounded-lg border border-neutral-200 px-4 py-2 text-xs font-medium text-neutral-700 hover:bg-neutral-50 cursor-pointer"
          >
            {STR.cancel}
          </button>
          <button
            onclick={saveSession}
            class="rounded-lg bg-blue-600 px-4 py-2 text-xs font-semibold text-white hover:bg-blue-700 cursor-pointer"
          >
            {STR.saveChanges}
          </button>
        </div>
      </div>
    </div>
  {/if}
</div>
