<script lang="ts">
  import { onMount } from 'svelte';
  import { Page } from 'framework7-svelte';
  import { clearCache } from '@edulink/mobile-core';
  import PageHeader from '@edulink/mobile-core/ui/molecules/PageHeader.svelte';
  import LoadError from '@edulink/mobile-core/ui/molecules/LoadError.svelte';
  import {
    createAcademicYear, createClass, createSemester, createSubject, createTimetableSlot,
    deleteClass, deleteTimetableSlot, getAcademicYears, getClasses, getMe, getSemesters,
    getSubjects, getTeacherDirectory, getTimetableSlots, updateClass, updateSubject,
    dayLabel, type AcademicYear, type ClassItem, type Semester, type SlotItem, type Subject,
    type TeacherDirectoryItem,
  } from '../lib/data';
  import { t } from '../lib/i18n.svelte';

  let years = $state<AcademicYear[]>([]);
  let semesters = $state<Semester[]>([]);
  let classes = $state<ClassItem[]>([]);
  let subjects = $state<Subject[]>([]);
  let slots = $state<SlotItem[]>([]);
  let teachers = $state<TeacherDirectoryItem[]>([]);
  let myUserId = $state('');
  let loaded = $state(false);
  let failed = $state(false);
  let busy = $state(false);
  let msg = $state('');
  let msgKind = $state<'ok' | 'err'>('ok');

  // Tahun ajaran & semester
  let ayName = $state('');
  let ayActive = $state(false);
  let semYearId = $state('');
  let semName = $state('');
  let semActive = $state(false);

  // Kelas
  let cName = $state('');
  let cYearId = $state('');
  let cCapacity = $state('32');
  let cHomeroom = $state('');
  let editClassId = $state('');
  let editClassName = $state('');
  let editClassCap = $state('');
  let editHomeroom = $state('');

  // Mapel
  let sCode = $state('');
  let sName = $state('');

  // Slot jadwal
  let slotClassId = $state('');
  let slotDay = $state('0');
  let slotStart = $state('07:00');
  let slotEnd = $state('08:30');
  let slotSubjectId = $state('');
  let slotTeacherId = $state('');
  let slotRoom = $state('');

  const yearName = (id: string) => years.find((y) => y.id === id)?.name ?? '—';
  const classSlots = $derived(slots.filter((s) => s.classId === slotClassId));

  async function loadSemesters(yearId: string): Promise<void> {
    semesters = yearId ? await getSemesters(yearId).catch(() => []) : [];
  }

  async function load(): Promise<void> {
    failed = false;
    loaded = false;
    try {
      const [me, yr, cls, sub, td] = await Promise.all([
        getMe().catch(() => null),
        getAcademicYears(),
        getClasses(),
        getSubjects().catch(() => [] as Subject[]),
        getTeacherDirectory().catch(() => [] as TeacherDirectoryItem[]),
      ]);
      myUserId = me?.userId ?? '';
      years = yr;
      classes = cls;
      subjects = sub;
      teachers = td;
      if (!semYearId) semYearId = years.find((y) => y.isActive)?.id ?? years[0]?.id ?? '';
      if (!cYearId) cYearId = years.find((y) => y.isActive)?.id ?? years[0]?.id ?? '';
      if (!slotClassId) slotClassId = classes[0]?.id ?? '';
      if (!slotTeacherId) slotTeacherId = myUserId;
      slots = await getTimetableSlots().catch(() => []);
      await loadSemesters(semYearId);
    } catch {
      failed = true;
    }
    loaded = true;
  }

  function done(noticeKey: string): void {
    msg = t(noticeKey);
    msgKind = 'ok';
  }
  function fail(e: unknown): void {
    msg = e instanceof Error && e.message ? e.message : t('master.err_save');
    msgKind = 'err';
  }

  async function addYear(): Promise<void> {
    if (!ayName.trim()) { msg = t('master.err_required'); msgKind = 'err'; return; }
    busy = true;
    try { await createAcademicYear(ayName.trim(), ayActive); ayName = ''; ayActive = false; done('master.notice_year'); await load(); }
    catch (e) { fail(e); }
    busy = false;
  }

  async function addSemester(): Promise<void> {
    if (!semYearId || !semName.trim()) { msg = t('master.err_required'); msgKind = 'err'; return; }
    busy = true;
    try { await createSemester(semYearId, semName.trim(), semActive); semName = ''; semActive = false; done('master.notice_semester'); await loadSemesters(semYearId); }
    catch (e) { fail(e); }
    busy = false;
  }

  async function addClass(): Promise<void> {
    if (!cName.trim() || !cYearId) { msg = t('master.err_required'); msgKind = 'err'; return; }
    busy = true;
    try {
      await createClass({ name: cName.trim(), academicYearId: cYearId, capacity: Number(cCapacity) || 32, homeroomTeacherId: cHomeroom || null });
      cName = ''; done('master.notice_class'); clearCache('classes'); await load();
    } catch (e) { fail(e); }
    busy = false;
  }

  function pickEditClass(id: string): void {
    editClassId = id;
    const c = classes.find((x) => x.id === id);
    editClassName = c?.name ?? '';
    editClassCap = String(c?.capacity ?? '');
    editHomeroom = '';
  }

  async function saveClass(): Promise<void> {
    if (!editClassId) return;
    busy = true;
    try {
      await updateClass({
        classId: editClassId, name: editClassName.trim() || undefined,
        capacity: editClassCap ? Number(editClassCap) : undefined,
        homeroomTeacherId: editHomeroom ? editHomeroom : null,
      });
      done('master.notice_class'); clearCache('classes'); await load();
    } catch (e) { fail(e); }
    busy = false;
  }

  async function removeClass(): Promise<void> {
    if (!editClassId || !window.confirm(t('master.delete_confirm'))) return;
    busy = true;
    try { await deleteClass(editClassId); editClassId = ''; done('master.notice_class_deleted'); clearCache('classes'); await load(); }
    catch (e) { fail(e); }
    busy = false;
  }

  async function addSubject(): Promise<void> {
    if (!sCode.trim() || !sName.trim()) { msg = t('master.err_required'); msgKind = 'err'; return; }
    busy = true;
    try { await createSubject(sCode.trim(), sName.trim()); sCode = ''; sName = ''; done('master.notice_subject'); await load(); }
    catch (e) { fail(e); }
    busy = false;
  }

  async function setSubjectActive(s: Subject, active: boolean): Promise<void> {
    busy = true;
    try { await updateSubject({ subjectId: s.id, isActive: active }); done('master.notice_subject'); await load(); }
    catch (e) { fail(e); }
    busy = false;
  }

  async function addSlot(): Promise<void> {
    if (!slotClassId || !slotStart || !slotEnd) { msg = t('master.err_required'); msgKind = 'err'; return; }
    busy = true;
    try {
      await createTimetableSlot({
        classId: slotClassId, dayOfWeek: Number(slotDay), startTime: slotStart, endTime: slotEnd,
        subjectId: slotSubjectId || null, teacherId: slotTeacherId || null, room: slotRoom.trim() || null,
      });
      slotRoom = ''; done('master.notice_slot'); clearCache('timetable'); await load();
    } catch (e) { fail(e); }
    busy = false;
  }

  async function removeSlot(id: string): Promise<void> {
    busy = true;
    try { await deleteTimetableSlot(id); done('master.notice_slot_deleted'); clearCache('timetable'); await load(); }
    catch (e) { fail(e); }
    busy = false;
  }

  const subjectName = (id: string | null) => (id ? subjects.find((s) => s.id === id)?.name ?? '' : '');
  const teacherName = (id: string | null) => (id ? teachers.find((x) => x.userId === id)?.fullName ?? '' : '');

  onMount(() => void load());
</script>

<Page>
  <PageHeader title={t('master.title')} subtitle={t('master.subtitle')} backHref="/" />
  <div style="padding-bottom:132px">
    {#if failed}<LoadError message={t('master.err_load')} onRetry={load} />{/if}
    {#if !loaded && !failed}
      <div aria-busy="true" style="display:grid;gap:12px;margin:16px">
        <div class="edu-skeleton" style="height:92px"></div>
        <div class="edu-skeleton" style="height:92px"></div>
        <div class="edu-skeleton" style="height:92px"></div>
      </div>
    {/if}
    {#if msg}
      <div class="edu-banner {msgKind === 'err' ? 'edu-banner-error' : 'edu-banner-ok'}" role="status">
        <span class="edu-banner-dot" aria-hidden="true"></span><span>{msg}</span>
      </div>
    {/if}

    <h2 class="page-section">{t('master.section_year')}</h2>
    <div class="inline-form">
      <div class="list-gap" style="padding:0">
        {#each years as y (y.id)}
          <div class="edu-card" style="display:flex;justify-content:space-between;align-items:center">
            <span>{y.name}</span>
            {#if y.isActive}<span class="dash-chip dash-chip-success">{t('master.active')}</span>{/if}
          </div>
        {/each}
      </div>
      <label class="edu-field-label">{t('master.name')}
        <input class="edu-field" type="text" bind:value={ayName} placeholder="2026/2027" />
      </label>
      <label style="display:flex;align-items:center;gap:8px;font-size:13px;font-weight:600;color:var(--edu-ink)">
        <input type="checkbox" bind:checked={ayActive} /> {t('master.active')}
      </label>
      <div class="form-actions">
        <button type="button" class="edu-btn-primary" disabled={busy} onclick={() => void addYear()}>{t('master.create_year')}</button>
      </div>

      <div class="edu-field-label"><span class="edu-field-label-text">{t('master.year')}</span>
        <select aria-label={t('master.year')} class="edu-field" bind:value={semYearId} onchange={(e: Event) => void loadSemesters((e.target as HTMLSelectElement).value)}>
          {#each years as y (y.id)}<option value={y.id}>{y.name}</option>{/each}
        </select>
      </div>
      {#if semesters.length > 0}
        <p class="muted-note">{semesters.map((s) => s.name + (s.isActive ? ' ✓' : '')).join(' · ')}</p>
      {/if}
      <label class="edu-field-label">{t('master.semester')}
        <input class="edu-field" type="text" bind:value={semName} placeholder={t('master.semester_name_ph')} />
      </label>
      <label style="display:flex;align-items:center;gap:8px;font-size:13px;font-weight:600;color:var(--edu-ink)">
        <input type="checkbox" bind:checked={semActive} /> {t('master.active')}
      </label>
      <div class="form-actions">
        <button type="button" class="edu-btn-primary" disabled={busy} onclick={() => void addSemester()}>{t('master.create_semester')}</button>
      </div>
    </div>

    <h2 class="page-section">{t('master.section_class')}</h2>
    <div class="inline-form">
      <label class="edu-field-label">{t('master.name')}
        <input class="edu-field" type="text" bind:value={cName} placeholder={t('master.class_name_ph')} />
      </label>
      <div class="edu-field-label"><span class="edu-field-label-text">{t('master.year')}</span>
        <select aria-label={t('master.year')} class="edu-field" bind:value={cYearId}>
          {#each years as y (y.id)}<option value={y.id}>{y.name}</option>{/each}
        </select>
      </div>
      <div class="inline-form-row">
        <label class="edu-field-label">{t('master.capacity')}
          <input class="edu-field" type="number" min="1" max="200" bind:value={cCapacity} />
        </label>
        <div class="edu-field-label"><span class="edu-field-label-text">{t('master.homeroom')}</span>
          <select aria-label={t('master.homeroom')} class="edu-field" bind:value={cHomeroom}>
            <option value="">{t('master.none')}</option>
            {#each teachers as tc (tc.id)}<option value={tc.userId}>{tc.fullName}</option>{/each}
          </select>
        </div>
      </div>
      <div class="form-actions">
        <button type="button" class="edu-btn-primary" disabled={busy} onclick={() => void addClass()}>{t('master.create_class')}</button>
      </div>

      <div class="edu-field-label"><span class="edu-field-label-text">{t('master.section_class')}</span>
        <select aria-label={t('master.section_class')} class="edu-field" value={editClassId} onchange={(e: Event) => pickEditClass((e.target as HTMLSelectElement).value)}>
          <option value="">{t('master.none')}</option>
          {#each classes as c (c.id)}<option value={c.id}>{c.name} ({yearName(c.academicYearId ?? '')})</option>{/each}
        </select>
      </div>
      {#if editClassId}
        <label class="edu-field-label">{t('master.name')}
          <input class="edu-field" type="text" bind:value={editClassName} />
        </label>
        <label class="edu-field-label">{t('master.capacity')}
          <input class="edu-field" type="number" min="1" max="200" bind:value={editClassCap} />
        </label>
        <div class="edu-field-label"><span class="edu-field-label-text">{t('master.homeroom')}</span>
          <select aria-label={t('master.homeroom')} class="edu-field" bind:value={editHomeroom}>
            <option value="">{t('master.none')}</option>
            {#each teachers as tc (tc.id)}<option value={tc.userId}>{tc.fullName}</option>{/each}
          </select>
        </div>
        <div class="form-actions">
          <button type="button" class="edu-btn-primary" disabled={busy} onclick={() => void saveClass()}>{t('master.edit_class')}</button>
          <button type="button" class="edu-btn-outline-danger" disabled={busy} onclick={() => void removeClass()}>{t('master.delete_class')}</button>
        </div>
      {/if}
    </div>

    <h2 class="page-section">{t('master.section_subject')}</h2>
    <div class="inline-form">
      <div class="inline-form-row">
        <label class="edu-field-label">{t('master.code')}
          <input class="edu-field" type="text" bind:value={sCode} placeholder={t('master.subject_code_ph')} />
        </label>
        <label class="edu-field-label">{t('master.name')}
          <input class="edu-field" type="text" bind:value={sName} placeholder={t('master.subject_name_ph')} />
        </label>
      </div>
      <div class="form-actions">
        <button type="button" class="edu-btn-primary" disabled={busy} onclick={() => void addSubject()}>{t('master.create_subject')}</button>
      </div>
      <div class="list-gap" style="padding:0">
        {#each subjects as s (s.id)}
          <div class="edu-card" style="display:flex;justify-content:space-between;align-items:center;gap:8px">
            <span>{s.name} <span class="muted-note">({s.code ?? '-'})</span></span>
            <button type="button" class="edu-btn-outline" disabled={busy} onclick={() => void setSubjectActive(s, !(s.isActive ?? true))}>
              {(s.isActive ?? true) ? t('master.deactivate') : t('master.activate')}
            </button>
          </div>
        {/each}
      </div>
    </div>

    <h2 class="page-section">{t('master.section_slot')}</h2>
    <div class="inline-form">
      <div class="edu-field-label"><span class="edu-field-label-text">{t('master.section_class')}</span>
        <select aria-label={t('master.section_class')} class="edu-field" bind:value={slotClassId}>
          {#each classes as c (c.id)}<option value={c.id}>{c.name}</option>{/each}
        </select>
      </div>
      <div class="inline-form-row">
        <div class="edu-field-label"><span class="edu-field-label-text">{t('master.day')}</span>
          <select aria-label={t('master.day')} class="edu-field" bind:value={slotDay}>
            {#each [0, 1, 2, 3, 4, 5, 6] as d (d)}<option value={d}>{t(`master.day${d}`)}</option>{/each}
          </select>
        </div>
        <label class="edu-field-label">{t('master.start')}
          <input class="edu-field" type="time" bind:value={slotStart} />
        </label>
        <label class="edu-field-label">{t('master.end')}
          <input class="edu-field" type="time" bind:value={slotEnd} />
        </label>
      </div>
      <div class="inline-form-row">
        <div class="edu-field-label"><span class="edu-field-label-text">{t('master.section_subject')}</span>
          <select aria-label={t('master.section_subject')} class="edu-field" bind:value={slotSubjectId}>
            <option value="">{t('master.none')}</option>
            {#each subjects as s (s.id)}<option value={s.id}>{s.name}</option>{/each}
          </select>
        </div>
        <label class="edu-field-label">{t('master.room')}
          <input class="edu-field" type="text" bind:value={slotRoom} />
        </label>
      </div>
      <div class="form-actions">
        <button type="button" class="edu-btn-primary" disabled={busy} onclick={() => void addSlot()}>{t('master.create_slot')}</button>
      </div>

      <h3 class="page-section" style="padding-left:0">{t('master.slot_list')}</h3>
      {#if classSlots.length === 0}
        <p class="muted-note">{t('master.no_slots')}</p>
      {:else}
        <div class="list-gap" style="padding:0">
          {#each classSlots as s (s.id)}
            <div class="edu-card" style="display:flex;justify-content:space-between;align-items:center;gap:8px">
              <span>
                {dayLabel(s.dayOfWeek)} · {s.startTime ?? '—'}–{s.endTime ?? '—'}
                {#if subjectName(s.subjectId)} · {subjectName(s.subjectId)}{/if}
                {#if teacherName(s.teacherId)} · {teacherName(s.teacherId)}{/if}
                {#if s.room} · {s.room}{/if}
              </span>
              <button type="button" class="edu-btn-outline-danger" disabled={busy} onclick={() => void removeSlot(s.id)}>{t('master.delete_slot')}</button>
            </div>
          {/each}
        </div>
      {/if}
    </div>
  </div>
</Page>
