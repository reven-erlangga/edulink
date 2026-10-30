<!--
  MOLECULE · SearchField
  Kolom cari dengan ikon + tombol clear.
  Debounce 300ms + min 2 karakter — dilepas ke pemanggil lewat `onSearch`
  (bukan filter di sini supaya server yang memutuskan).
-->
<script lang="ts">
  import type { ClassValue } from 'svelte/elements';
  interface Props {
    placeholder?: string;
    value?: string;
    label?: string;
    /** Delay sebelum onSearch dipanggil */
    debounce?: number;
    /** Petunjuk shortcut keyboard di kanan input (mis. "⌘K") */
    hint?: string | undefined;
    onSearch?: (term: string) => void;
    class?: ClassValue;
  }

  let {
    placeholder = 'Cari…',
    value = $bindable(''),
    label = 'Cari',
    debounce = 300,
    hint,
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
  <svg
    viewBox="0 0 16 16"
    class="text-neutral-400 pointer-events-none absolute left-3 size-4 fill-current"
    aria-hidden="true"
  >
    <path
      d="M11.74 10.34a5.5 5.5 0 1 0-1.4 1.4l3.2 3.2a1 1 0 0 0 1.42-1.42l-3.22-3.18ZM7 11a4 4 0 1 1 0-8 4 4 0 0 1 0 8Z"
    />
  </svg>

  <input
    id={inputId}
    type="search"
    aria-label={label}
    bind:value
    oninput={(e) => handleInput(e.currentTarget.value)}
    placeholder={placeholder}
    class="h-9 w-full rounded-lg border border-neutral-200 bg-neutral-0 pl-9 pr-9 text-xs text-neutral-800 placeholder:text-neutral-400 transition-colors focus:border-brand-500 focus:outline-hidden focus:ring-1 focus:ring-brand-500"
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
      aria-label="Bersihkan pencarian"
      class="text-neutral-400 hover:text-neutral-700 absolute right-1.5 flex size-6 items-center justify-center rounded transition-colors"
    >
      <svg viewBox="0 0 16 16" class="size-3.5 fill-current" aria-hidden="true">
        <path
          d="M3.72 3.72a.75.75 0 0 1 1.06 0L8 6.94l3.22-3.22a.75.75 0 1 1 1.06 1.06L9.06 8l3.22 3.22a.75.75 0 1 1-1.06 1.06L8 9.06l-3.22 3.22a.75.75 0 0 1-1.06-1.06L6.94 8 3.72 4.78a.75.75 0 0 1 0-1.06Z"
        />
      </svg>
    </button>
  {/if}
</div>