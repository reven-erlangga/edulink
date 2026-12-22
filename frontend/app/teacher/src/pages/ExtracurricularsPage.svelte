<script lang="ts">
  import { onMount } from 'svelte';
  import { Page } from 'framework7-svelte';
  import { gql } from '@edulink/mobile-core';
  import PageHeader from '@edulink/mobile-core/ui/molecules/PageHeader.svelte';
  import EmptyState from '@edulink/mobile-core/ui/atoms/EmptyState.svelte';
  import LoadError from '@edulink/mobile-core/ui/molecules/LoadError.svelte';
  import { CONFIG } from '../lib/config';
  import { getMe, getSchools, type School } from '../lib/data';
  import { t } from '../lib/i18n.svelte';

  interface Extra { id: string; schoolId: string | null; name: string; schedule: string | null; description: string | null; createdAt: string }

  let items = $state<Extra[]>([]);
  let schools = $state<School[]>([]);
  let loaded = $state(false);
  let failed = $state(false);
  let busy = $state(false);
  let msg = $state('');
  let msgKind = $state<'ok' | 'err'>('ok');
  let name = $state('');
  let schedule = $state('');
  let description = $state('');
  let schoolId = $state('');

  async function load(): Promise<void> {
    failed = false;
    loaded = false;
    try {
      const [ex, sc, me] = await Promise.all([
        gql<{ extracurriculars: Extra[] }>(CONFIG as never, `query { extracurriculars { id schoolId name schedule description createdAt } }`),
        getSchools().catch(() => [] as School[]),
        getMe().catch(() => null),
      ]);
      items = ex.extracurriculars ?? [];
      schools = sc;
      const mySchool = me?.roles.find((r) => r.schoolId)?.schoolId ?? '';
      if (!schools.some((s) => s.id === schoolId)) schoolId = mySchool || schools[0]?.id || '';
    } catch {
      failed = true;
    }
    loaded = true;
  }

  async function create(): Promise<void> {
    msg = '';
    if (!name.trim()) {
      msg = t('extra.err_name');
      msgKind = 'err';
      return;
    }
    busy = true;
    try {
      await gql(
        CONFIG as never,
        `mutation($n: String!, $sc: ID, $sch: String, $d: String) { createExtracurricular(name: $n, schoolId: $sc, schedule: $sch, description: $d) { id } }`,
        { n: name.trim(), sc: schoolId || null, sch: schedule.trim() || null, d: description.trim() || null },
      );
      name = '';
      schedule = '';
      description = '';
      msg = t('extra.notice_ok');
      msgKind = 'ok';
      await load();
    } catch (e) {
      msg = e instanceof Error ? e.message : t('extra.err_save');
      msgKind = 'err';
    }
    busy = false;
  }

  onMount(() => void load());
</script>

<Page>
  <PageHeader title={t('extra.title')} subtitle={t('extra.subtitle')} backHref="/" />

  <div style="padding-bottom:132px">
    {#if failed}
      <LoadError message={t('extra.err_load')} onRetry={load} />
    {/if}
    {#if msg}
      <div class="edu-banner {msgKind === 'err' ? 'edu-banner-error' : 'edu-banner-ok'}" role="status">
        <span class="edu-banner-dot" aria-hidden="true"></span><span>{msg}</span>
      </div>
    {/if}

    <div class="inline-form">
      <label class="edu-field-label">{t('extra.name')}
        <input class="edu-field" type="text" bind:value={name} placeholder={t('extra.name_ph')} />
      </label>
      <label class="edu-field-label">{t('extra.schedule')}
        <input class="edu-field" type="text" bind:value={schedule} placeholder={t('extra.schedule_ph')} />
      </label>
      <label class="edu-field-label">{t('extra.description')}
        <textarea class="edu-field" rows="2" bind:value={description} placeholder={t('extra.description_ph')}></textarea>
      </label>
      <div class="form-actions">
        <button type="button" class="edu-btn-primary" disabled={busy} onclick={() => void create()}>{busy ? t('extra.saving') : t('extra.add')}</button>
      </div>
    </div>

    <h2 class="page-section">{t('extra.list')}</h2>
    {#if !loaded}
      <div class="list-gap"><div class="edu-skeleton" style="height:76px"></div></div>
    {:else if items.length === 0}
      <div class="page-pad-x"><EmptyState title={t('extra.empty_title')} body={t('extra.empty_body')} icon="M12 2l3 6 7 1-5 5 1 7-6-3-6 3 1-7-5-5 7-1z" /></div>
    {:else}
      <div class="list-gap">
        {#each items as e (e.id)}
          <div class="dash-card dash-card-plain">
            <div class="dash-card-head">
              <span class="dash-card-title">{e.name}</span>
              {#if e.schedule}<span class="dash-chip">{e.schedule}</span>{/if}
            </div>
            {#if e.description}<p class="muted-note" style="margin:6px 0 0">{e.description}</p>{/if}
          </div>
        {/each}
      </div>
    {/if}
  </div>
</Page>
