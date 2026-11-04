import { expect, test } from '../../src/check.ts';
import { startsWith } from '../../src/i18n.ts';
import { conversationMenuButton, listMenuButton, message, openMenuByKeyboard, PARTNER, SELF, signIn, t } from './steps.ts';

// Sign in, start the direct conversation with Bernd from "Neues Gespräch",
// send a message and find it again after a reload, the two ⋮ menus by
// keyboard only (WAI-ARIA APG "Menu Button", components/menu.tsx), back to
// the list and sign out. All four projects are Anna and share the one
// conversation with Bernd (POST /conversations/direct is idempotent): each
// looks for its own message only, checks no unread numbers and never
// mutes, which would toggle between the projects. No networkidle: the
// event stream stays open.
test('Grundablauf', async ({ page, vos }, info) => {
  const phone = !!info.project.use.isMobile;
  const text = message(info, 'Grundablauf');
  await signIn(page, vos);
  const list = page.getByRole('region', { name: t('list.title') });

  // "Neues Gespräch": the icon in the head, while the list is empty also a button below it.
  await list.getByRole('button', { name: t('list.new'), exact: true }).first().click();
  await expect(page).toHaveURL(/\/neu$/);
  await expect(page.getByRole('heading', { level: 2, name: t('newConversation.title') })).toBeVisible();
  const start = (name: string) => page.getByRole('button', { name: t('newConversation.start', { name }), exact: true });
  await expect(start('Clara Wabenfee')).toBeVisible();
  await expect(start(SELF)).toHaveCount(0);
  await page.getByLabel(t('newConversation.search'), { exact: true }).fill('bernd');
  await expect(start(PARTNER)).toBeVisible();
  await expect(start('Clara Wabenfee')).toHaveCount(0);
  await vos.check('Neues Gespräch, Suche');
  await start(PARTNER).click();
  await expect(page).toHaveURL(/\/c\/\d+$/);
  await expect(page.getByRole('heading', { level: 2, name: PARTNER })).toBeVisible();

  // Send with the button, the same in every project (on touch screens only the button sends).
  const field = page.getByLabel(t('composer.label'), { exact: true });
  await field.fill(text);
  await page.getByRole('button', { name: t('composer.send'), exact: true }).click();
  const log = page.getByRole('log', { name: t('history.log') });
  const own = log.locator('[data-own]').filter({ has: page.getByText(text, { exact: true }) });
  await expect(own).toHaveCount(1);
  await expect(field).toHaveValue('');
  await vos.check('Nachricht gesendet');
  await page.reload();
  await expect(page.getByRole('heading', { level: 2, name: PARTNER })).toBeVisible();
  await expect(own).toHaveCount(1);

  // The menu of the conversation by keyboard only; no entry is chosen.
  const convButton = conversationMenuButton(page);
  const convMenu = await openMenuByKeyboard(page, convButton);
  const entries = convMenu.getByRole('menuitem');
  const count = await entries.count();
  for (const [key, index] of [
    ['ArrowDown', count > 1 ? 1 : 0],
    ['ArrowUp', 0],
    ['End', count - 1],
    ['Home', 0],
  ] as const) {
    await page.keyboard.press(key);
    await expect(convMenu).toBeVisible();
    await expect(entries.nth(index)).toBeFocused();
  }
  await vos.check('Menü des Gesprächs offen');
  await page.keyboard.press('Escape');
  await expect(convMenu).toBeHidden();
  await expect(convButton).toBeFocused();
  await expect(convButton).toHaveAttribute('aria-expanded', 'false');

  // Back to the list on the phone; on the desktop list and history stand side by side.
  if (phone) {
    await page.getByRole('button', { name: t('history.back'), exact: true }).click();
    await expect(page).toHaveURL(/\/$/);
    await expect(page.getByRole('heading', { level: 1, name: t('list.title') })).toBeVisible();
  } else {
    await expect(list).toBeVisible();
    const left = (await page.locator('[data-pane=list]').boundingBox())!;
    const right = (await page.locator('[data-pane=detail]').boundingBox())!;
    expect(left.x + left.width).toBeLessThanOrEqual(right.x + 0.5);
    await expect(page.getByRole('heading', { level: 2, name: PARTNER })).toBeVisible();
  }
  const entry = list.getByRole('link', { name: startsWith(PARTNER) });
  await expect(entry).toHaveCount(1);
  if (!phone) await expect(entry).toHaveAttribute('aria-current', 'page');
  await vos.check('Gesprächsliste mit Bernd');

  // The menu above the list by keyboard, "Abmelden" with Enter.
  const listMenu = await openMenuByKeyboard(page, listMenuButton(page));
  await expect(listMenu.getByRole('menuitem', { name: t('list.logout'), exact: true })).toBeFocused();
  await vos.check('Menü über der Liste offen');
  await page.keyboard.press('Enter');
  await expect(page.getByRole('heading', { level: 1, name: t('session.signedOutTitle') })).toBeVisible();
  await expect(page.getByText(t('session.signedOutText'), { exact: true })).toBeVisible();
  await expect(page.getByRole('link', { name: t('session.signInAgain'), exact: true })).toBeVisible();
  await vos.check('Abgemeldet');
});
