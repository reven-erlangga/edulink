<script lang="ts">
  import { Block, Button, Page } from 'framework7-svelte';
  import { getTokens, gql } from '@edulink/mobile-core';
  import { CONFIG } from '../lib/config';
  import PageHeader from '@edulink/mobile-core/ui/molecules/PageHeader.svelte';
  import { t } from '../lib/i18n.svelte';

  let oldPassword = $state('');
  let newPassword = $state('');
  let confirmPassword = $state('');
  let saving = $state(false);
  let msg = $state('');
  let msgKind = $state<'ok' | 'err'>('ok');

  function errorText(code?: string, fallback?: string): string {
    const map: Record<string, string> = {
      INVALID_CREDENTIALS: 'settings_password.old_wrong',
      BAD_CREDENTIALS: 'settings_password.old_wrong',
      WEAK_PASSWORD: 'settings_password.weak',
      VALIDATION_FAILED: 'settings_password.weak',
      PASSWORD_MISMATCH: 'settings_password.old_wrong',
    };
    return code && map[code] ? t(map[code]) : (fallback ?? t('settings_password.failed'));
  }

  async function save(): Promise<void> {
    msg = '';
    if (!oldPassword || !newPassword || !confirmPassword) { msg = t('settings_password.all_required'); msgKind = 'err'; return; }
    if (newPassword.length < 8) { msg = t('settings_password.min_length'); msgKind = 'err'; return; }
    if (newPassword !== confirmPassword) { msg = t('settings_password.mismatch'); msgKind = 'err'; return; }
    saving = true;
    try {
      await gql(
        CONFIG as never,
        `mutation($o: String!, $n: String!, $k: String) { changePassword(oldPassword: $o, newPassword: $n, keepRefreshToken: $k) }`,
        { o: oldPassword, n: newPassword, k: getTokens()?.refreshToken ?? null },
      );
      msg = t('settings_password.saved');
      msgKind = 'ok';
      oldPassword = '';
      newPassword = '';
      confirmPassword = '';
    } catch (e) {
      const err = e as { code?: string; message?: string };
      msg = errorText(err.code, err.message);
      msgKind = 'err';
    }
    saving = false;
  }
</script>

<Page>
  <PageHeader title={t('settings_password.title')} subtitle={t('settings_password.subtitle')} backHref="/profile" />
  <div class="page-body" style="padding-bottom:132px">
    {#if msg}
      <div class="edu-banner {msgKind === 'err' ? 'edu-banner-error' : 'edu-banner-ok'}" role={msgKind === 'err' ? 'alert' : 'status'}>
        <span class="edu-banner-dot" aria-hidden="true"></span><span>{msg}</span>
      </div>
    {/if}
    <Block strong inset class="edu-form-card edu-form-stack">
      <label class="edu-field-label">{t('settings_password.old')}
        <input class="edu-field" type="password" bind:value={oldPassword} placeholder={t('settings_password.old_ph')} autocomplete="current-password" />
      </label>
      <label class="edu-field-label">{t('settings_password.new')}
        <input class="edu-field" type="password" bind:value={newPassword} placeholder={t('settings_password.new_ph')} autocomplete="new-password" />
      </label>
      <label class="edu-field-label">{t('settings_password.confirm')}
        <input class="edu-field" type="password" bind:value={confirmPassword} placeholder={t('settings_password.confirm_ph')} autocomplete="new-password" />
      </label>
      <Button fill large class={saving ? 'edu-btn-loading' : undefined} disabled={saving} onclick={save}>{saving ? t('common.saving') : t('settings_password.save')}</Button>
    </Block>
  </div>
</Page>
