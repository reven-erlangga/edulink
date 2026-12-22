<!--
  ORGANISM · TodoCard
  Daftar tugas dengan checkbox + status. Untuk dashboard admin & guru.

  Interaksi checklist memakai input checkbox asli (bukan div onclick) supaya
  otomatis dapat keyboard + screen reader support.

  Status per item: `pending` | `in_progress` | `done` | `blocked`
  Label status tampil sebagai badge bertekst — bukan hanya warna.
-->
<script lang="ts">
  import type { Snippet } from 'svelte';
  import Card from '../../molecules/card/Card.svelte';
  import CardHeader from '../../molecules/card-header/CardHeader.svelte';
  import { formatNumber } from '../../charts/chart.types';

  export type TodoStatus = 'pending' | 'in_progress' | 'done' | 'blocked';

  interface Todo {
    id: string;
    label: string;
    meta?: string;
    status: TodoStatus;
    checked?: boolean;
  }

  interface Props {
    title: string;
    subtitle?: string;
    items: Todo[];
    /** Aksi di header ("Lihat semua") */
    actions?: Snippet | undefined;
    loading?: boolean;
    error?: string | undefined;
    onToggle?: (id: string, checked: boolean) => void;
    class?: string;
  }

  let {
    title,
    subtitle,
    items,
    actions,
    loading = false,
    error,
    onToggle,
    class: className = '',
  }: Props = $props();

  const STATUS_LABEL: Record<TodoStatus, string> = {
    pending: 'Belum',
    in_progress: 'Dikerjakan',
    done: 'Selesai',
    blocked: 'Terblokir',
  };

  const STATUS_CLASS: Record<TodoStatus, string> = {
    pending: 'bg-neutral-100 text-neutral-600',
    in_progress: 'bg-info-50 text-info-700',
    done: 'bg-success-50 text-success-700',
    blocked: 'bg-danger-50 text-danger-700',
  };

  const doneCount = $derived(items.filter((i) => i.status === 'done').length);
</script>

<Card padding={4} class={['flex h-full flex-col', className]}>
  <CardHeader {title} {subtitle}>
    {#if actions}{@render actions()}{/if}
  </CardHeader>

  {#if subtitle === undefined && items.length > 0}
    <p class="text-neutral-400 mt-1 text-2xs">
      {formatNumber(doneCount)} dari {formatNumber(items.length)} selesai
    </p>
  {/if}

  <div class="mt-3 min-h-0 flex-1">
    {#if loading}
      <div class="flex flex-col gap-3" role="status">
        <div class="skeleton h-9 w-full"></div>
        <div class="skeleton h-9 w-full"></div>
        <div class="skeleton h-9 w-full"></div>
        <span class="sr-only">Memuat {title}</span>
      </div>
    {:else if error}
      <div class="border-danger-100 text-danger-600 rounded-md border p-4 text-center text-xs">
        {error}
      </div>
    {:else if items.length === 0}
      <div class="px-4 py-10 text-center">
        <p class="text-neutral-500 text-xs">Belum ada tugas</p>
        <p class="text-neutral-400 mt-0.5 text-2xs">Tugas yang ditambahkan akan muncul di sini</p>
      </div>
    {:else}
      <ul class="divide-neutral-100 divide-y">
        {#each items as item (item.id)}
          <li class="flex items-center gap-3 py-2.5">
            <input
              type="checkbox"
              checked={item.status === 'done' || item.checked === true}
              onchange={(e) => onToggle?.(item.id, e.currentTarget.checked)}
              aria-label={item.label}
              class="border-neutral-300 text-brand-600 focus:ring-brand-500/30 size-4 shrink-0 rounded accent-brand-600"
            />

            <div class="min-w-0 flex-1">
              <p
                class={[
                  'truncate text-xs',
                  item.status === 'done' ? 'text-neutral-400 line-through' : 'text-neutral-800',
                ]}
              >
                {item.label}
              </p>
              {#if item.meta}
                <p class="text-neutral-400 mt-0.5 text-2xs">{item.meta}</p>
              {/if}
            </div>

            <span
              class={[
                'shrink-0 rounded-full px-2 py-0.5 text-2xs font-medium whitespace-nowrap',
                STATUS_CLASS[item.status],
              ]}
            >
              {STATUS_LABEL[item.status]}
            </span>
          </li>
        {/each}
      </ul>
    {/if}
  </div>
</Card>