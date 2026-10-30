<!--
  ATOM · Divider
  Garis pemisah horizontal atau vertikal.
-->
<script lang="ts">
  import type { ClassValue } from 'svelte/elements';
  interface Props {
    orientation?: 'horizontal' | 'vertical';
    /** Label di tengah garis — untuk pemisah berlabel */
    label?: string;
    class?: ClassValue;
  }

  let { orientation = 'horizontal', label, class: className = '' }: Props = $props();
</script>

{#if orientation === 'horizontal'}
  {#if label}
    <div class={['flex items-center gap-3', className]} role="separator" aria-label={label}>
      <span class="bg-neutral-200 h-px flex-1"></span>
      <span class="text-neutral-400 text-2xs font-medium tracking-wide uppercase">
        {label}
      </span>
      <span class="bg-neutral-200 h-px flex-1"></span>
    </div>
  {:else}
    <div class="bg-neutral-200 h-px w-full" role="separator" aria-orientation="horizontal"></div>
  {/if}
{:else}
  <div
    class="bg-neutral-200 w-px self-stretch"
    role="separator"
    aria-orientation="vertical"
    aria-label={label}
  ></div>
{/if}