import type { APIRoute } from 'astro';
import { gql } from '@/lib/gql/server';
import { acceptLoginFlow, fetchTenantSummary, tenantSlugFromLoginChallenge } from '@/lib/hydra';

export const POST: APIRoute = async ({ request, redirect, session }) => {
  const form = await request.formData();
  const challenge = String(form.get('login_challenge') || '');
  const formTenant = String(form.get('tenant') || '');
  const identifier = String(form.get('identifier') || '').trim();
  const password = String(form.get('password') || '');

  // Tenant otoritatif hanya dari login request Hydra (parameter tenant pada
  // authorize URL app asal, di balik login_challenge). Nilai form tenant
  // tidak pernah dipercaya — hanya dibawa kembali pada redirect error.
  const tenant = challenge ? await tenantSlugFromLoginChallenge(challenge) : null;

  const backToLogin = (error: string) =>
    redirect(
      `/auth/hydra/login?login_challenge=${encodeURIComponent(challenge)}&tenant=${encodeURIComponent(tenant ?? formTenant)}&error=${encodeURIComponent(error)}`,
      303,
    );

  if (!challenge || !tenant || !identifier || !password) {
    return backToLogin('LOGIN_FAILED');
  }

  // Slug → baris katalog (sumber penentu database di backend). Yayasan harus
  // ada dan aktif sebelum kredensial diverifikasi terhadap databasenya.
  const summary = await fetchTenantSummary(tenant);
  if (!summary || summary.status !== 'active') {
    return backToLogin('LOGIN_FAILED');
  }

  const res = await gql(
    `mutation($a: LoginArgs!) { authLogin(args: $a) { accessToken } }`,
    { a: { subdomain: tenant, email: identifier, password } },
  );
  const accessToken = res?.data?.authLogin?.accessToken as string | undefined;
  if (!accessToken) {
    return backToLogin(res?.errors?.[0]?.extensions?.code ?? 'LOGIN_FAILED');
  }

  const meRes = await gql<{ me: { userId: string; organizationId: string; email: string } | null }>(
    `query { me { userId organizationId email } }`,
    undefined,
    accessToken,
  );
  const me = meRes.data?.me;
  // Org hasil login harus persis org pada baris katalog tenant tersebut —
  // menjamin token yang diterbitkan tidak pernah lintas-database.
  if (!me || me.organizationId !== summary.id) return backToLogin('LOGIN_FAILED');

  if (session) {
    await session.set('hydra_subject', me.userId);
    await session.set('hydra_tenant', tenant);
    await session.set('hydra_org', me.organizationId);
    await session.set('hydra_email', me.email);
  }

  try {
    const finalUrl = await acceptLoginFlow(challenge, me.userId, {
      tenant,
      orgId: me.organizationId,
      email: me.email,
    });
    return redirect(finalUrl, 303);
  } catch (err) {
    console.error('[hydra-login] accept gagal:', err instanceof Error ? err.message : err);
    return backToLogin('LOGIN_FAILED');
  }
};
