<script lang="ts">
  import { onMount } from 'svelte';
  import { Page } from 'framework7-svelte';
  import PageHeader from '@edulink/mobile-core/ui/molecules/PageHeader.svelte';
  import EmptyState from '@edulink/mobile-core/ui/atoms/EmptyState.svelte';
  import { t } from '../lib/i18n.svelte';
  onMount(() => {
    let next = '/';
    try {
      const saved = sessionStorage.getItem('edulink_login_next');
      sessionStorage.removeItem('edulink_login_next');
      if (saved && saved.startsWith('/') && !saved.startsWith('//') && !saved.startsWith('/auth/')) next = saved;
    } catch {
      /* abaikan */
    }
    window.location.replace(next);
  });
</script>
<Page>
  <PageHeader title={t('callback.title')} />
  <div class="chat-page-body" aria-busy="true" aria-label={t('callback.redirecting')}>
    <div class="list-gap"><div class="edu-skeleton" style="height:96px"></div></div>
    <EmptyState title={t('callback.redirecting')} body={t('callback.wait')} icon="M12 2v4M12 18v4M4.9 4.9l2.8 2.8M16.3 16.3l2.8 2.8M2 12h4M18 12h4M4.9 19.1l2.8-2.8M16.3 7.7l2.8-2.8" />
  </div>
</Page>
