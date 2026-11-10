import { randomUUID } from 'node:crypto';
import { expect, test } from '../../src/check.ts';
import { conversationMenuButton, PARTNER, signIn, t } from './steps.ts';

/** A third person of the test core (core/cmd/vos-testcore), added and removed again. */
const THIRD = 'Clara Wabenfee';

// Group by hand (part 3e): Anna creates a group with Bernd from "Neues
// Gespräch", renames it in the group info, adds Clara and removes her
// again by keyboard through the menu of her row, hands the lead over to
// Bernd and then leaves the group. Each project creates a group
// of its own (unique name), so the four projects running side by side do
// not disturb one another.
test('Gruppe', async ({ page, vos }, info) => {
  const phone = !!info.project.use.isMobile;
  const suffix = `${info.project.name} ${randomUUID().slice(0, 8)}`;
  const name = `Gruppe ${suffix}`;
  const renamed = `Festausschuss ${suffix}`;
  await signIn(page, vos);
  const list = page.getByRole('region', { name: t('list.title') });

  await list.getByRole('button', { name: t('list.new'), exact: true }).first().click();
  await expect(page).toHaveURL(/\/neu$/);
  const entry = page.getByRole('link', { name: t('newConversation.group'), exact: true });
  await expect(entry).toBeVisible();
  await entry.click();

  await expect(page).toHaveURL(/\/neu\/gruppe$/);
  await expect(page.getByRole('heading', { level: 2, name: t('newGroup.title') })).toBeFocused();
  await expect(page.getByText(t('newGroup.hint'), { exact: true })).toBeVisible();
  const create = page.getByRole('button', { name: t('newGroup.create'), exact: true });
  await expect(create).toBeDisabled();
  await page.getByLabel(t('newGroup.name'), { exact: true }).fill(name);
  await page.getByLabel(t('newConversation.search'), { exact: true }).fill('bernd');
  await page.getByRole('checkbox', { name: PARTNER, exact: true }).check();
  await expect(page.getByRole('button', { name: t('newGroup.unchoose', { name: PARTNER }), exact: true })).toBeVisible();
  await vos.check('Neue Gruppe ausgefüllt');
  await create.click();

  await expect(page).toHaveURL(/\/c\/\d+$/);
  await expect(page.getByRole('heading', { level: 2, name, exact: true })).toBeVisible();
  await vos.check('Gruppe offen');

  await conversationMenuButton(page).click();
  await page.getByRole('menuitem', { name: t('history.info'), exact: true }).click();
  await expect(page).toHaveURL(/\/c\/\d+\/info$/);
  const groupInfo = page.getByRole('region', { name: t('groupInfo.title') });
  await expect(groupInfo.getByRole('heading', { level: 2, name: t('groupInfo.title') })).toBeFocused();

  // Rename in place.
  await groupInfo.getByRole('button', { name: t('groupInfo.edit'), exact: true }).click();
  const nameField = groupInfo.getByLabel(t('newGroup.name'), { exact: true });
  await expect(nameField).toBeFocused();
  await nameField.fill(renamed);
  await vos.check('Gruppeninfo bearbeiten');
  await groupInfo.getByRole('button', { name: t('groupInfo.save'), exact: true }).click();
  await expect(groupInfo.getByText(renamed, { exact: true })).toBeVisible();
  await expect(groupInfo.getByRole('button', { name: t('groupInfo.edit'), exact: true })).toBeFocused();

  // Add Clara.
  await groupInfo.getByRole('link', { name: t('groupInfo.add'), exact: true }).click();
  await expect(page).toHaveURL(/\/c\/\d+\/info\/neu$/);
  const adding = page.getByRole('region', { name: t('addMembers.title') });
  await expect(adding.getByRole('heading', { level: 2, name: t('addMembers.title') })).toBeFocused();
  // Bernd is a member already.
  await expect(adding.getByRole('button', { name: t('addMembers.add', { name: PARTNER }), exact: true })).toHaveCount(0);
  await adding.getByRole('button', { name: t('addMembers.add', { name: THIRD }), exact: true }).click();
  // The confirmation is visible text, not only for screen readers.
  await expect(adding.getByRole('status').filter({ hasText: t('addMembers.added', { name: THIRD }) })).toBeVisible();
  await vos.check('Clara hinzugefügt');
  await adding.getByRole('button', { name: t('addMembers.back'), exact: true }).click();
  await expect(page).toHaveURL(/\/c\/\d+\/info$/);
  const members = groupInfo.getByRole('list');
  await expect(members.getByText(THIRD, { exact: true })).toBeVisible();

  // Remove Clara by keyboard through the menu of her row; Escape closes
  // the dialog once without effect.
  const actions = groupInfo.getByRole('button', { name: t('groupInfo.memberActions', { name: THIRD }), exact: true });
  const removeEntry = page.getByRole('menuitem', { name: t('groupInfo.remove'), exact: true });
  await actions.focus();
  await page.keyboard.press('Enter');
  await expect(page.getByRole('menuitem', { name: t('groupInfo.transfer'), exact: true })).toBeFocused();
  await vos.check('Menü eines Mitglieds');
  await page.keyboard.press('ArrowDown');
  await expect(removeEntry).toBeFocused();
  await page.keyboard.press('Enter');
  const dialog = page.getByRole('dialog', { name: t('groupInfo.removeTitle', { name: THIRD }) });
  await expect(dialog).toBeVisible();
  await expect(dialog.getByRole('button', { name: t('groupInfo.cancel'), exact: true })).toBeFocused();
  await vos.check('Entfernen fragen');
  await page.keyboard.press('Escape');
  await expect(dialog).toBeHidden();
  await expect(actions).toBeFocused();
  await expect(members.getByText(THIRD, { exact: true })).toBeVisible();
  await page.keyboard.press('Enter');
  await page.keyboard.press('ArrowDown');
  await expect(removeEntry).toBeFocused();
  await page.keyboard.press('Enter');
  await expect(dialog).toBeVisible();
  await page.keyboard.press('Tab');
  await expect(dialog.getByRole('button', { name: t('groupInfo.remove'), exact: true })).toBeFocused();
  await page.keyboard.press('Enter');
  await expect(dialog).toBeHidden();
  await expect(members.getByText(THIRD, { exact: true })).toHaveCount(0);
  await expect(groupInfo.getByRole('status').filter({ hasText: t('groupInfo.removed', { name: THIRD }) })).toHaveCount(1);

  // Hand the lead over to Bernd: then Anna can no longer edit.
  await groupInfo.getByRole('button', { name: t('groupInfo.memberActions', { name: PARTNER }), exact: true }).click();
  await page.getByRole('menuitem', { name: t('groupInfo.transfer'), exact: true }).click();
  const handing = page.getByRole('dialog', { name: t('groupInfo.transferTitle', { name: PARTNER }) });
  await expect(handing.getByText(t('groupInfo.transferText', { name: PARTNER }), { exact: true })).toBeVisible();
  await vos.check('Leitung übergeben fragen');
  await handing.getByRole('button', { name: t('groupInfo.transferConfirm'), exact: true }).click();
  await expect(handing).toBeHidden();
  await expect(groupInfo.getByRole('status').filter({ hasText: t('groupInfo.transferred', { name: PARTNER }) })).toHaveCount(1);
  await expect(groupInfo.getByRole('button', { name: t('groupInfo.edit'), exact: true })).toHaveCount(0);
  await expect(groupInfo.getByRole('button', { name: t('groupInfo.memberActions', { name: PARTNER }), exact: true })).toHaveCount(0);
  await expect(groupInfo.getByRole('heading', { level: 3 })).toBeFocused();
  await vos.check('Leitung übergeben');

  // Leave: Bernd leads, Anna is a member.
  await groupInfo.getByRole('button', { name: t('groupInfo.leave'), exact: true }).click();
  const leaving = page.getByRole('dialog', { name: t('groupInfo.leaveTitle') });
  await expect(leaving.getByText(t('groupInfo.leaveText'), { exact: true })).toBeVisible();
  await vos.check('Verlassen fragen');
  await leaving.getByRole('button', { name: t('groupInfo.leaveConfirm'), exact: true }).click();
  await expect(page).toHaveURL(/\/$/);
  await expect(page.getByRole('heading', { level: 1, name: t('list.title') })).toBeVisible();
  if (!phone) await expect(page.getByText(t('list.choose'), { exact: true })).toBeVisible();
  await expect(list.getByRole('link', { name: new RegExp(suffix) })).toHaveCount(0);
  await vos.check('Gruppe verlassen');
});
