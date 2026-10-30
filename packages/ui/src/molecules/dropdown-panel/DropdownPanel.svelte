<!--
  MOLECULE · DropdownPanel
  Dropdown kustom berbasis panel view mengambang (bukan select default HTML).
-->
<script lang="ts">
  import PopoverPanel from '../../atoms/popover-panel/PopoverPanel.svelte';
  import ChevronDown from 'svelte-heros-v2/ChevronDown.svelte';
  import Check from 'svelte-heros-v2/Check.svelte';
  import type { DropdownPanelProps, DropdownOption } from './dropdown-panel.types';

  let {
    options,
    value = $bindable(''),
    placeholder = 'Select…',
    size = 'sm',
    leadingIcon,
    placement = 'bottom-right',
    minWidth = 'min-w-44',
    disabled = false,
    onChange,
    class: className = '',
  }: DropdownPanelProps = $props();

  let open = $state(false);

  const selectedOption = $derived(options.find((o) => o.value === value));

  function selectOption(opt: DropdownOption) {
    value = opt.value;
    open = false;
    onChange?.(opt.value);
  }
</script>

<div class={['relative inline-flex', className]}>
  <!-- Trigger Button -->
  <button
    type="button"
    {disabled}
    onclick={() => (open = !open)}
    aria-haspopup="listbox"
    aria-expanded={open}
    class={[
      'inline-flex items-center gap-2 rounded-md border font-medium transition-all cursor-pointer select-none',
      'border-neutral-200 bg-neutral-0 text-neutral-700 shadow-2xs hover:border-neutral-300 hover:bg-neutral-100/50',
      'focus:border-brand-500 focus:outline-hidden focus:ring-1 focus:ring-brand-500',
      'disabled:cursor-not-allowed disabled:bg-neutral-100 disabled:text-neutral-400',
      open && 'border-brand-500 ring-1 ring-brand-500',
      size === 'sm' ? 'h-9 px-3 text-xs' : 'h-10 px-3.5 text-sm',
    ]}
  >
    {#if leadingIcon}
      <span class="text-neutral-400 shrink-0">
        {@render leadingIcon()}
      </span>
    {/if}

    <span class="truncate text-left font-medium">
      {selectedOption ? selectedOption.label : placeholder}
    </span>

    <ChevronDown
      class={[
        'shrink-0 text-neutral-400 transition-transform duration-150',
        size === 'sm' ? 'size-3.5' : 'size-4',
        open && 'rotate-180 text-brand-600',
      ]}
    />
  </button>

  <!-- Panel View Listbox -->
  <PopoverPanel bind:open {placement} {minWidth}>
    <div role="listbox" class="py-1">
      {#each options as opt (opt.value)}
        {@const isSelected = opt.value === value}
        <button
          type="button"
          role="option"
          aria-selected={isSelected}
          onclick={() => selectOption(opt)}
          class={[
            'flex w-full items-center justify-between gap-3 rounded-lg px-2.5 py-1.5 text-left text-xs transition-colors cursor-pointer',
            isSelected
              ? 'bg-brand-50 text-brand-700 font-semibold'
              : 'text-neutral-700 hover:bg-neutral-100/75 hover:text-neutral-900',
          ]}
        >
          <span class="truncate">{opt.label}</span>

          <div class="flex items-center gap-1.5 shrink-0">
            {#if opt.badge}
              <span class="rounded-sm bg-neutral-100 px-1.5 py-0.5 text-3xs font-medium text-neutral-600">
                {opt.badge}
              </span>
            {/if}

            {#if isSelected}
              <Check class="size-3.5 text-brand-600" />
            {/if}
          </div>
        </button>
      {/each}
    </div>
  </PopoverPanel>
</div>
