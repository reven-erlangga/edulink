import { randomBytes } from 'node:crypto';
import type { APIRequestContext } from '@playwright/test';

export const AUTH_E2E = {
  baseUrl: (process.env.EDULINK_AUTH_URL ?? 'http://localhost:8102').replace(/\/$/, ''),
  tenant: process.env.AUTH_E2E_TENANT ?? 'demo',
  email: process.env.AUTH_E2E_EMAIL ?? 'owner@demo.sch.id',
  password: process.env.AUTH_E2E_PASSWORD ?? 'demo-password',
  role: process.env.AUTH_E2E_ROLE ?? 'owner',
  openObserveUrl: (process.env.OPENOBSERVE_URL ?? 'http://localhost:5080').replace(/\/$/, ''),
  openObserveOrg: process.env.OPENOBSERVE_ORG ?? 'default',
  openObserveUser: process.env.ZO_ROOT_USER_EMAIL ?? 'root@edulink.local',
  openObservePassword: process.env.ZO_ROOT_USER_PASSWORD ?? 'Dev-only-change-me-root1!',
  timeoutMs: Number(process.env.AUTH_E2E_AUDIT_TIMEOUT_MS ?? 30_000),
} as const;

export interface AuthAuditRun {
  userAgent: string;
  failedIp: string;
  successIp: string;
  logoutIp: string;
}

export interface AuthAuditRecord {
  action: string;
  ip: string;
  user_agent?: string;
  tenant?: string;
}

/** Generate unique client IPs and user agent for one audit-pipeline run. */
export function createAuditRun(): AuthAuditRun {
  const runId = randomBytes(3).toString('hex');
  const prefix = `2001:db8:${runId.slice(0, 4)}:${runId.slice(4, 6)}`;
  return {
    userAgent: `auth-e2e-audit/${runId}`,
    failedIp: `${prefix}:1::1`,
    successIp: `${prefix}:2::1`,
    logoutIp: `${prefix}:3::1`,
  };
}

function basicAuth(): string {
  return `Basic ${Buffer.from(`${AUTH_E2E.openObserveUser}:${AUTH_E2E.openObservePassword}`).toString('base64')}`;
}

interface AuditSearchResponse {
  hits?: AuthAuditRecord[];
  message?: string;
  error?: string;
}

export async function searchAuditRecords(
  request: APIRequestContext,
  userAgent: string,
): Promise<AuthAuditRecord[]> {
  const now = Date.now();
  const res = await request.post(
    `${AUTH_E2E.openObserveUrl}/api/${AUTH_E2E.openObserveOrg}/_search`,
    {
      headers: {
        authorization: basicAuth(),
        'content-type': 'application/json',
      },
      data: {
        query: {
          sql: `SELECT action, ip, user_agent, tenant FROM "auth_audit" WHERE user_agent = '${userAgent}' ORDER BY _timestamp DESC LIMIT 20`,
          start_time: (now - 10 * 60_000) * 1000,
          end_time: (now + 60_000) * 1000,
          from: 0,
          size: 20,
        },
        search_type: 'ui',
        timeout: 30,
      },
    },
  );
  if (!res.ok()) {
    const body = await res.text().catch(() => '');
    throw new Error(`OpenObserve search failed (${res.status()}): ${body.slice(0, 300)}`);
  }
  const body = (await res.json()) as AuditSearchResponse;
  if (body.error) throw new Error(`OpenObserve search error: ${body.error}`);
  return body.hits ?? [];
}

/** Poll OpenObserve until the audited actions for this run arrive. */
export async function waitForAuditRecords(
  request: APIRequestContext,
  run: AuthAuditRun,
): Promise<AuthAuditRecord[]> {
  const deadline = Date.now() + AUTH_E2E.timeoutMs;
  let lastRecords: AuthAuditRecord[] = [];
  let lastError: unknown;
  while (Date.now() < deadline) {
    try {
      lastRecords = await searchAuditRecords(request, run.userAgent);
      const actions = new Set(lastRecords.map((record) => record.action));
      if (actions.has('login.failed') && actions.has('login.success') && actions.has('logout')) {
        return lastRecords;
      }
      lastError = undefined;
    } catch (error) {
      lastError = error;
    }
    await new Promise((resolve) => setTimeout(resolve, 1_000));
  }
  const reason = lastError instanceof Error ? `; last error: ${lastError.message}` : '';
  throw new Error(
    `audit records for ${run.userAgent} did not reach OpenObserve within ${AUTH_E2E.timeoutMs}ms` +
      `; last records: ${JSON.stringify(lastRecords)}${reason}`,
  );
}
