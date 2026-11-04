import type { Locator, Page, TestInfo } from '@playwright/test';
import { expect, type Vos } from '../../src/check.ts';
import { texts } from '../../src/i18n.ts';

/** Texts of the chat surface and of the top bar. */
export const t = texts('chat');
export const bar = texts('topbar');

/** The partner of the direct conversation, from the member directory of the test core. */
export const PARTNER = 'Bernd Bienenfreund';

/** The own person of the test core, who never shows up as a partner. */
export const SELF = 'Anna Imkerin';

/**
 * A message unique per flow and project: all four projects are Anna and
 * share the one conversation with Bernd, so each looks for its own only.
 */
export function message(info: TestInfo, flow: string): string {
  return `Hallo ${flow} ${info.project.name}`;
}

/**
 * Signs the test person in (the test core asks nothing) and checks the
 * list of conversations with the top bar, where the flows begin.
 */
export async function signIn(page: Page, vos: Vos): Promise<void> {
  await page.goto('/login');
  await expect(page.getByRole('heading', { level: 1, name: t('list.title') })).toBeVisible();
  await expect(page.getByRole('button', { name: bar('apps') })).toBeVisible();
  await vos.check('Angemeldet, Gesprächsliste mit Leiste');
}

/** The ⋮ above the list ("Weitere Optionen"). */
export function listMenuButton(page: Page): Locator {
  return page.getByRole('button', { name: t('list.menu'), exact: true });
}

/** The ⋮ in the head of a conversation ("Optionen zum Gespräch"). */
export function conversationMenuButton(page: Page): Locator {
  return page.getByRole('button', { name: t('history.menu'), exact: true });
}

/** The open menu of the ⋮ button (role menu, components/menu.tsx). */
export function openMenu(page: Page): Locator {
  return page.getByRole('menu');
}

/**
 * Opens the menu of button with the keyboard only (WAI-ARIA APG "Menu
 * Button"): focus on the button, Enter opens, the focus is on the first
 * entry.
 */
export async function openMenuByKeyboard(page: Page, button: Locator): Promise<Locator> {
  await button.focus();
  await expect(button).toBeFocused();
  await expect(button).toHaveAttribute('aria-expanded', 'false');
  await page.keyboard.press('Enter');
  const menu = openMenu(page);
  await expect(menu).toBeVisible();
  await expect(button).toHaveAttribute('aria-expanded', 'true');
  await expect(menu.getByRole('menuitem').first()).toBeFocused();
  return menu;
}
