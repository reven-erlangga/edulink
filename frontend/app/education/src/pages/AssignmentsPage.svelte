<script lang="ts">
  import { onMount } from 'svelte';
  import { Page } from 'framework7-svelte';
  import PageHeader from '@edulink/mobile-core/ui/molecules/PageHeader.svelte';
  import EmptyState from '@edulink/mobile-core/ui/atoms/EmptyState.svelte';
  import LoadError from '@edulink/mobile-core/ui/molecules/LoadError.svelte';
  import { fmtDateTime, gql, tabLink } from '@edulink/mobile-core';
  import { CONFIG } from '../lib/config';
  import { getMe, getMyChildren, getStudentDashboard, resolveEducationRole, type ChildItem } from '../lib/data';
  import { t } from '../lib/i18n.svelte';

  interface Assignment { id: string; classId: string; title: string; description: string | null; dueAt: string | null; maxScore: number }
  interface MySubmission { assignmentId: string; score: number | null }

  let items = $state<Assignment[]>([]);
  let subs = $state<Record<string, MySubmission>>({});
  let children = $state<ChildItem[]>([]);
  let selectedChildId = $state('');
  let isParent = $state(false);
  let loaded = $state(false);
  let failed = $state(false);

  async function load(): Promise<void> {
    failed = false;
    loaded = false;
    try {
      const me = await getMe().catch(() => null);
      isParent = resolveEducationRole(me) === 'parent';
      if (isParent) {
        children = await getMyChildren().catch(() => []);
        if (!children.some((c) => c.id === selectedChildId)) selectedChildId = children[0]?.id ?? '';
      }
      const enr = await gql<{ enrollments: Array<{ studentId: string; classId: string }> }>(
        CONFIG as never,
        'query { enrollments { studentId classId } }',
      ).catch(() => ({ enrollments: [] as Array<{ studentId: string; classId: string }> }));
      let myEnr = isParent ? enr.enrollments.find((e) => e.studentId === selectedChildId) : undefined;
      if (!isParent && !myEnr) {
        const dash = await getStudentDashboard().catch(() => null);
        const ownStudentId = dash?.student?.id;
        myEnr = ownStudentId ? enr.enrollments.find((e) => e.studentId === ownStudentId) : undefined;
      }
      const classId = myEnr?.classId;
      const res = await gql<{ assignments: Assignment[] }>(
        CONFIG as never,
        'query($cid: ID) { assignments(classId: $cid) { id classId title description dueAt maxScore } }',
        { cid: classId ?? null },
      );
      items = (res.assignments ?? []).slice().sort((a, b) => (a.dueAt ?? '').localeCompare(b.dueAt ?? ''));
      if (!isParent) {
        const mine = await gql<{ mySubmissions: Array<{ assignmentId: string; score: number | null }> }>(
          CONFIG as never,
          'query { mySubmissions { assignmentId score } }',
        ).catch(() => null);
        subs = Object.fromEntries((mine?.mySubmissions ?? []).map((s) => [s.assignmentId, s]));
      }
    } catch {
      failed = true;
    }
    loaded = true;
  }

  async function pickChild(id: string): Promise<void> {
    selectedChildId = id;
    await load();
  }

  onMount(() => void load());
</script>

<Page>
  <PageHeader title={t('assignments.title')} subtitle={t('assignments.subtitle')} backHref="/" />
  <div class="page-body" style="padding-bottom:132px">
    {#if isParent && children.length > 1}
      <div class="dash-chips" style="margin-bottom:10px">
        {#each children as c (c.id)}
          <button type="button" class="dash-pick" class:active={selectedChildId === c.id} aria-pressed={selectedChildId === c.id} onclick={() => void pickChild(c.id)}>{c.fullName}</button>
        {/each}
      </div>
    {/if}
    {#if failed}
      <LoadError message={t('assignments.load_failed')} onRetry={() => void load()} />
    {:else if !loaded}
      <div class="list-gap" aria-busy="true">
        <div class="edu-skeleton" style="height:96px"></div>
        <div class="edu-skeleton" style="height:84px"></div>
      </div>
    {:else if items.length === 0}
      <EmptyState title={t('assignments.empty_title')} body={t('assignments.empty_body')} icon="M9 11l3 3 8-8M20 12v6a2 2 0 0 1-2 2H6a2 2 0 0 1-2-2V6a2 2 0 0 1 2-2h9" />
    {:else}
      <div class="list-gap">
        {#each items as a (a.id)}
          {@const sub = subs[a.id]}
          <a class="prevent-router edu-card" href={`/assignments/${a.id}${isParent && selectedChildId ? `?child=${selectedChildId}` : ''}`} onclick={(e: Event) => tabLink(e, `/assignments/${a.id}${isParent && selectedChildId ? `?child=${selectedChildId}` : ''}`)}>
            <div class="edu-card-head">
              <span class="edu-card-title">{a.title}</span>
              {#if !isParent}
                {#if sub?.score !== null && sub?.score !== undefined}
                  <span class="dash-chip dash-chip-success">{t('assignments.score_label')} {sub.score}</span>
                {:else if sub}
                  <span class="dash-chip dash-chip-primary">{t('assignments.status_submitted')}</span>
                {:else}
                  <span class="dash-chip dash-chip-warn">{t('assignments.status_not_submitted')}</span>
                {/if}
              {/if}
            </div>
            {#if a.description}<p class="muted-note">{a.description}</p>{/if}
            <div class="edu-card-meta">
              {#if a.dueAt}<span class="edu-meta-item">{t('assignments.due')} {fmtDateTime(a.dueAt, '')}</span>{/if}
              <span class="edu-meta-item">{t('assignments.max_score')} {a.maxScore}</span>
            </div>
          </a>
        {/each}
      </div>
    {/if}
  </div>
</Page>
