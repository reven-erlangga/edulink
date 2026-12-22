<!--
  ORGANISM · GradeGrid
  Input nilai massal per assessment (plans/09 US-22): spreadsheet di desktop,
  kartu di mobile — satu state yang sama.

  Aturan yang divisualkan:
  - nilai 0 ≤ n ≤ max_score, desimal maks 1 angka (inline error, tidak submit)
  - autosave per sel (debounce) + tombol "Selesai" sebagai penutup
  - sel kosong = belum diisi (bukan nol) — dibedakan visualnya

  A11y: input number asli dengan label per baris; error diumumkan via
  aria-invalid + aria-describedby.
-->
<script lang="ts">
  import type { ClassValue } from 'svelte/elements';
  import Card from '../../molecules/card/Card.svelte';
  import CardHeader from '../../molecules/card-header/CardHeader.svelte';
  import AlertBanner from '../../molecules/alert-banner/AlertBanner.svelte';
  import Avatar from '../../atoms/avatar/Avatar.svelte';
  import Button from '../../atoms/button/Button.svelte';

  export interface GradeRowInput {
    studentId: string;
    nis: string;
    fullName: string;
    initial?: number;
  }

  type CellState = 'idle' | 'saving' | 'saved' | 'error';

  interface Props {
    title: string;
    subtitle?: string;
    rows: GradeRowInput[];
    maxScore: number;
    /** Assessment sudah ditutup → semua read-only */
    closed?: boolean;
    emptyMessage?: string;
    class?: ClassValue;
  }

  let {
    title,
    subtitle,
    rows,
    maxScore,
    closed = false,
    emptyMessage = 'Belum ada siswa di assessment ini.',
    class: className = '',
  }: Props = $props();

  /** Nilai kerja per siswa (string mentah dari input) = nilai sesi + edit lokal.
      (Derived, bukan $state dari prop — pola yang sama seperti AttendanceGrid.) */
  let edits = $state<Record<string, string>>({});
  const values = $derived({
    ...Object.fromEntries(
      rows.map((r) => [r.studentId, r.initial !== undefined ? String(r.initial) : '']),
    ),
    ...edits,
  });
  let cellState = $state<Record<string, CellState>>({});
  let timers: Record<string, ReturnType<typeof setTimeout>> = {};
  let finished = $state(false);

  const parsed = $derived.by(() => {
    const out: Record<string, number | undefined> = {};
    for (const r of rows) {
      const raw = (values[r.studentId] ?? '').trim().replace(',', '.');
      if (raw === '') {
        out[r.studentId] = undefined;
        continue;
      }
      const n = Number(raw);
      out[r.studentId] = Number.isFinite(n) ? Math.round(n * 10) / 10 : NaN;
    }
    return out;
  });

  /** Baris yang nilainya di luar 0–max atau bukan angka. */
  const invalidIds = $derived(
    rows
      .filter((r) => {
        const v = parsed[r.studentId];
        return v !== undefined && (!Number.isFinite(v) || v < 0 || v > maxScore);
      })
      .map((r) => r.studentId),
  );

  const filledCount = $derived(
    rows.filter((r) => {
      const v = parsed[r.studentId];
      return v !== undefined && Number.isFinite(v) && v >= 0 && v <= maxScore;
    }).length,
  );

  function onInput(id: string, raw: string) {
    if (closed) return;
    edits[id] = raw;
    finished = false;
    cellState[id] = 'saving';
    clearTimeout(timers[id]);
    // TODO(Fase 3): ganti dengan autosave ke API (debounce server, plans/09 US-22).
    timers[id] = setTimeout(() => {
      cellState[id] = 'saved';
    }, 800);
  }

  function finish() {
    if (closed || invalidIds.length > 0) return;
    finished = true;
  }

  function inputClass(id: string): string {
    if (invalidIds.includes(id)) return 'border-danger-500';
    if (cellState[id] === 'saved') return 'border-success-500';
    return 'border-neutral-200';
  }
</script>

<Card padding={4} class={['flex flex-col', className]}>
  <CardHeader {title} {subtitle}>
    <span class="text-neutral-500 text-2xs tabular">
      {filledCount}/{rows.length} terisi · maks {maxScore}
    </span>
  </CardHeader>

  {#if closed}
    <div class="mt-3">
      <AlertBanner
        tone="info"
        message="Assessment sudah ditutup. Nilai tidak bisa diubah."
        dismissible={false}
      />
    </div>
  {/if}

  {#if finished}
    <div class="mt-3">
      <AlertBanner
        tone="success"
        message={`Selesai — ${filledCount} dari ${rows.length} siswa sudah ada nilainya.`}
      />
    </div>
  {/if}

  {#if invalidIds.length > 0}
    <div class="mt-3">
      <AlertBanner
        tone="danger"
        message={`${invalidIds.length} nilai di luar 0–${maxScore}. Perbaiki dulu sebelum selesai.`}
      />
    </div>
  {/if}

  {#if rows.length === 0}
    <p class="text-neutral-500 px-4 py-10 text-center text-xs">{emptyMessage}</p>
  {:else}
    <!-- Desktop: spreadsheet -->
    <div class="mt-3 hidden overflow-x-auto md:block">
      <table class="w-full border-collapse">
        <caption class="sr-only">{title}</caption>
        <thead>
          <tr class="border-neutral-200 border-b">
            <th scope="col" class="px-2 py-2 text-left">
              <span class="text-neutral-500 text-2xs font-semibold tracking-wider uppercase">
                Siswa
              </span>
            </th>
            <th scope="col" class="px-2 py-2 text-left">
              <span class="text-neutral-500 text-2xs font-semibold tracking-wider uppercase">
                NIS
              </span>
            </th>
            <th scope="col" class="w-40 px-2 py-2 text-right">
              <span class="text-neutral-500 text-2xs font-semibold tracking-wider uppercase">
                Nilai (0–{maxScore})
              </span>
            </th>
            <th scope="col" class="w-24 px-2 py-2 text-right">
              <span class="text-neutral-500 text-2xs font-semibold tracking-wider uppercase">
                Status
              </span>
            </th>
          </tr>
        </thead>
        <tbody class="divide-neutral-100 divide-y">
          {#each rows as row (row.studentId)}
            {@const invalid = invalidIds.includes(row.studentId)}
            {@const st = cellState[row.studentId] ?? 'idle'}
            <tr class="hover:bg-neutral-50 transition-colors">
              <td class="px-2 py-2">
                <span class="flex items-center gap-2">
                  <Avatar name={row.fullName} size="sm" />
                  <span class="text-neutral-800 text-xs font-medium">{row.fullName}</span>
                </span>
              </td>
              <td class="text-neutral-500 px-2 py-2 text-xs tabular">{row.nis}</td>
              <td class="px-2 py-2">
                <input
                  type="text"
                  inputmode="decimal"
                  value={values[row.studentId] ?? ''}
                  oninput={(e) => onInput(row.studentId, e.currentTarget.value)}
                  disabled={closed}
                  placeholder="—"
                  aria-label={`Nilai ${row.fullName}, 0 sampai ${maxScore}`}
                  aria-invalid={invalid}
                  aria-describedby={invalid ? `err-${row.studentId}` : undefined}
                  class={[
                    'h-9 w-full rounded-md border bg-neutral-0 px-3 text-right text-xs tabular',
                    'text-neutral-800 placeholder:text-neutral-300',
                    'focus:border-brand-500 focus:outline-none disabled:opacity-50',
                    inputClass(row.studentId),
                  ]}
                />
                {#if invalid}
                  <p id={`err-${row.studentId}`} class="text-danger-600 mt-0.5 text-right text-2xs">
                    Harus 0–{maxScore}.
                  </p>
                {/if}
              </td>
              <td class="px-2 py-2 text-right">
                {#if invalid}
                  <span class="text-danger-600 text-2xs font-semibold">Salah</span>
                {:else if st === 'saving'}
                  <span class="text-neutral-400 text-2xs">Menyimpan…</span>
                {:else if st === 'saved'}
                  <span class="text-success-600 text-2xs font-semibold">Tersimpan</span>
                {:else if (values[row.studentId] ?? '').trim() === ''}
                  <span class="text-neutral-300 text-2xs">Kosong</span>
                {:else}
                  <span class="text-neutral-400 text-2xs">—</span>
                {/if}
              </td>
            </tr>
          {/each}
        </tbody>
      </table>
    </div>

    <!-- Mobile: kartu -->
    <ul class="mt-3 flex flex-col gap-2 md:hidden">
      {#each rows as row (row.studentId)}
        {@const invalid = invalidIds.includes(row.studentId)}
        {@const st = cellState[row.studentId] ?? 'idle'}
        <li class="border-neutral-200 flex items-center gap-3 rounded-lg border p-3">
          <Avatar name={row.fullName} size="sm" />
          <div class="min-w-0 flex-1">
            <p class="text-neutral-800 truncate text-xs font-medium">{row.fullName}</p>
            <p class="text-neutral-400 text-2xs tabular">NIS {row.nis}</p>
            {#if invalid}
              <p class="text-danger-600 text-2xs">Harus 0–{maxScore}.</p>
            {:else if st === 'saving'}
              <p class="text-neutral-400 text-2xs">Menyimpan…</p>
            {:else if st === 'saved'}
              <p class="text-success-600 text-2xs font-semibold">Tersimpan</p>
            {/if}
          </div>
          <input
            type="text"
            inputmode="decimal"
            value={values[row.studentId] ?? ''}
            oninput={(e) => onInput(row.studentId, e.currentTarget.value)}
            disabled={closed}
            placeholder="—"
            aria-label={`Nilai ${row.fullName}, 0 sampai ${maxScore}`}
            aria-invalid={invalid}
            class={[
              'h-10 w-20 shrink-0 rounded-md border bg-neutral-0 px-2 text-center text-sm tabular',
              'text-neutral-800 placeholder:text-neutral-300',
              'focus:border-brand-500 focus:outline-none disabled:opacity-50',
              inputClass(row.studentId),
            ]}
          />
        </li>
      {/each}
    </ul>

    {#if !closed}
      <div class="border-neutral-100 mt-3 flex flex-wrap items-center justify-between gap-2 border-t pt-3">
        <p class="text-neutral-500 text-2xs">
          Autosave tiap sel · {filledCount}/{rows.length} terisi
        </p>
        <Button
          variant="primary"
          size="md"
          disabled={invalidIds.length > 0}
          onclick={finish}
        >
          Tandai Selesai
        </Button>
      </div>
    {/if}
  {/if}
</Card>
