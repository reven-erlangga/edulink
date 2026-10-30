import type { Snippet } from 'svelte';
import type { ClassValue } from 'svelte/elements';

export type ModalSize = 'sm' | 'md' | 'lg' | 'xl';

export interface ModalProps {
  open?: boolean;
  title?: string;
  description?: string;
  size?: ModalSize;
  children?: Snippet;
  footer?: Snippet;
  onclose?: () => void;
  class?: ClassValue;
}
