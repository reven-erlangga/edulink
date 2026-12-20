<script lang="ts">
  import { onMount } from 'svelte';
  import { Block, Button, Page } from 'framework7-svelte';
  import { gql } from '@edulink/mobile-core';
  import PageHeader from '@edulink/mobile-core/ui/molecules/PageHeader.svelte';
  import { CONFIG } from '../lib/config';
  import { getMe, type MeInfo } from '../lib/data';
  import { t } from '../lib/i18n.svelte';

  let fullName = $state('');
  let phone = $state('');
  let email = $state('');
  let loaded = $state(false);
  let saving = $state(false);
  let msg = $state('');
  let msgKind = $state<'ok' | 'err'>('ok');

  onMount(async () => {
    const me: MeInfo | null = await getMe().catch(() => null);
    fullName = me?.fullName ?? '';
    phone = me?.phone ?? '';
    email = me?.email ?? '';
    loaded = true;
  });

  async function save(): Promise<void> {
    msg = '';
    if (!fullName.trim()) { msg = t('settings_profile.name_required'); msgKind = 'err'; return; }
    if (phone.trim().length > 30) { msg = t('settings_profile.phone_max'); msgKind = 'err'; return; }
    saving = true;
    try {
      const res = await gql<{ updateMyProfile: { fullName: string; phone: string | null } | null }>(
        CONFIG as never,
        `mutation($n: String, $p: String) { updateMyProfile(fullName: $n, phone: $p) { userId fullName email phone photoUrl roles { role schoolId } permissions } }`,
        { n: fullName.trim(), p: phone.trim() },
      );
      if (!res.updateMyProfile) { msg = t('settings_profile.save_failed'); msgKind = 'err'; }
      else { fullName = res.updateMyProfile.fullName; phone = res.updateMyProfile.phone ?? ''; msg = t('settings_profile.saved'); msgKind = 'ok'; }
    } catch (e) {
      msg = e instanceof Error ? e.message : t('settings_profile.save_error');
      msgKind = 'err';
    }
    saving = false;
  }
</script>

<Page>
  <PageHeader title={t('settings_profile.title')} subtitle={t('settings_profile.subtitle')} backHref="/profile" />
  <div class="page-body" style="padding-bottom:132px">
    {#if msg}
      <div class="edu-banner {msgKind === 'err' ? 'edu-banner-error' : 'edu-banner-ok'}" role={msgKind === 'err' ? 'alert' : 'status'}>
        <span class="edu-banner-dot" aria-hidden="true"></span><span>{msg}</span>
      </div>
    {/if}
    {#if !loaded}
      <div class="edu-form-card edu-form-stack" aria-busy="true" aria-label={t('common.loading')}>
        {#each Array(3) as _, i}
          <div class="edu-skeleton" style="width:34%;height:13px;border-radius:999px"></div>
          <div class="edu-skeleton" style="height:46px;border-radius:12px"></div>
        {/each}
        <div class="edu-skeleton" style="height:46px;border-radius:999px"></div>
      </div>
    {:else}
      <Block strong inset class="edu-form-card edu-form-stack">
        <label class="edu-field-label">{t('settings_profile.full_name')}
          <input class="edu-field" type="text" bind:value={fullName} placeholder={t('settings_profile.full_name')} autocomplete="name" />
        </label>
        <label class="edu-field-label">{t('settings_profile.phone')}
          <input class="edu-field" type="tel" bind:value={phone} placeholder="08xxxxxxxxxx" autocomplete="tel" />
        </label>
        <label class="edu-field-label">{t('settings_profile.email')}
          <input class="edu-field" type="email" value={email} readonly disabled aria-readonly="true" />
        </label>
        <p class="edu-form-hint">{t('settings_profile.email_hint')}</p>
        <Button fill large class={saving ? 'edu-btn-loading' : undefined} disabled={saving || !loaded} onclick={save}>{saving ? t('common.saving') : t('settings_profile.save')}</Button>
      </Block>
    {/if}
  </div>
</Page>
