import { test, expect } from '../fixtures/test';
import { DEMO_ACCOUNTS, URLS } from '../../support/env';

test.describe('app · admin interactions (POM)', () => {
  test('settings/config select is clickable and theme toggle keeps the topbar', async ({
    page,
    api,
    loginPage,
    adminConfigPage,
  }) => {
    await loginPage.loginAsAdmin();
    await adminConfigPage.open();
    await adminConfigPage.clickFirstSelect();

    const { before, state } = await adminConfigPage.toggleTheme();
    expect(state.theme).not.toBe(before);
    expect(state.display).not.toBe('none');
    expect(state.visibility).not.toBe('hidden');
    expect(Number(state.buttons)).toBeGreaterThan(3);

    const token = await api.login(DEMO_ACCOUNTS.owner);
    const classes = await api.gql<{ classes: Array<{ id: string }> }>(
      'query { classes { id schoolId } }',
      undefined,
      token,
    );
    expect(classes.classes.length).toBeGreaterThan(0);
    expect(page.url()).toContain('/settings/config');
    void URLS;
  });

  test('sidebar collapse/expand works', async ({ loginPage, adminSidebarPage }) => {
    await loginPage.loginAsAdmin();
    await adminSidebarPage.open('/settings/config');
    expect(await adminSidebarPage.toggleCollapse()).toBe('clicked');
    expect(await adminSidebarPage.isCollapsed()).toBe('true');
    expect(await adminSidebarPage.toggleCollapse()).toBe('clicked');
    expect(await adminSidebarPage.isCollapsed()).toBe('false');
  });

  test('sidebar scroll position survives navigation', async ({ loginPage, adminSidebarPage }) => {
    await loginPage.loginAsAdmin();
    await adminSidebarPage.open('/');
    const prepared = await adminSidebarPage.prepareSidebarScroll();
    if (!prepared.ok) throw new Error(`sidebar viewport not ready: ${JSON.stringify(prepared)}`);
    if (!((prepared.afterSet ?? 0) > 40)) {
      throw new Error(`sidebar could not scroll (max=${prepared.max}, afterSet=${prepared.afterSet})`);
    }
    if (!((prepared.saved ?? 0) > 40)) {
      const diag = await adminSidebarPage.sidebarScrollDiagnostics();
      throw new Error(`sidebar scroll not persisted: ${JSON.stringify(diag)}`);
    }
    const clicked = await adminSidebarPage.clickNavLink('/settings/config', /\/settings\/config/);
    if (!clicked) throw new Error('sidebar /settings/config link not found');
    const restored = await adminSidebarPage.scrollTop();
    if (!(restored > 40)) {
      throw new Error(`sidebar scroll reset after navigation (scrollTop=${restored}, saved=${prepared.saved})`);
    }
  });

  test('sidebar Subjects drill-in and back restores scroll position', async ({ api, loginPage, adminSidebarPage }) => {
    const ownerToken = await api.login(DEMO_ACCOUNTS.owner);
    const users = await api.gql<{ users: Array<{ id: string; email: string }> }>(
      'query { users { id email } }',
      undefined,
      ownerToken,
    );
    const target = users.users.find((u) => u.email === 'it@demo.sch.id') ?? users.users.find((u) => u.email === DEMO_ACCOUNTS.owner)!;
    const classes = await api.gql<{ classes: Array<{ id: string; schoolId: string }> }>(
      'query { classes { id schoolId } }',
      undefined,
      ownerToken,
    );
    const schoolId = classes.classes[0]?.schoolId;
    if (!target || !schoolId) throw new Error('setup principal failed: user/class missing');

    const assigned = await api.request(
      'mutation($u:ID!, $r:String!, $s:ID){ assignRole(userId:$u, role:$r, schoolId:$s) }',
      { u: target.id, r: 'principal', s: schoolId },
      ownerToken,
    );
    if (assigned.errors) throw new Error(`assignRole failed: ${JSON.stringify(assigned.errors)}`);

    try {
      await loginPage.login(target.email);
      await adminSidebarPage.open('/');
      const before = await adminSidebarPage.scrollAndReport();
      if (!before.ok || !(before.top > 40)) {
        throw new Error(`main sidebar could not scroll: ${JSON.stringify(before)}`);
      }
      const clicked = await adminSidebarPage.clickNavLink('/subjects', /\/subjects/);
      if (!clicked) throw new Error('Subjects link not found in sidebar');
      const drilled = await adminSidebarPage.drilledSubjectsState();
      expect(drilled.hasBackButton).toBe(true);
      expect(drilled.hasChildren).toBe(true);
      expect(drilled.hasMainSections).toBe(false);

      await adminSidebarPage.clickDrillBack();
      const restored = await adminSidebarPage.scrollTop();
      expect(restored).toBeGreaterThanOrEqual(before.top - 15);
    } finally {
      await api.request(
        'mutation($u:ID!, $r:String!, $s:ID){ unassignRole(userId:$u, role:$r, schoolId:$s) }',
        { u: target.id, r: 'principal', s: schoolId },
        ownerToken,
      );
    }
  });
});
