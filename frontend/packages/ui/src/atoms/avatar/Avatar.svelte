<!--
  ATOM · Avatar
  Representasi user. Tanpa foto → inisial dengan warna deterministik dari
  nama (hash), supaya warna konsisten antar sesi.
-->
<script lang="ts">
  import type { ClassValue } from 'svelte/elements';
  import type { AvatarSize } from '../atoms.types';

  interface Props {
    name: string;
    src?: string | undefined;
    size?: AvatarSize;
    /** Tambah ring accent (untuk "best performer") */
    ring?: 'brand' | 'success' | 'warning' | 'none';
    class?: ClassValue;
  }

  let { name, src, size = 'md', ring = 'none', class: className = '' }: Props = $props();

  const SIZES = {
    xs: 'size-6 text-2xs',
    sm: 'size-8 text-xs',
    md: 'size-10 text-sm',
    lg: 'size-14 text-lg',
    xl: 'size-20 text-2xl',
  } as const;

  const RINGS = {
    none: '',
    brand: 'ring-brand-500 ring-2',
    success: 'ring-success-500 ring-2',
    warning: 'ring-warning-500 ring-2',
  } as const;

  /** Inisial: 1–2 huruf dari nama. */
  const initials = $derived(
    name
      .trim()
      .split(/\s+/)
      .slice(0, 2)
      .map((w) => w[0] ?? '')
      .join('')
      .toUpperCase(),
  );

  /** Palet fallback — dipilih deterministik dari nama (hash sederhana). */
  const PALETTE = [
    'bg-brand-500 text-white',
    'bg-success-500 text-white',
    'bg-accent-500 text-white',
    'bg-violet-500 text-white',
    'bg-warning-500 text-white',
    'bg-info-500 text-white',
  ] as const;

  const colorClass = $derived(
    PALETTE[
      [...name].reduce((acc, ch) => acc + ch.charCodeAt(0), 0) % PALETTE.length
    ] ?? PALETTE[0],
  );
</script>

{#if src}
  <img
    {src}
    alt={name}
    class={[
      'shrink-0 rounded-full object-cover',
      SIZES[size],
      RINGS[ring],
      className,
    ]}
  />
{:else}
  <span
    class={[
      'inline-flex shrink-0 items-center justify-center rounded-full font-semibold',
      SIZES[size],
      RINGS[ring],
      colorClass,
      className,
    ]}
    aria-hidden="true"
    title={name}
  >
    {initials}
  </span>
  <span class="sr-only">{name}</span>
{/if}