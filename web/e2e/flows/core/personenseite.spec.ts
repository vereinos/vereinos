import type { Locator, Page } from '@playwright/test';
import { expect, test } from '../../src/check.ts';
import { ADMIN, ADMIN_MEMBER, api, DEPARTMENTS, GROUPS, leadRole, pace, removeAuthenticator, ROLE, savePasskey, usePasskey, withLock } from '../../src/core.ts';
import { desktopView, onPhone } from '../../src/desktop.ts';
import { texts } from '../../src/i18n.ts';

// The person page (spec personen-personenseite): the page of the
// administrator's own member with its sections in order, where each role
// comes from (directly, through a group, only for a department), "What
// may … do?" with its reasons and the technical IDs folded away; then
// giving and taking roles with the passkey, also one for a department,
// the last administration that cannot go, and a new member that opens on
// its person page. page.route plays every write and the roles of the
// account on top of the real core, as the flow rollen-gruppen does: real
// roles of the administrator would change what the other flows and the
// four projects read. The confirmation with the passkey is real.
const t = texts('app');
const fussball = DEPARTMENTS[0]!.name;
const NAME = `${ADMIN_MEMBER.given_name} ${ADMIN_MEMBER.family_name}`;

interface Ids {
  account: string;
  member: string;
  group: string;
  department: string;
}

async function ids(page: Page): Promise<Ids> {
  const { accounts } = (await api(page, 'GET', '/api/v1/accounts')) as { accounts: { id: string; display_name: string; member_id: string | null }[] };
  const admin = accounts.find((a) => a.display_name === ADMIN && a.member_id);
  const { groups } = (await api(page, 'GET', '/api/v1/groups')) as { groups: { id: string; name: string }[] };
  const { departments } = (await api(page, 'GET', '/api/v1/departments')) as { departments: { id: string; name: string; parent_id: string | null }[] };
  const group = groups.find((g) => g.name === GROUPS.manual);
  const department = departments.find((d) => d.name === fussball && !d.parent_id);
  if (!admin?.member_id || !group || !department) throw new Error('set-up incomplete: administrator member, group or department missing');
  return { account: admin.id, member: admin.member_id, group: group.id, department: department.id };
}

interface Played {
  /** Roles played as held directly, beside the real ones. */
  direct: Set<string>;
  /** Roles played through the group by hand. */
  viaGroup: Set<string>;
  /** Role id → departments, played as given for one department. */
  scoped: Map<string, Set<string>>;
}

/**
 * Plays the roles of the administrator's account (GET ?principal=): the
 * real answer plus the played roles. Writes to roles of the account are
 * answered here: before the passkey confirmation of this page 403
 * reauth_required, afterwards 204; deleting admin always 409 last_admin.
 */
async function playRoles(page: Page, vos: { expectAnswer: (path: string, status: number) => void }, id: Ids, played: Played) {
  let fresh = false;
  page.on('response', (r) => {
    if (new URL(r.url()).pathname === '/api/v1/auth/reauth/finish' && r.ok()) fresh = true;
  });
  const roles = (await api(page, 'GET', '/api/v1/roles')) as { roles: Record<string, unknown>[] };
  await page.route(
    (url) => url.pathname === '/api/v1/roles' && url.searchParams.get('principal') === id.account,
    async (route) => {
      const res = await route.fetch();
      const body = (await res.json()) as { roles: Record<string, unknown>[]; scoped?: unknown[] };
      const extra = roles.roles
        .filter((r) => played.direct.has(String(r.id)) || played.viaGroup.has(String(r.id)))
        .map((r) => ({
          ...r,
          origins: [...(played.direct.has(String(r.id)) ? ['direct'] : []), ...(played.viaGroup.has(String(r.id)) ? [`group:${id.group}`] : [])],
        }));
      const scoped = [...played.scoped].flatMap(([role, deps]) => [...deps].map((department) => ({ role, department })));
      route.fulfill({ response: res, json: { roles: [...body.roles, ...extra], scoped: [...(body.scoped ?? []), ...scoped] } });
    },
  );
  const write = (path: string) => /^\/api\/v1\/roles\/[^/]+\/(principals|scoped)\//.test(path);
  await page.route(
    (url) => write(url.pathname),
    async (route) => {
      const req = route.request();
      const path = new URL(req.url()).pathname;
      const [, , , , role, kind, , department] = path.split('/').map(decodeURIComponent);
      if (req.method() === 'DELETE' && role === 'admin') return route.fulfill({ status: 409, json: { error: 'last_admin' } });
      if (!fresh) return route.fulfill({ status: 403, json: { error: 'reauth_required' } });
      if (kind === 'principals') {
        if (req.method() === 'PUT') played.direct.add(role!);
        else played.direct.delete(role!);
      } else {
        const deps = played.scoped.get(role!) ?? new Set<string>();
        if (req.method() === 'PUT') deps.add(department!);
        else deps.delete(department!);
        played.scoped.set(role!, deps);
      }
      return route.fulfill({ status: 204 });
    },
  );
  for (const path of [
    `/api/v1/roles/${ROLE.id}/principals/${id.account}`,
    `/api/v1/roles/admin/principals/${id.account}`,
  ]) {
    vos.expectAnswer(path, 403);
  }
  vos.expectAnswer(`/api/v1/roles/admin/principals/${id.account}`, 409);
}

/** Clicks action, confirms with the passkey of the administrator if the page asks, then waits for result. */
async function withFreshConfirmation(page: Page, action: () => Promise<void>, result: Locator) {
  await withLock('passkey-admin', async () => {
    const passkey = await usePasskey(page, 'admin');
    try {
      await action();
      const confirm = page.getByRole('button', { name: t('auth.security.reauth.passkey') });
      await expect(confirm.or(result).first()).toBeVisible();
      if (await confirm.isVisible()) {
        await pace(2);
        await confirm.click();
      }
      await expect(result).toBeVisible();
      await savePasskey(passkey, 'admin');
    } finally {
      await removeAuthenticator(passkey);
    }
  });
}

test('Personenseite: Bereiche, Herkunft und Was darf', async ({ page, vos }, info) => {
  await page.goto('/verwaltung/personen');
  const id = await ids(page);
  const lead = leadRole(info.project.name);
  await playRoles(page, vos, id, { direct: new Set(), viaGroup: new Set([ROLE.id]), scoped: new Map([[lead.id, new Set([id.department])]]) });
  // From the list of people: the row names the administration and the access.
  await page.reload();
  const row = page
    .getByRole('list', { name: t('people.list.title') })
    .getByRole('link', { name: t('members.list.name', { family: ADMIN_MEMBER.family_name, given: ADMIN_MEMBER.given_name }) });
  await expect(row.locator('[data-person-function]').filter({ hasText: t('people.list.admin') })).toBeVisible();
  await expect(row.locator('[data-person-access]')).toHaveText(t('people.list.access.yes'));
  await row.click();
  await expect(page).toHaveURL(new RegExp(`/verwaltung/personen/${id.member}$`));

  await expect(page.getByRole('heading', { level: 1, name: NAME })).toBeVisible();
  const rights = page.locator('[data-person-rights]');
  await expect(rights.locator('[data-right-sentence]').first()).toBeVisible();
  // The sections in order; those after "Details" are not this flow's business.
  const headings = (await page.locator('main h2').allInnerTexts()).slice(0, 4);
  expect(headings).toEqual([t('people.membership.title'), t('people.access.title'), t('people.rights.title', { name: NAME }), t('people.details.title')]);

  const access = page.locator('[data-person-access]');
  await expect(access.locator('[data-access-state]')).toHaveText(t('people.access.state.yes'));
  await expect(access.locator('[data-person-role="admin"] [data-origin="direct"]')).toHaveText(t('roles.origins.direct'));
  const viaGroup = access.locator(`[data-person-role="${ROLE.id}"] [data-origin="group:${id.group}"]`);
  await expect(viaGroup).toHaveText(`über Gruppe ${GROUPS.manual}`);
  await expect(viaGroup.getByRole('link', { name: GROUPS.manual })).toHaveAttribute('href', `/verwaltung/gruppen/${id.group}`);
  await expect(access.locator(`[data-person-role="${lead.id}"][data-scoped] [data-origin="scoped"]`)).toHaveText(t('people.access.onlyFor', { department: fussball }));
  await expect(access.locator(`[data-person-role="${ROLE.id}"]`).getByRole('link', { name: ROLE.name })).toHaveAttribute('href', `/verwaltung/rollen/${ROLE.id}`);
  if (onPhone()) {
    // Reading only: no buttons to give, take, lock or delete.
    await expect(access.getByRole('button', { name: t('people.access.assign') })).toHaveCount(0);
    await expect(access.locator('button[aria-label]')).toHaveCount(0);
    await expect(access.locator('[data-desktop-only-line]')).toBeVisible();
    await vos.check('Funktion und Zugang auf dem Handy');
  } else {
    await expect(access.getByRole('button', { name: t('people.access.assign') })).toBeVisible();
    await vos.check('Funktion und Zugang');
  }

  // Administration: no "Not" line; reasons by role, group and department.
  await rights.scrollIntoViewIfNeeded();
  await expect(rights.locator('[data-rights-not]')).toHaveCount(0);
  await expect(rights.getByText(t('people.rights.reason.role', { role: 'Administration' })).first()).toBeVisible();
  await expect(rights.getByText(t('people.rights.reason.group', { group: GROUPS.manual })).first()).toBeVisible();
  await expect(rights.getByText(t('people.rights.reason.scoped', { role: lead.name, department: fussball })).first()).toBeVisible();
  await expect(rights.locator('[data-rights-module="imkerei"] h3 a')).toHaveAttribute('href', '/verwaltung/module/imkerei');
  // IDs only under "Technical rights".
  const technical = rights.locator('[data-technical-rights]');
  await expect(technical.getByText('core.members.read', { exact: true })).toBeHidden();
  await technical.locator('summary').click();
  await expect(technical.getByText('core.members.read', { exact: true })).toBeVisible();
  await vos.check('Was darf');

  const holders = rights.locator(`[data-role-holders="${ROLE.id}"]`);
  await holders.locator('summary').click();
  await expect(holders).toContainText(t('people.rights.holders', { role: ROLE.name }));
  await expect(holders).not.toContainText(t('roles.functions.holders.loading'));
  await vos.check('Wer hat noch diese Funktion');
});

test('Personenseite: vergeben und entziehen', async ({ page, vos }, info) => {
  await page.goto('/verwaltung/personen');
  const id = await ids(page);
  const lead = leadRole(info.project.name);
  const played: Played = { direct: new Set(), viaGroup: new Set(), scoped: new Map() };
  await playRoles(page, vos, id, played);
  vos.expectAnswer(`/api/v1/roles/${lead.id}/scoped/${id.account}/${id.department}`, 403);

  // A new member set up without role and access (assistant "Person
  // einrichten"), then on to its person page; the POST is played with the
  // administrator's member, so the page that follows really exists.
  await page.route('**/api/v1/members', async (route) => {
    if (route.request().method() !== 'POST') return route.fallback();
    const sent = route.request().postDataJSON() as Record<string, unknown>;
    return route.fulfill({ status: 201, json: { id: id.member, ...ADMIN_MEMBER, joined_on: sent.joined_on, left_on: null, status: 'active' } });
  });
  await page.goto('/verwaltung/personen/neu');
  const next = page.getByRole('button', { name: t('personWizard.next'), exact: true });
  await page.getByLabel(t('members.form.givenName'), { exact: true }).fill('Paula');
  await page.getByLabel(t('members.form.familyName'), { exact: true }).fill('Person');
  await next.click();
  await expect(page.getByRole('heading', { level: 1, name: t('personWizard.where.title') })).toBeVisible();
  await next.click();
  await expect(page.getByRole('heading', { level: 1, name: t('personWizard.roles.title') })).toBeVisible();
  if (onPhone()) await expect(page.getByText(t('personWizard.roles.phone'))).toBeVisible();
  await next.click();
  await expect(page.getByRole('heading', { level: 1, name: t('personWizard.access.title') })).toBeVisible();
  await page.getByRole('radio', { name: t('personWizard.access.none') }).check();
  await next.click();
  await expect(page.getByRole('heading', { level: 1, name: t('personWizard.check.title') })).toBeVisible();
  await page.getByRole('button', { name: t('personWizard.check.submitPlain') }).click();
  await expect(page.getByRole('heading', { level: 1, name: t('personWizard.done.title', { name: 'Paula Person' }) })).toBeVisible();
  await page.getByRole('link', { name: t('personWizard.done.toPerson') }).click();
  await expect(page).toHaveURL(new RegExp(`/verwaltung/personen/${id.member}$`));
  await expect(page.getByRole('heading', { level: 1, name: NAME })).toBeVisible();

  await desktopView(page, 'accounts', { played: true });
  const access = page.locator('[data-person-access]');
  const rights = page.locator('[data-person-rights]');

  // Give the test role: the dialog says what it can, the passkey confirms.
  await access.getByRole('button', { name: t('people.access.assign') }).click();
  const dialog = page.getByRole('dialog', { name: t('roles.assign.title') });
  await dialog.getByRole('radio', { name: ROLE.name, exact: true }).check();
  const can = dialog.locator('[data-role-can]');
  await expect(can).toContainText(t('people.assign.can'));
  await expect(can).toContainText(t('roles.rightShort.core_members_read'));
  await vos.check('Funktion vergeben mit Kann');
  const chip = access.locator(`[data-person-role="${ROLE.id}"]:not([data-scoped])`);
  await withFreshConfirmation(page, () => dialog.getByRole('button', { name: t('roles.assign.confirm') }).click(), chip);
  await expect(chip.locator('[data-origin="direct"]')).toHaveText(t('roles.origins.direct'));
  await expect(rights.getByText(t('people.rights.reason.role', { role: ROLE.name })).first()).toBeVisible();
  await vos.check('Funktion vergeben');

  // The same role for one department.
  await access.getByRole('button', { name: t('people.access.assign') }).click();
  await dialog.getByRole('radio', { name: lead.name, exact: true }).check();
  await dialog.getByRole('radio', { name: t('roles.assign.scopeDepartment') }).check();
  await dialog.getByLabel(t('roles.assign.department'), { exact: true }).selectOption({ label: fussball });
  await dialog.getByRole('button', { name: t('roles.assign.confirm') }).click();
  const scoped = access.locator(`[data-person-role="${lead.id}"][data-scoped]`);
  await expect(scoped.locator('[data-origin="scoped"]')).toHaveText(t('people.access.onlyFor', { department: fussball }));
  await expect(rights.getByText(t('people.rights.reason.scoped', { role: lead.name, department: fussball })).first()).toBeVisible();

  // Take both again.
  const scopedLabel = t('roles.account.unassignLabel', { role: t('roles.account.scopedName', { role: lead.name, department: fussball }), name: NAME });
  await scoped.getByRole('button', { name: scopedLabel }).click();
  await page.getByRole('dialog', { name: t('roles.unassign.title') }).getByRole('button', { name: t('roles.unassign.confirm') }).click();
  await expect(scoped).toHaveCount(0);
  await chip.getByRole('button', { name: t('roles.account.unassignLabel', { role: ROLE.name, name: NAME }) }).click();
  await page.getByRole('dialog', { name: t('roles.unassign.title') }).getByRole('button', { name: t('roles.unassign.confirm') }).click();
  await expect(chip).toHaveCount(0);
  await expect(rights.getByText(t('people.rights.reason.role', { role: ROLE.name }))).toHaveCount(0);

  // The last administration stays, with the reason.
  await access.locator('[data-person-role="admin"]').getByRole('button', { name: t('roles.account.unassignLabel', { role: 'Administration', name: NAME }) }).click();
  await page.getByRole('dialog', { name: t('roles.unassign.title') }).getByRole('button', { name: t('roles.unassign.confirm') }).click();
  await expect(access.getByText(t('roles.error.lastAdmin'))).toBeVisible();
  await vos.check('Letzte Administration');

  // "More actions" is closed at first and holds lock and delete (not clicked: the own account).
  const more = access.locator('[data-more-actions]');
  await expect(more).not.toHaveAttribute('open', '');
  await more.locator('summary').click();
  await expect(more.getByRole('button', { name: t('accounts.actions.lockLabel', { name: ADMIN }) })).toBeVisible();
  await vos.check('Weitere Aktionen');
});
