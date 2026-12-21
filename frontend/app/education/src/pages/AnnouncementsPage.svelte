<script lang="ts">
  import { onMount } from 'svelte';
  import { Page } from 'framework7-svelte';
  import PageHeader from '@edulink/mobile-core/ui/molecules/PageHeader.svelte';
  import EmptyState from '@edulink/mobile-core/ui/atoms/EmptyState.svelte';
  import LoadError from '@edulink/mobile-core/ui/molecules/LoadError.svelte';
  import { fmtDateTime, gql } from '@edulink/mobile-core';
  import { CONFIG } from '../lib/config';
  import { t } from '../lib/i18n.svelte';

  interface Announcement { id: string; title: string; body: string; audience: string; isPinned: boolean; publishedAt: string }

  let items = $state<Announcement[]>([]);
  let loaded = $state(false);
  let failed = $state(false);

  function audienceLabel(aud: string): string {
    const key = {
      all: 'announcements.aud_all',
      teacher: 'announcements.aud_teacher',
      student: 'announcements.aud_student',
      parent: 'announcements.aud_parent',
    }[aud];
    return key ? t(key) : aud;
  }

  async function load(): Promise<void> {
    failed = false;
    loaded = false;
    try {
      const res = await gql<{ announcements: Announcement[] }>(
        CONFIG as never,
        'query { announcements { id title body audience isPinned publishedAt } }',
      );
      items = res.announcements ?? [];
    } catch {
      failed = true;
    }
    loaded = true;
  }

  onMount(() => void load());
</script>

<Page>
  <PageHeader title={t('announcements.title')} subtitle={t('announcements.subtitle')} backHref="/" />
  <div class="page-body" style="padding-bottom:132px">
    {#if failed}
      <LoadError message={t('announcements.load_failed')} onRetry={() => void load()} />
    {:else if !loaded}
      <div class="list-gap" aria-busy="true">
        <div class="edu-skeleton" style="height:110px"></div>
        <div class="edu-skeleton" style="height:96px"></div>
      </div>
    {:else if items.length === 0}
      <EmptyState title={t('announcements.empty_title')} body={t('announcements.empty_body')} icon="M18 8a6 6 0 1 0-12 0c0 7-3 8-3 8h18s-3-1-3-8M13.7 21a2 2 0 0 1-3.4 0" />
    {:else}
      <div class="list-gap">
        {#each items as a (a.id)}
          <div class="edu-card">
            <div class="edu-card-head">
              <span class="edu-card-title">{a.title}</span>
              {#if a.isPinned}<span class="dash-chip dash-chip-primary">{t('announcements.pinned')}</span>{/if}
              <span class="dash-chip dash-chip-neutral">{audienceLabel(a.audience)}</span>
            </div>
            <p class="muted-note" style="margin-top:6px">{a.body}</p>
            <div class="edu-card-meta"><span class="edu-meta-item">{fmtDateTime(a.publishedAt, '')}</span></div>
          </div>
        {/each}
      </div>
    {/if}
  </div>
</Page>
