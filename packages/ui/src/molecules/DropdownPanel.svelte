<script lang="ts">
  import DropdownPanel from './dropdown-panel/DropdownPanel.svelte';
  import type { DropdownPanelProps, DropdownOption } from './dropdown-panel/dropdown-panel.types';

  export type { DropdownOption };
  let { value = $bindable(''), ...rest }: DropdownPanelProps = $props();
</script>

<DropdownPanel {...rest} bind:value={value} />
