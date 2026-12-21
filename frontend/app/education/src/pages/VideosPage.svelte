<script lang="ts">
  import { onMount } from 'svelte';
  import { Page } from 'framework7-svelte';
  import PageHeader from '@edulink/mobile-core/ui/molecules/PageHeader.svelte';
  import EmptyState from '@edulink/mobile-core/ui/atoms/EmptyState.svelte';
  import LoadError from '@edulink/mobile-core/ui/molecules/LoadError.svelte';
  import { fmtDateTime, fmtFileSize, gql } from '@edulink/mobile-core';
  import { CONFIG } from '../lib/config';
  import { getMe, getMyChildren, getStudentDashboard, resolveEducationRole, type ChildItem } from '../lib/data';
  import { t } from '../lib/i18n.svelte';

  interface VideoItem {
    id: string;
    classId: string;
    title: string;
    description: string | null;
    status: string;
    durationSeconds: number | null;
    sizeBytes: number;
    segmentsCount: number;
    segmentSeconds: number;
    thumbnailUrl: string | null;
    embedUrl: string;
    renditions: Array<{ name: string }>;
    createdAt: string;
  }

  let items = $state<VideoItem[]>([]);
  let children = $state<ChildItem[]>([]);
  let selectedChildId = $state('');
  let isParent = $state(false);
  let loaded = $state(false);
  let failed = $state(false);

  function durationLabel(sec: number | null): string {
    if (!sec || sec <= 0) return '—';
    const m = Math.floor(sec / 60);
    const s = Math.round(sec % 60);
    return `${m}:${String(s).padStart(2, '0')}`;
  }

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
      const res = await gql<{ learningVideos: VideoItem[] }>(
        CONFIG as never,
        'query($cid: ID) { learningVideos(classId: $cid, status: "ready") { id classId title description status durationSeconds sizeBytes segmentsCount segmentSeconds thumbnailUrl embedUrl renditions { name } createdAt } }',
        { cid: myEnr?.classId ?? null },
      );
      items = res.learningVideos ?? [];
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
  <PageHeader title={t('videos.title')} subtitle={t('videos.subtitle')} backHref="/" />
  <div class="page-body" style="padding-bottom:132px">
    {#if isParent && children.length > 1}
      <div class="dash-chips" style="margin-bottom:10px">
        {#each children as c (c.id)}
          <button type="button" class="dash-pick" class:active={selectedChildId === c.id} aria-pressed={selectedChildId === c.id} onclick={() => void pickChild(c.id)}>{c.fullName}</button>
        {/each}
      </div>
    {/if}
    {#if failed}
      <LoadError message={t('videos.load_failed')} onRetry={() => void load()} />
    {:else if !loaded}
      <div class="list-gap" aria-busy="true">
        <div class="edu-skeleton" style="height:190px"></div>
        <div class="edu-skeleton" style="height:190px"></div>
      </div>
    {:else if items.length === 0}
      <EmptyState title={t('videos.empty_title')} body={t('videos.empty_body')} icon="M10 8.5v7l6-3.5-6-3.5ZM21 8H3v8h18V8Z" />
    {:else}
      <div class="list-gap">
        {#each items as v (v.id)}
          <a class="edu-card" href={v.embedUrl} target="_blank" rel="noopener noreferrer" style="display:block;text-decoration:none">
            {#if v.thumbnailUrl}
              <img src={v.thumbnailUrl} alt={v.title} style="width:100%;aspect-ratio:16/9;object-fit:cover;border-radius:12px" loading="lazy" />
            {:else}
              <div style="width:100%;aspect-ratio:16/9;border-radius:12px;background:var(--edu-card-alt, #1c1c22);display:flex;align-items:center;justify-content:center;color:var(--edu-ink-soft, #9a9aa5);font-size:13px">{t('videos.processing')}</div>
            {/if}
            <div class="edu-card-head" style="margin-top:10px">
              <span class="edu-card-title">{v.title}</span>
              <span class="dash-chip dash-chip-primary">{t('videos.watch')}</span>
            </div>
            {#if v.description}<p class="muted-note">{v.description}</p>{/if}
            <div class="edu-card-meta">
              <span class="edu-meta-item">{durationLabel(v.durationSeconds)} · {fmtFileSize(v.sizeBytes)}</span>
              <span class="edu-meta-item">{v.segmentsCount} part × {v.segmentSeconds} dt · {v.renditions.length} resolusi</span>
              <span class="edu-meta-item">{fmtDateTime(v.createdAt, '')}</span>
            </div>
          </a>
        {/each}
      </div>
    {/if}
  </div>
</Page>
