<script lang="ts">
  import { onMount } from 'svelte';
  import { Page } from 'framework7-svelte';
  import PageHeader from '@edulink/mobile-core/ui/molecules/PageHeader.svelte';
  import EmptyState from '@edulink/mobile-core/ui/atoms/EmptyState.svelte';
  import LoadError from '@edulink/mobile-core/ui/molecules/LoadError.svelte';
  import { fmtDateTime, fmtFileSize, gql } from '@edulink/mobile-core';
  import { CONFIG } from '../lib/config';
  import { getClasses, getMe, getMyChildren, getStudentDashboard, resolveEducationRole, type ChildItem } from '../lib/data';
  import { t } from '../lib/i18n.svelte';

  interface Attachment { id: string; url: string; name: string; mime: string; sizeBytes: number }
  interface MaterialItem {
    id: string;
    classId: string;
    subjectId: string | null;
    title: string;
    description: string | null;
    url: string | null;
    videoId: string | null;
    createdAt: string;
    attachments: Attachment[];
  }

  let items = $state<MaterialItem[]>([]);
  let classes = $state<Array<{ id: string; name: string }>>([]);
  let subjects = $state<Array<{ id: string; name: string }>>([]);
  let videoEmbeds = $state<Record<string, string>>({});
  let children = $state<ChildItem[]>([]);
  let selectedChildId = $state('');
  let isParent = $state(false);
  let loaded = $state(false);
  let failed = $state(false);

  const className = (id: string) => classes.find((c) => c.id === id)?.name ?? t('materials.class_fallback');
  const subjectName = (id: string | null) => (id ? subjects.find((s) => s.id === id)?.name ?? '' : '');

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

      const subjectsPromise = gql<{ subjects: Array<{ id: string; name: string }> }>(
        CONFIG as never,
        'query { subjects { id name } }',
      ).catch(() => ({ subjects: [] as Array<{ id: string; name: string }> }));
      const [matRes, fetchedClasses, fetchedSubjects, vidRes] = await Promise.all([
        gql<{ materials: MaterialItem[] }>(
          CONFIG as never,
          'query($cid: ID) { materials(classId: $cid) { id classId subjectId title description url videoId createdAt attachments { id url name mime sizeBytes } } }',
          { cid: myEnr?.classId ?? null },
        ),
        getClasses(),
        subjectsPromise.then((r) => r.subjects ?? []),
        gql<{ learningVideos: Array<{ id: string; embedUrl: string }> }>(
          CONFIG as never,
          'query { learningVideos(status: "ready") { id embedUrl } }',
        ).catch(() => null),
      ]);
      items = (matRes.materials ?? []).slice().sort((a, b) => b.createdAt.localeCompare(a.createdAt));
      classes = fetchedClasses;
      subjects = fetchedSubjects;
      videoEmbeds = Object.fromEntries((vidRes?.learningVideos ?? []).map((v) => [v.id, v.embedUrl]));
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
  <PageHeader title={t('materials.title')} subtitle={t('materials.subtitle')} backHref="/" />
  <div class="page-body" style="padding-bottom:132px">
    {#if isParent && children.length > 1}
      <div class="dash-chips" style="margin-bottom:10px">
        {#each children as c (c.id)}
          <button type="button" class="dash-pick" class:active={selectedChildId === c.id} aria-pressed={selectedChildId === c.id} onclick={() => void pickChild(c.id)}>{c.fullName}</button>
        {/each}
      </div>
    {/if}
    {#if failed}
      <LoadError message={t('materials.load_failed')} onRetry={() => void load()} />
    {:else if !loaded}
      <div class="list-gap" aria-busy="true">
        <div class="edu-skeleton" style="height:110px"></div>
        <div class="edu-skeleton" style="height:96px"></div>
      </div>
    {:else if items.length === 0}
      <EmptyState title={t('materials.empty_title')} body={t('materials.empty_body')} icon="M11 5H6a2 2 0 0 0-2 2v11a2 2 0 0 0 2 2h11a2 2 0 0 0 2-2v-5m-1.4-9.4a2 2 0 1 1 2.8 2.8L12 15l-4 1 1-4 8.6-8.4Z" />
    {:else}
      <div class="list-gap">
        {#each items as m (m.id)}
          <div class="edu-card">
            <div class="edu-card-head">
              <span class="edu-card-title">{m.title}</span>
              {#if m.videoId && videoEmbeds[m.videoId]}
                <a class="dash-chip dash-chip-primary" href={videoEmbeds[m.videoId]} target="_blank" rel="noopener noreferrer">{t('materials.watch_video')}</a>
              {/if}
            </div>
            <div class="edu-card-meta">
              <span class="edu-meta-item">{className(m.classId)}{subjectName(m.subjectId) ? ` · ${subjectName(m.subjectId)}` : ''}</span>
              <span class="edu-meta-item">{fmtDateTime(m.createdAt, '')}</span>
            </div>
            {#if m.description}<p class="muted-note">{m.description}</p>{/if}
            {#each m.attachments as a (a.id)}
              <p class="muted-note">
                <a href={a.url} target="_blank" rel="noopener noreferrer">{a.name}</a> · {fmtFileSize(a.sizeBytes)}
              </p>
            {/each}
            {#if m.url}
              <p class="muted-note"><a href={m.url} target="_blank" rel="noopener noreferrer">{t('materials.open_link')}</a></p>
            {/if}
          </div>
        {/each}
      </div>
    {/if}
  </div>
</Page>
