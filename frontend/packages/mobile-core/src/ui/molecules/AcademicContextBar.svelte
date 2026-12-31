<!--
  COMPONENT · AcademicContextBar (molecule reusable)
  Pemilih konteks akademik: sekolah · tahun ajaran · semester.
  Semua opsi berasal dari server (bukan daftar hardcode); perubahan diteruskan
  ke halaman untuk refetch data terfilter server-side.
-->
<script lang="ts">
  import type { AcademicContextSelection, AcademicContextView } from '../../academic-context';

  interface Option {
    id: string;
    name: string;
    isActive?: boolean;
  }

  interface Props {
    schools: Option[];
    years: Option[];
    semesters: Option[];
    context: AcademicContextView | null;
    labels: { school: string; year: string; semester: string };
    disabled?: boolean;
    variant?: 'dash' | 'page';
    onSelect?: (patch: AcademicContextSelection) => void;
  }

  let {
    schools,
    years,
    semesters,
    context,
    labels,
    disabled = false,
    variant = 'dash',
    onSelect = undefined,
  }: Props = $props();

  function pickSchool(event: Event): void {
    const value = (event.currentTarget as HTMLSelectElement).value;
    if (value) onSelect?.({ schoolId: value });
  }

  function pickYear(event: Event): void {
    const value = (event.currentTarget as HTMLSelectElement).value;
    if (value) onSelect?.({ academicYearId: value });
  }

  function pickSemester(event: Event): void {
    const value = (event.currentTarget as HTMLSelectElement).value;
    if (value) onSelect?.({ semesterId: value });
  }
</script>

{#if context}
  <div class="dash-context" class:ctx-bar-page={variant === 'page'}>
    {#if schools.length > 1}
      <span class="dash-context-chip">
        <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" aria-hidden="true"><path d="M3 21h18M5 21V7l7-4 7 4v14"/></svg>
        <select class="dash-select" aria-label={labels.school} value={context.schoolId} {disabled} onchange={pickSchool}>
          {#each schools as s (s.id)}<option value={s.id}>{s.name}</option>{/each}
        </select>
      </span>
    {:else if context.schoolName}
      <span class="dash-context-chip">
        <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" aria-hidden="true"><path d="M3 21h18M5 21V7l7-4 7 4v14"/></svg>
        {context.schoolName}
      </span>
    {/if}

    {#if years.length > 1}
      <span class="dash-context-chip">
        <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" aria-hidden="true"><rect x="3" y="5" width="18" height="16" rx="2"/><path d="M8 3v4M16 3v4M3 10h18"/></svg>
        <select class="dash-select" aria-label={labels.year} value={context.academicYearId ?? ''} {disabled} onchange={pickYear}>
          {#each years as y (y.id)}<option value={y.id}>{y.name}</option>{/each}
        </select>
      </span>
    {:else if context.academicYearName}
      <span class="dash-context-chip">
        <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" aria-hidden="true"><rect x="3" y="5" width="18" height="16" rx="2"/><path d="M8 3v4M16 3v4M3 10h18"/></svg>
        {context.academicYearName}
      </span>
    {/if}

    {#if semesters.length > 1}
      <span class="dash-context-chip">
        <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" aria-hidden="true"><path d="M4 5h16v14H4zM8 3v4M16 3v4M4 10h16"/></svg>
        <select class="dash-select" aria-label={labels.semester} value={context.semesterId ?? ''} {disabled} onchange={pickSemester}>
          {#each semesters as sem (sem.id)}<option value={sem.id}>{sem.name}</option>{/each}
        </select>
      </span>
    {:else if context.semesterName}
      <span class="dash-context-chip">
        <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" aria-hidden="true"><path d="M4 5h16v14H4zM8 3v4M16 3v4M4 10h16"/></svg>
        {context.academicYearName ? `${context.academicYearName} · ${context.semesterName}` : context.semesterName}
      </span>
    {/if}
  </div>
{/if}
