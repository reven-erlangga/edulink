<script lang="ts">
  import { onMount } from 'svelte';
  import { Page } from 'framework7-svelte';
  import PageHeader from '@edulink/mobile-core/ui/molecules/PageHeader.svelte';
  import EmptyState from '@edulink/mobile-core/ui/atoms/EmptyState.svelte';
  import QrScanner from '@edulink/mobile-core/ui/organisms/QrScanner.svelte';
  import {
    checkInAttendance,
    fmtShortDateTime,
    getAttendanceCheckinInfo,
    getCurrentPositionOnce,
    parseCheckinQrToken,
    tabLink,
    type AttendanceCheckinInfo,
    type AttendanceCheckinResult,
  } from '@edulink/mobile-core';
  import { getMe, resolveEducationRole } from '../lib/data';
  import { t } from '../lib/i18n.svelte';

  type Phase = 'loading' | 'scanning' | 'push_ready' | 'locating' | 'submitting' | 'success' | 'error';

  interface Props {
    f7route?: { params?: Record<string, string> };
  }
  let { f7route }: Props = $props();
  const pushSessionId = $derived(f7route?.params?.sessionId ?? '');

  let role = $state<'student' | 'parent' | null>(null);
  let loaded = $state(false);
  let phase = $state<Phase>('loading');
  let info = $state<AttendanceCheckinInfo | null>(null);
  let result = $state<AttendanceCheckinResult | null>(null);
  let errorText = $state('');
  let errorHint = $state('');
  let scanKey = $state(0);

  const ERROR_KEYS: Record<string, string> = {
    QR_INVALID: 'attendance.checkin_qr_invalid',
    QR_EXPIRED: 'attendance.checkin_qr_expired',
    OUTSIDE_GEOFENCE: 'attendance.checkin_outside',
    LOCATION_REQUIRED: 'attendance.checkin_location_required',
    LOCATION_INACCURATE: 'attendance.checkin_location_inaccurate',
    SESSION_CLOSED: 'attendance.checkin_session_closed',
    CHECKIN_NOT_ACTIVE: 'attendance.checkin_not_active',
    PERMISSION_DENIED: 'attendance.checkin_permission_denied',
    NOT_FOUND: 'attendance.checkin_not_found',
  };

  function startScan(): void {
    result = null;
    errorText = '';
    errorHint = '';
    scanKey += 1;
    phase = 'scanning';
  }

  function handleScannerError(code: string): void {
    errorText =
      code === 'CAMERA_DENIED'
        ? t('attendance.checkin_camera_denied')
        : code === 'CAMERA_UNAVAILABLE'
          ? t('attendance.checkin_camera_unavailable')
          : t('attendance.checkin_camera_failed');
    errorHint = t('attendance.checkin_manual_hint');
    phase = 'error';
  }

  async function loadPushInfo(): Promise<void> {
    errorText = '';
    errorHint = '';
    result = null;
    phase = 'loading';
    try {
      const res = await getAttendanceCheckinInfo(pushSessionId);
      info = res;
      if (res.alreadyCheckedIn) {
        result = {
          status: res.myStatus ?? 'hadir',
          message: '',
          studentId: '',
          studentName: res.studentName,
          checkedInAt: res.myCheckedInAt ?? new Date().toISOString(),
          distanceM: null,
          alreadyCheckedIn: true,
        };
        phase = 'success';
      } else if (!res.checkinActive) {
        errorText = t('attendance.checkin_not_available');
        errorHint = t('attendance.checkin_manual_hint');
        phase = 'error';
      } else {
        phase = 'push_ready';
      }
    } catch (e) {
      const code = (e as { code?: string } | null)?.code ?? '';
      errorText = t(ERROR_KEYS[code] ?? 'attendance.checkin_load_error');
      errorHint = t('attendance.checkin_manual_hint');
      phase = 'error';
    }
  }

  async function retryPushOrLoad(): Promise<void> {
    errorText = '';
    errorHint = '';
    result = null;
    if (pushSessionId) {
      if (info?.checkinActive) phase = 'push_ready';
      else await loadPushInfo();
    } else {
      startScan();
    }
  }

  async function locateOnce(): Promise<{ latitude: number; longitude: number; accuracyM: number } | null> {
    try {
      return await getCurrentPositionOnce({ timeoutMs: 10000 });
    } catch {
      return null;
    }
  }

  async function handlePushCheckin(): Promise<void> {
    if (phase !== 'push_ready' || !info) return;
    phase = 'locating';
    const pos = await locateOnce();
    phase = 'submitting';
    try {
      const res = await checkInAttendance({
        sessionId: info.sessionId,
        method: 'push',
        token: null,
        latitude: pos?.latitude ?? null,
        longitude: pos?.longitude ?? null,
        accuracyM: pos?.accuracyM ?? null,
      });
      result = res;
      phase = 'success';
    } catch (e) {
      const code = (e as { code?: string } | null)?.code ?? '';
      errorText = t(ERROR_KEYS[code] ?? 'attendance.checkin_failed');
      errorHint = t('attendance.checkin_manual_hint');
      phase = 'error';
    }
  }

  async function handleDetected(token: string): Promise<void> {
    if (phase !== 'scanning') return;
    const parsed = parseCheckinQrToken(token);
    if (!parsed) {
      errorText = t('attendance.checkin_qr_invalid');
      errorHint = t('attendance.checkin_manual_hint');
      phase = 'error';
      return;
    }
    phase = 'locating';
    const pos = await locateOnce();
    phase = 'submitting';
    try {
      const res = await checkInAttendance({
        sessionId: parsed.sessionId,
        method: 'qr',
        token,
        latitude: pos?.latitude ?? null,
        longitude: pos?.longitude ?? null,
        accuracyM: pos?.accuracyM ?? null,
      });
      result = res;
      phase = 'success';
    } catch (e) {
      const code = (e as { code?: string } | null)?.code ?? '';
      errorText = t(ERROR_KEYS[code] ?? 'attendance.checkin_failed');
      errorHint = t('attendance.checkin_manual_hint');
      phase = 'error';
    }
  }

  onMount(() => {
    void (async () => {
      const me = await getMe().catch(() => null);
      role = resolveEducationRole(me);
      loaded = true;
      if (role !== 'student') {
        phase = 'scanning';
        return;
      }
      if (pushSessionId) await loadPushInfo();
      else startScan();
    })();
  });
</script>

<Page>
  <PageHeader
    title={t('attendance.checkin_title')}
    subtitle={t('attendance.checkin_subtitle')}
    backHref="/attendance"
  />
  <div class="page-body checkin-body">
    {#if !loaded || phase === 'loading'}
      <div class="list-gap" style="padding-top:8px" aria-busy="true" aria-label={t('attendance.checkin_loading')}>
        <div class="edu-skeleton" style="height:48px;border-radius:999px"></div>
        <div class="edu-skeleton" style="height:280px;border-radius:20px"></div>
      </div>
    {:else if role !== 'student'}
      <div class="page-pad-x" style="padding-top:12px">
        <EmptyState
          title={t('attendance.checkin_student_only_title')}
          body={t('attendance.checkin_student_only_body')}
          icon="M16 11a4 4 0 1 0-4-4 4 4 0 0 0 4 4zm-8 0a4 4 0 1 0-4-4 4 4 0 0 0 4 4zm0 2c-2.7 0-8 1.3-8 4v3h8v-3m8-4c-2.7 0-8 1.3-8 4v3h16v-3c0-2.7-5.3-4-8-4z"
        />
        <a class="prevent-router checkin-entry" href="/attendance" onclick={(e: Event) => tabLink(e, '/attendance')}>
          {t('attendance.checkin_back')}
        </a>
      </div>
    {:else if phase === 'push_ready' && info}
      <div class="checkin-result">
        <span class="checkin-result-icon" aria-hidden="true">
          <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M18 8a6 6 0 1 0-12 0c0 7-3 8-3 8h18s-3-1-3-8"/><path d="M13.7 21a2 2 0 0 1-3.4 0"/></svg>
        </span>
        <h2>{t('attendance.checkin_push_title')}</h2>
        <p>{t('attendance.checkin_push_subtitle')}</p>
        <div class="checkin-detail-card">
          <div class="checkin-detail-row"><span>{t('attendance.checkin_class')}</span><span>{info.className}</span></div>
          <div class="checkin-detail-row"><span>{t('attendance.checkin_date')}</span><span>{info.sessionDate}</span></div>
          {#if info.checkinDeadline}
            <div class="checkin-detail-row">
              <span>{t('attendance.checkin_deadline')}</span>
              <span>{fmtShortDateTime(info.checkinDeadline, '')}</span>
            </div>
          {/if}
        </div>
        <p>{t('attendance.checkin_push_hint')}</p>
        <div class="checkin-result-actions">
          <button type="button" class="edu-btn-primary" onclick={() => void handlePushCheckin()}>
            {t('attendance.checkin_im_here')}
          </button>
          <a class="prevent-router edu-btn-outline" href="/attendance/checkin" onclick={(e: Event) => tabLink(e, '/attendance/checkin')}>
            {t('attendance.checkin_scan_qr')}
          </a>
        </div>
      </div>
    {:else if phase === 'success' && result}
      <div class="checkin-result" role="status">
        <span class="checkin-result-icon" data-status={result.status} aria-hidden="true">
          {#if result.status === 'terlambat'}
            <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="12" r="9"/><path d="M12 7v5l3 2"/></svg>
          {:else}
            <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M20 6L9 17l-5-5"/></svg>
          {/if}
        </span>
        <h2>{result.status === 'terlambat' ? t('attendance.checkin_success_late') : t('attendance.checkin_success_hadir')}</h2>
        <p>
          {result.alreadyCheckedIn
            ? t('attendance.checkin_already_desc')
            : result.status === 'terlambat'
              ? t('attendance.checkin_success_late_desc')
              : t('attendance.checkin_success_hadir_desc')}
        </p>
        <div class="checkin-detail-card">
          <div class="checkin-detail-row"><span>{t('attendance.checkin_student')}</span><span>{result.studentName}</span></div>
          <div class="checkin-detail-row">
            <span>{t('attendance.checkin_status_label')}</span>
            <span>{result.status === 'terlambat' ? t('attendance.status_terlambat') : t('attendance.status_hadir')}</span>
          </div>
          <div class="checkin-detail-row">
            <span>{t('attendance.checkin_time')}</span>
            <span>{fmtShortDateTime(result.checkedInAt, '')}</span>
          </div>
        </div>
        <div class="checkin-result-actions">
          {#if !pushSessionId}
            <button type="button" class="edu-btn-primary" onclick={startScan}>{t('attendance.checkin_retry')}</button>
          {/if}
          <a class="prevent-router edu-btn-outline" href="/attendance" onclick={(e: Event) => tabLink(e, '/attendance')}>{t('attendance.checkin_back')}</a>
        </div>
      </div>
    {:else if phase === 'error'}
      <div class="checkin-result" role="alert">
        <span class="checkin-result-icon checkin-error" aria-hidden="true">
          <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="12" r="9"/><path d="M12 8v5M12 16.5v.01"/></svg>
        </span>
        <h2>{t('attendance.checkin_error_title')}</h2>
        <p>{errorText}</p>
        {#if errorHint}<p>{errorHint}</p>{/if}
        <div class="checkin-result-actions">
          <button type="button" class="edu-btn-primary" onclick={() => void retryPushOrLoad()}>
            {pushSessionId ? t('attendance.checkin_try_again') : t('attendance.checkin_retry')}
          </button>
          {#if pushSessionId}
            <a class="prevent-router edu-btn-outline" href="/attendance/checkin" onclick={(e: Event) => tabLink(e, '/attendance/checkin')}>
              {t('attendance.checkin_scan_qr')}
            </a>
          {/if}
          <a class="prevent-router edu-btn-outline" href="/attendance" onclick={(e: Event) => tabLink(e, '/attendance')}>{t('attendance.checkin_back')}</a>
        </div>
      </div>
    {:else if phase === 'locating' || phase === 'submitting'}
      <div class="checkin-result" aria-busy="true">
        <div class="edu-skeleton" style="width:72px;height:72px;border-radius:999px"></div>
        <div class="edu-skeleton" style="width:58%;height:18px;border-radius:999px;margin-top:8px"></div>
        <h2>{phase === 'locating' ? t('attendance.checkin_locating') : t('attendance.checkin_submitting')}</h2>
      </div>
    {:else}
      <div class="checkin-scanner-card">
        {#key scanKey}
          <QrScanner
            active={phase === 'scanning'}
            ariaLabel={t('attendance.checkin_scanning')}
            onDetected={(value) => void handleDetected(value)}
            onError={handleScannerError}
          />
        {/key}
        <p class="edu-form-hint" style="text-align:center;margin-top:10px">{t('attendance.checkin_camera_hint')}</p>
      </div>
    {/if}
  </div>
</Page>
