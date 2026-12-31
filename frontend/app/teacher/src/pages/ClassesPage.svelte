<script lang="ts">
  import { onMount } from 'svelte';
  import { Page } from 'framework7-svelte';
  import { initialsOf, portalToBody } from '@edulink/mobile-core';
  import PageHeader from '@edulink/mobile-core/ui/molecules/PageHeader.svelte';
  import LoadError from '@edulink/mobile-core/ui/molecules/LoadError.svelte';
  import EmptyState from '@edulink/mobile-core/ui/atoms/EmptyState.svelte';
  import { tabLink } from '@edulink/mobile-core';
  import { getCurrentPositionOnce } from '@edulink/mobile-core';
  import { gql } from '@edulink/mobile-core';
  import { CONFIG } from '../lib/config';
  import {
    dayLabel, getClasses, getGeofenceSettings, getRoster, getVoiceConsent, issueStudentActivationCode,
    setClassGeofence, type ClassGeofence, type ClassItem, type RosterItem, type SlotItem, type VoiceConsentStatus,
  } from '../lib/data';
  import { t } from '../lib/i18n.svelte';

  let classes = $state<ClassItem[]>([]);
  let selectedId = $state('');
  let roster = $state<RosterItem[]>([]);
  let slots = $state<SlotItem[]>([]);
  let loaded = $state(false);
  let failed = $state(false);
  let loadingClass = $state(false);

  // Geofence kelas terpilih + consent suara sekolah (baca)
  let geoLoading = $state(false);
  let geoMsg = $state('');
  let geoMsgKind = $state<'ok' | 'err'>('ok');
  let schoolPoint = $state<string>('');
  let classPoint = $state<ClassGeofence | null>(null);
  let gRoom = $state('');
  let gRadius = $state('');
  let gLat = $state('');
  let gLng = $state('');
  let gBusy = $state(false);
  let consent = $state<VoiceConsentStatus | null>(null);

  // Kode aktivasi siswa
  let actStudent = $state<RosterItem | null>(null);
  let actCode = $state('');
  let actBusy = $state(false);
  let actError = $state('');

  const selectedClass = $derived(classes.find((c) => c.id === selectedId) ?? null);

  async function loadClass(id: string): Promise<void> {
    selectedId = id;
    loadingClass = true;
    try {
      const [r, data] = await Promise.all([
        getRoster(id).catch(() => [] as RosterItem[]),
        gql<{ timetableSlots: SlotItem[] }>(
          CONFIG as never,
          `query($c: ID!) { timetableSlots(classId: $c) { id dayOfWeek startTime endTime room } }`,
          { c: id },
        ).catch(() => ({ timetableSlots: [] as SlotItem[] })),
      ]);
      roster = r;
      slots = data.timetableSlots ?? [];
      const cls = classes.find((c) => c.id === id);
      if (cls) void loadGeofence(cls);
    } finally {
      loadingClass = false;
    }
    loaded = true;
  }

  async function loadGeofence(cls: ClassItem): Promise<void> {
    geoLoading = true;
    geoMsg = '';
    classPoint = null;
    consent = null;
    gRoom = ''; gRadius = ''; gLat = ''; gLng = '';
    const schoolId = cls.schoolId ?? '';
    if (!schoolId) { geoLoading = false; return; }
    try {
      const [settings, voice] = await Promise.all([
        getGeofenceSettings(schoolId),
        getVoiceConsent(schoolId).catch(() => null),
      ]);
      schoolPoint = settings.latitude != null && settings.longitude != null
        ? `${settings.latitude}, ${settings.longitude} · ${settings.radiusM ?? '—'} m`
        : t('geo.not_set');
      const mine = settings.classes.find((c) => c.classId === cls.id) ?? null;
      classPoint = mine;
      if (mine) {
        gRoom = mine.roomName ?? '';
        gRadius = mine.radiusM != null ? String(mine.radiusM) : '';
        gLat = mine.latitude != null ? String(mine.latitude) : '';
        gLng = mine.longitude != null ? String(mine.longitude) : '';
      }
      consent = voice;
    } catch {
      geoMsg = t('geo.err_load');
      geoMsgKind = 'err';
    }
    geoLoading = false;
  }

  async function useMyLocation(): Promise<void> {
    try {
      const pos = await getCurrentPositionOnce();
      gLat = String(pos.latitude);
      gLng = String(pos.longitude);
    } catch {
      geoMsg = t('geo.err_location');
      geoMsgKind = 'err';
    }
  }

  async function saveGeofence(): Promise<void> {
    if (!selectedId) return;
    gBusy = true;
    geoMsg = '';
    try {
      const lat = gLat.trim() === '' ? null : Number(gLat);
      const lng = gLng.trim() === '' ? null : Number(gLng);
      const saved = await setClassGeofence({
        classId: selectedId,
        roomName: gRoom.trim() || null,
        latitude: lat,
        longitude: lng,
        radiusM: gRadius.trim() === '' ? null : Number(gRadius),
      });
      classPoint = saved;
      geoMsg = t('geo.notice_saved');
      geoMsgKind = 'ok';
    } catch (e) {
      geoMsg = e instanceof Error && e.message ? e.message : t('geo.err_save');
      geoMsgKind = 'err';
    }
    gBusy = false;
  }

  async function recordConsent(): Promise<void> {
    const schoolId = classes.find((c) => c.id === selectedId)?.schoolId ?? '';
    if (!schoolId) return;
    gBusy = true;
    geoMsg = '';
    try {
      await gql(CONFIG as never, `mutation($s: ID!) { recordSchoolConsent(schoolId: $s, policyVersion: "v1") { consented policyVersion } }`, { s: schoolId });
      consent = await getVoiceConsent(schoolId).catch(() => consent);
      geoMsg = t('geo.consent_recorded');
      geoMsgKind = 'ok';
    } catch (e) {
      geoMsg = e instanceof Error && e.message ? e.message : t('geo.err_save');
      geoMsgKind = 'err';
    }
    gBusy = false;
  }

  async function issueCode(s: RosterItem): Promise<void> {
    actStudent = s;
    actCode = '';
    actError = '';
    actBusy = true;
    try {
      actCode = await issueStudentActivationCode(s.id);
    } catch {
      actError = t('activation.err');
    }
    actBusy = false;
  }

  async function init(): Promise<void> {
    failed = false;
    loaded = false;
    try {
      classes = await getClasses();
      if (classes[0]) await loadClass(classes[0].id);
      else loaded = true;
    } catch {
      failed = true;
      loaded = true;
    }
  }

  onMount(() => void init());
</script>

<Page>
  <PageHeader title={t('classes.title')} subtitle={t('classes.subtitle')} backHref="/" />
  {#if failed}<LoadError message={t('classes.err_load')} onRetry={init} />{/if}

  <div class="page-body" style="padding-bottom:132px">
    <h2 class="page-section">{t('classes.pick')} {#if classes.length > 0}<span class="section-count">{classes.length}</span>{/if}</h2>
    {#if !loaded && !failed}
      <div class="page-pad-x" aria-busy="true"><div class="edu-skeleton" style="height:80px"></div></div>
    {:else if loaded && classes.length === 0 && !failed}
      <div class="page-pad-x">
        <EmptyState title={t('classes.empty_title')} body={t('classes.empty_body')} icon="M3 21h18M5 21V7l7-4 7 4v14M9 21v-5h6v5" />
      </div>
    {:else if classes.length > 0}
      <div class="dash-chips" style="margin:0 16px 6px">
        {#each classes as c (c.id)}
          <button type="button" class="dash-pick" class:active={c.id === selectedId} aria-pressed={c.id === selectedId} onclick={() => void loadClass(c.id)}>{c.name}</button>
        {/each}
      </div>
    {/if}

    {#if selectedId}
      <h2 class="page-section">
        {selectedClass ? t('classes.roster_title', { name: selectedClass.name }) : t('classes.roster_fallback')}
        {#if !loadingClass}<span class="section-count">{roster.length}</span>{/if}
      </h2>
      {#if loadingClass}
        <div class="list-gap" aria-busy="true" aria-label={t('classes.loading')}>
          <div class="edu-skeleton" style="height:64px"></div>
          <div class="edu-skeleton" style="height:64px"></div>
          <div class="edu-skeleton" style="height:64px"></div>
        </div>
      {:else if roster.length > 0}
        <div class="list-gap">
          {#each roster as s (s.id)}
            <a class="prevent-router edu-card roster-card" href={`/students/${s.id}`} onclick={(e: Event) => tabLink(e, `/students/${s.id}`)}>
              <span class="roster-avatar" aria-hidden="true">{initialsOf(s.fullName)}</span>
              <span class="roster-body">
                <span class="edu-card-title">{s.fullName}</span>
                <span class="roster-sub">NIS {s.nis}</span>
              </span>
              <span class="roster-chevron" aria-hidden="true">›</span>
            </a>
            <button type="button" class="edu-btn-outline" style="margin-top:-6px" disabled={actBusy} onclick={() => void issueCode(s)}>
              {t('activation.issue')} · {s.fullName.split(' ')[0]}
            </button>
          {/each}
        </div>
      {:else}
        <div class="page-pad-x">
          <EmptyState title={t('classes.roster_empty_title')} body={t('classes.roster_empty_body')} icon="M16 11a4 4 0 1 0-4-4 4 4 0 0 0 4 4zm-8 0a4 4 0 1 0-4-4 4 4 0 0 0 4 4zm0 2c-2.7 0-8 1.3-8 4v3h8v-3c0-1.2.6-2.2 1.6-3-.5-.1-1.1-.1-1.6-.1zm8 0c-2.7 0-8 1.3-8 4v3h16v-3c0-2.7-5.3-4-8-4z" />
        </div>
      {/if}

      <h2 class="page-section">{t('classes.schedule')} {#if slots.length > 0}<span class="section-count">{slots.length}</span>{/if}</h2>
      {#if loadingClass}
        <div class="list-gap"><div class="edu-skeleton" style="height:64px"></div></div>
      {:else if slots.length > 0}
        <div class="list-gap">
          {#each slots as s (s.id)}
            <div class="edu-card class-schedule-card">
              <div class="edu-card-head">
                <span class="edu-card-title">{dayLabel(s.dayOfWeek)}</span>
                <span class="dash-chip">{s.startTime ?? '—'}{s.endTime ? `–${s.endTime}` : ''}</span>
              </div>
              {#if s.room}<div class="edu-card-meta"><span class="edu-meta-item">{t('classes.room', { room: s.room })}</span></div>{/if}
            </div>
          {/each}
        </div>
      {:else}
        <div class="page-pad-x">
          <EmptyState title={t('classes.schedule_empty_title')} body={t('classes.schedule_empty_body')} icon="M4 5h16v14H4zM8 3v4M16 3v4M4 10h16" />
        </div>
      {/if}

      <h2 class="page-section">{t('geo.section_title')}</h2>
      <div class="inline-form">
        <p class="muted-note">{t('geo.section_hint')}</p>
        {#if geoMsg}
          <div class="edu-banner {geoMsgKind === 'err' ? 'edu-banner-error' : 'edu-banner-ok'}" role="status">
            <span class="edu-banner-dot" aria-hidden="true"></span><span>{geoMsg}</span>
          </div>
        {/if}
        {#if geoLoading}
          <div class="edu-skeleton" style="height:64px"></div>
        {:else}
          <p class="muted-note">{t('geo.current_school')}: {schoolPoint || '—'}</p>
          <p class="muted-note">
            {t('geo.current_class')}:
            {classPoint && classPoint.latitude != null ? `${classPoint.latitude}, ${classPoint.longitude} · ${classPoint.radiusM ?? '—'} m` : t('geo.not_set')}
          </p>
          <label class="edu-field-label">{t('geo.room')}
            <input class="edu-field" type="text" bind:value={gRoom} placeholder={t('geo.room_ph')} />
          </label>
          <div class="inline-form-row">
            <label class="edu-field-label">{t('geo.latitude')}
              <input class="edu-field" type="text" inputmode="decimal" bind:value={gLat} />
            </label>
            <label class="edu-field-label">{t('geo.longitude')}
              <input class="edu-field" type="text" inputmode="decimal" bind:value={gLng} />
            </label>
            <label class="edu-field-label">{t('geo.radius')}
              <input class="edu-field" type="number" min="10" max="5000" bind:value={gRadius} />
            </label>
          </div>
          <div class="form-actions">
            <button type="button" class="edu-btn-outline" onclick={() => void useMyLocation()}>{t('geo.use_my_location')}</button>
            <button type="button" class="edu-btn-primary" disabled={gBusy} onclick={() => void saveGeofence()}>{gBusy ? t('geo.saving') : t('geo.save')}</button>
          </div>
          <p class="muted-note">
            {t('geo.consent_title')}:
            {consent ? (consent.consented ? t('geo.consent_on', { version: consent.policyVersion ?? '—' }) : t('geo.consent_off')) : '—'}
          </p>
          {#if consent && !consent.consented}
            <div class="form-actions">
              <button type="button" class="edu-btn-outline" disabled={gBusy} onclick={() => void recordConsent()}>{t('geo.consent_record')}</button>
            </div>
          {/if}
        {/if}
      </div>
    {/if}

    {#if actStudent}
      <div class="att-sheet-backdrop" role="presentation" use:portalToBody onclick={(e: MouseEvent) => { if (e.target === e.currentTarget) actStudent = null; }}>
        <div class="att-sheet" role="dialog" aria-modal="true" aria-label={t('activation.issue')}>
          <div class="att-sheet-head">
            <div style="min-width:0;flex:1">
              <h2 class="att-sheet-title">{t('activation.issue')}</h2>
              <p class="att-sheet-sub">{actStudent.fullName}</p>
            </div>
            <button type="button" class="att-sheet-close" aria-label={t('activation.close')} onclick={() => (actStudent = null)}>
              <svg viewBox="0 0 24 24" width="20" height="20" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" aria-hidden="true"><path d="M18 6L6 18M6 6l12 12"/></svg>
            </button>
          </div>
          {#if actBusy}
            <p class="muted-note" role="status">…</p>
          {:else if actError}
            <p class="muted-note" role="alert">{actError}</p>
          {:else}
            <p class="att-sheet-sub">{t('activation.hint')}</p>
            <p style="font-size:22px;font-weight:800;letter-spacing:2px;text-align:center;margin:12px 0">{actCode}</p>
          {/if}
          <div class="form-actions">
            <button type="button" class="edu-btn-primary" onclick={() => (actStudent = null)}>{t('activation.close')}</button>
          </div>
        </div>
      </div>
    {/if}
  </div>
</Page>
