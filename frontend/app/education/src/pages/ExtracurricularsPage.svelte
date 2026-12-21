<script lang="ts">
  import { onMount } from 'svelte';
  import { Page } from 'framework7-svelte';
  import PageHeader from '@edulink/mobile-core/ui/molecules/PageHeader.svelte';
  import EmptyState from '@edulink/mobile-core/ui/atoms/EmptyState.svelte';
  import LoadError from '@edulink/mobile-core/ui/molecules/LoadError.svelte';
  import { gql } from '@edulink/mobile-core';
  import { CONFIG } from '../lib/config';
  import { t } from '../lib/i18n.svelte';

  interface Extracurricular { id: string; name: string; schedule: string | null; description: string | null }

  let items = $state<Extracurricular[]>([]);
  let loaded = $state(false);
  let failed = $state(false);

  async function load(): Promise<void> {
    failed = false;
    loaded = false;
    try {
      const res = await gql<{ extracurriculars: Extracurricular[] }>(
        CONFIG as never,
        'query { extracurriculars { id name schedule description } }',
      );
      items = res.extracurriculars ?? [];
    } catch {
      failed = true;
    }
    loaded = true;
  }

  onMount(() => void load());
</script>

<Page>
  <PageHeader title={t('extracurriculars.title')} subtitle={t('extracurriculars.subtitle')} backHref="/" />
  <div class="page-body" style="padding-bottom:132px">
    {#if failed}
      <LoadError message={t('extracurriculars.load_failed')} onRetry={() => void load()} />
    {:else if !loaded}
      <div class="list-gap" aria-busy="true">
        <div class="edu-skeleton" style="height:110px"></div>
        <div class="edu-skeleton" style="height:96px"></div>
      </div>
    {:else if items.length === 0}
      <EmptyState title={t('extracurriculars.empty_title')} body={t('extracurriculars.empty_body')} icon="M12 7v5l3 2M21 12a9 9 0 1 1-18 0 9 9 0 0 1 18 0Z" />
    {:else}
      <div class="list-gap">
        {#each items as x (x.id)}
          <div class="edu-card">
            <div class="edu-card-head">
              <span class="edu-card-title">{x.name}</span>
              {#if x.schedule}<span class="dash-chip dash-chip-neutral">{x.schedule}</span>{/if}
            </div>
            {#if x.description}<p class="muted-note">{x.description}</p>{/if}
          </div>
        {/each}
      </div>
    {/if}
  </div>
</Page>
