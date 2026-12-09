import type { Locator, Page } from '@playwright/test';
import { expect, test } from '../../src/check.ts';
import { DEPARTMENTS, GROUPS, LEAD, MEMBERS, api, pace, removeAuthenticator, request, savePasskey, usePasskey, withLock } from '../../src/core.ts';
import { desktopView, onPhone } from '../../src/desktop.ts';
import { texts } from '../../src/i18n.ts';

// Short ways where one already is (Personen W3b, docs/hilfe/de/
// abteilungen.md, gruppen.md, person-einrichten.md): the administrator
// appoints the department leader of the set-up (Clara Probe) at
// "Fußball", binds the role "Schriftführung <Projekt>" to the group kept
// by hand, and sets up "Carl Wie-<Projekt>" like Clara.
//
// The four projects run side by side on one core, and the flows
// abteilungsleitung, gruppen and rollen-gruppen read the same lead, group
// and roles. So the writes on shared things are played with page.route,
// as in rollen-gruppen: the scoped assignments of "abteilungsleitung", the
// binding of the group and the roles of Clara as the source. What belongs
// to the project is real: its role "Schriftführung <Projekt>" and Carl,
// who lands in Turnen with an invitation that gives that role, checked
// afterwards on his person page and through the API.
const t = texts('app');

const fussball = DEPARTMENTS[0]!.name;
const turnen = DEPARTMENTS[1]!.name;

function schrift(project: string) {
  return { id: `schrift-${project}`, name: `Schriftführung ${project}`, rights: ['core.members.read'] };
}

/** Clicks action, confirms with the passkey of the administrator when the page asks, then waits for done. */
async function withFreshConfirmation(page: Page, action: () => Promise<void>, done: Locator) {
  await withLock('passkey-admin', async () => {
    const passkey = await usePasskey(page, 'admin');
    try {
      await action();
      const confirm = page.getByRole('button', { name: t('auth.security.reauth.passkey') });
      await expect(confirm.or(done).first()).toBeVisible();
      if (await confirm.isVisible()) {
        await pace(2);
        await confirm.click();
      }
      await expect(done).toBeVisible();
      await savePasskey(passkey, 'admin');
    } finally {
      await removeAuthenticator(passkey);
    }
  });
}

/** The role of the project, created once (a second run finds it). */
async function ensureRole(page: Page, role: ReturnType<typeof schrift>) {
  const found = await request(page, 'GET', `/api/v1/roles/${encodeURIComponent(role.id)}`);
  if (found.status === 200) return;
  await withLock('passkey-admin', async () => {
    const passkey = await usePasskey(page, 'admin');
    try {
      await api(page, 'POST', '/api/v1/roles', role);
      await savePasskey(passkey, 'admin');
    } finally {
      await removeAuthenticator(passkey);
    }
  });
}

interface ApiAccount {
  id: string;
  display_name: string;
  member_id: string | null;
}

test('Abteilungsleitung, Funktion an Gruppe, wie bei einer Person', async ({ page, vos }, info) => {
  const project = info.project.name;
  const role = schrift(project);
  await page.goto('/verwaltung/abteilungen');
  await ensureRole(page, role);
  const { accounts } = (await api(page, 'GET', '/api/v1/accounts')) as { accounts: ApiAccount[] };
  const clara = accounts.find((a) => a.display_name === LEAD && a.member_id);
  if (!clara) throw new Error('set-up incomplete: the department leader has no account');
  const { departments } = (await api(page, 'GET', '/api/v1/departments')) as { departments: { id: string; name: string; parent_id: string | null }[] };
  const fussballId = departments.find((d) => d.name === fussball && d.parent_id === null)!.id;

  // 1. Abteilungsleitung ernennen, played: the lead of "Fußball" is shared by every project.
  let leads: { principal: string; department: string }[] = [];
  await page.route('**/api/v1/roles/abteilungsleitung/scoped', (route) => route.fulfill({ json: { scoped: leads } }));
  await page.route('**/api/v1/roles/abteilungsleitung/scoped/*/*', (route) => {
    const [principal, department] = new URL(route.request().url()).pathname.split('/').slice(-2).map(decodeURIComponent);
    const others = leads.filter((l) => l.principal !== principal || l.department !== department);
    leads = route.request().method() === 'PUT' ? [...others, { principal: principal!, department: department! }] : others;
    return route.fulfill({ status: 204 });
  });
  await page.reload();
  const line = page.locator(`[data-department-lead-line="${fussballId}"]`);
  await expect(line).toHaveText(t('departmentLead.lineNone'));
  await page.getByRole('button', { name: t('departments.menuFor', { name: fussball }) }).click();
  await page.getByRole('menuitem', { name: t('departmentLead.action') }).click();
  const leadDialog = page.getByRole('dialog', { name: t('departmentLead.title', { department: fussball }) });
  await expect(leadDialog.getByRole('heading', { name: t('departmentLead.title', { department: fussball }) })).toBeFocused();
  if (onPhone()) {
    await expect(leadDialog.locator('[data-member-picker]')).toHaveCount(0);
    await vos.check('Abteilungsleitung am Handy');
    await desktopView(page, 'roles', { played: true });
  }
  await leadDialog.getByLabel(t('groups.picker.search'), { exact: true }).fill(MEMBERS[2]!.given_name);
  await vos.check('Abteilungsleitung ernennen');
  await withFreshConfirmation(
    page,
    () => leadDialog.getByRole('button', { name: t('members.list.name', { family: MEMBERS[2]!.family_name, given: MEMBERS[2]!.given_name }) }).click(),
    leadDialog.getByText(t('departmentLead.appointed', { name: LEAD, department: fussball })),
  );
  await expect(leadDialog.locator(`[data-lead="${clara.id}"]`)).toContainText(LEAD);
  await leadDialog.getByRole('button', { name: t('departmentLead.close') }).click();
  await expect(line).toHaveText(t('departmentLead.line', { names: LEAD }));
  await vos.check('Leitung ernannt');

  // 2. Funktion verbinden, played as well: the group "Übungsleiter" is shared.
  const { groups } = (await api(page, 'GET', '/api/v1/groups')) as { groups: { id: string; name: string }[] };
  const groupId = groups.find((g) => g.name === GROUPS.manual)!.id;
  let bound: string[] = [];
  await page.route(`**/api/v1/groups/${groupId}`, async (route) => {
    const res = await route.fetch();
    await route.fulfill({ response: res, json: { ...(await res.json()), role_ids: bound } });
  });
  await page.route(`**/api/v1/roles/${role.id}/groups/${groupId}`, (route) => {
    bound = route.request().method() === 'PUT' ? [role.id] : [];
    return route.fulfill({ status: 204 });
  });
  await page.goto(`/verwaltung/gruppen/${groupId}`);
  await expect(page.getByRole('heading', { level: 1, name: GROUPS.manual })).toBeVisible();
  await desktopView(page, 'groups', { played: true });
  const section = page.locator('[data-group-roles]');
  await section.getByRole('button', { name: t('groups.roles.bind.open') }).click();
  const bind = page.getByRole('dialog', { name: t('groups.roles.bind.title') });
  await expect(bind.locator('[data-bind-card="admin"]')).toHaveCount(0);
  await expect(bind.locator('[data-bind-reach]')).toHaveText(t('groups.roles.bind.reach_other', { count: 2 }));
  await bind.locator(`[data-bind-card="${role.id}"] input`).check();
  await vos.check('Funktion verbinden');
  await bind.getByRole('button', { name: t('groups.roles.bind.submit') }).click();
  await expect(bind).toBeHidden();
  await expect(section.getByRole('link', { name: role.name })).toBeVisible();
  await expect(page.getByText(t('groups.roles.bind.bound', { role: role.name }))).toBeVisible();
  await vos.check('Funktion verbunden');

  // 3. Carl wie Clara: her roles are played (she holds the role of the project directly and administration).
  await page.route((url) => url.pathname === '/api/v1/roles' && url.searchParams.get('principal') === clara.id, (route) =>
    route.fulfill({
      json: {
        roles: [
          { id: 'admin', name: 'Administration', builtin: true, rights: [], origins: ['direct'] },
          { ...role, builtin: false, origins: ['direct'] },
        ],
        scoped: [],
      },
    }),
  );
  const given = 'Carl';
  const family = `Wie-${project}`;
  const name = `${given} ${family}`;
  await page.goto('/verwaltung/personen/neu');
  const next = page.getByRole('button', { name: t('personWizard.next'), exact: true });
  await page.getByLabel(t('members.form.givenName'), { exact: true }).fill(given);
  await page.getByLabel(t('members.form.familyName'), { exact: true }).fill(family);
  await next.click();
  await page.getByLabel(t('departments.member.departmentOptional'), { exact: true }).selectOption({ label: turnen });
  await next.click();
  await expect(page.getByRole('heading', { level: 1, name: t('personWizard.roles.title') })).toBeVisible();
  // On a phone the exception for roles holds for the tab since step 1.
  await page.getByRole('button', { name: t('personCopy.open') }).click();
  const copy = page.getByRole('dialog', { name: t('personCopy.title') });
  await copy.getByLabel(t('personCopy.search'), { exact: true }).fill(MEMBERS[2]!.given_name);
  await copy.getByRole('button', { name: LEAD }).click();
  await expect(copy.locator(`[data-copy-role="${role.id}"]`)).toHaveText(role.name);
  await expect(copy.locator('[data-copy-skip="admin"]')).toContainText(t('personCopy.reason.admin'));
  await vos.check('Wie bei Clara');
  await copy.getByRole('button', { name: t('personCopy.apply') }).click();
  await expect(copy).toBeHidden();
  await expect(page.locator(`[data-role-card="${role.id}"] input`)).toBeChecked();
  await expect(page.locator('[data-role-card="admin"] input')).not.toBeChecked();
  await next.click();
  await page.getByRole('radio', { name: t('personWizard.access.link') }).check();
  await next.click();
  await expect(page.locator('[data-summary-row="roles"]')).toContainText(role.name);
  // Nothing of Clara is in the draft of the tab.
  const draft = await page.evaluate(() => JSON.stringify(Object.entries(sessionStorage)));
  expect(draft).not.toContain(clara.id);
  expect(draft).not.toContain(MEMBERS[2]!.given_name);
  await vos.check('Carl prüfen');
  const done = page.getByRole('heading', { level: 1, name: t('personWizard.done.title', { name }) });
  await withFreshConfirmation(page, () => page.getByRole('button', { name: t('personWizard.check.submit') }).click(), done);

  // The person page of Carl names the role his access brings; the core has it with the invitation.
  const personPath = await page.getByRole('link', { name: t('personWizard.done.toPerson') }).getAttribute('href');
  const memberId = decodeURIComponent(personPath!.split('/').pop()!);
  await page.goto(personPath!);
  await expect(page.locator('[data-invite-roles]')).toHaveText(t('people.access.inviteRoles', { roles: role.name }));
  const { invites } = (await api(page, 'GET', '/api/v1/accounts/invites')) as { invites: { member_id: string; roles: { role: string }[] }[] };
  expect(invites.find((i) => i.member_id === memberId)?.roles.map((r) => r.role)).toEqual([role.id]);
  await vos.check('Carl mit Funktion');
});
