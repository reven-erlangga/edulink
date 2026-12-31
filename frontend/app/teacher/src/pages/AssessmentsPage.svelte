<script lang="ts">
  import { onMount } from 'svelte';
  import { Page } from 'framework7-svelte';
  import PageHeader from '@edulink/mobile-core/ui/molecules/PageHeader.svelte';
  import LoadError from '@edulink/mobile-core/ui/molecules/LoadError.svelte';
  import EduCard from '@edulink/mobile-core/ui/molecules/EduCard.svelte';
  import EmptyState from '@edulink/mobile-core/ui/atoms/EmptyState.svelte';
  import { gql, tabLink } from '@edulink/mobile-core';
  import { CONFIG } from '../lib/config';
  import { getClasses, type ClassItem } from '../lib/data';
  import { t } from '../lib/i18n.svelte';

  interface Assessment {
    id: string;
    title: string;
    maxScore: number;
  }

  interface ClassGroup {
    classId: string;
    className: string;
    assessments: Assessment[];
  }

  let groups = $state<ClassGroup[]>([]);
  let loaded = $state(false);
  let failed = $state(false);
  let query = $state('');

  const filteredGroups = $derived.by(() => {
    const q = query.trim().toLowerCase();
    if (!q) return groups;
    return groups
      .map((g) => ({
        ...g,
        assessments: g.assessments.filter((a) => `${a.title} ${g.className}`.toLowerCase().includes(q)),
      }))
      .filter((g) => g.assessments.length > 0);
  });
  const totalAssessments = $derived(groups.reduce((n, g) => n + g.assessments.length, 0));

  async function load(): Promise<void> {
    failed = false;
    loaded = false;
    try {
      const classes: ClassItem[] = await getClasses().catch(() => []);
      groups = await Promise.all(
        classes.map(async (c) => {
          const data = await gql<{ assessments: Assessment[] }>(
            CONFIG as never,
            `query($c: ID!) { assessments(classId: $c) { id title maxScore } }`,
            { c: c.id },
          ).catch(() => ({ assessments: [] as Assessment[] }));
          return { classId: c.id, className: c.name, assessments: data.assessments ?? [] };
        }),
      );
    } catch {
      failed = true;
    }
    loaded = true;
  }

  onMount(() => void load());
</script>

<Page>
  <PageHeader title={t('assessments.title')} subtitle={t('assessments.subtitle')} backHref="/grades" />

  <div style="padding-bottom:132px">
    {#if !loaded}
      <div class="dash-list" style="margin:16px" aria-busy="true" aria-label={t('common.loading')}>
        <div class="edu-skeleton" style="height:76px"></div>
        <div class="edu-skeleton" style="height:76px"></div>
        <div class="edu-skeleton" style="height:76px"></div>
      </div>
    {:else if failed}
      <LoadError message={t('assessments.err_load')} onRetry={load} />
    {:else if totalAssessments === 0}
      <div class="page-pad-x">
        <EmptyState compact title={t('assessments.empty_title')} body={t('assessments.empty_body')} icon="M4 20V11M10 20V5M16 20v-7M21 20H3" />
        <a class="prevent-router edu-btn-outline" style="margin-top:8px" href="/grades/new" onclick={(e: Event) => tabLink(e, '/grades/new')}>{t('assessments.create')}</a>
      </div>
    {:else}
      <div style="margin:12px 16px 0">
        <input
          type="search"
          class="edu-field"
          value={query}
          placeholder={t('assessments.search_ph')}
          aria-label={t('assessments.search_ph')}
          oninput={(e: Event) => (query = (e.currentTarget as HTMLInputElement).value)}
        />
      </div>
      {#if filteredGroups.length === 0}
        <div class="page-pad-x" style="margin-top:12px">
          <EmptyState compact title={t('assessments.no_results_title')} body={t('assessments.no_results_body')} icon="M11 19a8 8 0 1 0 0-16 8 8 0 0 0 0 16Zm10 2-4.3-4.3" />
        </div>
      {:else}
        {#each filteredGroups as g (g.classId)}
          <h2 class="page-section">{g.className}</h2>
          <div class="dash-list" style="margin:0 16px">
            {#each g.assessments as a (a.id)}
              <EduCard href={`/grades/input?classId=${g.classId}&assessment=${a.id}`} onclick={(e: Event) => tabLink(e, `/grades/input?classId=${g.classId}&assessment=${a.id}`)}>
                <span class="edu-card-head">
                  <span class="edu-card-title">{a.title}</span>
                  <span class="dash-chip dash-chip-primary">{t('assessments.max', { max: a.maxScore })}</span>
                </span>
                <span class="edu-card-meta">
                  <span class="dash-meta-item">{g.className}</span>
                  <span class="dash-meta-item">{t('assessments.enter_hint')}</span>
                </span>
              </EduCard>
            {/each}
          </div>
        {/each}
      {/if}
    {/if}
  </div>
</Page>
