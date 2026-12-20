<script lang="ts">
  import Topbar from './topbar/Topbar.svelte';
  import type { TopbarProps } from './topbar/topbar.types';

  let props: TopbarProps = $props();
</script>

<Topbar {...props} />