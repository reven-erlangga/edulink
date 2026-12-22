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

  const errorMap = (): Record<string, string> => ({
    INVALID_CREDENTIALS: t('setpw.err_old'),
    BAD_CREDENTIALS: t('setpw.err_old'),
    WEAK_PASSWORD: t('setpw.err_short'),
    VALIDATION_FAILED: t('setpw.err_short'),
    PASSWORD_MISMATCH: t('setpw.err_old'),
  });

  async function save(): Promise<void> {
    msg = '';
    if (!oldPassword || !newPassword || !confirmPassword) {
      msg = t('setpw.err_required');
      msgKind = 'err';
      return;
    }
    if (newPassword.length < 8) {
      msg = t('setpw.err_short');
      msgKind = 'err';
      return;
    }
    if (newPassword !== confirmPassword) {
      msg = t('setpw.err_mismatch');
      msgKind = 'err';
      return;
    }
    saving = true;
    try {
      await gql(
        CONFIG as never,
        `mutation($o: String!, $n: String!, $k: String) { changePassword(oldPassword: $o, newPassword: $n, keepRefreshToken: $k) }`,
        { o: oldPassword, n: newPassword, k: getTokens()?.refreshToken ?? null },
      );
      msg = t('setpw.notice_ok');
      msgKind = 'ok';
      oldPassword = '';
      newPassword = '';
      confirmPassword = '';
    } catch (e) {
      const err = e as { code?: string; message?: string };
      msg = errorMap()[err.code ?? ''] ?? err.message ?? t('setpw.err_generic');
      msgKind = 'err';
    }
    saving = false;
  }
</script>

<Page>
  <PageHeader title={t('setpw.title')} subtitle={t('setpw.subtitle')} backHref="/profile" />

  <div style="padding-bottom:132px">
    {#if msg}
      <div class="edu-banner {msgKind === 'err' ? 'edu-banner-error' : 'edu-banner-ok'}" role={msgKind === 'err' ? 'alert' : 'status'}>
        <span class="edu-banner-dot" aria-hidden="true"></span><span>{msg}</span>
      </div>
    {/if}

    <Block strong inset class="edu-form-card edu-form-stack">
      <label class="edu-field-label">{t('setpw.old')}
        <input class="edu-field" type="password" bind:value={oldPassword} placeholder={t('setpw.old_ph')} autocomplete="current-password" />
      </label>
      <label class="edu-field-label">{t('setpw.new')}
        <input class="edu-field" type="password" bind:value={newPassword} placeholder={t('setpw.new_ph')} autocomplete="new-password" />
      </label>
      <label class="edu-field-label">{t('setpw.confirm')}
        <input class="edu-field" type="password" bind:value={confirmPassword} placeholder={t('setpw.confirm_ph')} autocomplete="new-password" />
      </label>
      <Button fill large class={saving ? 'edu-btn-loading' : undefined} disabled={saving} onclick={save}>{saving ? t('setpw.saving') : t('setpw.save')}</Button>
    </Block>
  </div>
</Page>
