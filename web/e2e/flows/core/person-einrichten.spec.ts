import type { Locator, Page } from '@playwright/test';
import { expect, test } from '../../src/check.ts';
import { DEPARTMENTS, acceptInvite, api, pace, removeAuthenticator, request, savePasskey, usePasskey, withLock } from '../../src/core.ts';
import { desktopView, onPhone } from '../../src/desktop.ts';
import { baseURL } from '../../src/env.ts';
import { texts } from '../../src/i18n.ts';

// The assistant "Person einrichten" (docs/hilfe/de/person-einrichten.md):
// the administrator sets up "Anna" with a department, the role Kassenwart
// and an invitation link, confirmed once with the passkey. Anna redeems
// the link in a browser context of her own and has the role right away,
// given by the core in the same transaction as her account.
//
// Every project sets up an Anna of its own (family name with the project)
// and has a Kassenwart role of its own: the template "Kassenwart" needs a
// money module, which the core set-up does not install, and the projects
// running side by side must not share an assignment. The new members land
// in Turnen, which no other flow counts.
const t = texts('app');

const turnen = DEPARTMENTS[1]!.name;

function kassenwart(project: string) {
  return { id: `kassenwart-${project}`, name: `Kassenwart ${project}`, rights: ['core.members.read'] };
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
async function ensureRole(page: Page, role: ReturnType<typeof kassenwart>) {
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

test('Person einrichten', async ({ page, vos, browser }, info) => {
  const project = info.project.name;
  const role = kassenwart(project);
  const given = 'Anna';
  const family = `Neu-${project}`;
  const name = `${given} ${family}`;
  await page.goto('/verwaltung/personen');
  await ensureRole(page, role);

  // 1. Wer?
  await page.getByRole('link', { name: t('people.list.add') }).first().click();
  await expect(page.getByText(t('personWizard.progress', { step: 1, total: 5 }))).toBeVisible();
  await expect(page.getByRole('heading', { level: 1, name: t('personWizard.who.title') })).toBeFocused();
  await page.getByLabel(t('members.form.givenName'), { exact: true }).fill(given);
  await page.getByLabel(t('members.form.familyName'), { exact: true }).fill(family);
  await vos.check('Schritt 1 Wer');
  const next = page.getByRole('button', { name: t('personWizard.next'), exact: true });
  await next.click();

  // 2. Wohin?
  await expect(page.getByRole('heading', { level: 1, name: t('personWizard.where.title') })).toBeVisible();
  await page.getByLabel(t('departments.member.departmentOptional'), { exact: true }).selectOption({ label: turnen });
  await vos.check('Schritt 2 Wohin');
  await next.click();

  // 3. Welche Funktion? On a phone the cards wait for the exception.
  await expect(page.getByRole('heading', { level: 1, name: t('personWizard.roles.title') })).toBeVisible();
  if (onPhone()) {
    await expect(page.getByText(t('personWizard.roles.phone'))).toBeVisible();
    await vos.check('Schritt 3 am Handy');
    await desktopView(page, 'roles');
  }
  await expect(page.getByRole('radio', { name: t('personWizard.roles.none') })).toBeChecked();
  await page.locator(`[data-role-card="${role.id}"] input`).check();
  await expect(page.getByRole('radio', { name: t('personWizard.roles.none') })).not.toBeChecked();
  await vos.check('Schritt 3 Funktion');
  await next.click();

  // 4. Zugang? Nothing is chosen, and "Weiter" says so. The core set-up
  // has no mailbox of the club, so mail is off with its reason.
  await expect(page.getByRole('heading', { level: 1, name: t('personWizard.access.title') })).toBeVisible();
  await expect(next).toHaveAttribute('aria-disabled', 'true');
  await next.click();
  await expect(page.getByText(t('personWizard.access.choose'))).toBeVisible();
  await expect(page.getByRole('radio', { name: t('personWizard.access.mail') })).toBeDisabled();
  await page.getByRole('radio', { name: t('personWizard.access.link') }).check();
  await vos.check('Schritt 4 Zugang');
  await next.click();

  // 5. Prüfen, then one confirmation for everything.
  await expect(page.getByRole('heading', { level: 1, name: t('personWizard.check.title') })).toBeVisible();
  await expect(page.getByRole('heading', { level: 2, name: t('personWizard.check.mayThen', { name }) })).toBeVisible();
  await expect(page.locator('[data-summary-row="roles"]')).toContainText(role.name);
  await vos.check('Schritt 5 Prüfen');
  const done = page.getByRole('heading', { level: 1, name: t('personWizard.done.title', { name }) });
  await withFreshConfirmation(page, () => page.getByRole('button', { name: t('personWizard.check.submit') }).click(), done);

  const link = await page.getByLabel(t('accounts.inviteDialog.linkLabel'), { exact: true }).inputValue();
  expect(link).toContain('/einladung#');
  await expect(page.getByRole('img', { name: t('accounts.inviteDialog.qrLabel') })).toBeVisible();
  await vos.check('Eingerichtet mit Link');
  const personPath = await page.getByRole('link', { name: t('personWizard.done.toPerson') }).getAttribute('href');
  const memberId = decodeURIComponent(personPath!.split('/').pop()!);

  // The person page says what comes with the account.
  await page.goto(personPath!);
  await expect(page.locator('[data-invite-roles]')).toHaveText(t('people.access.inviteRoles', { roles: role.name }));

  // Anna redeems the link in a context of her own.
  const anna = await browser.newContext({ baseURL: baseURL() });
  try {
    const p = await anna.newPage();
    await p.goto('/');
    await acceptInvite(p, link, name);
  } finally {
    await anna.close();
  }

  // Her account has the role, given with the account.
  const { accounts } = (await api(page, 'GET', '/api/v1/accounts')) as { accounts: { id: string; member_id: string | null }[] };
  const account = accounts.find((a) => a.member_id === memberId);
  expect(account, 'account of the new person').toBeDefined();
  const held = (await api(page, 'GET', `/api/v1/roles?principal=${encodeURIComponent(account!.id)}`)) as { roles: { id: string }[] };
  expect(held.roles.map((r) => r.id)).toContain(role.id);
  await page.reload();
  await expect(page.locator(`[data-person-role="${role.id}"]`).first()).toBeVisible();
  await vos.check('Anna mit Funktion');
});
