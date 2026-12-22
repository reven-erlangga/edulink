<!--
  ORGANISM · MiniCalendar
  Kalender bulanan ringkas. Dipakai di dashboard admin.

  Interaktif: pilih tanggal. Naveksi bulan. Tidak ada modal/agenda penuh —
  untuk agenda penuh pakai halaman terpisah.
-->
<script lang="ts">
  import Card from '../../molecules/card/Card.svelte';
  import IconButton from '../../atoms/icon-button/IconButton.svelte';

  interface Props {
    /** Tahun (mis. 2026) */
    year: number;
    /** Bulan 0–11 */
    month: number;
    /** Tanggal terpilih "YYYY-MM-DD" */
    selected?: string | undefined;
    /** Tanggal yang punya event, untuk penanda */
    markedDates?: string[];
    onSelect?: (date: string) => void;
    onPrevMonth?: () => void;
    onNextMonth?: () => void;
    loading?: boolean;
    class?: string;
  }

  let {
    year,
    month,
    selected,
    markedDates = [],
    onSelect,
    onPrevMonth,
    onNextMonth,
    loading = false,
    class: className = '',
  }: Props = $props();

  const MONTHS = [
    'Januari', 'Februari', 'Maret', 'April', 'Mei', 'Juni',
    'Juli', 'Agustus', 'September', 'Oktober', 'November', 'Desember',
  ];
  const WEEKDAYS = ['S', 'S', 'R', 'K', 'J', 'S', 'M'];

  const pad = (n: number) => String(n).padStart(2, '0');
  const iso = (d: number) => `${year}-${pad(month + 1)}-${pad(d)}`;

  /** Jumlah hari + offset hari pertama (0 = Minggu). */
  const cells = $derived.by(() => {
    const first = new Date(year, month, 1).getDay();
    const total = new Date(year, month + 1, 0).getDate();
    const prevTotal = new Date(year, month, 0).getDate();

    const out: { day: number; iso: string | null; outside: boolean }[] = [];
    for (let i = first - 1; i >= 0; i--) {
      out.push({ day: prevTotal - i, iso: null, outside: true });
    }
    for (let d = 1; d <= total; d++) {
      out.push({ day: d, iso: iso(d), outside: false });
    }
    // Lengkapi jadi kelipatan 7
    while (out.length % 7 !== 0) {
      out.push({ day: out.length - first - total + 1, iso: null, outside: true });
    }
    return out;
  });

  const todayIso = $derived.by(() => {
    const now = new Date();
    return `${now.getFullYear()}-${pad(now.getMonth() + 1)}-${pad(now.getDate())}`;
  });
</script>

<Card padding={4} class={className}>
  {#if loading}
    <div class="skeleton h-64 w-full" role="status"><span class="sr-only">Memuat kalender</span></div>
  {:else}
    <!-- Header bulan + navigasi -->
    <div class="mb-3 flex items-center justify-between">
      <IconButton label="Bulan sebelumnya" onClick={onPrevMonth} size="sm">
        {#snippet icon()}
          <svg viewBox="0 0 16 16" class="fill-current" aria-hidden="true">
            <path d="M10 3.5 5.5 8 10 12.5l-1 1L3.5 8 9 2.5l1 1Z" />
          </svg>
        {/snippet}
      </IconButton>

      <p class="text-neutral-800 text-sm font-semibold">{MONTHS[month]} {year}</p>

      <IconButton label="Bulan berikutnya" onClick={onNextMonth} size="sm">
        {#snippet icon()}
          <svg viewBox="0 0 16 16" class="fill-current" aria-hidden="true">
            <path d="M6 3.5 10.5 8 6 12.5l-1-1L8.5 8 5 4.5l1-1Z" />
          </svg>
        {/snippet}
      </IconButton>
    </div>

    <!-- Grid -->
    <div>
      <!-- Nama hari -->
      <div class="mb-1 grid grid-cols-7 gap-0.5">
        {#each WEEKDAYS as d, i (i)}
          <div class="text-neutral-400 py-1 text-center text-2xs font-medium" aria-hidden="true">
            {d}
          </div>
        {/each}
      </div>

      <!-- Hari -->
      <div class="grid grid-cols-7 gap-0.5" role="grid" aria-label={`Kalender ${MONTHS[month]} ${year}`}>
        {#each cells as cell, i (i)}
          {#if cell.iso}
            <button
              type="button"
              onclick={() => onSelect?.(cell.iso!)}
              aria-pressed={selected === cell.iso}
              aria-label={`${cell.day} ${MONTHS[month]} ${year}${markedDates.includes(cell.iso) ? ', ada agenda' : ''}`}
              class={[
                'relative flex aspect-square items-center justify-center rounded-md text-2xs tabular transition-colors',
                selected === cell.iso
                  ? 'bg-brand-600 font-semibold text-white'
                  : cell.iso === todayIso
                    ? 'bg-brand-50 text-brand-700 font-semibold hover:bg-brand-100'
                    : 'text-neutral-600 hover:bg-neutral-100',
              ]}
            >
              {cell.day}
              {#if markedDates.includes(cell.iso)}
                <span
                  class="absolute bottom-1 size-1 rounded-full bg-current"
                  aria-hidden="true"
                ></span>
              {/if}
            </button>
          {:else}
            <div class="aspect-square" aria-hidden="true"></div>
          {/if}
        {/each}
      </div>
    </div>
  {/if}
</Card>