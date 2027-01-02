import { test as base, expect } from '@playwright/test';
import { EdulinkApi, api } from '../../support/api-client';
import { DEMO_PASSWORD, URLS } from '../../support/env';
import { LoginPage } from '../pages/LoginPage';
import { DevicesPage } from '../pages/DevicesPage';
import { AdminConfigPage } from '../pages/AdminConfigPage';
import { AdminSidebarPage } from '../pages/AdminSidebarPage';
import { UsersPage } from '../pages/UsersPage';
import { EducationAttendancePage } from '../pages/EducationAttendancePage';
import { EducationAttendanceDetailPage } from '../pages/EducationAttendanceDetailPage';
import { TeacherAttendancePage } from '../pages/TeacherAttendancePage';
import { MfaLoginPage } from '../pages/MfaLoginPage';
import { SecurityPage } from '../pages/SecurityPage';

type AppFixtures = {
  api: EdulinkApi;
  loginPage: LoginPage;
  devicesPage: DevicesPage;
  adminConfigPage: AdminConfigPage;
  adminSidebarPage: AdminSidebarPage;
  usersPage: UsersPage;
  educationAttendancePage: EducationAttendancePage;
  educationAttendanceDetailPage: EducationAttendanceDetailPage;
  teacherAttendancePage: TeacherAttendancePage;
  mfaLoginPage: MfaLoginPage;
  securityPage: SecurityPage;
};

export const test = base.extend<AppFixtures>({
  api: async ({}, use) => {
    await use(api);
  },
  loginPage: async ({ page }, use) => {
    await use(new LoginPage(page));
  },
  devicesPage: async ({ page }, use) => {
    await use(new DevicesPage(page));
  },
  adminConfigPage: async ({ page }, use) => {
    await use(new AdminConfigPage(page));
  },
  adminSidebarPage: async ({ page }, use) => {
    await use(new AdminSidebarPage(page));
  },
  usersPage: async ({ page }, use) => {
    await use(new UsersPage(page));
  },
  educationAttendancePage: async ({ page }, use) => {
    await use(new EducationAttendancePage(page));
  },
  educationAttendanceDetailPage: async ({ page }, use) => {
    await use(new EducationAttendanceDetailPage(page));
  },
  teacherAttendancePage: async ({ page }, use) => {
    await use(new TeacherAttendancePage(page));
  },
  mfaLoginPage: async ({ page }, use) => {
    await use(new MfaLoginPage(page));
  },
  securityPage: async ({ page }, use) => {
    await use(new SecurityPage(page));
  },
});

/**
 * Seed a real BFF session (httpOnly cookies) by submitting the shared
 * credentials login form — the unified flow
 * (docs/auth-bff-spa-unification.md). SPA access tokens live in memory
 * only now, so specs must not inject tokens into localStorage anymore.
 * The redirect is not followed; cookies land in the browser context and
 * the SPA boots onto them (same localhost host across ports).
 */
export async function seedAppSession(
  page: import('@playwright/test').Page,
  credentials: { identifier: string; password?: string },
): Promise<void> {
  const res = await page.request.post(`${URLS.client}/api/auth/login`, {
    form: { identifier: credentials.identifier, password: credentials.password ?? DEMO_PASSWORD },
    maxRedirects: 0,
  });
  if (res.status() !== 303) {
    throw new Error(`seedAppSession: BFF login gagal untuk ${credentials.identifier} (HTTP ${res.status()})`);
  }
  await page.addInitScript(() => {
    try {
      localStorage.removeItem('edulink_tokens');
    } catch {
      /* abaikan */
    }
  });
}

export { expect };
