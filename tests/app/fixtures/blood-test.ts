import type { Page } from '@playwright/test';
import { test as base } from './test';
import { bloodBrowserEnabled, connectBloodBrowser } from '../../support/blood-browser';
import { ActivationStudentPage } from '../pages/ActivationStudentPage';
import { ActivationGuardianPage } from '../pages/ActivationGuardianPage';
import { ForgotPasswordPage } from '../pages/ForgotPasswordPage';
import { AuthHardeningPage } from '../pages/AuthHardeningPage';
import { AuthAuditPage } from '../pages/AuthAuditPage';
import { MfaLoginPage } from '../pages/MfaLoginPage';
import { SecurityPage } from '../pages/SecurityPage';
import { AppSessionPage } from '../pages/AppSessionPage';
import { TenantRoutingPage } from '../pages/TenantRoutingPage';
import {
  educationForgotPassword,
  teacherForgotPassword,
  type MobileForgotPasswordPage,
} from '../pages/MobileForgotPasswordPage';

type BloodFixtures = {
  /**
   * Page routed through Blood Browser (CDP) when BLOOD_BROWSER_CDP_URL is
   * set, otherwise the regular Playwright page. Does not depend on the
   * `page` fixture when CDP is used, so no Chromium is launched.
   */
  bloodPage: Page;
  activationStudentPage: ActivationStudentPage;
  activationGuardianPage: ActivationGuardianPage;
  forgotPasswordPage: ForgotPasswordPage;
  authHardeningPage: AuthHardeningPage;
  authAuditPage: AuthAuditPage;
  mfaLoginPage: MfaLoginPage;
  securityPage: SecurityPage;
  appSessionPage: AppSessionPage;
  tenantRoutingPage: TenantRoutingPage;
  teacherForgotPasswordPage: MobileForgotPasswordPage;
  educationForgotPasswordPage: MobileForgotPasswordPage;
};

export const test = base.extend<BloodFixtures>({
  bloodPage: async ({ page, playwright }, use) => {
    if (!bloodBrowserEnabled()) {
      await use(page);
      return;
    }
    const { browser, page: bloodPage } = await connectBloodBrowser(playwright);
    try {
      await use(bloodPage);
    } finally {
      await browser.close().catch(() => undefined);
    }
  },
  activationStudentPage: async ({ bloodPage }, use) => {
    await use(new ActivationStudentPage(bloodPage));
  },
  activationGuardianPage: async ({ bloodPage }, use) => {
    await use(new ActivationGuardianPage(bloodPage));
  },
  forgotPasswordPage: async ({ bloodPage }, use) => {
    await use(new ForgotPasswordPage(bloodPage));
  },
  authHardeningPage: async ({ bloodPage }, use) => {
    await use(new AuthHardeningPage(bloodPage));
  },
  authAuditPage: async ({ bloodPage }, use) => {
    await use(new AuthAuditPage(bloodPage));
  },
  mfaLoginPage: async ({ bloodPage }, use) => {
    await use(new MfaLoginPage(bloodPage));
  },
  securityPage: async ({ bloodPage }, use) => {
    await use(new SecurityPage(bloodPage));
  },
  appSessionPage: async ({ bloodPage }, use) => {
    await use(new AppSessionPage(bloodPage));
  },
  tenantRoutingPage: async ({ bloodPage }, use) => {
    await use(new TenantRoutingPage(bloodPage));
  },
  teacherForgotPasswordPage: async ({ bloodPage }, use) => {
    await use(teacherForgotPassword(bloodPage));
  },
  educationForgotPasswordPage: async ({ bloodPage }, use) => {
    await use(educationForgotPassword(bloodPage));
  },
});

export { expect } from './test';
