<!--
  MOLECULE · TextField
  Input teks dengan label, hint, dan error.

  Aturan a11y:
  - `label` WAJIB (boleh string atau Snippet).
  - Error ditampilkan sebagai teks, bukan hanya warna merah di border.
  - `id` di-bind ke `<label for>` — kalau pemanggil tidak kasih, di-generate.
-->
<script lang="ts">
  import type { Snippet } from 'svelte';
  import type { ClassValue, HTMLInputAttributes } from 'svelte/elements';
  import type { FieldSize, FieldState } from '../molecules.types';
  import Icon from '../../icons/Icon.svelte';

  interface Props {
    label: string;
    /** Nama field untuk submit form */
    name?: string | undefined;
    value?: string;
    placeholder?: string;
    type?: 'text' | 'email' | 'password' | 'number' | 'date' | 'tel' | 'url' | 'search';
    autocomplete?: HTMLInputAttributes['autocomplete'];
    minlength?: number | undefined;
    size?: FieldSize;
    state?: FieldState;
    hint?: string;
    /** Pesan error — WAJIB tampil sebagai teks */
    error?: string | undefined;
    disabled?: boolean;
    readonly?: boolean;
    required?: boolean;
    /** Ikon di kiri (leading) */
    leading?: Snippet | undefined;
    /** Ikon di kanan (trailing), mis. tombol clear */
    trailing?: Snippet | undefined;
    onInput?: (value: string) => void;
    onBlur?: () => void;
    class?: ClassValue;
    inputClass?: string;
  }

  let {
    label,
    name = undefined,
    value = $bindable(''),
    placeholder,
    type = 'text',
    autocomplete = undefined,
    minlength = undefined,
    size = 'md',
    state = 'default',
    hint,
    error,
    disabled = false,
    readonly = false,
    required = false,
    leading,
    trailing,
    onInput,
    onBlur,
    class: className = '',
    inputClass = '',
  }: Props = $props();

  // Id stabil per-instance: dipakai untuk wiring label ↔ input + pesan error
  const uid = $props.id();
  const inputId = `field-${uid}`;
  const msgId = `field-${uid}-msg`;

  const HEIGHTS = { sm: 'h-8 text-xs', md: 'h-10 text-sm', lg: 'h-12 text-base' } as const;

  const BORDER = {
    default: 'border-neutral-200 focus:border-brand-500 focus:ring-brand-500/20',
    error: 'border-danger-400 focus:border-danger-500 focus:ring-danger-500/20',
    success: 'border-success-400 focus:border-success-500 focus:ring-success-500/20',
  } as const;

  const shownId = $derived(state === 'error' ? msgId : undefined);
</script>

<div class={['flex flex-col gap-1.5', className]}>
  <label for={inputId} class="text-neutral-600 text-xs font-medium">
    {label}
    {#if required}
      <span class="text-danger-500" aria-hidden="true">*</span>
      <span class="sr-only">(wajib diisi)</span>
    {/if}
  </label>

  <div class="relative flex items-center">
    {#if leading}
      <span
        class="text-neutral-400 pointer-events-none absolute left-3 flex [&_svg]:size-4"
        aria-hidden="true"
      >
        {@render leading()}
      </span>
    {/if}

    <input
      id={inputId}
      bind:value
      {name}
      {type}
      {placeholder}
      {autocomplete}
      {minlength}
      {disabled}
      {readonly}
      {required}
      oninput={() => onInput?.(value)}
      onblur={() => onBlur?.()}
      aria-invalid={state === 'error'}
      aria-describedby={shownId}
      class={[
        'w-full rounded-lg border bg-neutral-0 text-neutral-900 transition-[border-color,box-shadow] duration-(--duration-fast)',
        'placeholder:text-neutral-500 focus:ring-3 focus:outline-none',
        'disabled:cursor-not-allowed disabled:bg-neutral-50 disabled:text-neutral-400',
        HEIGHTS[size],
        BORDER[state],
        leading ? 'pl-9' : 'pl-3',
        trailing ? 'pr-9' : 'pr-3',
        inputClass,
      ]}
    />

    {#if trailing}
      <span class="absolute right-2 flex">{@render trailing()}</span>
    {/if}
  </div>

  {#if error}
    <p id={msgId} class="text-danger-600 flex items-center gap-1 text-2xs">
      <Icon name="info" class="size-3.5 shrink-0" />
      {error}
    </p>
  {:else if hint}
    <p id={msgId} class="text-neutral-500 text-2xs">{hint}</p>
  {/if}
</div>