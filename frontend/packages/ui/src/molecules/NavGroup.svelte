<!--
  MOLECULE · NavGroup
  Grup menu sidebar dengan label kategori ("Akademik", "Keuangan", ...).
  Bisa di-collapse untuk hemat tinggi layar.
-->
<script lang="ts">
  import type { Snippet } from 'svelte';
  import type { ClassValue } from 'svelte/elements';

  interface Props {
    label: string;
    /** Konten = sekumpulan NavItem */
    children: Snippet;
    /** Mode collapsed: sembunyikan label grup, ganti jadi garis pemisah */
    collapsed?: boolean;
    /** Grup bisa dibuka/ditutup user */
    collapsible?: boolean;
    defaultOpen?: boolean;
    class?: ClassValue;
  }

  let {
    label,
    children,
    collapsed = false,
    collapsible = false,
    defaultOpen = true,
    class: className = '',
  }: Props = $props();

  // Nilai awal diambil dari prop saat mount. Setelah itu buka/tutup adalah
  // keputusan user, jadi sengaja TIDAK lagi mengikuti prop.
  function initOpen() {
    return defaultOpen;
  }
  let open = $state(initOpen());

  function toggle() {
    if (collapsible) open = !open;
  }
</script>

<div class={['flex flex-col', className]}>
  {#if !collapsed && label}
    <div class="px-2.5 pt-5 pb-1.5 first:pt-2">
      {#if collapsible}
        <button
          type="button"
          onclick={toggle}
          aria-expanded={open}
          class="text-neutral-500 hover:text-neutral-800 flex w-full items-center gap-1 text-2xs font-semibold transition-colors"
        >
          <svg
            viewBox="0 0 16 16"
            class={['size-3 fill-current transition-transform', open && 'rotate-90']}
            aria-hidden="true"
          >
            <path d="M6 3.5 10.5 8 6 12.5l-1-1L8.5 8 5 4.5l1-1Z" />
          </svg>
          {label}
        </button>
      {:else}
        <span class="text-neutral-500 block text-2xs font-semibold">{label}</span>
      {/if}
    </div>
  {:else}
    {#if label}<div class="my-1 h-px bg-neutral-200" role="separator" aria-label={label}></div>{/if}
  {/if}

  <!--
    Animasi buka/tutup: grid-rows 0fr → 1fr + overflow-hidden.
    Selalu mounted (tanpa {#if}) supaya transisinya jalan; konten tetap
    di-render (bagus untuk SSR), yang dianimasikan hanya tingginya.
  -->
  <nav
    aria-hidden={!open && collapsible ? 'true' : undefined}
    class={[
      'grid transition-[grid-template-rows] duration-(--duration-base) ease-(--ease-out-soft)',
      open || !collapsible ? 'grid-rows-[1fr]' : 'grid-rows-[0fr]',
      collapsed ? 'items-center' : '',
    ]}
  >
    <div class="flex min-h-0 flex-col gap-1 overflow-hidden">
      {@render children()}
    </div>
  </nav>
</div>