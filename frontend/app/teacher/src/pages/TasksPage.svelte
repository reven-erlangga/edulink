<script lang="ts">
  import { onMount } from 'svelte';
  import { Page } from 'framework7-svelte';
  import { fmtDateOnly, gql } from '@edulink/mobile-core';
  import PageHeader from '@edulink/mobile-core/ui/molecules/PageHeader.svelte';
  import LoadError from '@edulink/mobile-core/ui/molecules/LoadError.svelte';
  import EmptyState from '@edulink/mobile-core/ui/atoms/EmptyState.svelte';
  import { CONFIG } from '../lib/config';
  import { academicToday, getMe, getTeacherDirectory, type MeInfo, type TeacherDirectoryItem } from '../lib/data';
  import { loadAcademicContextBundle } from '../lib/academic-context';
  import { t } from '../lib/i18n.svelte';

  interface StaffTask {
    id: string;
    title: string;
    description: string | null;
    taskType: string;
    assigneeUserId: string;
    assigneeName: string | null;
    assignedBy: string | null;
    assignedByName: string | null;
    dueDate: string | null;
    status: string;
    createdAt: string;
    completedAt: string | null;
  }

  const TASK_TYPES = ['extracurricular_head', 'duty_teacher', 'homeroom', 'committee', 'general'] as const;
  const STATUSES = ['assigned', 'in_progress', 'done'] as const;

  let me = $state<MeInfo | null>(null);
  let tasks = $state<StaffTask[]>([]);
  let teachers = $state<TeacherDirectoryItem[]>([]);
  let loaded = $state(false);
  let failed = $state(false);
  let busy = $state(false);
  let busyId = $state('');
  let msg = $state('');
  let msgKind = $state<'ok' | 'err'>('ok');

  let assigneeId = $state('');
  let taskType = $state<string>('duty_teacher');
  let title = $state('');
  let description = $state('');
  let dueDate = $state('');

  const isManager = $derived(
    Boolean(me?.roles.some((r) => ['owner', 'admin', 'principal'].includes(r.role))),
  );

  async function load(): Promise<void> {
    failed = false;
    loaded = false;
    try {
      const [meRes, taskRes, dirRes] = await Promise.all([
        getMe(),
        gql<{ staffTasks: StaffTask[] }>(
          CONFIG as never,
          `query { staffTasks { id title description taskType assigneeUserId assigneeName assignedBy assignedByName dueDate status createdAt completedAt } }`,
        ),
        getTeacherDirectory().catch(() => [] as TeacherDirectoryItem[]),
      ]);
      me = meRes;
      tasks = taskRes.staffTasks ?? [];
      teachers = dirRes;
      if (!teachers.some((x) => x.userId === assigneeId)) assigneeId = teachers[0]?.userId ?? '';
    } catch {
      failed = true;
    }
    loaded = true;
  }

  async function assign(): Promise<void> {
    msg = '';
    if (!assigneeId || !title.trim()) {
      msg = t('tasks.err_required');
      msgKind = 'err';
      return;
    }
    busy = true;
    try {
      await gql(
        CONFIG as never,
        `mutation($a: ID!, $tt: String!, $ti: String!, $d: String, $due: String) {
          assignStaffTask(assigneeUserId: $a, taskType: $tt, title: $ti, description: $d, dueDate: $due) { id }
        }`,
        { a: assigneeId, tt: taskType, ti: title.trim(), d: description.trim() || null, due: dueDate || null },
      );
      title = '';
      description = '';
      dueDate = '';
      msg = t('tasks.notice_assigned');
      msgKind = 'ok';
      await load();
    } catch (e) {
      msg = e instanceof Error ? e.message : t('tasks.err_assign');
      msgKind = 'err';
    }
    busy = false;
  }

  async function setStatus(task: StaffTask, status: string): Promise<void> {
    busyId = task.id;
    msg = '';
    try {
      await gql(
        CONFIG as never,
        `mutation($id: ID!, $st: String!) { updateStaffTaskStatus(taskId: $id, status: $st) { id status } }`,
        { id: task.id, st: status },
      );
      await load();
    } catch (e) {
      msg = e instanceof Error ? e.message : 'Gagal mengubah status tugas.';
      msgKind = 'err';
    }
    busyId = '';
  }

  async function remove(task: StaffTask): Promise<void> {
    busyId = task.id;
    msg = '';
    try {
      await gql(CONFIG as never, `mutation($id: ID!) { deleteStaffTask(taskId: $id) }`, { id: task.id });
      await load();
    } catch (e) {
      msg = e instanceof Error ? e.message : 'Gagal menghapus tugas.';
      msgKind = 'err';
    }
    busyId = '';
  }

  const typeLabel = (v: string): string => t(`tasks.type.${v}`);
  const statusLabel = (v: string): string => t(`tasks.status.${v}`);
  let today = $state(academicToday());

  onMount(() => {
    void (async () => {
      const bundle = await loadAcademicContextBundle().catch(() => null);
      if (bundle?.context.today) today = bundle.context.today;
    })();
    void load();
  });
</script>

<Page>
  <PageHeader title={t('tasks.title')} subtitle={t('tasks.subtitle')} notifyHref="/notifications" />

  <div class="page-body" style="padding-bottom:132px">
    {#if failed}
      <LoadError message={t('tasks.err_load')} onRetry={load} />
    {/if}
    {#if msg}
      <div class="edu-banner {msgKind === 'err' ? 'edu-banner-error' : 'edu-banner-ok'}" role={msgKind === 'err' ? 'alert' : 'status'}>
        <span class="edu-banner-dot" aria-hidden="true"></span><span>{msg}</span>
      </div>
    {/if}

    {#if isManager}
      <h2 class="page-section">{t('tasks.assign_title')}</h2>
      <div class="inline-form">
        <div class="inline-form-row">
          <div class="edu-field-label"><span class="edu-field-label-text">{t('tasks.assignee')}</span>
<select aria-label="{t('tasks.assignee')}" class="edu-field" bind:value={assigneeId}>
              {#if teachers.length === 0}<option value="">—</option>{/if}
              {#each teachers as tc (tc.id)}<option value={tc.userId}>{tc.fullName}</option>{/each}
            </select></div>
          <div class="edu-field-label"><span class="edu-field-label-text">{t('tasks.type')}</span>
<select aria-label="{t('tasks.type')}" class="edu-field" bind:value={taskType}>
              {#each TASK_TYPES as tt (tt)}<option value={tt}>{typeLabel(tt)}</option>{/each}
            </select></div>
        </div>
        <label class="edu-field-label">{t('tasks.name')}
          <input class="edu-field" type="text" bind:value={title} placeholder={t('tasks.title_ph')} />
        </label>
        <label class="edu-field-label">{t('tasks.description')}
          <textarea class="edu-field" rows="2" bind:value={description} placeholder={t('tasks.desc_ph')}></textarea>
        </label>
        <label class="edu-field-label">{t('tasks.due')}
          <input class="edu-field" type="date" bind:value={dueDate} min={today} />
        </label>
        <div class="form-actions">
          <button type="button" class="edu-btn-primary" disabled={busy || teachers.length === 0} onclick={() => void assign()}>
            {busy ? t('common.saving') : t('tasks.submit')}
          </button>
        </div>
      </div>
    {/if}

    <h2 class="page-section">{t('tasks.list')} {#if tasks.length > 0}<span class="section-count">{tasks.length}</span>{/if}</h2>
    {#if !loaded}
      <div class="list-gap" aria-busy="true" aria-label={t('common.loading')}>
        <div class="edu-skeleton" style="height:84px"></div>
        <div class="edu-skeleton" style="height:84px"></div>
      </div>
    {:else if tasks.length === 0}
      <div class="page-pad-x">
        <EmptyState
          title={t('tasks.empty_title')}
          body={t('tasks.empty_body')}
          icon="M9 11l3 3 8-8M20 12v6a2 2 0 0 1-2 2H6a2 2 0 0 1-2-2V6a2 2 0 0 1 2-2h9"
        />
      </div>
    {:else}
      <div class="list-gap">
        {#each tasks as task (task.id)}
          <div class="edu-card task-card" data-status={task.status}>
            <div class="edu-card-head">
              <span class="edu-card-title">{task.title}</span>
              <span class={`dash-chip ${task.status === 'done' ? 'dash-chip-success' : task.status === 'in_progress' ? 'dash-chip-warn' : 'dash-chip-neutral'}`}>{statusLabel(task.status)}</span>
            </div>
            <div class="edu-card-meta">
              <span class="dash-chip">{typeLabel(task.taskType)}</span>
              {#if isManager && task.assigneeName}<span class="edu-meta-item">{t('tasks.for')}: {task.assigneeName}</span>{/if}
              {#if task.assignedByName}<span class="edu-meta-item">{t('tasks.by')}: {task.assignedByName}</span>{/if}
              {#if task.dueDate}<span class="edu-meta-item">Tenggat {fmtDateOnly(task.dueDate, '')}</span>{/if}
            </div>
            {#if task.description}<p class="muted-note" style="margin:6px 0 0">{task.description}</p>{/if}
            <div class="form-actions" style="margin-top:10px">
              {#if task.status !== 'done'}
                {#if task.status === 'assigned'}
                  <button type="button" class="edu-btn-outline" disabled={busyId === task.id} onclick={() => void setStatus(task, 'in_progress')}>{t('tasks.mark_progress')}</button>
                {/if}
                <button type="button" class="edu-btn-primary" disabled={busyId === task.id} onclick={() => void setStatus(task, 'done')}>{t('tasks.mark_done')}</button>
              {:else}
                <button type="button" class="edu-btn-outline" disabled={busyId === task.id} onclick={() => void setStatus(task, 'assigned')}>{t('tasks.mark_open')}</button>
              {/if}
              {#if isManager}
                <button type="button" class="edu-btn-outline-danger" disabled={busyId === task.id} onclick={() => void remove(task)}>Hapus</button>
              {/if}
            </div>
          </div>
        {/each}
      </div>
    {/if}
  </div>
</Page>
