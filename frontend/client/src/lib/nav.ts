/**
 * Role-based Navigation — Client App (English Standardized).
 *
 * Serializable navigation structure sent from .astro frontmatter
 * to Sidebar/MobileNav islands.
 */

import type { NavSection } from '@edulink/ui/organisms/nav.types';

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
          { key: 'subjects-list', label: 'Subject List', href: '/subjects' },
          { key: 'subjects-curriculum', label: 'Curriculum', href: '/subjects/curriculum' },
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
      { key: 'financial-reports', label: 'Financial Reports', href: '/reports', icon: 'reports' },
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

export function navForRole(role: string | undefined) {
  return NAV_BY_ROLE[role ?? ''] ?? NAV_BY_ROLE['student']!;
}