<script lang="ts">
  import PopoverPanel from './popover-panel/PopoverPanel.svelte';
  import type { PopoverPanelProps } from './popover-panel/popover-panel.types';

  let { open = $bindable(false), ...rest }: PopoverPanelProps = $props();
</script>

<PopoverPanel {...rest} bind:open={open} />
