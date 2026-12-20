<!--
  MOLECULE · Breadcrumb
  Jejak navigasi. Item terakhir = halaman saat ini (`aria-current="page"`,
  href-nya diabaikan). Semua label dari pemanggil — lokalisasi di level
  halaman, komponen hanya merender.
-->
<script lang="ts">
  import type { BreadcrumbProps } from './breadcrumb.types';

  let { items, ariaLabel = 'Breadcrumb', class: className = '' }: BreadcrumbProps = $props();
</script>

{#if items.length > 0}
  <nav aria-label={ariaLabel} class={className}>
    <ol class="text-neutral-500 flex flex-wrap items-center gap-1 text-2xs">
      {#each items as item, i (i)}
        <li class="flex items-center gap-1">
          {#if i > 0}
            <span aria-hidden="true">/</span>
          {/if}
          {#if item.href && i < items.length - 1}
            <a href={item.href} class="hover:text-neutral-800 transition-colors">{item.label}</a>
          {:else}
            <span class="text-neutral-800" aria-current="page">{item.label}</span>
          {/if}
        </li>
      {/each}
    </ol>
  </nav>
{/if}
