import type { Locator, Page } from '@playwright/test';
import { expect, test } from '../../src/check.ts';
import { DEPARTMENTS, GROUPS, LEAD, MEMBERS, api, ensureRole, withFreshConfirmation } from '../../src/core.ts';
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

/** A Finnish sentence with words of more than 25 letters (a stand-in, fi has no translation yet). */
const FINNISH = 'Kopioi yhdistyksentoimihenkilöiden käyttöoikeusmäärittelyt jäsenrekisterinhallintajärjestelmästä';

/** The focus is on target and in its dialog, not on body. */
async function expectFocusOn(page: Page, target: Locator): Promise<void> {
  await expect(target).toBeFocused();
  expect(await page.evaluate(() => document.activeElement !== document.body && document.activeElement?.closest('dialog, [role="dialog"]') != null)).toBe(true);
}

/**
 * Puts text into button for a moment: it wraps onto more than one line,
 * stays inside the viewport, starts at the start and nothing scrolls
 * sideways. The text of the button comes back afterwards.
 */
async function expectWraps(button: Locator, text: string): Promise<void> {
  const original = await button.evaluate((b, t) => {
    const node = [...b.childNodes].find((n) => n.nodeType === Node.TEXT_NODE)!;
    const before = node.nodeValue ?? '';
    node.nodeValue = t;
    return before;
  }, text);
  try {
    const seen = await button.evaluate((b) => {
      const node = [...b.childNodes].find((n) => n.nodeType === Node.TEXT_NODE)!;
      const range = document.createRange();
      range.selectNodeContents(node);
      const lines = new Set([...range.getClientRects()].map((r) => Math.round(r.top))).size;
      const r = b.getBoundingClientRect();
      const root = document.documentElement;
      return { lines, left: r.left, right: r.right, width: root.clientWidth, scroll: root.scrollWidth, align: getComputedStyle(b).textAlign };
    });
    expect(seen.lines, 'lines of the long text').toBeGreaterThan(1);
    expect(seen.left).toBeGreaterThanOrEqual(0);
    expect(seen.right).toBeLessThanOrEqual(seen.width);
    expect(seen.scroll, 'sideways scrolling').toBeLessThanOrEqual(seen.width);
    expect(seen.align).toBe('start');
  } finally {
    await button.evaluate((b, t) => {
      [...b.childNodes].find((n) => n.nodeType === Node.TEXT_NODE)!.nodeValue = t;
    }, original);
  }
}

interface ApiAccount {
  id: string;
  display_name: string;
  member_id: string | null;
}

test('Abteilungsleitung, Funktion an Gruppe, wie bei einer Person', async ({ page, vos }, info) => {
  // Three confirmations in desktop-hell, two elsewhere, and the four projects
  // wait in turn on one passkey and the auth bucket: the last one took 2.0 min.
  test.setTimeout(180_000);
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
  // The page asks the list of roles whether "abteilungsleitung" exists before
  // its assignments; played as existing, or the dialog would create it from
  // the template for real.
  const roleList = (url: URL) => url.pathname === '/api/v1/roles' && url.search === '';
  await page.route(roleList, async (route) => {
    if (route.request().method() !== 'GET') return route.fallback();
    const res = await route.fetch();
    const body = (await res.json()) as { roles: { id: string }[] };
    const lead = { id: 'abteilungsleitung', name: 'Abteilungsleitung', builtin: false, rights: ['core.members.read', 'core.members.write'], scopable: true };
    const roles = body.roles.some((r) => r.id === lead.id) ? body.roles : [...body.roles, lead];
    return route.fulfill({ response: res, json: { ...body, roles } });
  });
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
  // After the passkey the button used is gone: the focus stays in the dialog, on "Aktuelle Leitung".
  const current = leadDialog.getByRole('heading', { level: 3, name: t('departmentLead.current') });
  await expectFocusOn(page, current);
  await leadDialog.getByRole('button', { name: t('departmentLead.close') }).click();
  await expect(line).toHaveText(t('departmentLead.line', { names: LEAD }));
  await vos.check('Leitung ernannt');

  // Abberufen, played on the same routes (DELETE): the focus lands there too.
  // In one project only: every confirmation costs two tokens of the shared
  // auth bucket (pace), about 13 s, and the four projects wait on one passkey.
  if (project === 'desktop-hell') {
    await page.getByRole('button', { name: t('departments.menuFor', { name: fussball }) }).click();
    await page.getByRole('menuitem', { name: t('departmentLead.action') }).click();
    await withFreshConfirmation(
      page,
      () => leadDialog.getByRole('button', { name: t('departmentLead.revoke') }).click(),
      leadDialog.getByText(t('departmentLead.revoked', { name: LEAD, department: fussball })),
    );
    await expect(leadDialog.locator('[data-lead-none]')).toBeVisible();
    await expectFocusOn(page, current);
    await leadDialog.getByRole('button', { name: t('departmentLead.close') }).click();
    await expect(line).toHaveText(t('departmentLead.lineNone'));
  }
  await page.unroute(roleList);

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
  // The suggested member number is the same for every project running side
  // by side; the first to save takes it ("member_number": "taken" for the rest).
  await page.locator('input[name="member_number"]').fill('');
  await next.click();
  await page.getByLabel(t('departments.member.departmentOptional'), { exact: true }).selectOption({ label: turnen });
  await next.click();
  await expect(page.getByRole('heading', { level: 1, name: t('personWizard.roles.title') })).toBeVisible();
  // On a phone the exception for roles holds for the tab since step 1.
  const copyOpen = page.getByRole('button', { name: t('personCopy.open') });
  // fi is empty and not offered (OFFERED de, en): a long Finnish text stands
  // in for it at 360 px, to see the button wrap instead of running off.
  if (project === 'mobile-hell') await expectWraps(page.locator('[data-copy-open]'), FINNISH);
  await copyOpen.click();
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
