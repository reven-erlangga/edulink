import type { ClassValue } from 'svelte/elements';
import type { PopoverPlacement } from '../../atoms/popover-panel/popover-panel.types';

export interface FilterGroupOption {
  value: string;
  label: string;
}

export interface FilterGroupItem {
  key: string;
  label: string;
  options: FilterGroupOption[];
}

export interface FilterPanelMenuProps {
  groups: FilterGroupItem[];
  activeFilters?: Record<string, string>;
  placement?: PopoverPlacement;
  onFilterChange?: (key: string, value: string) => void;
  onReset?: () => void;
  class?: ClassValue;
}
