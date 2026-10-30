import type { Snippet } from 'svelte';
import type { ClassValue } from 'svelte/elements';

export type BadgeTone = 'neutral' | 'success' | 'warning' | 'danger' | 'info' | 'brand';
export type BadgeSize = 'xs' | 'sm' | 'md';

export interface BadgeProps {
  tone?: BadgeTone;
  size?: BadgeSize;
  dot?: boolean;
  class?: ClassValue;
  children: Snippet;
}
