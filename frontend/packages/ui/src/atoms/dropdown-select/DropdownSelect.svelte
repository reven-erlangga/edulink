<!--
  ATOM · DropdownSelect
  Elemen select presisi dengan custom chevron icon yang proporsional,
  padding seimbang, dan focus state seragam dengan design system.
-->
<script lang="ts">
  import type { ClassValue } from 'svelte/elements';
  import ChevronDown from 'svelte-heros-v2/ChevronDown.svelte';

  export interface SelectOption {
    value: string;
    label: string;
  }

  interface Props {
    options: SelectOption[];
    value?: string;
    placeholder?: string;
    size?: 'sm' | 'md';
    disabled?: boolean;
    ariaLabel?: string;
    name?: string;
    id?: string;
    onchange?: (val: string) => void;
    class?: ClassValue;
  }

  let {
    options,
    value = $bindable(''),
    placeholder,
    size = 'sm',
    disabled = false,
    ariaLabel,
    name,
    id,
    onchange,
    class: className = '',
  }: Props = $props();

  function handleChange(e: Event) {
    const target = e.target as HTMLSelectElement;
    value = target.value;
    onchange?.(target.value);
  }
</script>

<div class={['relative inline-flex items-center', className]}>
  <select
    {id}
    {name}
    {value}
    {disabled}
    aria-label={ariaLabel}
    onchange={handleChange}
    class={[
      'appearance-none rounded-md border border-neutral-200 bg-neutral-0 font-medium text-neutral-800 shadow-2xs transition-colors',
      'hover:border-neutral-300 focus:border-brand-500 focus:outline-hidden focus:ring-1 focus:ring-brand-500',
      'cursor-pointer disabled:cursor-not-allowed disabled:bg-neutral-100 disabled:text-neutral-400',
      size === 'sm' ? 'h-8.5 pl-3 pr-8.5 text-xs' : 'h-10 pl-3.5 pr-9 text-sm',
    ]}
  >
    {#if placeholder}
      <option value="" disabled selected={!value}>{placeholder}</option>
    {/if}
    {#each options as opt (opt.value)}
      <option value={opt.value}>{opt.label}</option>
    {/each}
  </select>

  <!-- Chevron Icon yang pas posisinya (tidak terlalu minggir) -->
  <div
    class="pointer-events-none absolute right-2.5 top-1/2 -translate-y-1/2 text-neutral-400"
    aria-hidden="true"
  >
    <ChevronDown class={size === 'sm' ? 'size-3.5' : 'size-4'} />
  </div>
</div>
