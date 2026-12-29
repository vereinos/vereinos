import { expect, test } from '../../src/check.ts';
import { DEPARTMENTS, GROUPS, MEMBERS } from '../../src/core.ts';
import { texts } from '../../src/i18n.ts';
import { expectPaper } from './print.ts';

// The groups of the set-up with the tabs of "Struktur", the rule editor
// with its preview, a group by hand from creating to deleting, the
// assistant up to the rule and the section "Gruppen" of a member. Only the
// group of the test is changed, named after its project: the four
// projects run side by side on the same core.
const t = texts('app');
const name = (m: (typeof MEMBERS)[number]) => t('members.list.name', { family: m.family_name, given: m.given_name });

test('Gruppen', async ({ page, vos }) => {
  await page.goto('/verwaltung/gruppen');
  await expect(page.getByRole('heading', { level: 1, name: t('groups.title') })).toBeVisible();
  const tabs = page.getByRole('navigation', { name: t('nav.structureTabs') });
  await expect(tabs.getByRole('link', { name: t('nav.groups') })).toHaveAttribute('aria-current', 'page');
  const nav = page.getByRole('navigation', { name: t('nav.adminLabel') });
  await expect(nav.getByRole('link', { name: t('nav.structure') })).toHaveAttribute('aria-current', 'page');
  // Six destinations on the rail, four and "More" in the bar: "Struktur" holds departments and groups.
  const wide = (page.viewportSize()?.width ?? 0) >= 600;
  await expect(nav.getByRole('link')).toHaveCount(wide ? 6 : 4);
  const manual = page.locator('[data-group]').filter({ has: page.getByRole('heading', { level: 2, name: GROUPS.manual }) });
  await expect(manual.getByText(t('groups.kind.manual'), { exact: true })).toBeVisible();
  await expect(manual.getByRole('link', { name: t('groups.membersLink_other', { count: 2, name: GROUPS.manual }) })).toBeVisible();
  const rule = page.locator('[data-group]').filter({ has: page.getByRole('heading', { level: 2, name: GROUPS.rule }) });
  await expect(rule.getByText(t('groups.kind.rule'), { exact: true })).toBeVisible();
  await vos.check('Liste');

  // The number leads to the list of people, filtered by the id of the group.
  await manual.getByRole('link', { name: t('groups.membersLink_other', { count: 2, name: GROUPS.manual }) }).click();
  await expect(page.getByRole('heading', { level: 1, name: t('people.list.title') })).toBeVisible();
  await expect(page).toHaveURL(/\/verwaltung\/personen\?gruppe=[0-9a-f-]{36}$/);
  const list = page.getByRole('list', { name: t('people.list.title') });
  await expect(list.getByRole('link')).toHaveCount(2);
  for (const m of MEMBERS.slice(0, 2)) await expect(list.getByRole('link', { name: name(m) })).toBeVisible();
  await expect(page.getByLabel(t('groups.filter.label'), { exact: true })).toHaveValue(/[0-9a-f-]{36}/);
  await vos.check('Mitgliederliste nach Gruppe');
});

test('Regel-Editor', async ({ page, vos }) => {
  await page.goto('/verwaltung/gruppen');
  await page.getByRole('link', { name: GROUPS.rule, exact: true }).click();
  await expect(page.getByRole('heading', { level: 1, name: GROUPS.rule })).toBeVisible();
  const editor = page.locator('[data-group-rule]');
  // Fußball with sub-departments: the first member.
  await expect(editor.locator('[data-rule-preview]')).toHaveText(t('groups.rule.preview_one', { count: 1 }));
  await expect(editor.getByLabel(t('groups.rule.subtree'), { exact: true })).toBeChecked();
  await expect(editor.getByLabel(t('groups.rule.feeType'), { exact: true })).toBeDisabled();
  await expect(page.locator('[data-group-members]').getByText(t('groups.source.rule'))).toBeVisible();
  await vos.check('Regel');

  // A second line with a fee type; nothing is saved.
  await editor.getByRole('button', { name: t('groups.rule.add') }).click();
  const second = editor.locator('[data-rule-line]').nth(1);
  await second.getByLabel(t('groups.rule.department'), { exact: true }).selectOption({ label: DEPARTMENTS[0]!.name });
  await second.getByLabel(t('groups.rule.feeType'), { exact: true }).selectOption({ label: DEPARTMENTS[0]!.fees[0]! });
  await expect(editor.locator('[data-rule-preview]')).toHaveText(t('groups.rule.preview_one', { count: 1 }));
  await vos.check('Regel mit zwei Zeilen');
});

test('Gruppe von Hand', async ({ page, vos }, info) => {
  const group = `Test ${info.project.name}`;
  const renamed = `${group} neu`;
  // Not the third member: the flow abkuerzungen copies her groups at the same time.
  const bernd = MEMBERS[1]!;
  await page.goto('/verwaltung/gruppen');
  await page.getByRole('button', { name: t('groups.add') }).click();
  let dialog = page.getByRole('dialog', { name: t('groups.dialog.create') });
  await dialog.getByLabel(t('groups.dialog.name'), { exact: true }).fill(group);
  await vos.check('Neue Gruppe');
  await dialog.getByRole('button', { name: t('groups.dialog.createSubmit') }).click();
  await expect(page.getByRole('heading', { level: 1, name: group })).toBeVisible();

  await page.getByRole('button', { name: t('groups.addMember') }).click();
  dialog = page.getByRole('dialog', { name: t('groups.addMemberTitle') });
  await dialog.getByLabel(t('groups.picker.search')).fill(bernd.family_name);
  await vos.check('Mitglied suchen');
  await dialog.getByRole('button', { name: name(bernd) }).click();
  const members = page.locator('[data-group-members]');
  await expect(members.getByRole('link', { name: name(bernd) })).toBeVisible();
  await vos.check('Mitglied in der Gruppe');

  await page.getByRole('button', { name: t('groups.menuFor', { name: group }) }).click();
  await page.getByRole('menuitem', { name: t('groups.action.rename') }).click();
  dialog = page.getByRole('dialog', { name: t('groups.dialog.rename', { name: group }) });
  await dialog.getByLabel(t('groups.dialog.name'), { exact: true }).fill(renamed);
  await dialog.getByRole('button', { name: t('groups.dialog.save') }).click();
  await expect(page.getByRole('heading', { level: 1, name: renamed })).toBeVisible();

  await members.getByRole('button', { name: t('groups.remove') }).click();
  await expect(members.getByText(t('groups.noMembers.manual'))).toBeVisible();

  await page.getByRole('button', { name: t('groups.menuFor', { name: renamed }) }).click();
  await page.getByRole('menuitem', { name: t('groups.action.delete') }).click();
  const ask = page.getByRole('alertdialog', { name: t('groups.dialog.delete', { name: renamed }) });
  await expect(ask.getByRole('button', { name: t('departments.dialog.cancel') })).toBeFocused();
  await vos.check('Gruppe löschen');
  await ask.getByRole('button', { name: t('groups.action.delete') }).click();
  await expect(page.getByRole('heading', { level: 1, name: t('groups.title') })).toBeVisible();
  await expect(page.getByRole('heading', { level: 2, name: renamed })).toHaveCount(0);
});

test('Assistent Gruppen einrichten', async ({ page, vos }) => {
  await page.goto('/verwaltung/gruppen');
  await page.getByRole('button', { name: t('groups.pageMenu') }).click();
  // The club has groups already: the assistant makes one more.
  await page.getByRole('menuitem', { name: t('groups.startWizardMore') }).click();
  await expect(page.getByRole('heading', { level: 1, name: t('groupsWizard.kind.title') })).toBeVisible();
  await expect(page.getByRole('button', { name: t('groups.later') })).toBeVisible();
  await expect(page.getByRole('button', { name: t('groups.notNow') })).toBeVisible();
  await vos.check('Wofür');

  await page.getByRole('radio', { name: t('groups.kind.ruleLong') }).check();
  await page.getByRole('button', { name: t('groupsWizard.next') }).click();
  await expect(page.getByRole('heading', { level: 1, name: t('groupsWizard.name.title') })).toBeVisible();
  await page.getByLabel(t('groups.dialog.name'), { exact: true }).fill('Jugend Kinder');
  await vos.check('Name');
  await page.getByRole('button', { name: t('groupsWizard.next') }).click();
  await expect(page.getByRole('heading', { level: 1, name: t('groupsWizard.content.title.rule') })).toBeVisible();
  await page.getByLabel(t('groups.rule.department'), { exact: true }).selectOption({ label: DEPARTMENTS[0]!.name });
  await page.getByLabel(t('groups.rule.feeType'), { exact: true }).selectOption({ label: DEPARTMENTS[0]!.fees[1]! });
  await expect(page.locator('[data-rule-preview]')).toHaveText(t('groups.rule.preview_other', { count: 0 }));
  await vos.check('Regel');
});

test('Druckansicht', async ({ page, vos }) => {
  await page.goto('/verwaltung/gruppen');
  await page.getByRole('link', { name: GROUPS.manual, exact: true }).click();
  await expect(page.getByRole('heading', { level: 1, name: GROUPS.manual })).toBeVisible();
  await page.getByRole('button', { name: t('groups.menuFor', { name: GROUPS.manual }) }).click();
  await page.getByRole('menuitem', { name: t('groups.action.print') }).click();
  await expect(page).toHaveURL(/\/verwaltung\/gruppen\/[0-9a-f-]{36}\/druck$/);
  await expect(page.getByRole('heading', { level: 1, name: GROUPS.manual })).toBeVisible();
  // The tab title does not name the group.
  await expect(page).toHaveTitle(new RegExp(`^${t('groups.print.title')} – `));
  const table = page.locator('[data-print-group] table');
  await expect(table.getByRole('columnheader')).toHaveText([t('groups.print.familyName'), t('groups.print.givenName'), t('groups.print.note')]);
  // Anna and Bert, sorted by family name.
  await expect(table.locator('tbody tr')).toHaveCount(2);
  for (const m of MEMBERS.slice(0, 2)) await expect(table.getByRole('cell', { name: m.family_name, exact: true })).toBeVisible();
  const print = page.getByRole('button', { name: t('groups.print.print') });
  const back = page.getByRole('link', { name: t('groups.print.back') });
  await expect(print).toBeVisible();
  await vos.check('Druckansicht');

  // On paper: no top bar, no navigation, no buttons, dark on light; the list stays.
  await expectPaper(page, table, async () => {
    await expect(print).toBeHidden();
    await expect(back).toBeHidden();
    await expect(table.locator('tbody tr')).toHaveCount(2);
    await page.evaluate(() => window.scrollTo(0, 0));
    await vos.check('Druckansicht auf Papier');
  });
  await expect(print).toBeVisible();
});

test('Gruppen eines Mitglieds', async ({ page, vos }) => {
  const anna = MEMBERS[0]!;
  await page.goto('/verwaltung/personen');
  await page.getByRole('list', { name: t('people.list.title') }).getByRole('link', { name: name(anna) }).click();
  const section = page.getByRole('region', { name: t('groups.member.title') });
  await expect(section.getByRole('link', { name: GROUPS.manual })).toBeVisible();
  await expect(section.getByRole('link', { name: GROUPS.rule })).toBeVisible();
  await expect(section.getByText(t('groups.member.byRule'))).toBeVisible();
  // Only the group by hand can be left here.
  await expect(section.getByRole('button', { name: t('groups.remove') })).toHaveCount(1);
  await section.scrollIntoViewIfNeeded();
  await vos.check('Abschnitt Gruppen');

  await section.getByRole('button', { name: t('groups.member.add') }).click();
  const dialog = page.getByRole('dialog', { name: t('groups.member.addTitle') });
  await expect(dialog.getByText(t('groups.member.manualOnly'))).toBeVisible();
  await vos.check('Zu Gruppe hinzufügen');
  await dialog.getByRole('button', { name: t('departments.dialog.cancel') }).click();
  await expect(dialog).toBeHidden();
});
