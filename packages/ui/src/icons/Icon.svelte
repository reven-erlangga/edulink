<!--
  ATOM · Icon
  Render ikon dari registry path data (tanpa library ikon).

  `name` merujuk ke `icons/paths.ts`. Semua ikon 24×24, `fill-current`,
  mewarisi warna dari `text-*` / `currentColor`.

  Ikon selalu **dekoratif** (`aria-hidden`). Label teks SELALU Provided oleh
  pemanggil — baik lewat `IconButton label=`, `aria-label`, atau teks di samping.
  Ini aturan a11y, bukan preferensi.
-->
<script lang="ts">
  import type { ClassValue } from 'svelte/elements';
  import { ICON_VIEWBOX, NAV_PATHS, ACTION_PATHS, type IconName } from '../icons/paths';

  interface Props {
    name: IconName;
    /** Ukuran — default mengikuti ukuran teks */
    size?: 'xs' | 'sm' | 'md' | 'lg';
    class?: ClassValue;
  }

  let { name, size, class: className = '' }: Props = $props();

  const PATHS = { ...NAV_PATHS, ...ACTION_PATHS };

  const d = $derived(PATHS[name]);

  const SIZES = {
    xs: 'size-3',
    sm: 'size-4',
    md: 'size-5',
    lg: 'size-6',
  } as const;
</script>

<svg
  viewBox={ICON_VIEWBOX}
  class={[size ? SIZES[size] : '', 'fill-current', className]}
  aria-hidden="true"
  focusable="false"
>
  <path {d} />
</svg>