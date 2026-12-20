import type { Snippet } from 'svelte';
import type { ClassValue } from 'svelte/elements';
import type { PopoverPlacement } from '../../atoms/popover-panel/popover-panel.types';

export interface DropdownOption {
  value: string;
  label: string;
  badge?: string;
}

export interface DropdownPanelProps {
  options: DropdownOption[];
  value?: string;
  placeholder?: string;
  size?: 'sm' | 'md';
  leadingIcon?: Snippet;
  placement?: PopoverPlacement;
  minWidth?: string;
  disabled?: boolean;
  onChange?: (val: string) => void;
  class?: ClassValue;
}
