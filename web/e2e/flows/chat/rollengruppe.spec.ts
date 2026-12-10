import { expect, test } from '../../src/check.ts';
import { conversationMenuButton, PARTNER, signIn, t } from './steps.ts';

/** The roles of the test core (core/cmd/vos-testcore): Anna and Bernd are "Trainer", Clara is "Kasse". */
const ROLE = 'Trainer';
const OTHER_ROLE = 'Kasse';
const OUTSIDER = 'Clara Wabenfee';

// Role group (part 3d-ii): Anna opens "Gruppe für eine Funktion" from "Neues
// Gespräch", sees only her role, creates the group of "Trainer" and finds
// its members in the group info. All four projects are Anna and share the
// one group of the role: whoever comes first creates it, the others see
// "Gruppe öffnen" or get role_taken, which opens the group as well. Anna
// leads it, so the group info offers "Bearbeiten" and, for Bernd, only
// "Leitung übergeben"; it is not used, the group stays as it is.
test('Rollengruppe', async ({ page, vos }) => {
  await signIn(page, vos);
  await page.getByRole('region', { name: t('list.title') }).getByRole('button', { name: t('list.new'), exact: true }).first().click();
  await expect(page).toHaveURL(/\/neu$/);
  const entry = page.getByRole('link', { name: t('newConversation.roleGroup'), exact: true });
  await expect(entry).toBeVisible();
  await vos.check('Neues Gespräch mit „Gruppe für eine Rolle“');
  await entry.click();

  await expect(page).toHaveURL(/\/neu\/rolle$/);
  const heading = page.getByRole('heading', { level: 2, name: t('roleGroup.title') });
  await expect(heading).toBeFocused();
  const roles = page.getByRole('group', { name: t('roleGroup.roles') });
  await expect(roles).toBeVisible();
  await expect(roles.getByText(OTHER_ROLE, { exact: true })).toHaveCount(0);
  const open = roles.getByRole('link', { name: t('roleGroup.openNamed', { role: ROLE }), exact: true });
  const radio = roles.getByRole('radio', { name: ROLE, exact: true });
  await expect(open.or(radio)).toBeVisible();

  if (await radio.isVisible()) {
    await radio.check();
    await expect(page.getByLabel(t('roleGroup.name'), { exact: true })).toHaveValue(ROLE);
    await expect(page.getByText(t('roleGroup.hint', { role: ROLE }), { exact: true })).toBeVisible();
    await vos.check('Rolle gewählt');
    // Another project may have been faster: role_taken opens its group too.
    await page.getByRole('button', { name: t('roleGroup.create'), exact: true }).click();
  } else {
    await vos.check('Gruppe der Rolle vorhanden');
    await open.click();
  }

  await expect(page).toHaveURL(/\/c\/\d+$/);
  await expect(page.getByText(t('history.role', { role: ROLE }), { exact: true })).toBeVisible();
  await vos.check('Rollengruppe offen');

  await conversationMenuButton(page).click();
  await page.getByRole('menuitem', { name: t('history.info'), exact: true }).click();
  await expect(page).toHaveURL(/\/c\/\d+\/info$/);
  const info = page.getByRole('region', { name: t('groupInfo.title') });
  await expect(info.getByRole('heading', { level: 2, name: t('groupInfo.title') })).toBeFocused();
  const members = info.getByRole('list');
  await expect(members.getByText(t('history.you'), { exact: true })).toBeVisible();
  await expect(members.getByText(PARTNER, { exact: true })).toBeVisible();
  await expect(members.getByText(OUTSIDER, { exact: true })).toHaveCount(0);
  await expect(info.getByText(t('groupInfo.roleNote', { role: ROLE }), { exact: true })).toBeVisible();
  // Anna leads (she or another of her projects created it): she may edit
  // and hand over, but not add, remove or leave.
  await expect(info.getByRole('button', { name: t('groupInfo.back'), exact: true })).toBeVisible();
  await expect(info.getByRole('button', { name: t('groupInfo.edit'), exact: true })).toBeVisible();
  await expect(info.getByRole('link', { name: t('groupInfo.add'), exact: true })).toHaveCount(0);
  await expect(info.getByRole('button', { name: t('groupInfo.leave'), exact: true })).toHaveCount(0);
  await info.getByRole('button', { name: t('groupInfo.memberActions', { name: PARTNER }), exact: true }).click();
  await expect(page.getByRole('menuitem')).toHaveText([t('groupInfo.transfer')]);
  await page.keyboard.press('Escape');
  await vos.check('Gruppeninfo der Rollengruppe');
});
