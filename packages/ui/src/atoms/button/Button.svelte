<!--
  ATOM · Button
  Aturan: satu tanggung jawab, tanpa state internal, tanpa data fetching.
  Semua varian visual berasal dari token, bukan hex literal.
  Svelte 5 runes mode.
-->
<script lang="ts">
  import type { ButtonProps, ButtonVariant, ButtonSize } from './button.types';

  let {
    variant = 'primary',
    size = 'md',
    loading = false,
    fullWidth = false,
    class: className = '',
    disabled,
    children,
    ...rest
  }: ButtonProps = $props();

  const VARIANTS: Record<ButtonVariant, string> = {
    primary: 'bg-brand-600 text-white hover:bg-brand-700 active:bg-brand-800',
    secondary: 'bg-neutral-100 text-neutral-900 hover:bg-neutral-200',
    ghost: 'bg-transparent text-neutral-700 hover:bg-neutral-100',
    danger: 'bg-danger-600 text-white hover:bg-danger-700',
  };

  const SIZES: Record<ButtonSize, string> = {
    sm: 'h-8 px-3 text-xs gap-1.5',
    md: 'h-10 px-4 text-sm gap-2',
    lg: 'h-12 px-6 text-base gap-2',
  };

  const isDisabled = $derived(loading || disabled);
</script>

<button
  type="button"
  class={[
    'inline-flex items-center justify-center rounded-md font-medium cursor-pointer',
    'transition-colors duration-(--duration-fast) ease-(--ease-out-soft)',
    'disabled:pointer-events-none disabled:opacity-50 disabled:cursor-not-allowed',
    VARIANTS[variant],
    SIZES[size],
    fullWidth && 'w-full',
    className,
  ]}
  disabled={isDisabled}
  aria-busy={loading || undefined}
  {...rest}
>
  {#if loading}
    <span
      class="border-current inline-block size-4 animate-spin rounded-full border-2 border-t-transparent"
      aria-hidden="true"
    ></span>
    <span class="sr-only">Memuat…</span>
  {/if}
  {@render children()}
</button>
