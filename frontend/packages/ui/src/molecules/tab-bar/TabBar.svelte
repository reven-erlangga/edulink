<!--
  MOLECULE · TabBar
  Baris tab horizontal. Dipakai untuk: Students | Teachers | Staff (absensi),
  filter periode, dsb.

  A11y: `role="tablist"`, tiap tab `role="tab"` + `aria-selected`,
  navigasi keyboard ← → Home End.
-->
<script lang="ts">
  import type { ClassValue } from 'svelte/elements';
  import type { TabTone } from '../molecules.types';

  export interface TabItem {
    value: string;
    label: string;
    /** Badge angka di kanan */
    count?: number;
    disabled?: boolean;
    /** Bila diisi, tab dirender sebagai tautan (navigasi server/GET) alih-alih tombol. */
    href?: string;
  }

  interface Props {
    items: TabItem[];
    value?: string;
    tone?: TabTone;
    size?: 'sm' | 'md';
    /** Label untuk screen reader */
    label?: string;
    onChange?: (value: string) => void;
    class?: ClassValue;
  }

  let {
    items,
    value = $bindable<string>(items[0]?.value ?? ''),
    tone = 'brand',
    size = 'md',
    label = 'Tab',
    onChange,
    class: className = '',
  }: Props = $props();

  const uid = $props.id();
  const baseId = `tab-${uid}`;

  const SIZES = {
    sm: 'px-2.5 py-1.5 text-2xs',
    md: 'px-3 py-2 text-xs',
  } as const;

  const ACTIVE: Record<TabTone, string> = {
    brand: 'text-brand-600 border-brand-600',
    neutral: 'text-neutral-900 border-neutral-900',
    underline: 'text-brand-600 border-brand-600 bg-brand-50 rounded-full',
  };

  const INACTIVE = 'text-neutral-500 hover:text-neutral-800 border-transparent';

  function select(v: string) {
    value = v;
    onChange?.(v);
  }

  function onKeydown(e: KeyboardEvent) {
    const enabled = items.filter((i) => !i.disabled);
    const idx = enabled.findIndex((i) => i.value === value);

    let next = idx;
    if (e.key === 'ArrowRight') next = (idx + 1) % enabled.length;
    else if (e.key === 'ArrowLeft') next = (idx - 1 + enabled.length) % enabled.length;
    else if (e.key === 'Home') next = 0;
    else if (e.key === 'End') next = enabled.length - 1;
    else return;

    e.preventDefault();
    const opt = enabled[next];
    if (opt) {
      select(opt.value);
      document.getElementById(`${baseId}-${opt.value}`)?.focus();
    }
  }
</script>

<div
  role="tablist"
  aria-label={label}
  class={[
    'inline-flex max-w-full items-center overflow-x-auto',
    tone === 'underline' ? 'gap-1' : 'gap-1 border-b border-neutral-200',
    className,
  ]}
>
  {#each items as item (item.value)}
    {#if item.href}
      <a
        id={`${baseId}-${item.value}`}
        href={item.href}
        role="tab"
        aria-selected={item.value === value}
        tabindex={item.value === value ? 0 : -1}
        class={[
          'flex items-center gap-1.5 border-b-2 font-medium whitespace-nowrap transition-colors duration-(--duration-fast)',
          SIZES[size],
          item.value === value ? ACTIVE[tone] : INACTIVE,
        ]}
      >
        {item.label}
        {#if item.count !== undefined}
          <span
            class={[
              'rounded-full px-1.5 py-px text-2xs tabular',
              item.value === value ? 'bg-brand-100 text-brand-700' : 'bg-neutral-100 text-neutral-500',
            ]}
          >
            {item.count}
          </span>
        {/if}
      </a>
    {:else}
      <button
        id={`${baseId}-${item.value}`}
        type="button"
        role="tab"
        aria-selected={item.value === value}
        tabindex={item.value === value ? 0 : -1}
        disabled={item.disabled}
        onclick={() => select(item.value)}
        onkeydown={onKeydown}
        class={[
          'flex items-center gap-1.5 border-b-2 font-medium whitespace-nowrap transition-colors duration-(--duration-fast)',
          'disabled:cursor-not-allowed disabled:text-neutral-300',
          SIZES[size],
          item.value === value ? ACTIVE[tone] : INACTIVE,
        ]}
      >
        {item.label}
        {#if item.count !== undefined}
          <span
            class={[
              'rounded-full px-1.5 py-px text-2xs tabular',
              item.value === value ? 'bg-brand-100 text-brand-700' : 'bg-neutral-100 text-neutral-500',
            ]}
          >
            {item.count}
          </span>
        {/if}
      </button>
    {/if}
  {/each}
</div>