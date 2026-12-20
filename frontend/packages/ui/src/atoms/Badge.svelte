<script lang="ts">
  import Badge from './badge/Badge.svelte';
  import type { BadgeProps } from './badge/badge.types';

  let props: BadgeProps = $props();
</script>

<Badge {...props} />
