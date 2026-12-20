<script lang="ts">
  import { onMount } from 'svelte';
  import PageHeader from '@edulink/mobile-core/ui/molecules/PageHeader.svelte';
  import { Button, Page } from 'framework7-svelte';
  import { handleCallback, startLogin } from '@edulink/mobile-core';
  import { CONFIG } from '../lib/config';

  let error = $state('');

  onMount(async () => {
    try {
      await handleCallback(CONFIG);
      window.location.replace('/');
    } catch {
      error = 'Login gagal diselesaikan. Silakan coba lagi.';
    }
  });
</script>

<Page>
  <PageHeader title="Masuk" />
  <section class="edu-hero" style="margin-top:8px;text-align:center" aria-label="Proses masuk">
    <p class="edu-hero-name" style="font-size:19px">{error ? 'Login belum selesai' : 'Menyelesaikan login…'}</p>
    <p class="edu-hero-sub">{error || 'Sebentar, kami menyiapkan beranda Anda.'}</p>
    {#if error}
      <div style="margin-top:16px"><Button fill large color="white" style="color:var(--f7-theme-color)" onclick={() => startLogin(CONFIG)}>Coba masuk lagi</Button></div>
    {/if}
  </section>
</Page>
