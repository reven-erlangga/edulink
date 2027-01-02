import { expect, test } from '@playwright/test';
import { AUTH_E2E, createAuditRun, waitForAuditRecords } from '../support/auth-audit';

test.describe('auth audit pipeline', () => {
  test('login.failed, login.success and logout reach OpenObserve with client IP', async ({ request }) => {
    const run = createAuditRun();

    const failed = await request.post('/api/v1/auth/login', {
      headers: {
        'x-forwarded-for': run.failedIp,
        'user-agent': run.userAgent,
      },
      data: {
        tenant: AUTH_E2E.tenant,
        identifier: AUTH_E2E.email,
        password: `${AUTH_E2E.password}-wrong`,
      },
    });
    expect(failed.status()).toBe(401);

    const success = await request.post('/api/v1/auth/login', {
      headers: {
        'x-forwarded-for': run.successIp,
        'user-agent': run.userAgent,
      },
      data: {
        tenant: AUTH_E2E.tenant,
        identifier: AUTH_E2E.email,
        password: AUTH_E2E.password,
        role: AUTH_E2E.role,
      },
    });
    expect(success.status()).toBe(200);
    const session = (await success.json()) as {
      access_token?: string;
      refresh_token?: string;
    };
    expect(session.access_token).toContain('ory_at_');
    expect(session.refresh_token).toContain('ory_rt_');

    const logout = await request.post('/api/v1/auth/logout', {
      headers: {
        'x-forwarded-for': run.logoutIp,
        'user-agent': run.userAgent,
      },
      data: {
        access_token: session.access_token,
        refresh_token: session.refresh_token,
      },
    });
    expect(logout.status()).toBe(200);
    expect(await logout.json()).toMatchObject({ status: 'ok' });

    const records = await waitForAuditRecords(request, run);
    for (const [action, expectedIp] of [
      ['login.failed', run.failedIp],
      ['login.success', run.successIp],
      ['logout', run.logoutIp],
    ] as const) {
      const record = records.find((item) => item.action === action && item.ip === expectedIp);
      expect(record, `missing OpenObserve audit ${action} with ip ${expectedIp}: ${JSON.stringify(records)}`).toBeTruthy();
      expect(record?.user_agent).toBe(run.userAgent);
    }
  });
});
