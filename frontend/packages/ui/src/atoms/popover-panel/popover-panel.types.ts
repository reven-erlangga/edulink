import type { Snippet } from 'svelte';
import type { ClassValue } from 'svelte/elements';

export type PopoverPlacement = 'bottom-left' | 'bottom-right' | 'top-left' | 'top-right';

export interface PopoverPanelProps {
  open?: boolean;
  placement?: PopoverPlacement;
  minWidth?: string;
  children?: Snippet;
  onclose?: () => void;
  class?: ClassValue;
}
