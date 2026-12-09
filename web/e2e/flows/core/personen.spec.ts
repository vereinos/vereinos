import type { Page } from '@playwright/test';
import { expect, test } from '../../src/check.ts';
import { ADMIN_MEMBER, DEPARTMENTS, MEMBER_DETAILS, MEMBERS } from '../../src/core.ts';
import { texts } from '../../src/i18n.ts';

// The list of people (spec personen-liste) with the members of the set-up:
// the chips of function and access, the search, the filters in the
// address (department, access), the hint on member details, and the old
// address that leads here. Then one person page with its fields, the
// optional details, its departments and the dialog "Abteilung
// hinzufügen", the club mail of the member (played: an objection of the
// member itself, none with "Rundmails abbestellen" and its confirmation,
// one of the administration with "Abbestellung aufheben"), and back; then
// the page "Angaben zu Mitgliedern". Nothing is changed.
const t = texts('app');
const name = (m: { given_name: string; family_name: string }) => t('members.list.name', { family: m.family_name, given: m.given_name });

/** Below 600 px the filters sit behind "Filter": opens them, unless they are open. */
async function showFilters(page: Page) {
  const toggle = page.locator('[data-filter-toggle]');
  if ((await toggle.isVisible()) && (await toggle.getAttribute('aria-expanded')) === 'false') await toggle.click();
}

test('Personen', async ({ page, vos }) => {
  // The old address leads here.
  await page.goto('/verwaltung/mitglieder');
  await expect(page).toHaveURL(/\/verwaltung\/personen$/);
  await expect(page.getByRole('heading', { level: 1, name: t('people.list.title') })).toBeVisible();
  const list = page.getByRole('list', { name: t('people.list.title') });
  for (const m of MEMBERS) await expect(list.getByRole('link', { name: name(m) })).toBeVisible();
  await expect(page.getByRole('heading', { level: 2, name: t('memberFields.hint.title') })).toBeVisible();
  // The administrator: administration and access; the leader has an account; Anna has none.
  const admin = list.getByRole('link', { name: name(ADMIN_MEMBER) });
  await expect(admin.locator('[data-person-function]').filter({ hasText: t('people.list.admin') })).toBeVisible();
  await expect(admin.locator('[data-person-access]')).toHaveText(t('people.list.access.yes'));
  await expect(list.getByRole('link', { name: name(MEMBERS[2]!) }).locator('[data-person-access]')).toHaveText(t('people.list.access.yes'));
  await expect(list.getByRole('link', { name: name(MEMBERS[0]!) }).locator('[data-person-access]')).toHaveText(t('people.list.access.none'));
  await expect(list.getByRole('link', { name: name(MEMBERS[0]!) })).toContainText(DEPARTMENTS[0]!.name);
  await vos.check('Liste');

  // The search: case and accents do not matter, the address stays as it is.
  const search = page.getByLabel(t('people.search.label'), { exact: true });
  await search.fill(MEMBERS[1]!.family_name.toUpperCase());
  await expect(list.getByRole('link')).toHaveCount(1);
  await expect(list.getByRole('link', { name: name(MEMBERS[1]!) })).toBeVisible();
  await expect(page).toHaveURL(/\/verwaltung\/personen$/);
  await vos.check('Suche');
  await search.fill('');

  await showFilters(page);
  await page.getByLabel(t('departments.filter.label'), { exact: true }).selectOption({ label: DEPARTMENTS[0]!.name });
  const anna0 = MEMBERS[0]!;
  await expect(list.getByRole('link')).toHaveCount(1);
  await expect(list.getByRole('link', { name: name(anna0) })).toBeVisible();
  await expect(page.getByLabel(t('departments.filter.subtree'))).toBeChecked();
  await expect(page).toHaveURL(/\?abteilung=[0-9a-f-]{36}$/);
  await vos.check('Filter Abteilung');
  await page.getByLabel(t('departments.filter.label'), { exact: true }).selectOption({ label: t('departments.filter.all') });
  // The three members and the administrator's own (ADMIN_MEMBER), each by
  // name: other flows on the same core add people of their own.
  for (const m of [...MEMBERS, ADMIN_MEMBER]) await expect(list.getByRole('link', { name: name(m) })).toBeVisible();

  // The filter "Zugang" from the address, as the notice on the start page links it.
  await page.goto('/verwaltung/personen?zugang=ja');
  await expect(list.getByRole('link', { name: name(ADMIN_MEMBER) })).toBeVisible();
  await expect(list.getByRole('link', { name: name(MEMBERS[2]!) })).toBeVisible();
  await expect(list.getByRole('link', { name: name(anna0) })).toHaveCount(0);
  await showFilters(page);
  await expect(page.getByLabel(t('people.filter.access'), { exact: true })).toHaveValue('yes');
  await vos.check('Filter Zugang');
  await page.getByLabel(t('people.filter.access'), { exact: true }).selectOption({ label: t('people.filter.allAccess') });
  await expect(page).toHaveURL(/\/verwaltung\/personen$/);

  const anna = MEMBERS[0]!;
  // An objection to club mail, played: the hint at the member, with what
  // the core lets the administrator do (club-wide; Anna played with an
  // account, so the confirmation says she can take it back herself). Only
  // GET is answered; the flow never sends PUT or DELETE.
  let objection: { since: string; source: string } | null = { since: '2026-11-01T09:00:00Z', source: 'self' };
  await page.route('**/api/v1/mail/objections/*', (route) =>
    route.request().method() === 'GET'
      ? route.fulfill({ json: { objection, can_set: true, can_withdraw: objection?.source === 'admin', has_account: true } })
      : route.fallback(),
  );
  await list.getByRole('link', { name: name(anna) }).click();
  await expect(page.getByRole('heading', { level: 1, name: `${anna.given_name} ${anna.family_name}` })).toBeVisible();
  await expect(page.getByLabel(t('members.form.givenName'))).toHaveValue(anna.given_name);
  await expect(page.getByLabel(t('members.form.familyName'))).toHaveValue(anna.family_name);
  await expect(page.getByLabel(t('members.form.joinedOn'))).toHaveValue(anna.joined_on);
  await expect(page.getByLabel(t('memberFields.label.member_number'))).toHaveValue(MEMBER_DETAILS.member_number);
  await expect(page.getByLabel(t('memberFields.label.birth_date'))).toHaveValue(MEMBER_DETAILS.birth_date);
  await expect(page.getByLabel(t('memberFields.label.country'))).toHaveValue(MEMBER_DETAILS.country);
  await expect(page.getByLabel(t('memberFields.label.email'))).toHaveValue(MEMBER_DETAILS.email);
  const departments = page.getByRole('region', { name: t('departments.member.title') });
  // On the person page the departments sit under "Zugehörigkeit": one level deeper.
  await expect(departments.getByRole('heading', { level: 4, name: DEPARTMENTS[0]!.name })).toBeVisible();
  await expect(departments.getByText(t('departments.member.fee', { fee: DEPARTMENTS[0]!.fees[0]! }), { exact: false })).toBeVisible();
  await vos.check('Mitgliedsseite');

  await departments.getByRole('button', { name: t('departments.member.add') }).click();
  const dialog = page.getByRole('dialog', { name: t('departments.member.addTitle') });
  await dialog.getByLabel(t('departments.member.department'), { exact: true }).selectOption({ label: DEPARTMENTS[0]!.name });
  await expect(dialog.getByLabel(t('departments.member.feeType'))).toBeVisible();
  await vos.check('Abteilung hinzufügen');
  await dialog.getByRole('button', { name: t('departments.dialog.cancel') }).click();
  await expect(dialog).toBeHidden();

  // The administrator writes members club-wide: without an objection it
  // offers to record one on the member's request, with a confirmation.
  objection = null;
  await page.reload();
  const unsubscribe = page.getByRole('button', { name: t('broadcast.objection.admin.object') });
  await expect(unsubscribe).toBeVisible();
  await unsubscribe.click();
  const confirm = page.getByRole('alertdialog', { name: t('broadcast.objection.admin.confirmTitle') });
  await expect(confirm.getByText(t('broadcast.objection.admin.confirmText'))).toBeVisible();
  await expect(confirm.getByText(t('broadcast.objection.admin.confirmAccount'))).toBeVisible();
  await vos.check('Rundmails abbestellen');
  await confirm.getByRole('button', { name: t('departments.dialog.cancel') }).click();
  await expect(confirm).toBeHidden();
  // An objection of the administration it may withdraw (not clicked).
  objection = { since: '2026-11-20T09:00:00Z', source: 'admin' };
  await page.reload();
  await expect(page.getByRole('button', { name: t('broadcast.objection.admin.withdraw') })).toBeVisible();
  await vos.check('Abbestellung der Verwaltung');

  await page.goBack();
  await expect(page).toHaveURL(/\/verwaltung\/personen$/);
  await expect(page.getByRole('heading', { level: 1, name: t('people.list.title') })).toBeVisible();
  await vos.check('Zurück zur Liste');

  await page.goto('/verwaltung/verein/angaben-mitglieder');
  await expect(page.getByRole('heading', { level: 1, name: t('memberFields.settings.title') })).toBeVisible();
  await expect(page.getByRole('switch', { name: t('memberFields.label.birth_date') })).toBeChecked();
  await vos.check('Angaben zu Mitgliedern');
});
