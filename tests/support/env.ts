/** Shared test environment configuration (URLs + demo accounts). */
export const URLS = {
  api: process.env.EDULINK_BACKEND_URL ?? 'http://localhost:8100/graphql',
  client: process.env.EDULINK_CLIENT_URL ?? 'http://localhost:4321',
  teacher: process.env.EDULINK_TEACHER_URL ?? 'http://localhost:4323',
  education: process.env.EDULINK_EDUCATION_URL ?? 'http://localhost:4324',
  auth: process.env.EDULINK_AUTH_URL ?? 'http://localhost:8102',
} as const;

export const DEMO_PASSWORD = 'demo-password';
export const DEMO_SUBDOMAIN = 'demo';

export const DEMO_ACCOUNTS = {
  owner: 'owner@demo.sch.id',
  teacher: 'guru@demo.sch.id',
  student: 'siswa@demo.sch.id',
  parent: 'ortu@demo.sch.id',
} as const;
