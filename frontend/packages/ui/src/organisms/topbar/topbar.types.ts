import type { Snippet } from 'svelte';
import type { ClassValue } from 'svelte/elements';
import type { CommandPaletteItem } from '../command-palette/command-palette.types';

export interface TopbarSearchProps {
  placeholder?: string;
  hint?: string;
  items?: CommandPaletteItem[];
  onSearch?: (query: string) => void;
  onSelect?: (item: CommandPaletteItem) => void;
}

export interface TopbarProps {
  activePath?: string;
  search?: TopbarSearchProps;
  periodPicker?: Snippet;
  academicYear?: string;
  showMenuButton?: boolean;
  onMenuClick?: () => void;
  showThemeToggle?: boolean;
  showFullscreen?: boolean;
  showLocale?: boolean;
  locale?: 'id' | 'en';
  onLocaleChange?: (locale: 'id' | 'en') => void;
  sticky?: boolean;
  class?: ClassValue;
}
