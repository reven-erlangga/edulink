<!--
  LAYOUT · Container
  Wrapper terpusat dengan lebar maksimum + padding horizontal standar.
  Ini "page frame" — dipakai template, bukan komponen feature.
-->
<script lang="ts">
  import type { Snippet } from 'svelte';
  import type { ClassValue } from 'svelte/elements';
  import { CONTAINER, type ContainerWidth } from '../types';

  interface Props {
    width?: ContainerWidth;
    /** Padding horizontal responsif */
    padded?: boolean;
    class?: ClassValue;
    children: Snippet;
  }

  let { width = 'xl', padded = true, class: className = '', children }: Props = $props();
</script>

<div class={['mx-auto w-full', CONTAINER[width], padded && 'px-4 md:px-6', className]}>
  {@render children()}
</div>