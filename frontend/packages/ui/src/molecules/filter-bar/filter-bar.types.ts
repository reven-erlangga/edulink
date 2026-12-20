import type { Snippet } from 'svelte';
import type { ClassValue } from 'svelte/elements';

export interface FilterBarProps {
  /** Kontrol pencarian — biasanya SearchField dari parent */
  search?: Snippet | undefined;
  /** Kontrol filter tambahan (SelectMenu, dsb) dari parent */
  children?: Snippet | undefined;
  class?: ClassValue;
}
