import type { ClassValue } from 'svelte/elements';

export interface CommandPaletteItem {
  id: string;
  title: string;
  subtitle?: string;
  category: string;
  href?: string;
  icon?: string;
  badge?: string;
  keywords?: string[];
  action?: () => void;
}

export interface CommandPaletteProps {
  open?: boolean;
  placeholder?: string;
  items?: CommandPaletteItem[];
  onclose?: () => void;
  onselect?: (item: CommandPaletteItem) => void;
  /** Bahasa chrome komponen; item kustom tetap dari pemanggil. */
  locale?: 'id' | 'en';
  class?: ClassValue;
}
