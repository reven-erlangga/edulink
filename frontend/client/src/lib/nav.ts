/**
 * Role-based Navigation — Client App (English Standardized).
 *
 * Serializable navigation structure sent from .astro frontmatter
 * to Sidebar/MobileNav islands.
 */

import type { NavSection } from '@edulink/ui/organisms/nav.types';
import { localizeMobileItems, localizeSections, type AdminLocale } from '@/lib/i18n';

/** App Framework7 terpisah (plans/30): teacher & education pindah dari client. */
const TEACHER_APP_URL = (import.meta.env.PUBLIC_TEACHER_APP_URL as string | undefined) ?? 'http://localhost:4323';
const EDUCATION_APP_URL = (import.meta.env.PUBLIC_EDUCATION_APP_URL as string | undefined) ?? 'http://localhost:4324';
import type { IconName } from '@edulink/ui/icons/paths';

type MobileNavItem = {
  key: string;
  label: string;
  href: string;
  iconName: IconName;
  badge?: string | number;
};

/** Menu sections for `school_admin` / `school_head`. */
export const SCHOOL_ADMIN_NAV: NavSection[] = [
  {
    key: 'main',
    label: 'Main',
    items: [
      { key: 'dashboard', label: 'Dashboard', href: '/', icon: 'dashboard' },
      { key: 'attendance', label: 'Attendance', href: '/attendance', icon: 'attendance' },
      { key: 'grades', label: 'Grades', href: '/grades', icon: 'grades' },
      { key: 'schedule', label: 'Schedule', href: '/schedule', icon: 'schedule' },
      { key: 'videos', label: 'Video Pembelajaran', href: '/videos', icon: 'content' },
      { key: 'materials', label: 'Materi Ajar', href: '/materials', icon: 'content' },
    ],
  },
  {
    key: 'peoples',
    label: 'Peoples',
    collapsible: true,
    items: [
      { key: 'students', label: 'Students', href: '/students', icon: 'students' },
      { key: 'parents', label: 'Parents', href: '/parents', icon: 'profile' },
      { key: 'guardians', label: 'Guardians', href: '/guardians', icon: 'profile' },
      { key: 'teachers', label: 'Teachers', href: '/teachers', icon: 'teachers' },
    ],
  },
  {
    key: 'academic',
    label: 'Academic',
    collapsible: true,
    items: [
      { key: 'classes', label: 'Classes', href: '/classes', icon: 'classes' },
      {
        key: 'subjects',
        label: 'Subjects',
        href: '/subjects',
        icon: 'classes',
        children: [
          { key: 'subjects-list', label: 'Subject List', href: '/subjects', icon: 'list' },
          { key: 'subjects-curriculum', label: 'Curriculum', href: '/subjects/curriculum', icon: 'library' },
        ],
      },
      {
        key: 'admissions',
        label: 'Admissions',
        href: '/admissions',
        icon: 'ppdb',
        badge: 12,
      },
    ],
  },
  {
    key: 'finance',
    label: 'Finance',
    collapsible: true,
    items: [
      { key: 'invoices', label: 'Invoices', href: '/invoices', icon: 'billing' },
      { key: 'payments', label: 'Payments', href: '/payments', icon: 'dollar' },
      {
        key: 'finance-reports',
        label: 'Financial Reports',
        href: '/reports/financial',
        icon: 'reports',
      },
      { key: 'arrears', label: 'Outstanding Arrears', href: '/reports/arrears', icon: 'warning', badge: 5 },
    ],
  },
  {
    key: 'reports',
    label: 'Analytics',
    items: [
      { key: 'reports-hub', label: 'All Reports', href: '/reports', icon: 'reports' },
    ],
  },
  {
    key: 'communication',
    label: 'Communication',
    items: [
      { key: 'messages', label: 'Messages', href: '/messages', icon: 'announcements' },
      { key: 'notifications', label: 'Notifications', href: '/notifications', icon: 'bell', badge: 4 },
    ],
  },
  {
    key: 'settings',
    label: 'Settings',
    items: [
      { key: 'school-settings', label: 'School Settings', href: '/settings/config', icon: 'settings' },
      { key: 'payment-integrations', label: 'Payment Integrations', href: '/settings/integrations', icon: 'dollar' },
      { key: 'consent-settings', label: 'Consent & Policies', href: '/settings/consent', icon: 'reports' },
      { key: 'profile-settings', label: 'My Profile', href: '/settings/profile', icon: 'profile' },
    ],
  },
];

export const SCHOOL_ADMIN_MOBILE: MobileNavItem[] = [
  { key: 'dashboard', label: 'Dashboard', href: '/', iconName: 'dashboard' },
  { key: 'attendance', label: 'Attendance', href: '/attendance', iconName: 'attendance' },
  { key: 'students', label: 'Students', href: '/students', iconName: 'students' },
  { key: 'reports', label: 'Reports', href: '/reports', iconName: 'reports' },
  { key: 'notifications', label: 'Notifications', href: '/notifications', iconName: 'bell', badge: 4 },
];

/** Menu sections for `teacher`. */
export const TEACHER_NAV: NavSection[] = [
  {
    key: 'main',
    label: 'Main',
    items: [
      { key: 'dashboard', label: 'Dashboard', href: `${TEACHER_APP_URL}`, icon: 'dashboard' },
      { key: 'attendance', label: 'Attendance', href: `${TEACHER_APP_URL}/attendance`, icon: 'attendance' },
      { key: 'grades', label: 'Grades', href: `${TEACHER_APP_URL}/grades`, icon: 'grades' },
      { key: 'schedule', label: 'My Schedule', href: `${TEACHER_APP_URL}/schedule`, icon: 'schedule' },
    ],
  },
  {
    key: 'teaching',
    label: 'Teaching',
    items: [
      { key: 'students', label: 'Students', href: `${TEACHER_APP_URL}/classes`, icon: 'students' },
      { key: 'syllabus', label: 'Syllabus & KBM', href: '/courses/mat-7a/syllabus', icon: 'classes' },
      { key: 'videos', label: 'Video Pembelajaran', href: '/videos', icon: 'content' },
      { key: 'materials', label: 'Materi Ajar', href: '/materials', icon: 'content' },
      { key: 'assignments', label: 'Assignments', href: '/assignments', icon: 'content', badge: 4 },
      { key: 'messages', label: 'Messages', href: '/messages', icon: 'announcements' },
      { key: 'notifications', label: 'Notifications', href: '/notifications', icon: 'bell' },
    ],
  },
];

export const TEACHER_MOBILE: MobileNavItem[] = [
  { key: 'dashboard', label: 'Dashboard', href: `${TEACHER_APP_URL}`, iconName: 'dashboard' },
  { key: 'attendance', label: 'Attendance', href: `${TEACHER_APP_URL}/attendance`, iconName: 'attendance' },
  { key: 'grades', label: 'Grades', href: `${TEACHER_APP_URL}/grades`, iconName: 'grades' },
  { key: 'schedule', label: 'Schedule', href: `${TEACHER_APP_URL}/schedule`, iconName: 'schedule' },
  { key: 'profile', label: 'Profile', href: '/settings/profile', iconName: 'profile' },
];

/** Menu sections for ``yayasan_owner` / `yayasan_admin`. */
export const ORG_OWNER_NAV: NavSection[] = [
  {
    key: 'main',
    label: 'Main',
    items: [
      { key: 'dashboard', label: 'Dashboard', href: '/', icon: 'dashboard' },
      {
        key: 'reports',
        label: 'Consolidated Reports',
        href: '/reports',
        icon: 'reports',
      },
    ],
  },
  {
    key: 'schools',
    label: 'Schools',
    collapsible: true,
    items: [
      { key: 'schools-list', label: 'School Registry', href: '/schools', icon: 'school' },
      { key: 'students', label: 'All Students', href: '/students', icon: 'students' },
      { key: 'teachers', label: 'Teachers & Staff', href: '/teachers', icon: 'teachers' },
    ],
  },
  {
    key: 'finance',
    label: 'Finance',
    collapsible: true,
    items: [
      { key: 'finance-summary', label: 'Financials', href: '/finance', icon: 'dollar' },
      { key: 'arrears', label: 'Arrears', href: '/reports/arrears', icon: 'warning' },
      { key: 'payments', label: 'Payments', href: '/payments', icon: 'billing' },
    ],
  },
  {
    key: 'settings',
    label: 'Settings',
    items: [
      { key: 'org-settings', label: 'Foundation Settings', href: '/settings/config', icon: 'settings' },
      { key: 'profile-settings', label: 'My Profile', href: '/settings/profile', icon: 'profile' },
    ],
  },
];

export const ORG_OWNER_MOBILE: MobileNavItem[] = [
  { key: 'dashboard', label: 'Dashboard', href: '/', iconName: 'dashboard' },
  { key: 'schools', label: 'Schools', href: '/schools', iconName: 'school' },
  { key: 'finance', label: 'Finance', href: '/finance', iconName: 'dollar' },
  { key: 'reports', label: 'Reports', href: '/reports', iconName: 'reports' },
  { key: 'notifications', label: 'Notifications', href: '/notifications', iconName: 'bell' },
];

/** Menu sections for `student`. */
export const STUDENT_NAV: NavSection[] = [
  {
    key: 'main',
    label: 'Main',
    items: [
      { key: 'dashboard', label: 'Dashboard', href: `${EDUCATION_APP_URL}`, icon: 'dashboard' },
      { key: 'schedule', label: 'Schedule', href: `${EDUCATION_APP_URL}/schedule`, icon: 'schedule' },
      { key: 'grades', label: 'Grades', href: `${EDUCATION_APP_URL}/grades`, icon: 'grades' },
      { key: 'report-card', label: 'Report Card', href: `${EDUCATION_APP_URL}/grades`, icon: 'reports' },
      { key: 'invoices', label: 'Tuition Invoices', href: `${EDUCATION_APP_URL}/bills`, icon: 'billing' },
    ],
  },
  {
    key: 'student-life',
    label: 'Student Life',
    items: [
      { key: 'assignments', label: 'Assignments', href: '/assignments', icon: 'content' },
      { key: 'messages', label: 'Messages', href: '/messages', icon: 'announcements' },
      { key: 'notifications', label: 'Notifications', href: '/notifications', icon: 'bell', badge: 2 },
    ],
  },
];

export const STUDENT_MOBILE: MobileNavItem[] = [
  { key: 'dashboard', label: 'Dashboard', href: `${EDUCATION_APP_URL}`, iconName: 'dashboard' },
  { key: 'schedule', label: 'Schedule', href: `${EDUCATION_APP_URL}/schedule`, iconName: 'schedule' },
  { key: 'grades', label: 'Grades', href: `${EDUCATION_APP_URL}/grades`, iconName: 'grades' },
  { key: 'bills', label: 'Bills', href: `${EDUCATION_APP_URL}/bills`, iconName: 'billing' },
  { key: 'profile', label: 'Profile', href: '/settings/profile', iconName: 'profile' },
];

/** Menu sections for ``parent`. */
export const PARENT_NAV: NavSection[] = [
  {
    key: 'main',
    label: 'Main',
    items: [
      { key: 'dashboard', label: 'Dashboard', href: `${EDUCATION_APP_URL}`, icon: 'dashboard' },
      { key: 'child-monitor', label: 'Pantau Anak (MVP)', href: `${EDUCATION_APP_URL}`, icon: 'students' },
      { key: 'children', label: 'Children Profile', href: `${EDUCATION_APP_URL}`, icon: 'students' },
      { key: 'attendance', label: 'Attendance', href: `${EDUCATION_APP_URL}/attendance`, icon: 'attendance' },
      { key: 'grades', label: 'Grades', href: `${EDUCATION_APP_URL}/grades`, icon: 'grades' },
      { key: 'invoices', label: 'Tuition Invoices', href: `${EDUCATION_APP_URL}/bills`, icon: 'billing' },
    ],
  },
  {
    key: 'communication',
    label: 'Communication',
    items: [
      { key: 'messages', label: 'Messages', href: '/messages', icon: 'announcements' },
      { key: 'notifications', label: 'Notifications', href: '/notifications', icon: 'bell' },
    ],
  },
];

export const PARENT_MOBILE: MobileNavItem[] = [
  { key: 'dashboard', label: 'Dashboard', href: `${EDUCATION_APP_URL}`, iconName: 'dashboard' },
  { key: 'children', label: 'Children', href: `${EDUCATION_APP_URL}`, iconName: 'students' },
  { key: 'attendance', label: 'Attendance', href: `${EDUCATION_APP_URL}/attendance`, iconName: 'attendance' },
  { key: 'grades', label: 'Grades', href: `${EDUCATION_APP_URL}/grades`, iconName: 'grades' },
  { key: 'profile', label: 'Profile', href: '/settings/profile', iconName: 'profile' },
];

/** Menu sections for `finance`. */
export const FINANCE_NAV: NavSection[] = [
  {
    key: 'main',
    label: 'Main',
    items: [
      { key: 'dashboard', label: 'Dashboard', href: '/', icon: 'dashboard' },
      { key: 'invoices', label: 'Invoices', href: '/invoices', icon: 'billing' },
      { key: 'payments', label: 'Payments', href: '/payments', icon: 'dollar' },
    ],
  },
  {
    key: 'reports',
    label: 'Reports',
    items: [
      { key: 'financial-reports', label: 'Financial Reports', href: '/reports/financial', icon: 'reports' },
      { key: 'arrears', label: 'Arrears', href: '/reports/arrears', icon: 'warning' },
      { key: 'students', label: 'Student Billing Roster', href: '/students', icon: 'students' },
    ],
  },
];

export const FINANCE_MOBILE: MobileNavItem[] = [
  { key: 'dashboard', label: 'Dashboard', href: '/', iconName: 'dashboard' },
  { key: 'invoices', label: 'Invoices', href: '/invoices', iconName: 'billing' },
  { key: 'payments', label: 'Payments', href: '/payments', iconName: 'dollar' },
  { key: 'arrears', label: 'Arrears', href: '/reports/arrears', iconName: 'warning' },
];

/** Menu sections for `yayasan_finance`. */
export const ORG_FINANCE_NAV: NavSection[] = [
  {
    key: 'main',
    label: 'Main',
    items: [
      { key: 'dashboard', label: 'Dashboard', href: '/', icon: 'dashboard' },
      {
        key: 'reports',
        label: 'Consolidated Reports',
        href: '/reports',
        icon: 'reports',
      },
    ],
  },
  {
    key: 'finance',
    label: 'Finance',
    items: [
      { key: 'invoices', label: 'Invoices', href: '/invoices', icon: 'billing' },
      { key: 'verification', label: 'Payment Verification', href: '/payments/verify', icon: 'dollar' },
      { key: 'arrears', label: 'Arrears', href: '/reports/arrears', icon: 'warning' },
    ],
  },
];

export const ORG_FINANCE_MOBILE: MobileNavItem[] = [
  { key: 'dashboard', label: 'Dashboard', href: '/', iconName: 'dashboard' },
  { key: 'invoices', label: 'Invoices', href: '/invoices', iconName: 'billing' },
  { key: 'verification', label: 'Verify', href: '/payments/verify', iconName: 'dollar' },
  { key: 'arrears', label: 'Arrears', href: '/reports/arrears', iconName: 'warning' },
];

export const NAV_BY_ROLE: Record<
  string,
  { sections: NavSection[]; mobile: MobileNavItem[] }
> = {
  yayasan_owner: { sections: ORG_OWNER_NAV, mobile: ORG_OWNER_MOBILE },
  yayasan_admin: { sections: ORG_OWNER_NAV, mobile: ORG_OWNER_MOBILE },
  yayasan_finance: { sections: ORG_FINANCE_NAV, mobile: ORG_FINANCE_MOBILE },
  school_admin: { sections: SCHOOL_ADMIN_NAV, mobile: SCHOOL_ADMIN_MOBILE },
  school_head: { sections: SCHOOL_ADMIN_NAV, mobile: SCHOOL_ADMIN_MOBILE },
  teacher: { sections: TEACHER_NAV, mobile: TEACHER_MOBILE },
  student: { sections: STUDENT_NAV, mobile: STUDENT_MOBILE },
  parent: { sections: PARENT_NAV, mobile: PARENT_MOBILE },
  finance: { sections: FINANCE_NAV, mobile: FINANCE_MOBILE },
  staff: { sections: FINANCE_NAV, mobile: FINANCE_MOBILE },
};

export type { MobileNavItem };

export function navForRole(role: string | undefined, locale: AdminLocale = 'en') {
  const base = NAV_BY_ROLE[role ?? ''] ?? NAV_BY_ROLE['student']!;
  return {
    sections: localizeSections(base.sections, locale),
    mobile: localizeMobileItems(base.mobile, locale),
  };
}

/**
 * RBAC-aware navigation — modul yang tampil mengikuti permission user login
 * (dari `me.permissions` backend, plans/08), bukan halaman yang dibuka.
 * Item tanpa pemetaan di ITEM_PERMISSIONS selalu tampil (dashboard, profil,
 * notifikasi); section yang itemnya habis difilter ikut hilang.
 */
const ITEM_PERMISSIONS: Record<string, string> = {
  attendance: 'attendance.read',
  grades: 'grade.read',
  'report-card': 'report_card.read',
  schedule: 'class.read',
  videos: 'class.read',
  materials: 'class.read',
  syllabus: 'subject.read',
  assignments: 'assessment.read',
  students: 'student.read',
  children: 'student.read',
  'child-monitor': 'student.read',
  admissions: 'student.read',
  parents: 'user.read',
  guardians: 'user.read',
  teachers: 'teacher.read',
  classes: 'class.read',
  subjects: 'subject.read',
  'subjects-list': 'subject.read',
  'subjects-curriculum': 'subject.read',
  schools: 'school.read',
  'schools-list': 'school.read',
  invoices: 'bill.read',
  bills: 'bill.read',
  arrears: 'bill.read',
  'finance-summary': 'bill.read',
  payments: 'payment.read',
  verification: 'payment.read',
  'payment-integrations': 'org.billing.update',
  'school-settings': 'setting.read',
  'org-settings': 'org.config.update',
};

export interface NavUser {
  roles: string[];
  permissions: string[];
}

function itemAllowed(key: string, granted: Set<string>): boolean {
  const required = ITEM_PERMISSIONS[key];
  return !required || granted.has(required);
}

type NavSet = { sections: NavSection[]; mobile: MobileNavItem[] };

/** Gabung beberapa set nav: section per key, item per key (urutan pertama menang). */
function mergeNavSets(sets: NavSet[]): NavSet {
  const sectionOrder: string[] = [];
  const bySection = new Map<string, NavSection>();
  const mobileByKey = new Map<string, MobileNavItem>();
  const seenItemKeys = new Set<string>();
  for (const set of sets) {
    for (const section of set.sections) {
      const fresh = section.items.filter((i) => !seenItemKeys.has(i.key));
      fresh.forEach((i) => seenItemKeys.add(i.key));
      const existing = bySection.get(section.key);
      if (!existing) {
        sectionOrder.push(section.key);
        bySection.set(section.key, { ...section, items: fresh });
      } else {
        existing.items.push(...fresh);
      }
    }
    for (const item of set.mobile) {
      if (!mobileByKey.has(item.key)) mobileByKey.set(item.key, item);
    }
  }
  // Grup Pengaturan selalu terakhir (kontrak tampilan sidebar) — nav gabungan
  // multi-role bisa menyelipkan section lain setelahnya dari set berikutnya.
  const orderedKeys = [
    ...sectionOrder.filter((k) => k !== 'settings'),
    ...(sectionOrder.includes('settings') ? ['settings'] : []),
  ];
  return {
    sections: orderedKeys.map((k) => bySection.get(k)!),
    mobile: [...mobileByKey.values()],
  };
}

/**
 * Set nav per tier role — owner/admin melihat gabungan modul yayasan + sekolah
 * (dulu hanya subset yayasan, sehingga modul sekolah seperti Mata Pelajaran
 * tidak terjangkau dari menunya); principal mendapat modul sekolah + keuangan
 * yang lolos filter permission; sisanya satu set sesuai role.
 */
function navSetsForRoles(roles: Set<string>): NavSet[] {
  if (roles.has('owner') || roles.has('admin')) {
    return [NAV_BY_ROLE['yayasan_owner']!, NAV_BY_ROLE['school_admin']!, NAV_BY_ROLE['finance']!];
  }
  if (roles.has('treasurer')) {
    return [NAV_BY_ROLE['yayasan_finance']!, NAV_BY_ROLE['finance']!];
  }
  if (roles.has('principal')) {
    return [NAV_BY_ROLE['school_admin']!, NAV_BY_ROLE['finance']!];
  }
  if (roles.has('finance')) return [NAV_BY_ROLE['finance']!];
  if (roles.has('teacher')) return [NAV_BY_ROLE['teacher']!];
  if (roles.has('librarian') || roles.has('staff') || roles.has('it')) return [NAV_BY_ROLE['staff']!];
  if (roles.has('parent')) return [NAV_BY_ROLE['parent']!];
  return [NAV_BY_ROLE['student']!];
}

export function navForUser(user: NavUser, locale: AdminLocale = 'id') {
  const roles = new Set(user.roles ?? []);
  const base = mergeNavSets(navSetsForRoles(roles));
  const perms = user.permissions ?? [];
  if (perms.length === 0) {
    return {
      sections: localizeSections(base.sections, locale),
      mobile: localizeMobileItems(base.mobile, locale),
    };
  }
  const granted = new Set(perms);

  const sections = base.sections
    .map((section) => ({
      ...section,
      items: section.items
        .map((item) => {
          if (!itemAllowed(item.key, granted)) return null;
          if (!item.children) return item;
          const children = item.children.filter((c) => itemAllowed(c.key, granted));
          return children.length > 0 ? { ...item, children } : null;
        })
        .filter((item): item is NonNullable<typeof item> => item !== null),
    }))
    .filter((section) => section.items.length > 0);

  return {
    sections: localizeSections(sections, locale),
    mobile: localizeMobileItems(
      base.mobile.filter((item) => itemAllowed(item.key, granted)),
      locale,
    ),
  };
}