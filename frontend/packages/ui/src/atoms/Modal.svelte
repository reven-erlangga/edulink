<script lang="ts">
  import Modal from './modal/Modal.svelte';
  import type { ModalProps } from './modal/modal.types';

  let { open = $bindable(false), ...rest }: ModalProps = $props();
</script>

<Modal {...rest} bind:open={open} />
