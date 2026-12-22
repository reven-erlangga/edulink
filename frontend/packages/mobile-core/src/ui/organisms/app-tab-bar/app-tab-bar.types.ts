import type { MobileTabItem } from '../MobileTabBar.svelte';

export interface AppTabBarProps {
  /** Item tab (label sudah diterjemahkan pemanggil). */
  items: MobileTabItem[];
  fab: { href: string; label: string; icon: string };
  ariaLabel: string;
  /** Pathname halaman tab utama — tab bar hanya tampil di sini. */
  tabRoots: string[];
  /** Sembunyikan di path ini bila query memuat param berikut (mis. tampilan detail anak `?child=`). */
  hideOnPathsWithQueryParam?: string;
  hideOnPaths?: string[];
}

export type { MobileTabItem };
