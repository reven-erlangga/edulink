<script lang="ts">
  import { onMount } from 'svelte';
  import { Page } from 'framework7-svelte';
  import { gql } from '@edulink/mobile-core';
  import PageHeader from '@edulink/mobile-core/ui/molecules/PageHeader.svelte';
  import LoadError from '@edulink/mobile-core/ui/molecules/LoadError.svelte';
  import { goTab } from '@edulink/mobile-core';
  import { CONFIG } from '../lib/config';
  import { getClasses, getSubjects, type ClassItem, type Subject } from '../lib/data';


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
    { value: 'daily', label: 'Ulangan harian' },
    { value: 'midterm', label: 'Tengah semester' },
    { value: 'final', label: 'Akhir semester' },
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
      msg = 'Pilih kelas terlebih dahulu.';
      return;
    }
    if (!title.trim()) {
      msg = 'Judul penilaian wajib diisi.';
      return;
    }
    const ms = Number(maxScore);
    if (!Number.isFinite(ms) || ms <= 0 || ms > 1000) {
      msg = 'Skor maksimal harus antara 1–1000.';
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
      msg = e instanceof Error ? e.message : 'Gagal membuat penilaian. Periksa koneksi lalu coba lagi.';
    }
    saving = false;
  }
</script>

<Page>
  <PageHeader title="Buat Penilaian" subtitle="Tambahkan asesmen baru untuk kelas" backHref="/grades" />

  <div style="padding-bottom:132px">
    {#if loadFailed}
      <LoadError message="Data kelas/subjek belum bisa dimuat." onRetry={init} />
    {/if}

    {#if msg}
      <div class="edu-banner edu-banner-error" role="alert">
        <span class="edu-banner-dot" aria-hidden="true"></span><span>{msg}</span>
      </div>
    {/if}

    {#if !loaded}
      <div class="inline-form" aria-busy="true" aria-label="Memuat form penilaian">
        {#each Array(4) as _, i}
          <div class="edu-skeleton" style="width:36%;height:13px;border-radius:999px"></div>
          <div class="edu-skeleton" style="height:46px;border-radius:12px"></div>
        {/each}
        <div class="edu-skeleton" style="height:46px;width:150px;border-radius:999px"></div>
      </div>
    {:else}
    <div class="inline-form">
      <div class="edu-field-label"><span class="edu-field-label-text">Kelas</span>
<select aria-label="Kelas" class="edu-field" bind:value={classId}>
          {#each classes as c (c.id)}
            <option value={c.id}>{c.name}</option>
          {/each}
        </select></div>
      <div class="edu-field-label"><span class="edu-field-label-text">Mata pelajaran (opsional)</span>
<select aria-label="Mata pelajaran (opsional)" class="edu-field" bind:value={subjectId}>
          <option value="">— Semua / tidak spesifik —</option>
          {#each subjects as s (s.id)}
            <option value={s.id}>{s.name}</option>
          {/each}
        </select></div>
      <label class="edu-field-label">Judul penilaian
        <input class="edu-field" type="text" bind:value={title} placeholder="Contoh: Ulangan Harian Bab 2" />
      </label>
      <div class="inline-form-row">
        <div class="edu-field-label"><span class="edu-field-label-text">Kategori</span>
<select aria-label="Kategori" class="edu-field" bind:value={category}>
            {#each CATEGORIES as c (c.value)}
              <option value={c.value}>{c.label}</option>
            {/each}
          </select></div>
        <label class="edu-field-label">Tanggal
          <input class="edu-field" type="date" bind:value={assessmentDate} />
        </label>
        <label class="edu-field-label">Skor maksimal
          <input class="edu-field" type="number" min="1" max="1000" bind:value={maxScore} />
        </label>
      </div>
      <div class="form-actions">
        <button type="button" class="edu-btn-primary" disabled={saving} onclick={() => void save()}>
          {saving ? 'Menyimpan…' : 'Buat & isi nilai'}
        </button>
      </div>
    </div>
    {/if}
  </div>
</Page>
