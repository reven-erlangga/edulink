import type { ClassValue } from 'svelte/elements';
import type { PopoverPlacement } from '../../atoms/popover-panel/popover-panel.types';

export interface ReportQuickItem {
  key: string;
  title: string;
  value: string;
  trend?: string;
  href: string;
}

export interface ReportsPanelProps {
  open?: boolean;
  placement?: PopoverPlacement;
  items?: ReportQuickItem[];
  onclose?: () => void;
  class?: ClassValue;
}
