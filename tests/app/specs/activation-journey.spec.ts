import { test, expect } from '../fixtures/blood-test';

/**
 * Activation journeys (Page Object Model, see .agents/rules/e2e-pom.md).
 *
 * These run on the default Playwright Chromium, or on Blood Browser when
 * BLOOD_BROWSER_CDP_URL points at `blood-browser serve --cdp`.
 *
 * Full-completion tests are env-gated: seed a fresh student/guardian +
 * activation code (platform issue + tenant row), then pass
 * E2E_ACTIVATION_STUDENT_NIS / E2E_ACTIVATION_STUDENT_CODE (and the
 * guardian equivalents).
 */
const studentNis = process.env.E2E_ACTIVATION_STUDENT_NIS ?? '';
const studentCode = process.env.E2E_ACTIVATION_STUDENT_CODE ?? '';
const guardianCode = process.env.E2E_ACTIVATION_GUARDIAN_CODE ?? '';
const guardianEmail = process.env.E2E_ACTIVATION_GUARDIAN_EMAIL ?? '';
const activationPassword = process.env.E2E_ACTIVATION_PASSWORD ?? 'KuatPass123!';

test.describe('app · activation journey (POM)', () => {
  test('student activation link prefills code and subdomain', async ({ activationStudentPage }) => {
    await activationStudentPage.openWithLink('EDU-PREFILL-1', 'demo');
    await activationStudentPage.expectPrefilled('EDU-PREFILL-1', 'demo');
    await expect(activationStudentPage.nis()).toHaveValue('');
  });

  test('guardian activation link prefills code and subdomain', async ({ activationGuardianPage }) => {
    await activationGuardianPage.openWithLink('EDU-PREFILL-2', 'demo');
    await activationGuardianPage.expectPrefilled('EDU-PREFILL-2', 'demo');
    await expect(activationGuardianPage.email()).toHaveValue('');
  });

  test('student activation with an unknown code is rejected with feedback', async ({ activationStudentPage }) => {
    await activationStudentPage.openWithLink('EDU-INVALID-9', 'demo');
    await activationStudentPage.submitActivation('000000000', activationPassword);
    await activationStudentPage.expectRejected('NOT_FOUND|BAD_REQUEST');
  });

  test('student completes activation from the emailed link', async ({ activationStudentPage }) => {
    test.skip(!studentCode || !studentNis, 'set E2E_ACTIVATION_STUDENT_NIS and E2E_ACTIVATION_STUDENT_CODE');
    await activationStudentPage.openWithLink(studentCode, 'demo');
    await activationStudentPage.expectPrefilled(studentCode, 'demo');
    await activationStudentPage.submitActivation(studentNis, activationPassword);
    await activationStudentPage.expectActivated();
  });

  test('guardian completes activation from the emailed link', async ({ activationGuardianPage }) => {
    test.skip(!guardianCode || !guardianEmail, 'set E2E_ACTIVATION_GUARDIAN_CODE and E2E_ACTIVATION_GUARDIAN_EMAIL');
    await activationGuardianPage.openWithLink(guardianCode, 'demo');
    await activationGuardianPage.expectPrefilled(guardianCode, 'demo');
    await activationGuardianPage.submitActivation(guardianEmail, 'Wali Live FE', activationPassword);
    await activationGuardianPage.expectActivated();
  });
});
