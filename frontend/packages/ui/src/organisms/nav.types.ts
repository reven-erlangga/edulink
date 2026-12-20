import type { IconName } from '../icons/paths';

/**
 * Data navigasi sidebar.
 *
 * WAJIB serializable (tanpa Snippet) supaya bisa dikirim dari .astro
 * frontmatter ke island. Ikon ditulis sebagai `IconName`, bukan komponen.
 */
export interface NavNode {
  key: string;
  label: string;
  href?: string;
  /** Nama ikon dari `@edulink/ui/icons` */
  icon?: IconName;
  badge?: string | number;
  children?: NavNode[];
}

/** Grup = satu section di sidebar ("Akademik", "Keuangan", ...). */
export interface NavSection {
  key: string;
  label: string;
  items: NavNode[];
  collapsible?: boolean;
}

export type ShellArea = 'client' | 'portal';