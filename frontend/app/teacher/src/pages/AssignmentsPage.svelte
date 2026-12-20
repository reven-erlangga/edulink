<script lang="ts">
  import { onMount } from 'svelte';
  import { Page } from 'framework7-svelte';
  import { fmtShortDateTime, gql } from '@edulink/mobile-core';
  import PageHeader from '@edulink/mobile-core/ui/molecules/PageHeader.svelte';
  import EmptyState from '@edulink/mobile-core/ui/atoms/EmptyState.svelte';
  import LoadError from '@edulink/mobile-core/ui/molecules/LoadError.svelte';
  import { tabLink } from '@edulink/mobile-core';
  import { CONFIG } from '../lib/config';
  import { getAssignments, getClasses, getSubjects, type AssignmentItem, type ClassItem, type Subject } from '../lib/data';

  interface Material { id: string; classId: string; title: string; description: string | null; url: string | null; createdAt: string }

  let classes = $state<ClassItem[]>([]);
  let subjects = $state<Subject[]>([]);
  let assignments = $state<AssignmentItem[]>([]);
  let materials = $state<Material[]>([]);
  let loaded = $state(false);
  let failed = $state(false);
  let tab = $state<'tugas' | 'materi'>('tugas');
  let msg = $state('');
  let msgKind = $state<'ok' | 'err'>('ok');
  let busy = $state(false);

  // form tugas
  let aClassId = $state('');
  let aSubjectId = $state('');
  let aTitle = $state('');
  let aDescription = $state('');
  let aDue = $state('');
  let aMax = $state('100');

  // form materi
  let mClassId = $state('');
  let mTitle = $state('');
  let mDescription = $state('');
  let mUrl = $state('');

  const className = (id: string) => classes.find((c) => c.id === id)?.name ?? 'Kelas';
  const subjectName = (id: string | null) => (id ? subjects.find((s) => s.id === id)?.name ?? '' : '');

  async function load(): Promise<void> {
    failed = false;
    loaded = false;
    try {
      const [cls, sub, asg, mat] = await Promise.all([
        getClasses(),
        getSubjects().catch(() => [] as Subject[]),
        getAssignments(),
        gql<{ materials: Material[] }>(CONFIG as never, `query { materials { id classId title description url createdAt } }`).catch(() => ({ materials: [] as Material[] })),
      ]);
      classes = cls;
      subjects = sub;
      assignments = asg;
      materials = mat.materials ?? [];
      if (!aClassId) aClassId = classes[0]?.id ?? '';
      if (!mClassId) mClassId = classes[0]?.id ?? '';
    } catch {
      failed = true;
    }
    loaded = true;
  }

  async function createAssignment(): Promise<void> {
    msg = '';
    if (!aClassId || !aTitle.trim()) {
      msg = 'Kelas dan judul tugas wajib diisi.';
      msgKind = 'err';
      return;
    }
    const ms = Number(aMax);
    if (!Number.isFinite(ms) || ms <= 0 || ms > 1000) {
      msg = 'Skor maksimal harus 1–1000.';
      msgKind = 'err';
      return;
    }
    busy = true;
    try {
      const dueIso = aDue ? new Date(aDue).toISOString() : null;
      await gql(
        CONFIG as never,
        `mutation($sid: ID, $cid: ID!, $sub: ID, $t: String!, $d: String, $due: String, $ms: Float) {
          createAssignment(schoolId: $sid, classId: $cid, subjectId: $sub, title: $t, description: $d, dueAt: $due, maxScore: $ms) { id }
        }`,
        { sid: null, cid: aClassId, sub: aSubjectId || null, t: aTitle.trim(), d: aDescription.trim() || null, due: dueIso, ms },
      );
      aTitle = '';
      aDescription = '';
      aDue = '';
      msg = 'Tugas berhasil dibuat dan siswa mendapat notifikasi.';
      msgKind = 'ok';
      await load();
    } catch (e) {
      msg = e instanceof Error ? e.message : 'Gagal membuat tugas.';
      msgKind = 'err';
    }
    busy = false;
  }

  async function createMaterial(): Promise<void> {
    msg = '';
    if (!mClassId || !mTitle.trim()) {
      msg = 'Kelas dan judul materi wajib diisi.';
      msgKind = 'err';
      return;
    }
    busy = true;
    try {
      await gql(
        CONFIG as never,
        `mutation($cid: ID!, $t: String!, $d: String, $u: String) { createMaterial(classId: $cid, title: $t, description: $d, url: $u) { id } }`,
        { cid: mClassId, t: mTitle.trim(), d: mDescription.trim() || null, u: mUrl.trim() || null },
      );
      mTitle = '';
      mDescription = '';
      mUrl = '';
      msg = 'Materi berhasil ditambahkan.';
      msgKind = 'ok';
      await load();
    } catch (e) {
      msg = e instanceof Error ? e.message : 'Gagal menambahkan materi.';
      msgKind = 'err';
    }
    busy = false;
  }

  async function removeMaterial(id: string): Promise<void> {
    try {
      await gql(CONFIG as never, `mutation($id: ID!) { deleteMaterial(materialId: $id) }`, { id });
      materials = materials.filter((m) => m.id !== id);
      msg = 'Materi dihapus.';
      msgKind = 'ok';
    } catch {
      msg = 'Gagal menghapus materi.';
      msgKind = 'err';
    }
  }

  onMount(() => void load());
</script>

<Page>
  <PageHeader title="Tugas & Materi" subtitle="Kelola tugas dan bahan ajar kelas" backHref="/" />

  <div style="padding-bottom:132px">
    {#if failed}
      <LoadError message="Data tugas & materi belum bisa dimuat." onRetry={load} />
    {/if}

    {#if msg}
      <div class="edu-banner {msgKind === 'err' ? 'edu-banner-error' : 'edu-banner-ok'}" role="status">
        <span class="edu-banner-dot" aria-hidden="true"></span><span>{msg}</span>
      </div>
    {/if}

    <div class="tab-pill-row" role="tablist" aria-label="Jenis konten">
      <button type="button" class="tab-pill" class:active={tab === 'tugas'} aria-pressed={tab === 'tugas'} onclick={() => (tab = 'tugas')}>Tugas ({assignments.length})</button>
      <button type="button" class="tab-pill" class:active={tab === 'materi'} aria-pressed={tab === 'materi'} onclick={() => (tab = 'materi')}>Materi ({materials.length})</button>
    </div>

    {#if tab === 'tugas'}
      <div class="inline-form">
        <div class="edu-field-label"><span class="edu-field-label-text">Kelas</span>
<select aria-label="Kelas" class="edu-field" bind:value={aClassId}>
            {#each classes as c (c.id)}<option value={c.id}>{c.name}</option>{/each}
          </select></div>
        <div class="edu-field-label"><span class="edu-field-label-text">Mata pelajaran (opsional)</span>
<select aria-label="Mata pelajaran (opsional)" class="edu-field" bind:value={aSubjectId}>
            <option value="">— Umum —</option>
            {#each subjects as s (s.id)}<option value={s.id}>{s.name}</option>{/each}
          </select></div>
        <label class="edu-field-label">Judul tugas
          <input class="edu-field" type="text" bind:value={aTitle} placeholder="Contoh: Latihan Soal Bab 3" />
        </label>
        <label class="edu-field-label">Deskripsi
          <textarea class="edu-field" rows="2" bind:value={aDescription} placeholder="Instruksi singkat untuk siswa"></textarea>
        </label>
        <div class="inline-form-row">
          <label class="edu-field-label">Tenggat
            <input class="edu-field" type="datetime-local" bind:value={aDue} />
          </label>
          <label class="edu-field-label">Skor maksimal
            <input class="edu-field" type="number" min="1" bind:value={aMax} />
          </label>
        </div>
        <div class="form-actions">
          <button type="button" class="edu-btn-primary" disabled={busy} onclick={() => void createAssignment()}>{busy ? 'Menyimpan…' : 'Buat tugas'}</button>
        </div>
      </div>

      {#if !loaded}
        <div class="list-gap"><div class="edu-skeleton" style="height:74px"></div></div>
      {:else if assignments.length === 0}
        <div class="page-pad-x"><EmptyState title="Belum ada tugas" body="Tugas yang dibuat akan tampil di sini." icon="M9 11l3 3 8-8M20 12v6a2 2 0 0 1-2 2H6a2 2 0 0 1-2-2V6a2 2 0 0 1 2-2h9" /></div>
      {:else}
        <div class="list-gap">
          {#each assignments as a (a.id)}
            <a class="prevent-router edu-card" href={`/assignments/${a.id}`} onclick={(e: Event) => tabLink(e, `/assignments/${a.id}`)}>
              <span class="edu-card-row">
                <span class="edu-card-icon" aria-hidden="true"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M9 11l3 3 8-8M20 12v6a2 2 0 0 1-2 2H6a2 2 0 0 1-2-2V6a2 2 0 0 1 2-2h9"/></svg></span>
                <span class="edu-card-body">
                  <span class="edu-card-head">
                    <span class="edu-card-title">{a.title}</span>
                    <span class="dash-chip">Maks {a.maxScore}</span>
                  </span>
                  <span class="edu-card-meta">
                    <span class="edu-meta-item">{className(a.classId)}</span>
                    {#if subjectName(a.subjectId)}<span class="edu-meta-item">{subjectName(a.subjectId)}</span>{/if}
                    <span class="edu-meta-item">{fmtShortDateTime(a.dueAt)}</span>
                  </span>
                </span>
              </span>
            </a>
          {/each}
        </div>
      {/if}
    {:else}
      <div class="inline-form">
        <div class="edu-field-label"><span class="edu-field-label-text">Kelas</span>
<select aria-label="Kelas" class="edu-field" bind:value={mClassId}>
            {#each classes as c (c.id)}<option value={c.id}>{c.name}</option>{/each}
          </select></div>
        <label class="edu-field-label">Judul materi
          <input class="edu-field" type="text" bind:value={mTitle} placeholder="Contoh: Modul Persamaan Linear" />
        </label>
        <label class="edu-field-label">Deskripsi
          <textarea class="edu-field" rows="2" bind:value={mDescription} placeholder="Ringkasan materi"></textarea>
        </label>
        <label class="edu-field-label">Tautan materi (opsional)
          <input class="edu-field" type="url" bind:value={mUrl} placeholder="https://..." />
        </label>
        <div class="form-actions">
          <button type="button" class="edu-btn-primary" disabled={busy} onclick={() => void createMaterial()}>{busy ? 'Menyimpan…' : 'Tambah materi'}</button>
        </div>
      </div>

      {#if !loaded}
        <div class="list-gap"><div class="edu-skeleton" style="height:74px"></div></div>
      {:else if materials.length === 0}
        <div class="page-pad-x"><EmptyState title="Belum ada materi" body="Materi/bahan ajar yang dibagikan akan tampil di sini." icon="M4 19.5A2.5 2.5 0 0 1 6.5 17H20M4 19.5V5a2 2 0 0 1 2-2h12v14H6.5A2.5 2.5 0 0 0 4 19.5z" /></div>
      {:else}
        <div class="list-gap">
          {#each materials as m (m.id)}
            <div class="edu-card">
              <span class="edu-card-row">
                <span class="edu-card-icon" aria-hidden="true"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M4 19.5A2.5 2.5 0 0 1 6.5 17H20M4 19.5V5a2 2 0 0 1 2-2h12v14H6.5A2.5 2.5 0 0 0 4 19.5z"/></svg></span>
                <span class="edu-card-body">
                  <span class="edu-card-head">
                    <span class="edu-card-title">{m.title}</span>
                    <span class="dash-chip">{className(m.classId)}</span>
                  </span>
                  {#if m.description}<span class="edu-card-text">{m.description}</span>{/if}
                  <span class="form-actions" style="margin-top:8px">
                    {#if m.url}<a class="edu-btn-outline" href={m.url} target="_blank" rel="noopener">Buka materi</a>{/if}
                    <button type="button" class="edu-btn-outline-danger" onclick={() => void removeMaterial(m.id)}>Hapus</button>
                  </span>
                </span>
              </span>
            </div>
          {/each}
        </div>
      {/if}
    {/if}
  </div>
</Page>
