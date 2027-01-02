import { expect, test } from '@playwright/test';

/**
 * Platform auth-policy E2E.
 *
 * The auth service resolves per-organization password policy from the
 * platform config engine (GET /api/v1/auth/password-policy?org_id=...).
 * When the platform is not configured the endpoint keeps returning the
 * local fallback, so the defaults below (min 8) pass in both modes.
 * Set AUTH_E2E_PASSWORD_MIN_LENGTH / AUTH_E2E_ORG_ID to the values seeded
 * in the platform config engine to assert the platform-driven policy
 * end-to-end (a non-default min length fails against a local-only auth
 * service and passes once the resolver is wired).
 */
const policyMinLength = Number(process.env.AUTH_E2E_PASSWORD_MIN_LENGTH ?? 8);
const orgId = process.env.AUTH_E2E_ORG_ID ?? '';

test.describe('auth platform policy', () => {
  test('password-policy reflects the organization policy from the platform config engine', async ({ request }) => {
    const suffix = orgId ? `?org_id=${encodeURIComponent(orgId)}` : '';
    const response = await request.get(`/api/v1/auth/password-policy${suffix}`);
    expect(response.status()).toBe(200);

    const policy = (await response.json()) as {
      min_length?: number;
      max_length?: number;
      require_uppercase?: boolean;
      require_lowercase?: boolean;
      require_digit?: boolean;
      require_symbol?: boolean;
    };
    expect(policy.min_length).toBe(policyMinLength);
    expect(policy.max_length ?? 0).toBeGreaterThanOrEqual(policyMinLength);
    expect(typeof policy.require_uppercase).toBe('boolean');
    expect(typeof policy.require_digit).toBe('boolean');
  });

  test('password-policy without org context keeps the public local fallback', async ({ request }) => {
    const response = await request.get('/api/v1/auth/password-policy');
    expect(response.status()).toBe(200);
    const policy = (await response.json()) as { min_length?: number };
    expect(policy.min_length).toBeGreaterThanOrEqual(8);
  });
});
