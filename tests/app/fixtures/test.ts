import { test as base, expect } from '@playwright/test';
import { EdulinkApi, api, appSessionToken } from '../../support/api-client';
import { LoginPage } from '../pages/LoginPage';
import { DevicesPage } from '../pages/DevicesPage';
import { AdminConfigPage } from '../pages/AdminConfigPage';
import { AdminSidebarPage } from '../pages/AdminSidebarPage';
import { UsersPage } from '../pages/UsersPage';
import { EducationAttendancePage } from '../pages/EducationAttendancePage';
import { EducationAttendanceDetailPage } from '../pages/EducationAttendanceDetailPage';
import { TeacherAttendancePage } from '../pages/TeacherAttendancePage';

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
});

/** Inject a valid app session token into localStorage before the SPA boots. */
export async function seedAppSession(page: import('@playwright/test').Page, accessToken: string): Promise<void> {
  const payload = appSessionToken(accessToken);
  await page.addInitScript(`localStorage.setItem('edulink_tokens', ${JSON.stringify(payload)})`);
}

export { expect };
