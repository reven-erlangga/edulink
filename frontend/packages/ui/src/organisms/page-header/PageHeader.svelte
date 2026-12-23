<!--
  ORGANISM · PageHeader
  Header halaman: breadcrumb, judul, deskripsi, dan aksi utama.
  Ada alert/status tepat di bawahnya (bukan di dalam header) supaya
  tinggi header konsisten antar halaman.
-->
<script lang="ts">
  import type { Snippet } from 'svelte';
  import type { ClassValue } from 'svelte/elements';
  import Breadcrumb from '../../molecules/breadcrumb/Breadcrumb.svelte';
  import type { BreadcrumbItem } from '../../molecules/breadcrumb/breadcrumb.types';

  type Crumb = BreadcrumbItem;

  interface Props {
    title: string;
    description?: string;
    /** Breadcrumb [{ label, href }] */
    crumbs?: Crumb[];
    /** Aksi utama di kanan (Tambah, Export, dll) */
    actions?: Snippet | undefined;
    /** Alert/status di bawah header */
    banner?: Snippet | undefined;
    /**
     * Astro selalu mengirim `children` ke komponen. Header tidak merender
     * isinya — konten halaman ada di bawah header — tapi prop ini tetap
     * dideklarasikan supaya tipe Astro tidak complained.
     */
    children?: Snippet | undefined;
    class?: ClassValue;
  }

  let {
    title,
    description,
    crumbs,
    actions,
    banner,
    children: _children,
    class: className = '',
  }: Props = $props();
</script>

<div class={['flex flex-col gap-3', className]}>
  <!-- Breadcrumb -->
  {#if crumbs && crumbs.length > 0}
    <Breadcrumb items={crumbs} />
  {/if}

  <!-- Judul + aksi -->
  <div class="flex flex-wrap items-start justify-between gap-3">
    <div class="min-w-0 flex-1 basis-56">
      <h1 class="text-neutral-900 text-lg font-bold tracking-tight break-words sm:text-xl md:text-2xl">{title}</h1>
      {#if description}
        <p class="text-neutral-500 mt-1 max-w-2xl text-xs leading-relaxed line-clamp-2 sm:text-sm">{description}</p>
      {/if}
    </div>

    {#if actions}
      <div class="flex shrink-0 flex-wrap items-center gap-2">{@render actions()}</div>
    {/if}
  </div>

  {#if banner}
    <div>{@render banner()}</div>
  {/if}
</div>