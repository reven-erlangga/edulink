<script lang="ts">
  import { onMount } from 'svelte';
  import { Page } from 'framework7-svelte';
  import PageHeader from '@edulink/mobile-core/ui/molecules/PageHeader.svelte';
  import EmptyState from '@edulink/mobile-core/ui/atoms/EmptyState.svelte';
  import { fmtDateOnly, gql } from '@edulink/mobile-core';
  import { CONFIG } from '../lib/config';
  import { getMe, resolveEducationRole } from '../lib/data';
  import { t } from '../lib/i18n.svelte';

  interface Bill { id: string; title: string; studentId: string; studentName: string; due: number; dueDate: string | null }

  let bills = $state<Bill[]>([]);
  let loaded = $state(false);
  let failed = $state(false);
  let busyId = $state('');
  let msg = $state('');
  let msgKind = $state<'ok' | 'err'>('ok');
  let role = $state<'student' | 'parent' | null>(null);

  interface Props { f7route?: { query?: Record<string, string> } }
  let { f7route }: Props = $props();
  const hasDetailContext = $derived(Boolean(f7route?.query?.child));

  async function load(): Promise<void> {
    failed = false;
    loaded = false;
    try {
      const me = await getMe().catch(() => null);
      role = resolveEducationRole(me);
      const data = await gql<{ myBills: Bill[] }>(
        CONFIG as never,
        `query { myBills { id title studentId studentName due dueDate } }`,
      );
      bills = data.myBills ?? [];
    } catch {
      failed = true;
    }
    loaded = true;
  }

  async function pay(bill: Bill): Promise<void> {
    msg = '';
    busyId = bill.id;
    try {
      const res = await gql<{ createBillPaymentLink: { redirectUrl: string | null; snapToken: string | null } }>(
        CONFIG as never,
        `mutation($id: ID!) { createBillPaymentLink(studentBillId: $id) { orderId snapToken redirectUrl grossAmount status } }`,
        { id: bill.id },
      );
      const link = res.createBillPaymentLink;
      if (!link?.redirectUrl) throw new Error(t('bills.link_unavailable'));
      window.location.href = link.redirectUrl;
    } catch (e) {
      const err = e as { message?: string };
      msg = err.message ?? t('bills.pay_failed');
      msgKind = 'err';
      busyId = '';
    }
  }

  onMount(() => void load());
</script>

<Page>
  <PageHeader title={t('bills.title')} subtitle={t('bills.subtitle')} backHref={hasDetailContext ? '/' : undefined} />
  <div class="page-body" style="padding-bottom:132px" class:edu-parent-bills={role === 'parent'} class:edu-student-bills={role === 'student'}>
    {#if msg}
      <div class="edu-banner {msgKind === 'err' ? 'edu-banner-error' : 'edu-banner-ok'}" role={msgKind === 'err' ? 'alert' : 'status'}>
        <span class="edu-banner-dot" aria-hidden="true"></span><span>{msg}</span>
      </div>
    {/if}
    {#if failed}
      <div class="page-pad-x" style="padding-top:12px">
        <EmptyState title={t('bills.load_failed')} body={t('common.check_connection')} icon="M3 6h18v13H3zM3 10h18" />
      </div>
    {:else if !loaded}
      <div class="list-gap" aria-busy="true">
        <div class="edu-skeleton" style="height:96px"></div>
        <div class="edu-skeleton" style="height:84px"></div>
      </div>
    {:else if bills.length === 0}
      <div class="page-pad-x" style="padding-top:12px">
        <EmptyState title={t('bills.all_paid_title')} body={t('bills.all_paid_body')} icon="M9 11l3 3 8-8M20 12v6a2 2 0 0 1-2 2H6a2 2 0 0 1-2-2V6a2 2 0 0 1 2-2h9" />
      </div>
    {:else}
      <div class="edu-summary-chips">
        <span class="edu-summary-chip"><strong>{bills.length}</strong> {t('bills.count_unit')}</span>
        <span class="edu-summary-chip">{t('bills.total')} <strong>Rp {bills.reduce((s, b) => s + b.due, 0).toLocaleString('id-ID')}</strong></span>
      </div>
      <div class="list-gap">
        {#each bills as b (b.id)}
          <div class="edu-card">
            <div class="edu-card-head">
              <span class="edu-card-title">{b.title}</span>
              <span class="dash-chip dash-chip-warn">Rp {b.due.toLocaleString('id-ID')}</span>
            </div>
            <div class="edu-card-meta">
              {#if role === 'parent'}<span class="edu-meta-item">{b.studentName}</span>{/if}
              {#if b.dueDate}<span class="edu-meta-item">{t('home.due_date')} {fmtDateOnly(b.dueDate)}</span>{/if}
            </div>
            <div class="form-actions" style="margin-top:10px">
              <button type="button" class="edu-btn-primary" disabled={busyId === b.id} onclick={() => void pay(b)}>
                {busyId === b.id ? t('bills.preparing') : t('bills.pay_online')}
              </button>
            </div>
          </div>
        {/each}
      </div>
    {/if}
  </div>
</Page>
