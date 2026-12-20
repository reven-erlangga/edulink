import type { ClassValue } from 'svelte/elements';

export interface BreadcrumbItem {
  label: string;
  href?: string | undefined;
}

export interface BreadcrumbProps {
  items: BreadcrumbItem[];
  /** Label untuk screen reader (lokalisasi dari pemanggil) */
  ariaLabel?: string;
  class?: ClassValue;
}
