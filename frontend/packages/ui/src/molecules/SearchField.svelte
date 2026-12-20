<!--
  MOLECULE · SearchField
  Kolom cari dengan ikon + tombol clear.
  Debounce 300ms + min 2 karakter — dilepas ke pemanggil lewat `onSearch`
  (bukan filter di sini supaya server yang memutuskan).
-->
<script lang="ts">
  import type { ClassValue } from 'svelte/elements';
  import Icon from '../icons/Icon.svelte';
  interface Props {
    placeholder?: string;
    value?: string;
    label?: string;
    /** Delay sebelum onSearch dipanggil */
    debounce?: number;
    /** Petunjuk shortcut keyboard di kanan input (mis. "⌘K") */
    hint?: string | undefined;
    /** Label tombol clear untuk screen reader (lokalisasi dari pemanggil) */
    clearLabel?: string;
    onSearch?: (term: string) => void;
    class?: ClassValue;
  }

  let {
    placeholder = 'Cari…',
    value = $bindable(''),
    label = 'Cari',
    debounce = 300,
    hint,
    clearLabel = 'Bersihkan pencarian',
    onSearch,
    class: className = '',
  }: Props = $props();

  const uid = $props.id();
  const inputId = `search-${uid}`;

  let timer: ReturnType<typeof setTimeout> | undefined;

  function handleInput(next: string) {
    value = next;
    clearTimeout(timer);
    timer = setTimeout(() => {
      // Min 2 karakter: query 1 huruf = scan seluruh tabel
      if (next.trim().length >= 2 || next.length === 0) onSearch?.(next.trim());
    }, debounce);
  }

  function clear() {
    value = '';
    clearTimeout(timer);
    onSearch?.('');
  }
</script>

<div class={['relative flex items-center', className]}>
  <Icon name="search" class="text-neutral-400 pointer-events-none absolute left-3 size-4" />

  <input
    id={inputId}
    type="search"
    aria-label={label}
    bind:value
    oninput={(e) => handleInput(e.currentTarget.value)}
    placeholder={placeholder}
    class="h-10 w-full rounded-lg border border-neutral-200 bg-neutral-0 pl-9 pr-9 text-sm text-neutral-800 placeholder:text-neutral-500 transition-colors focus:border-brand-500 focus:outline-hidden focus:ring-3 focus:ring-brand-500/20"
  />

  {#if hint && !value}
    <kbd
      class="pointer-events-none absolute right-2.5 top-1/2 -translate-y-1/2 hidden rounded-sm border border-neutral-200 bg-neutral-0 px-1.5 py-0.5 text-3xs font-semibold text-neutral-400 shadow-2xs sm:block"
      aria-hidden="true"
    >
      {hint}
    </kbd>
  {/if}

  {#if value}
    <button
      type="button"
      onclick={clear}
      aria-label={clearLabel}
      class="text-neutral-400 hover:text-neutral-700 absolute right-1.5 flex size-6 items-center justify-center rounded transition-colors"
    >
      <Icon name="close" class="size-3.5" />
    </button>
  {/if}
</div>