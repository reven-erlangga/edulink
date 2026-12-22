<!--
  MOLECULE · AlertBanner
  Banner pesan full-width dengan dismiss. Dipakai untuk: info billing,
  pengumuman penting, error sinkronisasi offline (`12` §12.5).

  A11y:
  - `role="status"` untuk tone sukses/info, `role="alert"` untuk warning/danger.
  - Ikon selalu dekoratif (aria-hidden), teks yang membawa makna.
-->
<script lang="ts">
  import type { Snippet } from 'svelte';
  import type { ClassValue } from 'svelte/elements';
  import type { AlertTone } from '../card.types';

  interface Props {
    tone?: AlertTone;
    message: string;
    /** Judul opsional (tebal, di atas message) */
    title?: string;
    /** Ikon di kiri */
    icon?: Snippet | undefined;
    /** Aksi di kanan (tombol/tautan) */
    actions?: Snippet | undefined;
    /** Bisa ditutup user */
    dismissible?: boolean;
    onDismiss?: () => void;
    /** Lebar penuh (default true) */
    full?: boolean;
    /** Dikirim Astro ke setiap komponen; banner tidak merender children */
    children?: Snippet | undefined;
    class?: ClassValue;
  }

  let {
    tone = 'info',
    message,
    title,
    icon,
    actions,
    dismissible = true,
    onDismiss,
    full = true,
    children: _children,
    class: className = '',
  }: Props = $props();

  const TONES = {
    success: { wrap: 'bg-success-50 border-success-500 text-success-700', icon: 'text-success-600' },
    info: { wrap: 'bg-info-50 border-info-500 text-info-700', icon: 'text-info-600' },
    brand: { wrap: 'bg-brand-50 border-brand-500 text-brand-700', icon: 'text-brand-600' },
    warning: { wrap: 'bg-warning-50 border-warning-500 text-warning-700', icon: 'text-warning-600' },
    danger: { wrap: 'bg-danger-50 border-danger-500 text-danger-700', icon: 'text-danger-600' },
  } as const;

  const resolved = $derived(TONES[tone]);
  const role = $derived(tone === 'success' || tone === 'info' ? 'status' : 'alert');
</script>

<div
  {role}
  class={[
    'flex items-center gap-3 rounded-lg border py-2.5 pr-3 pl-3.5',
    resolved.wrap,
    full && 'w-full',
    className,
  ]}
>
  {#if icon}
    <span class={['flex shrink-0 [&_svg]:size-4', resolved.icon]} aria-hidden="true">
      {@render icon()}
    </span>
  {/if}

  <div class="min-w-0 flex-1">
    {#if title}
      <p class="text-xs font-semibold">{title}</p>
    {/if}
    <p class="text-xs leading-relaxed">{message}</p>
  </div>

  {#if actions}
    <div class="flex shrink-0 items-center gap-1.5">{@render actions()}</div>
  {/if}

  {#if dismissible}
    <button
      type="button"
      onclick={() => onDismiss?.()}
      aria-label="Tutup notifikasi"
      class="hover:text-neutral-900 -mr-1 flex size-6 shrink-0 items-center justify-center rounded opacity-70 transition-opacity hover:opacity-100"
    >
      <svg viewBox="0 0 16 16" class="size-3.5 fill-current" aria-hidden="true">
        <path
          d="M3.72 3.72a.75.75 0 0 1 1.06 0L8 6.94l3.22-3.22a.75.75 0 1 1 1.06 1.06L9.06 8l3.22 3.22a.75.75 0 1 1-1.06 1.06L8 9.06l-3.22 3.22a.75.75 0 0 1-1.06-1.06L6.94 8 3.72 4.78a.75.75 0 0 1 0-1.06Z"
        />
      </svg>
    </button>
  {/if}
</div>