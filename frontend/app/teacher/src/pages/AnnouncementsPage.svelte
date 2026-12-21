<script lang="ts">
  import { onMount } from 'svelte';
  import { Page } from 'framework7-svelte';
  import { fmtDateTime, gql } from '@edulink/mobile-core';
  import PageHeader from '@edulink/mobile-core/ui/molecules/PageHeader.svelte';
  import EmptyState from '@edulink/mobile-core/ui/atoms/EmptyState.svelte';
  import LoadError from '@edulink/mobile-core/ui/molecules/LoadError.svelte';
  import { CONFIG } from '../lib/config';

  interface Announcement { id: string; title: string; body: string; audience: string; isPinned: boolean; publishedAt: string }

  let items = $state<Announcement[]>([]);
  let loaded = $state(false);
  let failed = $state(false);
  let busy = $state(false);
  let msg = $state('');
  let msgKind = $state<'ok' | 'err'>('ok');
  let title = $state('');
  let body = $state('');
  let audience = $state('all');
  let pinned = $state(false);

  const AUD_LABEL: Record<string, string> = { all: 'Semua', parent: 'Orang tua', teacher: 'Guru', student: 'Siswa' };

  async function load(): Promise<void> {
    failed = false;
    loaded = false;
    try {
      const res = await gql<{ announcements: Announcement[] }>(
        CONFIG as never,
        `query { announcements { id title body audience isPinned publishedAt } }`,
      );
      items = res.announcements ?? [];
    } catch {
      failed = true;
    }
    loaded = true;
  }

  async function create(): Promise<void> {
    msg = '';
    if (!title.trim() || !body.trim()) {
      msg = 'Judul dan isi pengumuman wajib diisi.';
      msgKind = 'err';
      return;
    }
    busy = true;
    try {
      await gql(
        CONFIG as never,
        `mutation($t: String!, $b: String!, $a: String, $p: Boolean) { createAnnouncement(title: $t, body: $b, audience: $a, isPinned: $p) { id } }`,
        { t: title.trim(), b: body.trim(), a: audience, p: pinned },
      );
      title = '';
      body = '';
      pinned = false;
      msg = 'Pengumuman dipublikasikan dan notifikasi terkirim.';
      msgKind = 'ok';
      await load();
    } catch (e) {
      msg = e instanceof Error ? e.message : 'Gagal membuat pengumuman.';
      msgKind = 'err';
    }
    busy = false;
  }

  onMount(() => void load());
</script>

<Page>
  <PageHeader title="Pesan & Pengumuman" subtitle="Komunikasi dengan siswa, wali, dan guru" backHref="/" />

  <div style="padding-bottom:132px">
    {#if failed}
      <LoadError message="Pengumuman belum bisa dimuat." onRetry={load} />
    {/if}
    {#if msg}
      <div class="edu-banner {msgKind === 'err' ? 'edu-banner-error' : 'edu-banner-ok'}" role="status">
        <span class="edu-banner-dot" aria-hidden="true"></span><span>{msg}</span>
      </div>
    {/if}

    <div class="inline-form">
      <label class="edu-field-label">Judul
        <input class="edu-field" type="text" bind:value={title} placeholder="Contoh: Libur Hari Raya" />
      </label>
      <label class="edu-field-label">Isi pengumuman
        <textarea class="edu-field" rows="3" bind:value={body} placeholder="Tulis pesan untuk penerima"></textarea>
      </label>
      <div class="inline-form-row">
        <div class="edu-field-label"><span class="edu-field-label-text">Penerima</span>
<select aria-label="Penerima" class="edu-field" bind:value={audience}>
            <option value="all">Semua (siswa, wali, guru)</option>
            <option value="parent">Orang tua / wali</option>
            <option value="teacher">Guru</option>
          </select></div>
      </div>
      <label style="display:flex;align-items:center;gap:8px;font-size:13px;font-weight:600;color:var(--edu-ink)">
        <input type="checkbox" bind:checked={pinned} /> Sematkan di atas
      </label>
      <div class="form-actions">
        <button type="button" class="edu-btn-primary" disabled={busy} onclick={() => void create()}>{busy ? 'Mengirim…' : 'Kirim pengumuman'}</button>
      </div>
    </div>

    <h2 class="page-section">Daftar Pengumuman</h2>
    {#if !loaded}
      <div class="list-gap"><div class="edu-skeleton" style="height:86px"></div></div>
    {:else if items.length === 0}
      <div class="page-pad-x"><EmptyState title="Belum ada pengumuman" body="Pengumuman yang dikirim akan tampil di sini." icon="M18 8a6 6 0 1 0-12 0c0 7-3 8-3 8h18s-3-1-3-8M13.7 21a2 2 0 0 1-3.4 0" /></div>
    {:else}
      <div class="list-gap">
        {#each items as a (a.id)}
          <div class="dash-card dash-card-plain">
            <div class="dash-card-head">
              <span class="dash-card-title">{a.title}</span>
              {#if a.isPinned}<span class="dash-chip">Disematkan</span>{/if}
              <span class="dash-chip dash-chip-neutral">{AUD_LABEL[a.audience] ?? a.audience}</span>
            </div>
            <p class="muted-note" style="margin:8px 0 0">{a.body}</p>
            <div class="dash-card-meta"><span class="dash-meta-item">{fmtDateTime(a.publishedAt, '')}</span></div>
          </div>
        {/each}
      </div>
    {/if}
  </div>
</Page>
