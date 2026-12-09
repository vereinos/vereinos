import type { BrowserContext, Locator, Page } from '@playwright/test';
import { expect, test } from '../../src/check.ts';
import { DEPARTMENTS, LEAD, LEAD_SESSION, MEMBERS, leadRole, pace, removeAuthenticator, savePasskey, usePasskey, withLock } from '../../src/core.ts';
import { desktopView, onPhone } from '../../src/desktop.ts';
import { baseURL } from '../../src/env.ts';
import { texts } from '../../src/i18n.ts';

// A role for one department (part 4-ii, docs/rollen.md): the administrator
// gives the department leader of the set-up (Clara Probe) the role of this
// project only for Fußball on her person page, with a fresh
// confirmation. The leader, signed in in a browser context of its own,
// finds "Personen" the way a person would (app grid → Verwaltung →
// Personen), sees there only the members of Fußball (Anna Beispiel) and
// no answer 403; the same view is checked in the watched page with the
// cookies of the leader. The role also writes members (part 4-iv): the
// leader adds a member in "Fußball / Jugend" and changes Anna Beispiel.
// page.route answers both writes, and a second look at Anna with
// "editable": false, as the core answers for a member also in another
// department: a real new member would change what the flows personen
// and gruppen count. Then the administrator takes the role away again.
// Every project has a role of its own (leadRole), so the projects running
// side by side never take away each other's assignment.
const t = texts('app');
const bar = texts('topbar');

type Cookies = Awaited<ReturnType<BrowserContext['cookies']>>;

/** Puts next in place of the cookies of page's context and returns the old ones. */
async function swapCookies(page: Page, next: Cookies): Promise<Cookies> {
  const before = await page.context().cookies();
  await page.context().clearCookies();
  if (next.length > 0) await page.context().addCookies(next);
  return before;
}

/** Clicks action, confirms with the passkey of the administrator if the page asks, then waits for done. */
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

/** The person page of the leader, from the list of people, with the exception for phones unless the tab has it already. */
async function openLeader(page: Page) {
  await page.goto('/verwaltung/personen');
  await page.getByRole('list', { name: t('people.list.title') }).getByRole('link', { name: memberLink(MEMBERS[2]!) }).click();
  await expect(page.getByRole('heading', { level: 1, name: LEAD })).toBeVisible();
  await page.waitForLoadState('networkidle');
  const notice = page.locator('[data-desktop-only="accounts"]');
  if (!onPhone() || (await notice.count()) > 0) await desktopView(page, 'accounts');
}

const fussball = DEPARTMENTS[0]!.name;
const jugend = DEPARTMENTS[0]!.children[0]!.name;
const [anna, bernd] = [MEMBERS[0]!, MEMBERS[1]!];
const memberLink = (m: { given_name: string; family_name: string }) => t('members.list.name', { family: m.family_name, given: m.given_name });

/**
 * Adds a member in "Fußball / Jugend" as the leader with the assistant
 * "Person einrichten" (AC 14): without core.roles.write and
 * core.accounts.invite the steps role and access are left out with their
 * reason, and the department is required and limited to the scope. The
 * core's answer to the POST is played. It names Anna's ID, so the person
 * page that follows is one the core really has, in the leader's scope.
 */
async function addMember(page: Page) {
  let sent: Record<string, unknown> | undefined;
  const list = (await (await page.request.get('/api/v1/members?status=all&limit=500')).json()) as { members: { id: string; given_name: string }[] };
  const played = list.members.find((m) => m.given_name === anna.given_name)!.id;
  await page.route('**/api/v1/members', async (route) => {
    if (route.request().method() !== 'POST') return route.fallback();
    sent = route.request().postDataJSON() as Record<string, unknown>;
    return route.fulfill({
      status: 201,
      json: { id: played, given_name: 'Nele', family_name: 'Neu', joined_on: sent.joined_on, left_on: null, status: 'active' },
    });
  });
  await page.goto('/verwaltung/personen');
  await page.getByRole('link', { name: t('people.list.add') }).first().click();
  const next = page.getByRole('button', { name: t('personWizard.next'), exact: true });

  // 1. Wer?
  await expect(page.getByRole('heading', { level: 1, name: t('personWizard.who.title') })).toBeVisible();
  await page.getByLabel(t('members.form.givenName'), { exact: true }).fill('Nele');
  await page.getByLabel(t('members.form.familyName'), { exact: true }).fill('Neu');
  await next.click();

  // 2. Wohin? Only departments of the scope, and one of them is required.
  await expect(page.getByRole('heading', { level: 1, name: t('personWizard.where.title') })).toBeVisible();
  await expect(page.getByText(t('personWizard.where.scopeIntro'))).toBeVisible();
  const department = page.getByLabel(t('departments.member.departmentRequired'), { exact: true });
  await expect(department.locator('option')).toHaveText([t('departments.member.chooseDepartment'), fussball, `${fussball} / ${jugend}`]);
  await next.click();
  await expect(department).toHaveAttribute('aria-invalid', 'true');
  await department.selectOption({ label: `${fussball} / ${jugend}` });
  await next.click();

  // 5. Prüfen: role and access are left out, each with its reason.
  await expect(page.getByRole('heading', { level: 1, name: t('personWizard.check.title') })).toBeVisible();
  await expect(page.getByText(t('personWizard.progress', { step: 5, total: 5 }))).toBeVisible();
  await expect(page.locator('[data-step-skipped="roles"]')).toHaveText(t('personWizard.skipped.noInvite', { step: 3 }));
  await expect(page.locator('[data-step-skipped="access"]')).toHaveText(t('personWizard.skipped.noInvite', { step: 4 }));
  await expect(page.locator('[data-summary-row="department"]')).toContainText(`${fussball} / ${jugend}`);
  await page.getByRole('button', { name: t('personWizard.check.submitPlain') }).click();
  await expect(page.getByRole('heading', { level: 1, name: t('personWizard.done.title', { name: 'Nele Neu' }) })).toBeVisible();
  expect(sent?.department_id, 'the department goes with the new member').toBeTruthy();

  // On to the person page of the new member.
  await page.getByRole('link', { name: t('personWizard.done.toPerson') }).click();
  await expect(page).toHaveURL(new RegExp(`/verwaltung/personen/${played}$`));
  await expect(page.getByRole('heading', { level: 1, name: t('members.edit.title') })).toBeVisible();
  await page.unroute('**/api/v1/members');
}

/** Changes the given name of Anna as the leader; the core's answer to the PATCH is played, nothing is stored. */
async function changeAnna(page: Page) {
  await page.route(/\/api\/v1\/members\/[0-9a-f-]+$/, async (route) => {
    if (route.request().method() !== 'PATCH') return route.fallback();
    const current = await page.request.get(route.request().url());
    return route.fulfill({ json: { ...(await current.json()), ...(route.request().postDataJSON() as object) } });
  });
  await page.goto('/verwaltung/personen');
  await page.getByRole('list', { name: t('people.list.title') }).getByRole('link', { name: memberLink(anna) }).click();
  const given = page.getByLabel(t('members.form.givenName'), { exact: true });
  await expect(given).toHaveValue(anna.given_name);
  await given.fill('Annika');
  await page.getByRole('button', { name: t('members.edit.submit') }).click();
  await expect(page.getByText(t('members.notice.saved'))).toBeVisible();
  await page.unrouteAll({ behavior: 'wait' });
}

test('Abteilungsleitung', async ({ page, vos, browser }, info) => {
  const role = leadRole(info.project.name);
  const scopedName = t('roles.account.scopedName', { role: role.name, department: fussball });

  // 1. Give the role for Fußball only, on the person page of the leader.
  await openLeader(page);
  const access = page.locator('[data-person-access]');
  await access.getByRole('button', { name: t('people.access.assign') }).click();
  const dialog = page.getByRole('dialog', { name: t('roles.assign.title') });
  await dialog.getByRole('radio', { name: role.name, exact: true }).check();
  await expect(dialog.getByRole('radio', { name: t('roles.assign.scopeClub') })).toBeChecked();
  await dialog.getByRole('radio', { name: t('roles.assign.scopeDepartment') }).check();
  await dialog.getByLabel(t('roles.assign.department'), { exact: true }).selectOption({ label: fussball });
  await expect(dialog.getByText(t('roles.assign.departmentHint'))).toBeVisible();
  await vos.check('Rolle nur für eine Abteilung');
  const chip = access.locator(`[data-person-role="${role.id}"][data-scoped]`);
  await withFreshConfirmation(page, () => dialog.getByRole('button', { name: t('roles.assign.confirm') }).click(), chip);
  await expect(chip.locator('[data-origin="scoped"]')).toHaveText(t('people.access.onlyFor', { department: fussball }));
  await vos.check('Rolle · Abteilung an der Person');
  // The list of people names the role with its department.
  await page.goto('/verwaltung/personen');
  const row = page.getByRole('list', { name: t('people.list.title') }).getByRole('listitem').filter({ hasText: LEAD });
  await expect(row.locator('[data-person-function]').filter({ hasText: t('people.list.scopedRole', { role: role.name, department: fussball }) })).toBeVisible();

  // 2. The leader in a browser context of its own: only Fußball, no 403.
  const use = info.project.use;
  const lead = await browser.newContext({
    baseURL: baseURL(),
    storageState: LEAD_SESSION,
    viewport: use.viewport,
    isMobile: use.isMobile,
    hasTouch: use.hasTouch,
    deviceScaleFactor: use.deviceScaleFactor,
    colorScheme: use.colorScheme,
    locale: 'de-DE',
    timezoneId: 'Europe/Berlin',
  });
  try {
    const p = await lead.newPage();
    const problems: string[] = [];
    p.on('console', (msg) => {
      if (msg.type() === 'error') problems.push(`console: ${msg.text()}`);
    });
    p.on('response', (resp) => {
      if (resp.status() >= 400) problems.push(`${resp.request().method()} ${new URL(resp.url()).pathname}: ${resp.status()}`);
    });
    // The way in: app grid of the bar → tile "Verwaltung" → "Personen".
    await p.goto('/');
    await p.getByRole('button', { name: bar('apps'), exact: true }).click();
    await p.getByRole('dialog', { name: bar('apps') }).getByRole('link', { name: bar('admin') }).click();
    await p.getByRole('navigation', { name: t('nav.adminLabel') }).getByRole('link', { name: t('nav.people') }).click();
    await expect(p.getByRole('heading', { level: 1, name: t('people.list.title') })).toBeVisible();
    await expect(p.locator('[data-members-scope]')).toContainText(fussball);
    const list = p.getByRole('list', { name: t('people.list.title') });
    await expect(list.getByRole('link', { name: memberLink(anna) })).toBeVisible();
    await expect(list.getByRole('link', { name: memberLink(bernd) })).toHaveCount(0);
    await expect(p.getByRole('radiogroup', { name: t('members.filter.label') })).toHaveCount(0);
    await p.waitForLoadState('networkidle');
    expect(problems).toEqual([]);

    // The same view in the watched page, for screenshots, axe and the console.
    const admin = await swapCookies(page, await lead.cookies());
    try {
      await page.goto('/verwaltung/personen');
      await expect(page.locator('[data-members-scope]')).toContainText(fussball);
      await vos.check('Mitglieder als Abteilungsleitung');
      await addMember(page);
      await vos.check('Neues Mitglied als Abteilungsleitung');
      await changeAnna(page);
      await vos.check('Mitglied ändern als Abteilungsleitung');
      await page.route(/\/api\/v1\/members\/[0-9a-f-]+$/, async (route) => {
        if (route.request().method() !== 'GET') return route.fallback();
        const answer = await route.fetch();
        return route.fulfill({ response: answer, json: { ...(await answer.json()), editable: false } });
      });
      await page.goto('/verwaltung/personen');
      await page.getByRole('list', { name: t('people.list.title') }).getByRole('link', { name: memberLink(anna) }).click();
      await expect(page.locator('[data-member-read-only]')).toContainText(t('members.scope.notEditable'));
      await expect(page.getByRole('textbox')).toHaveCount(0);
      await vos.check('Mitglied nur lesend');
      await page.unrouteAll({ behavior: 'wait' });
    } finally {
      await swapCookies(page, admin);
    }
  } finally {
    await lead.close();
  }

  // 3. Take the role away again, after asking.
  await openLeader(page);
  await chip.getByRole('button', { name: t('roles.account.unassignLabel', { role: scopedName, name: LEAD }) }).click();
  const ask = page.getByRole('dialog', { name: t('roles.unassign.title') });
  await expect(ask.getByRole('button', { name: t('auth.cancel') })).toBeFocused();
  await vos.check('Rolle für die Abteilung entziehen?');
  const gone = page.getByText(t('roles.notice.unassignedScoped', { name: LEAD, role: role.name, department: fussball }));
  await withFreshConfirmation(page, () => ask.getByRole('button', { name: t('roles.unassign.confirm') }).click(), gone);
  await expect(chip).toHaveCount(0);
});
