<!--
  ORGANISM · QuickLinks
  Deretan tile aksi cepat. Dipakai di dashboard admin & guru.

  Mobile: 2 kolom (tap target besar). Desktop: jumlah kolom bebas.
-->
<script lang="ts">
  import type { Snippet } from 'svelte';
  import type { ClassValue } from 'svelte/elements';
  import Grid from '../../layout/grid/Grid.svelte';
  import ActionTile from '../../molecules/action-tile/ActionTile.svelte';
  import type { TileTone } from '../../molecules/card.types';
  import type { IconName } from '../../icons/paths';

  interface Props {
    items: {
      label: string;
      /** Ikon sebagai Snippet (dari Svelte parent) */
      icon?: Snippet | undefined;
      /** Ikon sebagai nama — dipakai kalau data dari .astro frontmatter */
      iconName?: IconName | undefined;
      tone?: TileTone;
      badge?: string | number;
      href?: string;
    }[];
    /** Label grup — kalau kosong, hanya tile */
    title?: string;
    cols?: 1 | 2 | 3 | 4 | 6;
    class?: ClassValue;
  }

  let { items, title, cols = 2, class: className = '' }: Props = $props();
</script>

{#if title}
  <h2 class="text-neutral-500 mb-2 px-1 text-2xs font-semibold tracking-wider uppercase">
    {title}
  </h2>
{/if}

<Grid cols={cols} colsMd={cols} gap={3} class={className}>
  {#each items as item (item.label)}
    <ActionTile
      label={item.label}
      icon={item.icon}
      iconName={item.iconName}
      tone={item.tone}
      badge={item.badge}
      href={item.href}
      chevron={Boolean(item.href)}
    />
  {/each}
</Grid>