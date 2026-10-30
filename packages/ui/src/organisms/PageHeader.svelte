<!--
  ORGANISM · PageHeader
  Header halaman: breadcrumb, judul, deskripsi, dan aksi utama.
  Ada alert/status tepat di bawahnya (bukan di dalam header) supaya
  tinggi header konsisten antar halaman.
-->
<script lang="ts">
  import type { Snippet } from 'svelte';
  import type { ClassValue } from 'svelte/elements';

  interface Crumb {
    label: string;
    href?: string | undefined;
  }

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
    <nav aria-label="Breadcrumb">
      <ol class="text-neutral-400 flex flex-wrap items-center gap-1 text-2xs">
        {#each crumbs as crumb, i (i)}
          <li class="flex items-center gap-1">
            {#if i > 0}
              <span aria-hidden="true">/</span>
            {/if}
            {#if crumb.href && i < crumbs.length - 1}
              <a href={crumb.href} class="hover:text-neutral-700 transition-colors">
                {crumb.label}
              </a>
            {:else}
              <span class="text-neutral-600" aria-current="page">{crumb.label}</span>
            {/if}
          </li>
        {/each}
      </ol>
    </nav>
  {/if}

  <!-- Judul + aksi -->
  <div class="flex flex-wrap items-start justify-between gap-3">
    <div class="min-w-0">
      <h1 class="text-neutral-900 text-xl font-bold tracking-tight md:text-2xl">{title}</h1>
      {#if description}
        <p class="text-neutral-500 mt-1 text-xs">{description}</p>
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