<!--
  MOLECULE · ImageUpload
  Pilih gambar → downscale via canvas → kirim data URL ke `uploadUrl`
  (server route yang meneruskan ke storage backend) → URL hasil disimpan
  di hidden input `name` agar ikut terkirim bersama form induk.
  Update preview langsung setelah upload berhasil.
-->
<script lang="ts">
  import Button from '../../atoms/button/Button.svelte';
  import Icon from '../../icons/Icon.svelte';
  import type { ImageUploadProps } from './image-upload.types';

  let {
    name,
    value = null,
    uploadUrl,
    label,
    strings,
    maxDimension = 512,
    maxSourceMb = 10,
    onChange,
    class: className = '',
  }: ImageUploadProps = $props();

  let preview = $state<string | null>(value);
  let uploading = $state(false);
  let error = $state('');
  let inputEl: HTMLInputElement | undefined = $state();

  async function toDataUrl(file: File): Promise<string> {
    const bitmap = await createImageBitmap(file);
    const scale = Math.min(1, maxDimension / Math.max(bitmap.width, bitmap.height));
    const canvas = document.createElement('canvas');
    canvas.width = Math.max(1, Math.round(bitmap.width * scale));
    canvas.height = Math.max(1, Math.round(bitmap.height * scale));
    const ctx = canvas.getContext('2d');
    if (!ctx) throw new Error('canvas');
    ctx.drawImage(bitmap, 0, 0, canvas.width, canvas.height);
    bitmap.close();
    return canvas.toDataURL('image/jpeg', 0.85);
  }

  async function onFile(event: Event) {
    const file = (event.target as HTMLInputElement).files?.[0];
    if (!file) return;
    error = '';
    if (!file.type.startsWith('image/')) {
      error = strings.invalid;
      return;
    }
    if (file.size > maxSourceMb * 1024 * 1024) {
      error = strings.tooBig;
      return;
    }
    uploading = true;
    try {
      const dataUrl = await toDataUrl(file);
      const res = await fetch(uploadUrl, {
        method: 'POST',
        headers: { 'content-type': 'application/json' },
        body: JSON.stringify({ dataUrl }),
      });
      if (!res.ok) throw new Error(String(res.status));
      const body = (await res.json()) as { url?: string };
      if (!body.url) throw new Error('no-url');
      preview = body.url;
      onChange?.(body.url);
    } catch {
      error = strings.failed;
    } finally {
      uploading = false;
      if (inputEl) inputEl.value = '';
    }
  }
</script>

<div class={['flex items-center gap-4', className]}>
  {#if preview}
    <img src={preview} alt="" class="size-16 shrink-0 rounded-lg border border-neutral-200 object-contain bg-neutral-0" />
  {:else}
    <span
      class="bg-neutral-100 text-neutral-400 flex size-16 shrink-0 items-center justify-center rounded-lg"
      aria-hidden="true"
    >
      <Icon name="upload" class="size-6" />
    </span>
  {/if}
  <div class="min-w-0">
    <Button type="button" variant="outline" size="sm" disabled={uploading} onclick={() => inputEl?.click()}>
      {uploading ? strings.uploading : strings.change}
    </Button>
    <p class="text-neutral-500 mt-1.5 text-xs">{label} · {strings.hint}</p>
    {#if error}<p role="alert" class="mt-1 text-xs text-danger-600 dark:text-danger-400">{error}</p>{/if}
  </div>
  <input bind:this={inputEl} type="file" accept="image/png,image/jpeg,image/webp" class="sr-only" onchange={onFile} />
  <input type="hidden" {name} value={preview ?? ''} />
</div>
