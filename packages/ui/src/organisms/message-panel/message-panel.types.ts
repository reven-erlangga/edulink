import type { ClassValue } from 'svelte/elements';
import type { PopoverPlacement } from '../../atoms/popover-panel/popover-panel.types';

export interface MessageThread {
  id: string;
  sender: string;
  avatar?: string;
  role?: string;
  snippet: string;
  time: string;
  unread: boolean;
}

export interface MessagePanelProps {
  open?: boolean;
  placement?: PopoverPlacement;
  threads?: MessageThread[];
  onread?: (id: string) => void;
  onclose?: () => void;
  class?: ClassValue;
}
