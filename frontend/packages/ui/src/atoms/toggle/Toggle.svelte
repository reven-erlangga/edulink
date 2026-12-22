<!--
  ATOM · Toggle
  Switch on/off. B controlled (nilai dari pemanggil).
  WAJIB punya `label` — switch tanpa label tidak bisa di.screen reader.
-->
<script lang="ts">
  import type { ClassValue } from 'svelte/elements';
  import type { ToggleSize } from '../atoms.types';

  interface Props {
    label: string;
    checked?: boolean;
    disabled?: boolean;
    size?: ToggleSize;
    /** Label tambahan di kanan switch */
    description?: string;
    onChange?: (checked: boolean) => void;
    class?: ClassValue;
  }

  let {
    label,
    checked = false,
    disabled = false,
    size = 'md',
    description,
    onChange,
    class: className = '',
  }: Props = $props();

  const TRACK = {
    sm: { track: 'h-5 w-9', thumb: 'size-4', travel: 'translate-x-4' },
    md: { track: 'h-6 w-11', thumb: 'size-5', travel: 'translate-x-5' },
  } as const;

  function handle() {
    if (!disabled) onChange?.(!checked);
  }
</script>

<button
  type="button"
  role="switch"
  aria-checked={checked}
  aria-label={label}
  {disabled}
  onclick={handle}
  class={[
    'inline-flex shrink-0 items-center gap-2.5 disabled:opacity-50',
    className,
  ]}
>
  <span
    class={[
      'relative inline-flex shrink-0 items-center rounded-full transition-colors duration-(--duration-base) ease-(--ease-out-soft)',
      TRACK[size].track,
      checked ? 'bg-brand-600' : 'bg-neutral-300',
    ]}
  >
    <span
      class={[
        'pointer-events-none inline-block rounded-full bg-white shadow-sm transition-transform duration-(--duration-base) ease-(--ease-out-soft)',
        TRACK[size].thumb,
        checked ? TRACK[size].travel : 'translate-x-0.5',
      ]}
    ></span>
  </span>
  {#if description}
    <span class="text-neutral-600 text-xs">{description}</span>
  {/if}
</button>