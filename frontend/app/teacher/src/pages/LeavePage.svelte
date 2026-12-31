<script lang="ts">
  import { onMount } from 'svelte';
  import { Page } from 'framework7-svelte';
  import { gql } from '@edulink/mobile-core';
  import PageHeader from '@edulink/mobile-core/ui/molecules/PageHeader.svelte';
  import EmptyState from '@edulink/mobile-core/ui/atoms/EmptyState.svelte';
  import LoadError from '@edulink/mobile-core/ui/molecules/LoadError.svelte';
  import { CONFIG } from '../lib/config';
  import { academicToday, getSchools, getTeacherDirectory, type School, type TeacherDirectoryItem } from '../lib/data';
  import { loadAcademicContextBundle } from '../lib/academic-context';
  import { t } from '../lib/i18n.svelte';

  interface Leave { id: string; teacherName: string | null; startDate: string; endDate: string; leaveType: string; reason: string | null; substituteTeacherId: string | null; substituteName: string | null; status: string; createdAt: string }

  let leaves = $state<Leave[]>([]);
  let schools = $state<School[]>([]);
  let teachers = $state<TeacherDirectoryItem[]>([]);
  let loaded = $state(false);
  let failed = $state(false);
  let busy = $state(false);
  let msg = $state('');
  let msgKind = $state<'ok' | 'err'>('ok');

  let schoolId = $state('');
  let startDate = $state(academicToday());
  let endDate = $state(academicToday());
  let leaveType = $state('izin');
  let reason = $state('');
  let substituteId = $state('');

  const statusLabel = (s: string): string => t(`leave.status_${s}`);
  const typeLabel = (s: string): string => t(`leave.type_${s}`);

  async function load(): Promise<void> {
    failed = false;
    loaded = false;
    try {
      const previousToday = academicToday();
      const [bundle, lv, sc, tc] = await Promise.all([
        loadAcademicContextBundle().catch(() => null),
        gql<{ teacherLeaves: Leave[] }>(
          CONFIG as never,
          `query { teacherLeaves { id teacherName startDate endDate leaveType reason substituteTeacherId substituteName status createdAt } }`,
        ),
        getSchools().catch(() => [] as School[]),
        getTeacherDirectory().catch(() => [] as TeacherDirectoryItem[]),
      ]);
      if (bundle?.context.today) {
        if (startDate === previousToday) startDate = bundle.context.today;
        if (endDate === previousToday) endDate = bundle.context.today;
      }
      leaves = lv.teacherLeaves ?? [];
      schools = sc;
      teachers = tc;
      if (!schools.some((s) => s.id === schoolId)) schoolId = schools[0]?.id ?? '';
    } catch {
      failed = true;
    }
    loaded = true;
  }

  async function submit(): Promise<void> {
    msg = '';
    if (!schoolId) {
      msg = t('leave.err_school');
      msgKind = 'err';
      return;
    }
    if (!startDate || !endDate) {
      msg = t('leave.err_dates');
      msgKind = 'err';
      return;
    }
    busy = true;
    try {
      await gql(
        CONFIG as never,
        `mutation($sc: ID!, $d1: String!, $d2: String!, $lt: String!, $r: String, $sub: ID) {
          createTeacherLeave(schoolId: $sc, startDate: $d1, endDate: $d2, leaveType: $lt, reason: $r, substituteTeacherId: $sub) { id status }
        }`,
        { sc: schoolId, d1: startDate, d2: endDate, lt: leaveType, r: reason.trim() || null, sub: substituteId || null },
      );
      reason = '';
      substituteId = '';
      msg = t('leave.notice_ok');
      msgKind = 'ok';
      await load();
    } catch (e) {
      msg = e instanceof Error ? e.message : t('leave.err_save');
      msgKind = 'err';
    }
    busy = false;
  }

  onMount(() => void load());
</script>

<Page>
  <PageHeader title={t('leave.title')} subtitle={t('leave.subtitle')} backHref="/" />

  <div style="padding-bottom:132px">
    {#if failed}
      <LoadError message={t('leave.err_load')} onRetry={load} />
    {/if}
    {#if msg}
      <div class="edu-banner {msgKind === 'err' ? 'edu-banner-error' : 'edu-banner-ok'}" role="status">
        <span class="edu-banner-dot" aria-hidden="true"></span><span>{msg}</span>
      </div>
    {/if}

    <div class="inline-form">
      {#if schools.length > 1}
        <div class="edu-field-label"><span class="edu-field-label-text">{t('leave.school')}</span>
<select aria-label={t('leave.school')} class="edu-field" bind:value={schoolId}>
            {#each schools as s (s.id)}<option value={s.id}>{s.name}</option>{/each}
          </select></div>
      {/if}
      <div class="inline-form-row">
        <label class="edu-field-label">{t('leave.start')}
          <input class="edu-field" type="date" bind:value={startDate} />
        </label>
        <label class="edu-field-label">{t('leave.end')}
          <input class="edu-field" type="date" bind:value={endDate} />
        </label>
      </div>
      <div class="inline-form-row">
        <div class="edu-field-label"><span class="edu-field-label-text">{t('leave.type')}</span>
<select aria-label={t('leave.type')} class="edu-field" bind:value={leaveType}>
            <option value="izin">{t('leave.type_izin')}</option>
            <option value="sakit">{t('leave.type_sakit')}</option>
            <option value="cuti">{t('leave.type_cuti')}</option>
            <option value="dinas">{t('leave.type_dinas')}</option>
          </select></div>
        <div class="edu-field-label"><span class="edu-field-label-text">{t('leave.substitute')}</span>
<select aria-label={t('leave.substitute')} class="edu-field" bind:value={substituteId}>
            <option value="">{t('leave.substitute_none')}</option>
            {#each teachers as t (t.id)}<option value={t.userId}>{t.fullName}</option>{/each}
          </select></div>
      </div>
      <label class="edu-field-label">{t('leave.reason')}
        <textarea class="edu-field" rows="2" bind:value={reason} placeholder={t('leave.reason_ph')}></textarea>
      </label>
      <div class="form-actions">
        <button type="button" class="edu-btn-primary" disabled={busy} onclick={() => void submit()}>{busy ? t('leave.sending') : t('leave.submit')}</button>
      </div>
    </div>

    <h2 class="page-section">{t('leave.history')}</h2>
    {#if !loaded}
      <div class="list-gap"><div class="edu-skeleton" style="height:80px"></div></div>
    {:else if leaves.length === 0}
      <div class="page-pad-x"><EmptyState title={t('leave.empty_title')} body={t('leave.empty_body')} icon="M4 5h16v14H4zM8 3v4M16 3v4M4 10h16" /></div>
    {:else}
      <div class="list-gap">
        {#each leaves as l (l.id)}
          <div class="edu-card">
            <span class="edu-card-row">
              <span class="edu-card-icon" aria-hidden="true"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><rect x="3" y="5" width="18" height="16" rx="2"/><path d="M8 3v4M16 3v4M3 10h18M9 15h6"/></svg></span>
              <span class="edu-card-body">
                <span class="edu-card-head">
                  <span class="edu-card-title">{typeLabel(l.leaveType)}</span>
                  <span class={`dash-chip ${l.status === 'approved' ? 'dash-chip-success' : l.status === 'rejected' ? 'dash-chip-warn' : 'dash-chip-neutral'}`}>{statusLabel(l.status)}</span>
                </span>
                <span class="edu-card-meta">
                  <span class="edu-meta-item">{t('leave.range', { start: l.startDate, end: l.endDate })}</span>
                  {#if l.substituteName}<span class="edu-meta-item">{t('leave.substitute_label', { name: l.substituteName })}</span>{/if}
                </span>
                {#if l.reason}<span class="edu-card-text" style="margin-bottom:0">{l.reason}</span>{/if}
              </span>
            </span>
          </div>
        {/each}
      </div>
    {/if}
  </div>
</Page>
