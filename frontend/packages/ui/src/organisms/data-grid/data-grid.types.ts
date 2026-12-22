import type { ClassValue } from 'svelte/elements';
import type { SelectOption } from '../../molecules/select-menu/SelectMenu.svelte';
import type { BadgeTone } from '../../atoms/badge/badge.types';

export interface GridMetaItem {
  label: string;
  value: string | number;
}

export interface GridQuickAction {
  icon: 'chat' | 'phone' | 'mail';
  label: string;
  href?: string;
  onClick?: () => void;
}

export interface GridFooterAction {
  label: string;
  href?: string;
  variant?: 'primary' | 'secondary' | 'ghost' | 'danger';
  onClick?: () => void;
}

export interface GridChildRelation {
  name: string;
  avatarUrl?: string;
  href?: string;
}

export interface GridSubjectBadge {
  label: string;
  tone?: 'danger' | 'warning' | 'info' | 'success' | 'brand' | 'neutral' | 'rose';
}

export interface DataGridItem {
  id: string;
  /** Judul utama kartu (mis. Nama Lengkap) */
  title: string;
  /** Sub-judul (mis. Rombel / Kelas atau "Added on 25 Mar 2024") */
  subtitle?: string;
  /** Kode unik (mis. NIS / NISN / NIP / Roll No) */
  code?: string;
  /** URL ke halaman detail */
  href?: string;
  /** URL foto / avatar */
  avatarUrl?: string;
  /** Status badge */
  status?: {
    label: string;
    tone?: BadgeTone;
  };
  /** Varian layout kartu: 'student' (centered) atau 'contact' (horizontal info) */
  cardVariant?: 'student' | 'contact';
  /** Metadata 3 kolom (Student: Roll No, Gender, Tanggal Gabung, dll) */
  meta?: GridMetaItem[];
  /** Email kontak (Parent / Guardian / Teacher) */
  email?: string;
  /** No HP kontak (Parent / Guardian / Teacher) */
  phone?: string;
  /** Data relasi anak (Parent / Guardian footer) */
  child?: GridChildRelation;
  /** Mata pelajaran (Teacher footer) */
  subject?: GridSubjectBadge;
  /** Icon kontak cepat di footer kiri (Chat, Telp, Email) */
  quickActions?: GridQuickAction[];
  /** Tombol aksi di footer kanan (Add Fees / View Details) */
  footerAction?: GridFooterAction;
  /** Field tambahan untuk sorting/filtering */
  [key: string]: unknown;
}

export interface GridSortOption {
  label: string;
  key: string;
  direction?: 'asc' | 'desc';
}

export interface GridFilterGroup {
  label: string;
  key: string;
  options: SelectOption[];
}

export interface DataGridProps {
  /** Bahasa label bawaan grid (default dari prop pemanggil tetap menang). */
  locale?: 'id' | 'en';
  title?: string;
  subtitle?: string;
  items: DataGridItem[];
  /** Teks rentang tanggal (mis. '15 May 2020 - 24 May 2024') */
  dateRange?: string;
  /** Placeholder input pencarian */
  searchPlaceholder?: string;
  /** Kunci atribut yang dicari (default: title, subtitle, code) */
  searchKeys?: string[];
  /** Opsi sortir */
  sortOptions?: GridSortOption[];
  /** Pilihan filter kelompok */
  filterGroups?: GridFilterGroup[];
  /** Jumlah item per halaman (default: 12) */
  pageSize?: number;
  /** Mode tampilan awal (grid / list) */
  viewMode?: 'grid' | 'list';
  /** Teks saat data kosong */
  emptyMessage?: string;
  emptyHint?: string;
  class?: ClassValue;
}
