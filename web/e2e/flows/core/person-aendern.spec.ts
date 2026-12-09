import type { Locator, Page } from '@playwright/test';
import { expect, test } from '../../src/check.ts';
import { DEPARTMENTS, acceptInvite, api, pace, removeAuthenticator, request, savePasskey, usePasskey, withLock } from '../../src/core.ts';
import { desktopView, onPhone } from '../../src/desktop.ts';
import { baseURL } from '../../src/env.ts';
import { texts } from '../../src/i18n.ts';

// The assistant "Funktion und Zugang ändern" (docs/hilfe/de/person-einrichten.md#aendern):
// a person with an account holds a treasurer role; the administrator
// swaps it for the cash audit in the assistant, sees "Vorher / Nachher",
// confirms once with the passkey, and the person page shows the new role.
//
// Every project has a person and two roles of its own (ids with the
// project), so the projects running side by side share no assignment. The
// person lands in Turnen, which no other flow counts.
const t = texts('app');

const turnen = DEPARTMENTS[1]!.name;

const roleOf = (id: string, name: string) => ({ id, name, rights: ['core.members.read'] });

/** Runs action with the passkey of the administrator, confirming when the page asks, then waits for done. */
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

/** Calls the API with the passkey of the administrator at hand, for writes that need a fresh confirmation. */
async function withPasskey<T>(page: Page, run: () => Promise<T>): Promise<T> {
  return withLock('passkey-admin', async () => {
    const passkey = await usePasskey(page, 'admin');
    try {
      const out = await run();
      await savePasskey(passkey, 'admin');
      return out;
    } finally {
      await removeAuthenticator(passkey);
    }
  });
}

test('Funktion und Zugang ändern', async ({ page, vos, browser }, info) => {
  const project = info.project.name;
  const kasse = roleOf(`kasse-${project}`, `Kassenwart ${project}`);
  const pruefung = roleOf(`pruefung-${project}`, `Kassenprüfung ${project}`);
  const given = 'Kai';
  const family = `Wechsel-${project}`;
  const name = `${given} ${family}`;
  await page.goto('/verwaltung/personen');

  // Kai with an account and the role Kassenwart, set up through the API.
  const kai = await withPasskey(page, async () => {
    for (const role of [kasse, pruefung]) {
      const found = await request(page, 'GET', `/api/v1/roles/${encodeURIComponent(role.id)}`);
      if (found.status !== 200) await api(page, 'POST', '/api/v1/roles', role);
    }
    const { departments } = (await api(page, 'GET', '/api/v1/departments')) as { departments: { id: string; name: string }[] };
    const department = departments.find((d) => d.name === turnen)!.id;
    const member = (await api(page, 'POST', '/api/v1/members', { given_name: given, family_name: family, joined_on: '2024-01-01', department_id: department })) as { id: string };
    const invite = (await api(page, 'POST', '/api/v1/accounts/invites', { member_id: member.id, roles: [{ role: kasse.id }] })) as { link: string };
    return { memberId: member.id, link: invite.link };
  });
  const context = await browser.newContext({ baseURL: baseURL() });
  try {
    const p = await context.newPage();
    await p.goto('/');
    await acceptInvite(p, kai.link, name);
  } finally {
    await context.close();
  }

  // From the person page into the assistant, at step 2.
  const personPath = `/verwaltung/personen/${encodeURIComponent(kai.memberId)}`;
  await page.goto(personPath);
  await expect(page.locator(`[data-person-role="${kasse.id}"]`).first()).toBeVisible();
  await page.getByRole('link', { name: t('personChange.open') }).click();
  await expect(page.getByText(t('personWizard.progress', { step: 2, total: 5 }))).toBeVisible();
  await expect(page.getByRole('heading', { level: 1, name: t('personWizard.where.title') })).toBeFocused();
  await expect(page.getByText(t('personChange.whoDone', { name }))).toBeVisible();
  await vos.check('Ändern Schritt 2');
  const next = page.getByRole('button', { name: t('personWizard.next'), exact: true });
  await next.click();

  // 3. Today's role is chosen; swap it.
  await expect(page.getByRole('heading', { level: 1, name: t('personWizard.roles.title') })).toBeVisible();
  if (onPhone()) {
    await expect(page.getByText(t('personWizard.roles.phone'))).toBeVisible();
    await desktopView(page, 'roles');
  }
  await expect(page.locator(`[data-role-card="${kasse.id}"] input`)).toBeChecked();
  await page.locator(`[data-role-card="${kasse.id}"] input`).uncheck();
  await page.locator(`[data-role-card="${pruefung.id}"] input`).check();
  await vos.check('Ändern Schritt 3');
  await next.click();

  // 4. The account is there: nothing to choose.
  await expect(page.getByRole('heading', { level: 1, name: t('personWizard.access.title') })).toBeVisible();
  await expect(page.getByText(t('personChange.access.account'))).toBeVisible();
  await next.click();

  // 5. Vorher / Nachher, then one confirmation.
  await expect(page.getByRole('heading', { level: 1, name: t('personWizard.check.title') })).toBeVisible();
  const roles = page.locator('[data-compare-row="roles"]');
  await expect(roles.locator(`[data-compare-item="${kasse.id}"][data-mark="gone"]`)).toContainText(t('personChange.compare.gone'));
  await expect(roles.locator(`[data-compare-item="${pruefung.id}"][data-mark="new"]`)).toContainText(t('personChange.compare.new'));
  await vos.check('Ändern Vorher Nachher');
  const done = page.getByRole('heading', { level: 1, name: t('personChange.done.title', { name }) });
  await withFreshConfirmation(page, () => page.getByRole('button', { name: t('personChange.check.submit') }).click(), done);

  // The person page agrees.
  await page.getByRole('link', { name: t('personWizard.done.toPerson') }).click();
  await expect(page.locator(`[data-person-role="${pruefung.id}"]`).first()).toBeVisible();
  await expect(page.locator(`[data-person-role="${kasse.id}"]`)).toHaveCount(0);
  await vos.check('Ändern Personenseite');
});
