/**
 * Mock data — PEOPLES (Parents, Guardians, Teachers).
 *
 * Sesuai referensi visual UI Preskool / EduLink.
 */

export interface ParentMock {
  id: string;
  code: string;
  name: string;
  dateAdded: string;
  email: string;
  phone: string;
  childName: string;
  childAvatarUrl?: string;
  avatarUrl?: string;
}

export interface GuardianMock {
  id: string;
  code: string;
  name: string;
  dateAdded: string;
  email: string;
  phone: string;
  childName: string;
  childAvatarUrl?: string;
  avatarUrl?: string;
}

export interface TeacherMock {
  id: string;
  code: string;
  name: string;
  classes: string;
  email: string;
  phone: string;
  subject: string;
  subjectTone?: 'danger' | 'warning' | 'info' | 'success' | 'brand' | 'neutral';
  status: 'active' | 'inactive';
  avatarUrl?: string;
}

export const PARENTS_MOCK: ParentMock[] = [
  {
    id: 'pr-001',
    code: 'P124556',
    name: 'Thomas',
    dateAdded: '25 Mar 2024',
    email: 'tom@example.com',
    phone: '+1 65738 58937',
    childName: 'Janet',
    childAvatarUrl: 'https://images.unsplash.com/photo-1534528741775?auto=format&fit=crop&w=80&h=80&q=80',
    avatarUrl: 'https://images.unsplash.com/photo-1507003211169-0a1dd7228f2d?auto=format&fit=crop&w=160&h=160&q=80',
  },
  {
    id: 'pr-002',
    code: 'P124555',
    name: 'Marquita',
    dateAdded: '18 Mar 2024',
    email: 'mar@example.com',
    phone: '+1 65738 58937',
    childName: 'Joann',
    childAvatarUrl: 'https://images.unsplash.com/photo-1517841905240-472988babdf9?auto=format&fit=crop&w=80&h=80&q=80',
    avatarUrl: 'https://images.unsplash.com/photo-1544005313-94ddf0286df2?auto=format&fit=crop&w=160&h=160&q=80',
  },
  {
    id: 'pr-003',
    code: 'P124554',
    name: 'Johnson',
    dateAdded: '14 Mar 2024',
    email: 'joh@example.com',
    phone: '+1 65738 58937',
    childName: 'Kathleen',
    childAvatarUrl: 'https://images.unsplash.com/photo-1524504388940-b1c1722653e1?auto=format&fit=crop&w=80&h=80&q=80',
    avatarUrl: 'https://images.unsplash.com/photo-1500648767791-00dcc994a43e?auto=format&fit=crop&w=160&h=160&q=80',
  },
  {
    id: 'pr-004',
    code: 'P124552',
    name: 'Arthur',
    dateAdded: '11 Feb 2024',
    email: 'art@example.com',
    phone: '+1 65738 58937',
    childName: 'Gifford',
    childAvatarUrl: 'https://images.unsplash.com/photo-1492562080023-ab3db95bfbce?auto=format&fit=crop&w=80&h=80&q=80',
    avatarUrl: 'https://images.unsplash.com/photo-1472099645785-5658abf4ff4e?auto=format&fit=crop&w=160&h=160&q=80',
  },
  {
    id: 'pr-005',
    code: 'P124551',
    name: 'Colleen',
    dateAdded: '24 Jan 2024',
    email: 'col@example.com',
    phone: '+1 65738 58937',
    childName: 'Lisa',
    childAvatarUrl: 'https://images.unsplash.com/photo-1519085360753-af0119f7cbe7?auto=format&fit=crop&w=80&h=80&q=80',
    avatarUrl: 'https://images.unsplash.com/photo-1534528741875?auto=format&fit=crop&w=160&h=160&q=80',
  },
  {
    id: 'pr-006',
    code: 'P124550',
    name: 'Robert',
    dateAdded: '19 Jan 2024',
    email: 'rob@example.com',
    phone: '+1 65738 58937',
    childName: 'Ralph',
    childAvatarUrl: 'https://images.unsplash.com/photo-1506794778202-cad84cf45f1d?auto=format&fit=crop&w=80&h=80&q=80',
    avatarUrl: 'https://images.unsplash.com/photo-1519085360753-af0119f7cbe7?auto=format&fit=crop&w=160&h=160&q=80',
  },
  {
    id: 'pr-007',
    code: 'P124548',
    name: 'Michael',
    dateAdded: '22 Dec 2023',
    email: 'mic@example.com',
    phone: '+1 65738 58937',
    childName: 'Julie',
    childAvatarUrl: 'https://images.unsplash.com/photo-1517841905240-472988babdf9?auto=format&fit=crop&w=80&h=80&q=80',
    avatarUrl: 'https://images.unsplash.com/photo-1500648767791-00dcc994a43e?auto=format&fit=crop&w=160&h=160&q=80',
  },
  {
    id: 'pr-008',
    code: 'P124547',
    name: 'Mary',
    dateAdded: '15 Dec 2024',
    email: 'mar@example.com',
    phone: '+1 65738 58937',
    childName: 'Ryan',
    childAvatarUrl: 'https://images.unsplash.com/photo-1507003211169-0a1dd7228f2d?auto=format&fit=crop&w=80&h=80&q=80',
    avatarUrl: 'https://images.unsplash.com/photo-1544005313-94ddf0286df2?auto=format&fit=crop&w=160&h=160&q=80',
  },
  {
    id: 'pr-009',
    code: 'P124546',
    name: 'Edwin',
    dateAdded: '10 Dec 2023',
    email: 'edw@example.com',
    phone: '+1 65738 58937',
    childName: 'Susan',
    childAvatarUrl: 'https://images.unsplash.com/photo-1534528741775?auto=format&fit=crop&w=80&h=80&q=80',
    avatarUrl: 'https://images.unsplash.com/photo-1492562080023-ab3db95bfbce?auto=format&fit=crop&w=160&h=160&q=80',
  },
  {
    id: 'pr-010',
    code: 'P124553',
    name: 'Claudia',
    dateAdded: '27 Feb 2024',
    email: 'tom@example.com',
    phone: '+1 65738 58937',
    childName: 'Richard',
    childAvatarUrl: 'https://images.unsplash.com/photo-1507003211169-0a1dd7228f2d?auto=format&fit=crop&w=80&h=80&q=80',
    avatarUrl: 'https://images.unsplash.com/photo-1534528741875?auto=format&fit=crop&w=160&h=160&q=80',
  },
  {
    id: 'pr-011',
    code: 'P124549',
    name: 'Jessie',
    dateAdded: '08 Jan 2024',
    email: 'tom@example.com',
    phone: '+1 65738 58937',
    childName: 'Kathleen',
    childAvatarUrl: 'https://images.unsplash.com/photo-1524504388940-b1c1722653e1?auto=format&fit=crop&w=80&h=80&q=80',
    avatarUrl: 'https://images.unsplash.com/photo-1517841905240-472988babdf9?auto=format&fit=crop&w=160&h=160&q=80',
  },
  {
    id: 'pr-012',
    code: 'P124545',
    name: 'Avila',
    dateAdded: '01 Dec 2023',
    email: 'avi@example.com',
    phone: '+1 65738 58937',
    childName: 'Gifford',
    childAvatarUrl: 'https://images.unsplash.com/photo-1492562080023-ab3db95bfbce?auto=format&fit=crop&w=80&h=80&q=80',
    avatarUrl: 'https://images.unsplash.com/photo-1544005313-94ddf0286df2?auto=format&fit=crop&w=160&h=160&q=80',
  },
];

export const GUARDIANS_MOCK: GuardianMock[] = [
  {
    id: 'gd-001',
    code: 'G124545',
    name: 'Avila',
    dateAdded: '01 Dec 2023',
    email: 'avi@example.com',
    phone: '+1 65738 58937',
    childName: 'Gifford',
    childAvatarUrl: 'https://images.unsplash.com/photo-1492562080023-ab3db95bfbce?auto=format&fit=crop&w=80&h=80&q=80',
    avatarUrl: 'https://images.unsplash.com/photo-1544005313-94ddf0286df2?auto=format&fit=crop&w=160&h=160&q=80',
  },
  {
    id: 'gd-002',
    code: 'G124553',
    name: 'Claudia',
    dateAdded: '27 Feb 2024',
    email: 'tom@example.com',
    phone: '+1 65738 58937',
    childName: 'Richard',
    childAvatarUrl: 'https://images.unsplash.com/photo-1507003211169-0a1dd7228f2d?auto=format&fit=crop&w=80&h=80&q=80',
    avatarUrl: 'https://images.unsplash.com/photo-1534528741875?auto=format&fit=crop&w=160&h=160&q=80',
  },
  {
    id: 'gd-003',
    code: 'G124549',
    name: 'Jessie',
    dateAdded: '08 Jan 2024',
    email: 'tom@example.com',
    phone: '+1 65738 58937',
    childName: 'Kathleen',
    childAvatarUrl: 'https://images.unsplash.com/photo-1524504388940-b1c1722653e1?auto=format&fit=crop&w=80&h=80&q=80',
    avatarUrl: 'https://images.unsplash.com/photo-1517841905240-472988babdf9?auto=format&fit=crop&w=160&h=160&q=80',
  },
  {
    id: 'gd-004',
    code: 'G124546',
    name: 'Edwin',
    dateAdded: '10 Dec 2023',
    email: 'edw@example.com',
    phone: '+1 65738 58937',
    childName: 'Susan',
    childAvatarUrl: 'https://images.unsplash.com/photo-1534528741775?auto=format&fit=crop&w=80&h=80&q=80',
    avatarUrl: 'https://images.unsplash.com/photo-1492562080023-ab3db95bfbce?auto=format&fit=crop&w=160&h=160&q=80',
  },
  {
    id: 'gd-005',
    code: 'G124548',
    name: 'Michael',
    dateAdded: '22 Dec 2023',
    email: 'mic@example.com',
    phone: '+1 65738 58937',
    childName: 'Julie',
    childAvatarUrl: 'https://images.unsplash.com/photo-1517841905240-472988babdf9?auto=format&fit=crop&w=80&h=80&q=80',
    avatarUrl: 'https://images.unsplash.com/photo-1500648767791-00dcc994a43e?auto=format&fit=crop&w=160&h=160&q=80',
  },
  {
    id: 'gd-006',
    code: 'G124547',
    name: 'Mary',
    dateAdded: '15 Dec 2024',
    email: 'mar@example.com',
    phone: '+1 65738 58937',
    childName: 'Ryan',
    childAvatarUrl: 'https://images.unsplash.com/photo-1507003211169-0a1dd7228f2d?auto=format&fit=crop&w=80&h=80&q=80',
    avatarUrl: 'https://images.unsplash.com/photo-1544005313-94ddf0286df2?auto=format&fit=crop&w=160&h=160&q=80',
  },
];

export const TEACHERS_MOCK: TeacherMock[] = [
  {
    id: 'tc-001',
    code: 'T849127',
    name: 'Teresa',
    classes: 'III A',
    email: 'teresa@example.com',
    phone: '+1 82392 37359',
    subject: 'Physics',
    subjectTone: 'danger',
    status: 'active',
    avatarUrl: 'https://images.unsplash.com/photo-1544005313-94ddf0286df2?auto=format&fit=crop&w=160&h=160&q=80',
  },
  {
    id: 'tc-002',
    code: 'T849126',
    name: 'Daniel',
    classes: 'II (A)',
    email: 'daniel@example.com',
    phone: '+1 56752 86742',
    subject: 'Computer',
    subjectTone: 'danger',
    status: 'active',
    avatarUrl: 'https://images.unsplash.com/photo-1507003211169-0a1dd7228f2d?auto=format&fit=crop&w=160&h=160&q=80',
  },
  {
    id: 'tc-003',
    code: 'T849125',
    name: 'Hellana',
    classes: 'VI (A)',
    email: 'hellana@example.com',
    phone: '+1 23566 52683',
    subject: 'English',
    subjectTone: 'danger',
    status: 'active',
    avatarUrl: 'https://images.unsplash.com/photo-1517841905240-472988babdf9?auto=format&fit=crop&w=160&h=160&q=80',
  },
  {
    id: 'tc-004',
    code: 'T849124',
    name: 'Erickson',
    classes: 'VI (B) , V (A)',
    email: 'erickson@example.com',
    phone: '+1 14259 85573',
    subject: 'Spanish',
    subjectTone: 'danger',
    status: 'active',
    avatarUrl: 'https://images.unsplash.com/photo-1500648767791-00dcc994a43e?auto=format&fit=crop&w=160&h=160&q=80',
  },
  {
    id: 'tc-005',
    code: 'T849123',
    name: 'Morgan',
    classes: 'VIII',
    email: 'morgan@example.com',
    phone: '+1 63204 35730',
    subject: 'Env Science',
    subjectTone: 'danger',
    status: 'active',
    avatarUrl: 'https://images.unsplash.com/photo-1492562080023-ab3db95bfbce?auto=format&fit=crop&w=160&h=160&q=80',
  },
  {
    id: 'tc-006',
    code: 'T849122',
    name: 'Aaron',
    classes: 'I (A)',
    email: 'aaron@example.com',
    phone: '+1 26267 80542',
    subject: 'Chemistry',
    subjectTone: 'danger',
    status: 'inactive',
    avatarUrl: 'https://images.unsplash.com/photo-1472099645785-5658abf4ff4e?auto=format&fit=crop&w=160&h=160&q=80',
  },
  {
    id: 'tc-007',
    code: 'T849121',
    name: 'Jacquelin',
    classes: 'IV',
    email: 'jacquelin@example.com',
    phone: '+1 77502 54845',
    subject: 'Maths',
    subjectTone: 'danger',
    status: 'active',
    avatarUrl: 'https://images.unsplash.com/photo-1524504388940-b1c1722653e1?auto=format&fit=crop&w=160&h=160&q=80',
  },
  {
    id: 'tc-008',
    code: 'T849120',
    name: 'Raul',
    classes: 'IX',
    email: 'raul@example.com',
    phone: '+1 67845 78784',
    subject: 'Biology',
    subjectTone: 'danger',
    status: 'active',
    avatarUrl: 'https://images.unsplash.com/photo-1519085360753-af0119f7cbe7?auto=format&fit=crop&w=160&h=160&q=80',
  },
];
