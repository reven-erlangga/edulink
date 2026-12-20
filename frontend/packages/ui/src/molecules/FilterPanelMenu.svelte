<script lang="ts">
  import FilterPanelMenu from './filter-panel-menu/FilterPanelMenu.svelte';
  import type { FilterPanelMenuProps, FilterGroupItem, FilterGroupOption } from './filter-panel-menu/filter-panel-menu.types';

  export type { FilterGroupItem, FilterGroupOption };
  let { activeFilters = $bindable({}), ...rest }: FilterPanelMenuProps = $props();
</script>

<FilterPanelMenu {...rest} bind:activeFilters={activeFilters} />
