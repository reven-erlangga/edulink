<script lang="ts">
  import { onMount } from 'svelte';
  import { Page } from 'framework7-svelte';
  import { fmtDateTime } from '@edulink/mobile-core';
  import {
    listAuthSessions,
    revokeAuthSession,
    revokeAllAuthSessions,
    type AuthSession,
  } from '@edulink/mobile-core';
  import PageHeader from '@edulink/mobile-core/ui/molecules/PageHeader.svelte';
  import EmptyState from '@edulink/mobile-core/ui/atoms/EmptyState.svelte';
  import { CLIENT_URL, CONFIG } from '../lib/config';
  import { t } from '../lib/i18n.svelte';

  let sessions = $state<AuthSession[]>([]);
  let loaded = $state(false);
  let busyId = $state('');
  let msg = $state('');
  let msgKind = $state<'ok' | 'err'>('ok');

  async function load(): Promise<void> {
    try {
      sessions = await listAuthSessions(CONFIG, CLIENT_URL);
    } catch {
      msg = t('settings_devices.revoke_failed');
      msgKind = 'err';
    }
    loaded = true;
  }
  async function revoke(id: string): Promise<void> {
    busyId = id; msg = '';
    try { await revokeAuthSession(CONFIG, CLIENT_URL, id); msg = t('settings_devices.revoked'); msgKind = 'ok'; }
    catch (e) { msg = e instanceof Error ? e.message : t('settings_devices.revoke_failed'); msgKind = 'err'; }
    busyId = ''; await load();
  }
  async function revokeAll(): Promise<void> {
    busyId = 'all'; msg = '';
    try { await revokeAllAuthSessions(CONFIG, CLIENT_URL, false); msg = t('settings_devices.revoked_all'); msgKind = 'ok'; }
    catch (e) { msg = e instanceof Error ? e.message : t('settings_devices.revoke_failed'); msgKind = 'err'; }
    busyId = ''; await load();
  }
  onMount(() => void load());
</script>

<Page>
  <PageHeader title={t('settings_devices.title')} subtitle={t('settings_devices.subtitle')} backHref="/profile" />
  <div class="page-body" style="padding-bottom:132px">
    {#if msg}
      <div class="edu-banner {msgKind === 'err' ? 'edu-banner-error' : 'edu-banner-ok'}" role={msgKind === 'err' ? 'alert' : 'status'}>
        <span class="edu-banner-dot" aria-hidden="true"></span><span>{msg}</span>
      </div>
    {/if}
    <h2 class="page-section">{t('settings_devices.active')}</h2>
    {#if !loaded}
      <div class="list-gap" aria-busy="true" aria-label={t('common.loading')}>
        <div class="edu-skeleton" style="height:76px"></div>
        <div class="edu-skeleton" style="height:76px"></div>
      </div>
    {:else if sessions.length === 0}
      <div class="page-pad-x"><EmptyState title={t('settings_devices.no_sessions')} body={t('settings_devices.no_sessions_body')} icon="M6 2h12v20H6zM11 18h2" /></div>
    {:else}
      <div class="list-gap">
        {#each sessions as s (s.id)}
          <div class="device-card">
            <div class="device-head">
              <span class="pg-icon-btn" aria-hidden="true"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round"><rect x="6" y="2" width="12" height="20" rx="2"/><path d="M11 18h2"/></svg></span>
              <span style="min-width:0;flex:1">
                <span class="device-name">
                  {s.device || t('settings_devices.device')}
                  <span class="device-source">{s.source === 'hydra' ? t('settings_devices.source_hydra') : t('settings_devices.source_legacy')}</span>
                </span>
                <span class="device-meta">{s.ip || t('settings_devices.ip_unknown')} · {t('settings_devices.valid_until')} {fmtDateTime(s.expires_at)}</span>
                <span class="device-meta">{t('settings_devices.signed_in')} {fmtDateTime(s.created_at)}</span>
              </span>
              <button type="button" class="edu-btn-outline" disabled={busyId === s.id} onclick={() => void revoke(s.id)}>{busyId === s.id ? t('common.processing') : t('settings_devices.revoke')}</button>
            </div>
          </div>
        {/each}
      </div>
    {/if}
    <div class="form-actions" style="margin:18px 16px 0">
      <button type="button" class="edu-btn-danger" style="width:100%" disabled={busyId === 'all' || sessions.length === 0} onclick={() => void revokeAll()}>
        <svg viewBox="0 0 24 24" width="18" height="18" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" aria-hidden="true"><path d="M15 4h3a2 2 0 0 1 2 2v12a2 2 0 0 1-2 2h-3"/><path d="M10 8l-4 4 4 4M6 12h10"/></svg>
        {busyId === 'all' ? t('common.processing') : t('settings_devices.revoke_all')}
      </button>
    </div>
  </div>
</Page>

<style>
  .device-source {
    margin-left: 8px;
    display: inline-flex;
    border-radius: 999px;
    background: var(--edu-surface-muted, #f3f4f6);
    padding: 1px 8px;
    font-size: 10px;
    font-weight: 600;
    opacity: 0.8;
  }
</style>
