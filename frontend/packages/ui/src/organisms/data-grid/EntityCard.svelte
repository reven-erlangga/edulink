<!--
  ORGANISM / MOLECULE · EntityCard
  Kartu entitas berdesain presisi (sesuai referensi UI Preskool / EduLink):
  - Atas: Code (NIS/ID biru), Status pill (Active/Inactive), Menu kebab
  - Tengah (Student): Avatar besar, Nama, Kelas/Subjudul, 3 kolom meta ringkasan
  - Tengah (Contact / Parent / Guardian / Teacher): Card avatar + Nama/Subjudul sampingan, 2 kolom Email & No HP
  - Bawah (Student): Quick actions (Chat, Telp, Mail) + Tombol aksi
  - Bawah (Parent/Guardian): Child avatar + nama anak + Tombol 'View Details'
  - Bawah (Teacher): Subject badge pill + Tombol 'View Details'
-->
<script lang="ts">
  import Avatar from '../../atoms/avatar/Avatar.svelte';
  import Badge from '../../atoms/badge/Badge.svelte';
  import EllipsisVertical from 'svelte-heros-v2/EllipsisVertical.svelte';
  import ChatBubbleLeftRight from 'svelte-heros-v2/ChatBubbleLeftRight.svelte';
  import Phone from 'svelte-heros-v2/Phone.svelte';
  import Envelope from 'svelte-heros-v2/Envelope.svelte';
  import type { DataGridItem } from './data-grid.types';

  interface Props {
    item: DataGridItem;
  }

  let { item }: Props = $props();

  const statusTone = $derived(item.status?.tone ?? 'neutral');

  const isContactLayout = $derived(
    item.cardVariant === 'contact' ||
      Boolean(item.child || item.subject || (item.email && !item.meta)),
  );
</script>

<div
  class="group relative flex flex-col justify-between rounded-xl border border-neutral-200 bg-neutral-0 p-5 transition-all duration-150 hover:border-neutral-300 hover:shadow-xs"
>
  <!-- Baris Atas: Kode / NIS, Status Badge, dan Menu Kebab -->
  <div class="flex items-center justify-between gap-2">
    {#if item.code}
      {#if item.href}
        <a
          href={item.href}
          class="text-xs font-semibold text-brand-600 transition-colors hover:text-brand-700 hover:underline"
        >
          {item.code}
        </a>
      {:else}
        <span class="text-xs font-semibold text-brand-600">
          {item.code}
        </span>
      {/if}
    {:else}
      <span></span>
    {/if}

    <div class="flex items-center gap-2">
      {#if item.status}
        <Badge tone={statusTone} size="sm" dot>
          {item.status.label}
        </Badge>
      {/if}

      <button
        type="button"
        aria-label="Options menu"
        class="inline-flex size-7 items-center justify-center rounded-md text-neutral-400 transition-colors hover:bg-neutral-100 hover:text-neutral-700 cursor-pointer"
      >
        <EllipsisVertical class="size-4.5" />
      </button>
    </div>
  </div>

  <!-- KONTEN TENGAH: VARIANT CONTACT (Parent, Guardian, Teacher) -->
  {#if isContactLayout}
    <!-- Horizontal Box: Avatar di kiri, Nama & Subtitle di kanan -->
    <div class="mt-4 flex items-center gap-3 rounded-lg bg-neutral-50/75 p-3">
      {#if item.href}
        <a href={item.href} class="shrink-0 focus:outline-hidden">
          <Avatar name={item.title} src={item.avatarUrl} size="md" />
        </a>
        <div class="min-w-0 flex-1">
          <a
            href={item.href}
            class="block truncate text-sm font-bold text-neutral-900 transition-colors hover:text-brand-600"
          >
            {item.title}
          </a>
          {#if item.subtitle}
            <p class="mt-0.5 truncate text-xs font-medium text-neutral-500">
              {item.subtitle}
            </p>
          {/if}
        </div>
      {:else}
        <div class="shrink-0">
          <Avatar name={item.title} src={item.avatarUrl} size="md" />
        </div>
        <div class="min-w-0 flex-1">
          <span class="block truncate text-sm font-bold text-neutral-900">
            {item.title}
          </span>
          {#if item.subtitle}
            <p class="mt-0.5 truncate text-xs font-medium text-neutral-500">
              {item.subtitle}
            </p>
          {/if}
        </div>
      {/if}
    </div>

    <!-- 2 Kolom Ringkasan: Email & Phone -->
    <div class="mt-3.5 grid grid-cols-2 gap-2 text-left">
      <div class="min-w-0">
        <span class="block text-2xs font-medium text-neutral-400">Email</span>
        <span
          class="mt-0.5 block truncate text-xs font-medium text-neutral-700"
          title={item.email ?? '-'}
        >
          {item.email ?? '-'}
        </span>
      </div>
      <div class="min-w-0">
        <span class="block text-2xs font-medium text-neutral-400">Phone</span>
        <span
          class="mt-0.5 block truncate text-xs font-medium text-neutral-700"
          title={item.phone ?? '-'}
        >
          {item.phone ?? '-'}
        </span>
      </div>
    </div>
  {:else}
    <!-- KONTEN TENGAH: VARIANT STUDENT (Avatar Tengah, Nama, Subtitle, 3-Col Meta) -->
    <div class="mt-4 flex flex-col items-center text-center">
      {#if item.href}
        <a href={item.href} class="focus:outline-hidden">
          <Avatar name={item.title} src={item.avatarUrl} size="lg" />
        </a>
        <a
          href={item.href}
          class="mt-3 block text-sm font-bold text-neutral-900 transition-colors hover:text-brand-600"
        >
          {item.title}
        </a>
      {:else}
        <Avatar name={item.title} src={item.avatarUrl} size="lg" />
        <span class="mt-3 block text-sm font-bold text-neutral-900">
          {item.title}
        </span>
      {/if}

      {#if item.subtitle}
        <p class="mt-0.5 text-xs text-neutral-500 font-medium">
          {item.subtitle}
        </p>
      {/if}
    </div>

    <!-- Meta Info Grid (3 Kolom kecil: Roll No, Gender, Joined On) -->
    {#if item.meta && item.meta.length > 0}
      <div
        class="mt-4 grid grid-cols-3 divide-x divide-neutral-100 rounded-lg bg-neutral-50/75 py-2.5 px-1 text-center"
      >
        {#each item.meta.slice(0, 3) as m, i (i)}
          <div class="px-1 min-w-0">
            <span class="block truncate text-2xs font-medium text-neutral-400">
              {m.label}
            </span>
            <span class="mt-0.5 block truncate text-xs font-semibold text-neutral-700">
              {m.value}
            </span>
          </div>
        {/each}
      </div>
    {/if}
  {/if}

  <!-- FOOTER -->
  <div class="mt-4 flex items-center justify-between gap-2 border-t border-neutral-100 pt-3.5">
    <!-- Footer Kiri: Child Avatar (Parent/Guardian) ATAU Subject Badge (Teacher) ATAU Quick Actions (Student) -->
    {#if item.child}
      <div class="flex items-center gap-2 min-w-0">
        <Avatar name={item.child.name} src={item.child.avatarUrl} size="xs" />
        <span class="truncate text-xs font-medium text-neutral-700" title={item.child.name}>
          {item.child.name}
        </span>
      </div>
    {:else if item.subject}
      <span
        class="inline-flex items-center rounded-md bg-rose-50 px-2.5 py-0.5 text-2xs font-semibold text-rose-600 border border-rose-100"
      >
        {item.subject.label}
      </span>
    {:else if item.quickActions}
      <div class="flex items-center gap-1">
        {#each item.quickActions as qa, i (i)}
          {#if qa.href}
            <a
              href={qa.href}
              aria-label={qa.label}
              title={qa.label}
              class="inline-flex size-7.5 items-center justify-center rounded-md border border-neutral-200 text-neutral-500 transition-colors hover:border-neutral-300 hover:bg-neutral-50 hover:text-neutral-800 cursor-pointer"
            >
              {#if qa.icon === 'chat'}
                <ChatBubbleLeftRight class="size-3.5" />
              {:else if qa.icon === 'phone'}
                <Phone class="size-3.5" />
              {:else}
                <Envelope class="size-3.5" />
              {/if}
            </a>
          {:else}
            <button
              type="button"
              onclick={qa.onClick}
              aria-label={qa.label}
              title={qa.label}
              class="inline-flex size-7.5 items-center justify-center rounded-md border border-neutral-200 text-neutral-500 transition-colors hover:border-neutral-300 hover:bg-neutral-50 hover:text-neutral-800 cursor-pointer"
            >
              {#if qa.icon === 'chat'}
                <ChatBubbleLeftRight class="size-3.5" />
              {:else if qa.icon === 'phone'}
                <Phone class="size-3.5" />
              {:else}
                <Envelope class="size-3.5" />
              {/if}
            </button>
          {/if}
        {/each}
      </div>
    {:else}
      <span></span>
    {/if}

    <!-- Footer Kanan: Tombol Aksi (Add Fees / View Details) -->
    {#if item.footerAction}
      {@const act = item.footerAction}
      {#if act.href}
        <a
          href={act.href}
          class="inline-flex h-7.5 shrink-0 items-center justify-center rounded-md bg-neutral-100 px-3 text-xs font-semibold text-neutral-800 transition-colors hover:bg-neutral-200 cursor-pointer"
        >
          {act.label}
        </a>
      {:else}
        <button
          type="button"
          onclick={act.onClick}
          class="inline-flex h-7.5 shrink-0 items-center justify-center rounded-md bg-neutral-100 px-3 text-xs font-semibold text-neutral-800 transition-colors hover:bg-neutral-200 cursor-pointer"
        >
          {act.label}
        </button>
      {/if}
    {:else if item.href}
      <a
        href={item.href}
        class="inline-flex h-7.5 shrink-0 items-center justify-center rounded-md bg-neutral-100 px-3 text-xs font-semibold text-neutral-800 transition-colors hover:bg-neutral-200 cursor-pointer"
      >
        View Details
      </a>
    {:else}
      <button
        type="button"
        class="inline-flex h-7.5 shrink-0 items-center justify-center rounded-md bg-neutral-100 px-3 text-xs font-semibold text-neutral-800 transition-colors hover:bg-neutral-200 cursor-pointer"
      >
        View Details
      </button>
    {/if}
  </div>
</div>
