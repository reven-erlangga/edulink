// Unit + source guards: tenant routing & Hydra flow safety.
// Tenant authority is the server-validated Host — never a body/form/query
// subdomain, never a cookie, never a hardcoded 'demo' fallback in Hydra
// start/consent, and never an unverified ?tenant= on the Hydra login page.
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { dirname, join } from 'node:path';
import {
  extractTenantSlug,
  surfaceFromHost,
  tenantSlugForHost,
} from '../../../frontend/client/src/lib/tenant.ts';

const root = join(dirname(fileURLToPath(import.meta.url)), '..', '..', '..');
const read = (p) => readFileSync(join(root, p), 'utf8');

test('extractTenantSlug: tenant hosts resolve their slug', () => {
  assert.equal(extractTenantSlug('demo.localhost'), 'demo');
  assert.equal(extractTenantSlug('demo.localhost:4321'), 'demo');
  assert.equal(extractTenantSlug('yadika.edulink.id'), 'yadika');
  assert.equal(extractTenantSlug('guru.demo.localhost'), 'demo');
  assert.equal(extractTenantSlug('guru.yadika.edulink.id'), 'yadika');
  assert.equal(extractTenantSlug('belajar.demo.localhost:4324'), 'demo');
});

test('extractTenantSlug: unknown/shared hosts resolve to null', () => {
  for (const host of [
    'localhost',
    'localhost:4321',
    '127.0.0.1',
    'edulink.id',
    'www.edulink.id',
    'admin.edulink.id',
    'login.edulink.com',
    'login.localhost',
    'auth.edulink.id',
    'guru.edulink.id', // surface label without tenant label
    'belajar.localhost',
  ]) {
    assert.equal(extractTenantSlug(host), null, `${host} must not resolve a tenant`);
  }
});

test('tenantSlugForHost: bare localhost has no tenant without dev bypass', () => {
  // Node test env has no TENANT_DEV_BYPASS → bare localhost is unknown.
  assert.equal(tenantSlugForHost('localhost:4321'), null);
  assert.equal(tenantSlugForHost('demo.localhost:4321'), 'demo');
  assert.equal(surfaceFromHost('guru.demo.localhost'), 'teacher');
  assert.equal(surfaceFromHost('belajar.demo.localhost'), 'education');
  assert.equal(surfaceFromHost('demo.localhost'), null);
});

test('guard: Hydra start & consent contain no demo tenant fallback', () => {
  const hydra = read('frontend/client/src/lib/hydra.ts');
  assert.ok(!hydra.includes("?? 'demo'"), 'hydra.ts must not default tenant to demo');
  assert.ok(!hydra.includes('?? "demo"'), 'hydra.ts must not default tenant to demo');
  const consent = read('frontend/client/src/pages/auth/hydra/consent.astro');
  assert.ok(!consent.includes("?? 'demo'"), 'consent.astro must not default tenant to demo');
});

test('guard: Hydra login page never trusts ?tenant= query param', () => {
  const login = read('frontend/client/src/pages/auth/hydra/login.astro');
  assert.ok(!login.includes("searchParams.get('tenant')"), 'hydra login page must derive tenant from the verified challenge only');
  const api = read('frontend/client/src/pages/api/hydra/login.ts');
  assert.ok(!api.includes('formTenant'), 'hydra login API must not round-trip a form tenant');
});

test('guard: activation endpoints ignore form subdomain and use host tenant', () => {
  for (const p of [
    'frontend/client/src/pages/api/auth/activate-code.ts',
    'frontend/client/src/pages/api/auth/activate-student.ts',
  ]) {
    const src = read(p);
    assert.ok(!src.includes("form.get('subdomain')"), `${p} must not read subdomain from the form`);
    assert.ok(src.includes('tenantSlugForHost'), `${p} must derive tenant from the server host`);
  }
  for (const p of [
    'frontend/client/src/pages/auth/activate-student.astro',
    'frontend/client/src/pages/auth/activate-guardian.astro',
  ]) {
    const src = read(p);
    assert.ok(!src.includes('name="subdomain"'), `${p} must not render an editable subdomain field`);
  }
});

test('guard: forgot-password BFF ignores body tenant/subdomain', () => {
  const src = read('frontend/client/src/pages/api/auth/forgot-password.ts');
  assert.ok(!src.includes('body.tenant'), 'forgot-password must not trust body tenant');
  assert.ok(!src.includes('body.subdomain'), 'forgot-password must not trust body subdomain');
  assert.ok(!src.includes("form.get('tenant')"), 'forgot-password must not trust form tenant');
  assert.ok(src.includes('tenantSlugFromLoginChallenge'), 'login-host flow must verify tenant from the login challenge');
});

test('guard: user activation derives tenant from host, not cookie demo', () => {
  const src = read('frontend/client/src/pages/api/users/activate.ts');
  assert.ok(!src.includes("?? 'demo'"), 'users/activate must not default to demo');
  assert.ok(src.includes('tenantSlugForHost'), 'users/activate must derive tenant from host');
});

test('guard: session refresh derives tenant from host, not cookie', () => {
  const src = read('frontend/client/src/middleware.ts');
  assert.ok(src.includes('tenantSlugForHost(context.url.hostname)'), 'refresh must use host-derived tenant');
});
