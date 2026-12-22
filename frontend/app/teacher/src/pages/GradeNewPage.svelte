<script lang="ts">
  import { onMount } from 'svelte';
  import { Page } from 'framework7-svelte';
  import { gql } from '@edulink/mobile-core';
  import PageHeader from '@edulink/mobile-core/ui/molecules/PageHeader.svelte';
  import LoadError from '@edulink/mobile-core/ui/molecules/LoadError.svelte';
  import { goTab } from '@edulink/mobile-core';
  import { CONFIG } from '../lib/config';
  import { getClasses, getSubjects, type ClassItem, type Subject } from '../lib/data';
  import { t } from '../lib/i18n.svelte';


  let classes = $state<ClassItem[]>([]);
  let subjects = $state<Subject[]>([]);
  let classId = $state('');
  let subjectId = $state('');
  let title = $state('');
  let category = $state('daily');
  let assessmentDate = $state('');
  let maxScore = $state('100');
  let loadFailed = $state(false);
  let saving = $state(false);
  let loaded = $state(false);
  let msg = $state('');

  const CATEGORIES = [
    { value: 'daily', labelKey: 'gradenew.cat_daily' },
    { value: 'midterm', labelKey: 'gradenew.cat_midterm' },
    { value: 'final', labelKey: 'gradenew.cat_final' },
  ];

  async function init(): Promise<void> {
    loadFailed = false;
    try {
      const [cls, sub] = await Promise.all([
        getClasses(),
        getSubjects().catch(() => [] as Subject[]),
      ]);
      classes = cls;
      subjects = sub;
      classId = classes[0]?.id ?? '';
    } catch {
      loadFailed = true;
    }
    loaded = true;
  }

  onMount(() => void init());

  async function save(): Promise<void> {
    msg = '';
    if (!classId) {
      msg = t('gradenew.err_class');
      return;
    }
    if (!title.trim()) {
      msg = t('gradenew.err_title');
      return;
    }
    const ms = Number(maxScore);
    if (!Number.isFinite(ms) || ms <= 0 || ms > 1000) {
      msg = t('gradenew.err_max');
      return;
    }
    saving = true;
    try {
      const res = await gql<{ createAssessment: { id: string } | null }>(
        CONFIG as never,
        `mutation($c: ID!, $t: String!, $s: ID, $d: String, $cat: String, $ms: Float) {
          createAssessment(classId: $c, title: $t, subjectId: $s, assessmentType: "uh", assessmentDate: $d, category: $cat, maxScore: $ms) { id }
        }`,
        {
          c: classId,
          t: title.trim(),
          s: subjectId || null,
          d: assessmentDate || null,
          cat: category,
          ms,
        },
      );
      if (!res.createAssessment) throw new Error('gagal membuat penilaian');
      goTab(`/grades/input?classId=${classId}&assessment=${res.createAssessment.id}`);
    } catch (e) {
      msg = e instanceof Error ? e.message : t('gradenew.err_save');
    }
    saving = false;
  }
</script>

<Page>
  <PageHeader title={t('gradenew.title')} subtitle={t('gradenew.subtitle')} backHref="/grades" />

  <div style="padding-bottom:132px">
    {#if loadFailed}
      <LoadError message={t('gradenew.err_load')} onRetry={init} />
    {/if}

    {#if msg}
      <div class="edu-banner edu-banner-error" role="alert">
        <span class="edu-banner-dot" aria-hidden="true"></span><span>{msg}</span>
      </div>
    {/if}

    {#if !loaded}
      <div class="inline-form" aria-busy="true" aria-label={t('gradenew.loading')}>
        {#each Array(4) as _, i}
          <div class="edu-skeleton" style="width:36%;height:13px;border-radius:999px"></div>
          <div class="edu-skeleton" style="height:46px;border-radius:12px"></div>
        {/each}
        <div class="edu-skeleton" style="height:46px;width:150px;border-radius:999px"></div>
      </div>
    {:else}
    <div class="inline-form">
      <div class="edu-field-label"><span class="edu-field-label-text">{t('gradenew.class')}</span>
<select aria-label={t('gradenew.class')} class="edu-field" bind:value={classId}>
          {#each classes as c (c.id)}
            <option value={c.id}>{c.name}</option>
          {/each}
        </select></div>
      <div class="edu-field-label"><span class="edu-field-label-text">{t('gradenew.subject_optional')}</span>
<select aria-label={t('gradenew.subject_optional')} class="edu-field" bind:value={subjectId}>
          <option value="">{t('gradenew.subject_any')}</option>
          {#each subjects as s (s.id)}
            <option value={s.id}>{s.name}</option>
          {/each}
        </select></div>
      <label class="edu-field-label">{t('gradenew.title_label')}
        <input class="edu-field" type="text" bind:value={title} placeholder={t('gradenew.title_ph')} />
      </label>
      <div class="inline-form-row">
        <div class="edu-field-label"><span class="edu-field-label-text">{t('gradenew.category')}</span>
<select aria-label={t('gradenew.category')} class="edu-field" bind:value={category}>
            {#each CATEGORIES as c (c.value)}
              <option value={c.value}>{t(c.labelKey)}</option>
            {/each}
          </select></div>
        <label class="edu-field-label">{t('gradenew.date')}
          <input class="edu-field" type="date" bind:value={assessmentDate} />
        </label>
        <label class="edu-field-label">{t('gradenew.max_score')}
          <input class="edu-field" type="number" min="1" max="1000" bind:value={maxScore} />
        </label>
      </div>
      <div class="form-actions">
        <button type="button" class="edu-btn-primary" disabled={saving} onclick={() => void save()}>
          {saving ? t('gradenew.saving') : t('gradenew.submit')}
        </button>
      </div>
    </div>
    {/if}
  </div>
</Page>
