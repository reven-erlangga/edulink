import type { ClassValue } from 'svelte/elements';
import type { PopoverPlacement } from '../../atoms/popover-panel/popover-panel.types';

export type NotificationType = 'academic' | 'finance' | 'attendance' | 'security' | 'system';

export interface NotificationItem {
  id: string;
  title: string;
  message: string;
  time: string;
  type?: NotificationType;
  read: boolean;
}

export interface NotificationPanelProps {
  open?: boolean;
  placement?: PopoverPlacement;
  notifications?: NotificationItem[];
  onread?: (id: string) => void;
  onmarkallread?: () => void;
  onclose?: () => void;
  class?: ClassValue;
}
