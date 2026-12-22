<!--
  MOLECULE · DateTimePicker
  Pemilih tanggal/waktu dalam panel: mode `date` (tanggal saja), `time`
  (jam saja), `datetime` (keduanya), `range` (rentang tanggal).
  Nilai disimpan sebagai string ISO: `yyyy-mm-dd`, `hh:mm`,
  `yyyy-mm-ddThh:mm`, atau `valueStart`/`valueEnd` untuk range.
  `name`/`startName`/`endName` memasang hidden input agar ikut di form native.
-->
<script lang="ts">
  import type { ClassValue } from 'svelte/elements';
  import Icon from '../../icons/Icon.svelte';
  import {
    DATETIME_STRINGS_EN,
    DATETIME_STRINGS_ID,
    type DateTimeMode,
    type DateTimePickerStrings,
  } from './datetime-picker.types';

  interface Props {
    mode?: DateTimeMode;
    label?: string;
    /** Nilai tunggal (date/time/datetime). Bindable. */
    value?: string | undefined;
    /** Nilai rentang (mode range). Bindable. */
    valueStart?: string | undefined;
    valueEnd?: string | undefined;
    name?: string | undefined;
    startName?: string | undefined;
    endName?: string | undefined;
    placeholder?: string;
    disabled?: boolean;
    /** Langkah menit pada pemilih jam (15/30/60…) */
    stepMinutes?: number;
    /** Batas tanggal inklusif `yyyy-mm-dd` */
    min?: string | undefined;
    max?: string | undefined;
    locale?: 'id' | 'en';
    strings?: DateTimePickerStrings;
    onChange?: () => void;
    class?: ClassValue;
  }

  let {
    mode = 'date',
    label = undefined,
    value = $bindable<string | undefined>(undefined),
    valueStart = $bindable<string | undefined>(undefined),
    valueEnd = $bindable<string | undefined>(undefined),
    name = undefined,
    startName = undefined,
    endName = undefined,
    placeholder = undefined,
    disabled = false,
    stepMinutes = 15,
    min = undefined,
    max = undefined,
    locale = 'id',
    strings = undefined,
    onChange = undefined,
    class: className = '',
  }: Props = $props();

  const STR: DateTimePickerStrings = $derived(strings ?? (locale === 'en' ? DATETIME_STRINGS_EN : DATETIME_STRINGS_ID));
  const uid = $props.id();
  const panelId = `dtp-${uid}`;
  const buttonId = `dtp-btn-${uid}`;

  // --- helpers tanggal ------------------------------------------------------
  const pad = (n: number) => String(n).padStart(2, '0');
  const toISODate = (y: number, m: number, d: number) => `${y}-${pad(m + 1)}-${pad(d)}`;

  function parseParts(v: string | undefined): { date: string; hour: number; minute: number } {
    const date = v?.slice(0, 10) ?? '';
    const t = v?.slice(11, 16) ?? '';
    const tp = t.split(':').map((x) => Number(x));
    const h = tp[0] ?? Number.NaN;
    const mi = tp[1] ?? Number.NaN;
    return { date, hour: Number.isFinite(h) ? h : 0, minute: Number.isFinite(mi) ? mi : 0 };
  }

  function fmtDate(iso: string | undefined): string {
    if (!iso) return '';
    const parts = iso.split('-').map(Number);
    const y = parts[0] ?? 0;
    const m = parts[1] ?? 0;
    const d = parts[2] ?? 0;
    if (!y || !m || !d) return iso;
    return `${pad(d)}/${pad(m)}/${y}`;
  }

  const display = $derived.by(() => {
    if (mode === 'range') {
      if (!valueStart && !valueEnd) return '';
      return `${fmtDate(valueStart)} – ${fmtDate(valueEnd)}`;
    }
    if (!value) return '';
    if (mode === 'time') return value.slice(0, 5);
    if (mode === 'datetime') return `${fmtDate(value.slice(0, 10))} ${value.slice(11, 16)}`;
    return fmtDate(value);
  });

  // --- state panel ----------------------------------------------------------
  let open = $state(false);
  const seed = $derived(parseParts(mode === 'range' ? valueStart : value));
  let viewYear = $state(new Date().getFullYear());
  let viewMonth = $state(new Date().getMonth());
  let draftDate = $state('');
  let draftStart = $state('');
  let draftEnd = $state('');
  let hour = $state(0);
  let minute = $state(0);

  function openPanel() {
    if (disabled) return;
    const base = seed.date || toISODate(viewYear, viewMonth, 1);
    const [y, m] = base.split('-').map(Number);
    if (y && m) { viewYear = y; viewMonth = m - 1; }
    draftDate = seed.date;
    draftStart = valueStart ?? '';
    draftEnd = valueEnd ?? '';
    hour = seed.hour;
    minute = Math.round(seed.minute / stepMinutes) * stepMinutes % 60;
    open = true;
  }

  function shiftMonth(delta: number) {
    // Kedua kalender rentang selalu bergerak bersama (b = a + 1 bulan).
    const total = viewYear * 12 + viewMonth + delta;
    viewYear = Math.floor(total / 12);
    viewMonth = ((total % 12) + 12) % 12;
  }

  function monthCells(y: number, m: number): (string | null)[] {
    const first = (new Date(y, m, 1).getDay() + 6) % 7; // Senin = 0
    const days = new Date(y, m + 1, 0).getDate();
    return [...Array(first).fill(null), ...Array.from({ length: days }, (_, i) => toISODate(y, m, i + 1))];
  }

  const isDisabledDay = (iso: string) => (!!min && iso < min) || (!!max && iso > max);

  function pickDay(iso: string) {
    if (mode === 'date') { value = iso; close(true); }
    else if (mode === 'datetime') { draftDate = iso; }
    else if (mode === 'range') {
      if (!draftStart || (draftStart && draftEnd) || iso < draftStart) { draftStart = iso; draftEnd = ''; }
      else draftEnd = iso;
    }
  }

  function apply() {
    if (mode === 'time') value = `${pad(hour)}:${pad(minute)}`;
    else if (mode === 'datetime') value = `${draftDate || toISODate(viewYear, viewMonth, 1)}T${pad(hour)}:${pad(minute)}`;
    else if (mode === 'range') { valueStart = draftStart || undefined; valueEnd = draftEnd || undefined; }
    close(true);
  }

  function clear() {
    value = undefined; valueStart = undefined; valueEnd = undefined;
    draftDate = ''; draftStart = ''; draftEnd = '';
    close(true);
  }

  function close(changed = false) {
    open = false;
    if (changed) onChange?.();
  }

  const minutes = $derived(Array.from({ length: 60 / stepMinutes }, (_, i) => i * stepMinutes));
  const isRange = $derived(mode === 'range');
  const showTime = $derived(mode === 'time' || mode === 'datetime');
</script>

{#snippet calendar(y: number, m: number)}
  <div class="w-64 shrink-0">
    <div class="mb-1 flex items-center justify-between">
      <button type="button" aria-label="Bulan sebelumnya" onclick={() => shiftMonth(-1)} class="text-neutral-500 hover:bg-neutral-100 inline-flex size-7 items-center justify-center rounded-md">
        <Icon name="chevronLeft" class="size-4" />
      </button>
      <p class="text-xs font-semibold text-neutral-800">{STR.months[m]} {y}</p>
      <button type="button" aria-label="Bulan berikutnya" onclick={() => shiftMonth(1)} class="text-neutral-500 hover:bg-neutral-100 inline-flex size-7 items-center justify-center rounded-md">
        <Icon name="chevronRight" class="size-4" />
      </button>
    </div>
    <div class="text-neutral-400 grid grid-cols-7 text-center text-[10px] font-semibold">
      {#each STR.weekdays as wd (wd)}<span class="py-1">{wd}</span>{/each}
    </div>
    <div class="grid grid-cols-7 gap-0.5">
      {#each monthCells(y, m) as cell, i (i)}
        {#if cell === null}
          <span></span>
        {:else}
          {@const isStart = isRange ? cell === draftStart : mode === 'datetime' ? cell === draftDate : cell === (value ?? '')}
          {@const inRange = isRange && draftStart && draftEnd && cell > draftStart && cell < draftEnd}
          <button
            type="button"
            disabled={isDisabledDay(cell) || mode === 'time'}
            onclick={() => pickDay(cell)}
            aria-pressed={Boolean(isStart || inRange)}
            class={[
              'aspect-square rounded-md text-xs transition-colors disabled:cursor-not-allowed disabled:opacity-30',
              isStart ? 'bg-brand-600 font-semibold text-white hover:bg-brand-700'
                : inRange ? 'bg-brand-50 text-brand-800'
                : 'text-neutral-700 hover:bg-neutral-100',
            ]}
          >{Number(cell.slice(8))}</button>
        {/if}
      {/each}
    </div>
  </div>
{/snippet}

<div class={['relative', className]}>
  {#if label}
    <label for={buttonId} class="text-neutral-700 mb-1 block text-xs font-medium">{label}</label>
  {/if}
  {#if name && mode !== 'range'}<input type="hidden" {name} value={value ?? ''} />{/if}
  {#if isRange && startName}<input type="hidden" name={startName} value={valueStart ?? ''} />{/if}
  {#if isRange && endName}<input type="hidden" name={endName} value={valueEnd ?? ''} />{/if}
  <button
    id={buttonId}
    type="button"
    role="combobox"
    aria-haspopup="dialog"
    aria-expanded={open}
    aria-controls={panelId}
    {disabled}
    onclick={openPanel}
    class="field-control flex w-full items-center gap-2 text-left disabled:cursor-not-allowed disabled:opacity-50"
  >
    <Icon name={mode === 'time' ? 'clock' : 'calendar'} class="text-neutral-400 size-4 shrink-0" />
    <span class={['flex-1 truncate', !display && 'text-neutral-400']}>{display || placeholder || 'Pilih…'}</span>
  </button>

  {#if open}
    <!-- svelte-ignore a11y_click_events_have_key_events -->
    <!-- svelte-ignore a11y_no_static_element_interactions -->
    <div class="fixed inset-0 z-10" onclick={() => close()}></div>
    <div
      id={panelId}
      role="dialog"
      aria-label={label ?? 'Pemilih tanggal/waktu'}
      class="border-neutral-200 bg-neutral-0 absolute top-full left-0 z-20 mt-1 max-w-[calc(100vw-2rem)] overflow-x-auto rounded-lg border p-3 shadow-lg"
    >
      {#if mode === 'time'}
        <div class="flex items-center gap-2">
          <label class="text-xs text-neutral-500">HH
            <select bind:value={hour} class="field-control-sm mt-1 block w-20">
              {#each Array.from({ length: 24 }, (_, i) => i) as h (h)}<option value={h}>{pad(h)}</option>{/each}
            </select>
          </label>
          <span class="pt-5 text-neutral-400">:</span>
          <label class="text-xs text-neutral-500">mm
            <select bind:value={minute} class="field-control-sm mt-1 block w-20">
              {#each minutes as mi (mi)}<option value={mi}>{pad(mi)}</option>{/each}
            </select>
          </label>
        </div>
      {:else if isRange}
        <p class="text-neutral-500 mb-2 text-xs">{STR.rangeHint}</p>
        <div class="flex flex-col gap-3 sm:flex-row">
          {@render calendar(viewYear, viewMonth)}
          {@render calendar(viewYear + Math.floor((viewMonth + 1) / 12), (viewMonth + 1) % 12)}
        </div>
      {:else}
        {@render calendar(viewYear, viewMonth)}
      {/if}

      {#if showTime && mode === 'datetime'}
        <div class="border-neutral-100 mt-3 flex items-center gap-2 border-t pt-3">
          <Icon name="clock" class="text-neutral-400 size-4" />
          <select bind:value={hour} aria-label="Jam" class="field-control-sm w-20">
            {#each Array.from({ length: 24 }, (_, i) => i) as h (h)}<option value={h}>{pad(h)}</option>{/each}
          </select>
          <span class="text-neutral-400">:</span>
          <select bind:value={minute} aria-label="Menit" class="field-control-sm w-20">
            {#each minutes as mi (mi)}<option value={mi}>{pad(mi)}</option>{/each}
          </select>
        </div>
      {/if}

      <div class="border-neutral-100 mt-3 flex items-center justify-between border-t pt-3">
        <button type="button" onclick={clear} class="text-neutral-500 hover:text-neutral-800 text-xs font-medium">{STR.clear}</button>
        {#if mode !== 'date'}
          <button type="button" onclick={apply} class="btn-primary-sm">{STR.apply}</button>
        {/if}
      </div>
    </div>
  {/if}
</div>
