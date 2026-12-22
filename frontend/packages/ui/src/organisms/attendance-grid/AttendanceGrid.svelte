<!--
  ORGANISM · AttendanceGrid
  Input absensi harian per kelas (plans/09 US-20): daftar siswa + tap status
  + alasan wajib untuk izin/alpa + rekap + submit sekali.

  Aturan yang divisualkan (nilai resolved dari server, bukan dihitung di sini):
  - default semua `hadir`
  - alasan wajib untuk izin/alpa
  - sesi terkunci (>24 jam) → banner + semua disabled

  A11y: status pakai radiogroup (bukan div onclick) supaya keyboard + SR jalan.
-->
<script lang="ts">
  import type { ClassValue } from 'svelte/elements';
  import Card from '../../molecules/card/Card.svelte';
  import CardHeader from '../../molecules/card-header/CardHeader.svelte';
  import AlertBanner from '../../molecules/alert-banner/AlertBanner.svelte';
  import Avatar from '../../atoms/avatar/Avatar.svelte';
  import Button from '../../atoms/button/Button.svelte';
  import Badge from '../../atoms/badge/Badge.svelte';

  export type AttendanceStatus = 'hadir' | 'izin' | 'sakit' | 'alpa' | 'terlambat';

  export interface AttendanceRowInput {
    studentId: string;
    nis: string;
    fullName: string;
    initial: AttendanceStatus;
  }

  interface Props {
    title: string;
    subtitle?: string;
    rows: AttendanceRowInput[];
    /** Sesi terkunci → banner + semua kontrol disabled */
    locked?: boolean;
    lockMessage?: string;
    emptyMessage?: string;
    class?: ClassValue;
  }

  let {
    title,
    subtitle,
    rows,
    locked = false,
    lockMessage,
    emptyMessage = 'Tidak ada siswa di kelas ini.',
    class: className = '',
  }: Props = $props();

  const STATUS: { value: AttendanceStatus; label: string; short: string }[] = [
    { value: 'hadir', label: 'Hadir', short: 'H' },
    { value: 'izin', label: 'Izin', short: 'I' },
    { value: 'sakit', label: 'Sakit', short: 'S' },
    { value: 'alpa', label: 'Alpa', short: 'A' },
    { value: 'terlambat', label: 'Terlambat', short: 'T' },
  ];

  const STATUS_TONE: Record<AttendanceStatus, string> = {
    hadir: 'bg-success-500 text-white',
    izin: 'bg-info-500 text-white',
    sakit: 'bg-warning-500 text-white',
    alpa: 'bg-danger-500 text-white',
    terlambat: 'bg-accent-500 text-white',
  };

  /** Status per siswa — nilai sesi tersimpan + override lokal user.
      (Derived, bukan $state dari prop — supaya tetap benar kalau `rows` berganti
      dan tidak memicu warning state_referenced_locally.) */
  let overrides = $state<Record<string, AttendanceStatus>>({});
  const statusById = $derived({
    ...Object.fromEntries(rows.map((r) => [r.studentId, r.initial])),
    ...overrides,
  });
  /** Alasan (wajib untuk izin/alpa). */
  let reasonById = $state<Record<string, string>>({});
  /** Status submit (simulasi — backend Fase 3). */
  let submitState = $state<'idle' | 'saving' | 'saved'>('idle');
  let savedAt = $state('');

  const counts = $derived.by(() => {
    const out: Record<AttendanceStatus, number> = {
      hadir: 0,
      izin: 0,
      sakit: 0,
      alpa: 0,
      terlambat: 0,
    };
    for (const r of rows) out[statusById[r.studentId] ?? 'hadir']! += 1;
    return out;
  });

  /** Alasan kurang untuk baris izin/alpa → submit diblokir + pesan jelas. */
  const missingReasons = $derived(
    rows.filter(
      (r) =>
        (statusById[r.studentId] === 'izin' || statusById[r.studentId] === 'alpa') &&
        !(reasonById[r.studentId] ?? '').trim(),
    ),
  );

  const changedCount = $derived(
    rows.filter((r) => statusById[r.studentId] !== r.initial).length,
  );

  function setStatus(id: string, s: AttendanceStatus) {
    if (locked) return;
    overrides[id] = s;
    submitState = 'idle';
  }

  function submit() {
    if (locked || missingReasons.length > 0) return;
    submitState = 'saving';
    // TODO(Fase 3): ganti dengan POST attendance_sessions + offline queue (plans/12).
    setTimeout(() => {
      submitState = 'saved';
      savedAt = new Date().toLocaleTimeString('id-ID', {
        hour: '2-digit',
        minute: '2-digit',
      });
    }, 800);
  }
</script>

<Card padding={4} class={['flex flex-col', className]}>
  <CardHeader {title} {subtitle}>
    <span class="text-neutral-500 text-2xs tabular">
      {rows.length} siswa
    </span>
  </CardHeader>

  {#if locked && lockMessage}
    <div class="mt-3">
      <AlertBanner tone="warning" message={lockMessage} dismissible={false} />
    </div>
  {/if}

  {#if submitState === 'saved'}
    <div class="mt-3">
      <AlertBanner
        tone="success"
        message={`Absensi tersimpan pukul ${savedAt}. Submit ulang dalam 24 jam tetap boleh.`}
      />
    </div>
  {/if}

  {#if missingReasons.length > 0 && submitState !== 'saving'}
    <div class="mt-3">
      <AlertBanner
        tone="danger"
        message={`${missingReasons.length} siswa izin/alpa belum ada alasan. Isi alasan dulu sebelum simpan.`}
      />
    </div>
  {/if}

  <!-- Rekap cepat -->
  <div class="mt-3 flex flex-wrap gap-1.5" role="status" aria-label="Rekap absensi">
    {#each STATUS as s (s.value)}
      <span
        class={[
          'flex items-center gap-1 rounded-full px-2 py-0.5 text-2xs font-semibold tabular',
          counts[s.value] > 0 ? STATUS_TONE[s.value] : 'bg-neutral-100 text-neutral-400',
        ]}
      >
        {s.label}: {counts[s.value]}
      </span>
    {/each}
  </div>

  <!-- Daftar siswa -->
  {#if rows.length === 0}
    <p class="text-neutral-500 px-4 py-10 text-center text-xs">{emptyMessage}</p>
  {:else}
    <ul class="divide-neutral-100 mt-2 divide-y">
      {#each rows as row (row.studentId)}
        {@const st = statusById[row.studentId] ?? 'hadir'}
        {@const needReason = st === 'izin' || st === 'alpa'}
        {@const reasonMissing = needReason && !(reasonById[row.studentId] ?? '').trim()}
        <li class="flex flex-col gap-2 py-3">
          <div class="flex items-center gap-3">
            <Avatar name={row.fullName} size="sm" />
            <div class="min-w-0 flex-1">
              <p class="text-neutral-800 truncate text-xs font-medium">{row.fullName}</p>
              <p class="text-neutral-400 text-2xs tabular">NIS {row.nis}</p>
            </div>
            {#if st !== 'hadir'}
              <Badge tone={st === 'alpa' ? 'danger' : st === 'izin' ? 'info' : 'warning'}>
                {STATUS.find((s) => s.value === st)?.label}
              </Badge>
            {/if}
          </div>

          <!-- Pilih status: radiogroup asli -->
          <div
            role="radiogroup"
            aria-label={`Status ${row.fullName}`}
            class="grid grid-cols-5 gap-1"
          >
            {#each STATUS as s (s.value)}
              <button
                type="button"
                role="radio"
                aria-checked={st === s.value}
                aria-label={`${s.label} — ${row.fullName}`}
                title={s.label}
                disabled={locked}
                onclick={() => setStatus(row.studentId, s.value)}
                class={[
                  'flex h-9 items-center justify-center rounded-md border text-xs font-semibold transition-colors',
                  'disabled:cursor-not-allowed disabled:opacity-50',
                  st === s.value
                    ? `${STATUS_TONE[s.value]} border-transparent`
                    : 'border-neutral-200 text-neutral-500 hover:border-neutral-300 hover:text-neutral-800',
                ]}
              >
                <span class="sm:hidden">{s.short}</span>
                <span class="hidden sm:inline">{s.label}</span>
              </button>
            {/each}
          </div>

          {#if needReason}
            <label class="flex flex-col gap-1">
              <span class="text-neutral-500 text-2xs">
                Alasan {st === 'izin' ? 'izin' : 'alpa'} — wajib diisi
              </span>
              <input
                type="text"
                value={reasonById[row.studentId] ?? ''}
                oninput={(e) => {
                  reasonById[row.studentId] = e.currentTarget.value;
                  submitState = 'idle';
                }}
                disabled={locked}
                placeholder={st === 'izin' ? 'mis. Acara keluarga' : 'mis. Tanpa keterangan'}
                aria-label={`Alasan ${st} ${row.fullName}`}
                class={[
                  'h-9 w-full rounded-md border bg-neutral-0 px-3 text-xs',
                  'text-neutral-800 placeholder:text-neutral-400',
                  'focus:border-brand-500 focus:outline-none disabled:opacity-50',
                  reasonMissing ? 'border-danger-500' : 'border-neutral-200',
                ]}
              />
              {#if reasonMissing}
                <span class="text-danger-600 text-2xs">Alasan wajib diisi untuk {st}.</span>
              {/if}
            </label>
          {/if}
        </li>
      {/each}
    </ul>
  {/if}

  <!-- Submit bar -->
  {#if !locked && rows.length > 0}
    <div
      class="border-neutral-100 bg-neutral-0 sticky bottom-0 mt-3 flex flex-wrap items-center justify-between gap-2 border-t pt-3"
    >
      <p class="text-neutral-500 text-2xs">
        {#if changedCount > 0}
          {changedCount} diubah dari sesi tersimpan
        {:else}
          Belum ada perubahan
        {/if}
      </p>
      <Button
        variant="primary"
        size="md"
        disabled={missingReasons.length > 0 || submitState === 'saving'}
        loading={submitState === 'saving'}
        onclick={submit}
      >
        {submitState === 'saved' ? 'Tersimpan — kirim ulang' : 'Simpan Absensi'}
      </Button>
    </div>
  {/if}
</Card>
