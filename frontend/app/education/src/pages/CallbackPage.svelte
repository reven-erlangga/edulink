<script lang="ts">
  import { onMount } from 'svelte';
  import { Button, Page } from 'framework7-svelte';
  import PageHeader from '@edulink/mobile-core/ui/molecules/PageHeader.svelte';
  import { handleCallback, startLogin } from '@edulink/mobile-core';
  import { CONFIG } from '../lib/config';
  import { t } from '../lib/i18n.svelte';

  let error = $state('');

  onMount(async () => {
    try {
      await handleCallback(CONFIG);
      let next = '/';
      try {
        const saved = sessionStorage.getItem('edulink_login_next');
        sessionStorage.removeItem('edulink_login_next');
        if (saved && saved.startsWith('/') && !saved.startsWith('//') && !saved.startsWith('/auth/')) next = saved;
      } catch {
        /* abaikan */
      }
      window.location.replace(next);
    } catch {
      error = t('auth.failed');
    }
  });
</script>

<Page>
  <PageHeader title={t('auth.title')} />
  <section class="edu-hero" style="margin-top:8px;text-align:center" aria-label={t('auth.title')}>
    <p class="edu-hero-name" style="font-size:19px">{error ? t('auth.incomplete') : t('auth.in_progress')}</p>
    <p class="edu-hero-sub">{error || t('auth.wait')}</p>
    {#if error}
      <div style="margin-top:16px"><Button fill large color="white" style="color:var(--f7-theme-color)" onclick={() => startLogin(CONFIG)}>{t('auth.retry')}</Button></div>
    {/if}
  </section>
</Page>
