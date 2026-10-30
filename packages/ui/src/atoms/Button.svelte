<script lang="ts">
  import Button from './button/Button.svelte';
  import type { ButtonProps } from './button/button.types';

  let props: ButtonProps = $props();
</script>

<Button {...props} />
