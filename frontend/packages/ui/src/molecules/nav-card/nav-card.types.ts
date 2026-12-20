import type { Snippet } from 'svelte';
import type { ClassValue } from 'svelte/elements';
import type { IconName } from '../../icons/paths';
import type { TileTone } from '../card.types';

export interface NavCardProps {
  /** Tujuan navigasi */
  href: string;
  title: string;
  subtitle?: string | undefined;
  /** Ikon sebagai Snippet (dari Svelte parent) */
  icon?: Snippet | undefined;
  /** Ikon sebagai nama — dipakai kalau data datang dari .astro frontmatter */
  iconName?: IconName | undefined;
  /** Badge angka di kanan judul (mis. jumlah notifikasi belum dibaca) */
  badge?: string | number | undefined;
  tone?: TileTone;
  class?: ClassValue;
}
