import type { Locator, Page } from '@playwright/test';
import { expect, test } from '../../src/check.ts';
import { ADMIN, api } from '../../src/core.ts';
import { desktopView } from '../../src/desktop.ts';
import { texts } from '../../src/i18n.ts';

// Tooltips on buttons (spec knoepfe-kurzhilfe, stages a to c): hover over an icon
// button, keyboard focus on a button with consequences, Escape in a dialog
// and the tooltip inside the viewport at 360 px. Reads only: no button is
// pressed that changes anything.
const t = texts('app');

/** The tooltip right after a button. */
const tooltipOf = (button: Locator) => button.locator('xpath=following-sibling::*[@role="tooltip"][1]');

/** Presses Tab until target has the focus; the keyboard, not focus(), so the ring and the tooltip show. */
async function tabTo(page: Page, target: Locator, max = 20) {
  for (let i = 0; i < max; i++) {
    await page.keyboard.press('Tab');
    if (await target.evaluate((el) => el === document.activeElement)) return;
  }
  throw new Error('target not reached with Tab');
}

/** Whether the box of the tooltip lies wholly in the viewport. */
async function expectInViewport(page: Page, tip: Locator) {
  const box = await tip.boundingBox();
  const size = page.viewportSize();
  expect(box && size).toBeTruthy();
  expect(box!.x).toBeGreaterThanOrEqual(0);
  expect(box!.y).toBeGreaterThanOrEqual(0);
  expect(box!.x + box!.width).toBeLessThanOrEqual(size!.width);
  expect(box!.y + box!.height).toBeLessThanOrEqual(size!.height);
}

test('Kurzhilfe', async ({ page, vos }) => {
  // The icon button of the groups page: the pointer rests on it, the tooltip shows its name.
  await page.goto('/verwaltung/gruppen');
  await expect(page.getByRole('heading', { level: 1, name: t('groups.title') })).toBeVisible();
  const menu = page.getByRole('button', { name: t('groups.pageMenu') });
  await menu.hover();
  const menuTip = tooltipOf(menu);
  await expect(menuTip).toBeVisible();
  await expect(menuTip).toHaveText(t('groups.pageMenu'));
  await expect(menuTip).toHaveAttribute('aria-hidden', 'true');
  // At the right edge of a 360 px screen it moves left, inside the viewport.
  await expectInViewport(page, menuTip);
  await vos.check('Kurzhilfe am Symbolknopf');
  await page.mouse.move(0, 0);
  await expect(menuTip).toBeHidden();

  // The own person page: Tab to "Sperren" shows the tooltip. The own account
  // cannot be locked, so it says why, the same text as its description.
  const { accounts } = (await api(page, 'GET', '/api/v1/accounts')) as { accounts: { display_name: string; member_id: string | null }[] };
  const member = accounts.find((a) => a.display_name === ADMIN && a.member_id)?.member_id;
  if (!member) throw new Error('set-up incomplete: administrator member missing');
  await page.goto(`/verwaltung/personen/${member}`);
  await desktopView(page, 'accounts');
  const more = page.locator('[data-person-access] [data-more-actions]');
  await more.locator('summary').click();
  const lock = more.getByRole('button', { name: t('accounts.actions.lockLabel', { name: ADMIN }) });
  await expect(lock).toBeVisible();
  await more.locator('summary').focus();
  await tabTo(page, lock);
  const lockTip = tooltipOf(lock);
  await expect(lockTip).toBeVisible();
  await expect(lockTip).toHaveText(t('accounts.reason.self'));
  await expect(lock).toHaveAccessibleDescription(t('accounts.reason.self'));
  await expectInViewport(page, lockTip);
  await page.keyboard.press('Escape');
  await expect(lockTip).toBeHidden();
  await expect(lock).toBeFocused();

  // Stage b, the own security page. The administrator has one passkey: its
  // blocked remove button shows the reason on hover.
  await page.goto('/konto/sicherheit');
  const passkeys = page.getByRole('region', { name: t('auth.security.passkeys.title') });
  const removeKey = passkeys.getByRole('button').filter({ hasText: t('auth.security.passkeys.remove') });
  await expect(removeKey).toHaveCount(1);
  await expect(removeKey).toHaveAttribute('aria-disabled', 'true');
  await removeKey.hover();
  await expect(tooltipOf(removeKey)).toBeVisible();
  await expect(tooltipOf(removeKey)).toHaveText(t('auth.security.passkeys.lastReason'));
  await expectInViewport(page, tooltipOf(removeKey));
  await page.mouse.move(0, 0);
  await expect(tooltipOf(removeKey)).toBeHidden();
  // Back from the help link with the keyboard to "Sign out everywhere": the
  // tooltip describes the button.
  const devices = page.getByRole('region', { name: t('auth.security.devices.title') });
  const everywhere = devices.getByRole('button', { name: t('auth.security.devices.signOutEverywhere') });
  await devices.locator('a').last().focus();
  await page.keyboard.press('Shift+Tab');
  await expect(everywhere).toBeFocused();
  await expect(tooltipOf(everywhere)).toBeVisible();
  await expect(everywhere).toHaveAccessibleDescription(t('hint.security.signOutEverywhere'));
  await expectInViewport(page, tooltipOf(everywhere));
  await page.keyboard.press('Escape');
  await expect(tooltipOf(everywhere)).toBeHidden();

  // In a dialog the first Escape closes the tooltip of an arrow, the second the dialog.
  await page.goto('/');
  const customize = page.getByRole('button', { name: t('desk.tiles.customize') });
  await customize.focus();
  await page.keyboard.press('Enter');
  const dialog = page.getByRole('dialog', { name: t('desk.tiles.customize') });
  await expect(dialog).toBeVisible();
  const arrow = dialog.locator('[data-move="up"]').first();
  await tabTo(page, arrow);
  const arrowTip = tooltipOf(arrow);
  await expect(arrowTip).toBeVisible();
  await expectInViewport(page, arrowTip);
  await vos.check('Kurzhilfe im Dialog');
  await page.keyboard.press('Escape');
  await expect(arrowTip).toBeHidden();
  await expect(dialog).toBeVisible();
  await expect(arrow).toBeFocused();
  // Opened by the pointer, with the focus elsewhere: Escape still closes only the tooltip.
  const down = dialog.locator('[data-move="down"]').first();
  await down.hover();
  await expect(tooltipOf(down)).toBeVisible();
  await page.keyboard.press('Escape');
  await expect(tooltipOf(down)).toBeHidden();
  await expect(dialog).toBeVisible();
  await page.keyboard.press('Escape');
  await expect(dialog).toBeHidden();

  // Stage c, the page of a module. The core of --core runs without
  // vos-supervisor, so page.route plays the overview as in
  // module-aktionen.spec.ts: a stopped module whose backup waits to be
  // restored. Start is locked and says why; "Remove" says what follows.
  await page.route('**/api/v1/modules', (route) =>
    route.fulfill({
      json: {
        supervisor: 'ok',
        modules: [
          {
            id: 'kasse',
            name: { de: 'Vereinskasse', en: 'Till' },
            version: '2026.10.1',
            managed: true,
            installed_at: '2026-10-26T09:01:00Z',
            state: 'stopped',
            sign_in: true,
            disturbed: false,
            resources: { memory_limit_mb: 256, cpu_limit: 0.5, memory_used_bytes: 0, cpu_percent: 0 },
            update: 'restore_pending',
          },
        ],
      },
    }),
  );
  await page.route('**/api/v1/modules/catalog', (route) => route.fulfill({ json: { modules: [] } }));
  await page.route('**/api/v1/modules/jobs', (route) => route.fulfill({ json: { jobs: [] } }));
  await page.route('**/api/v1/modules/publishers/refresh', (route) => route.fulfill({ json: { results: {} } }));
  await page.goto('/verwaltung/module/kasse');
  await desktopView(page, 'modules', { played: true });
  const care = page.getByRole('group', { name: t('modules.actions.label', { name: 'Vereinskasse' }) });
  const start = care.locator('[data-action="start"]');
  await expect(start).toHaveAttribute('aria-disabled', 'true');
  await start.hover();
  await expect(tooltipOf(start)).toBeVisible();
  await expect(tooltipOf(start)).toHaveText(t('modules.locked.restorePending'));
  await expectInViewport(page, tooltipOf(start));
  await page.mouse.move(0, 0);
  await expect(tooltipOf(start)).toBeHidden();
  const remove = care.locator('[data-action="remove"]');
  await start.focus();
  await tabTo(page, remove);
  await expect(tooltipOf(remove)).toBeVisible();
  await expect(remove).toHaveAccessibleDescription(t('hint.modules.remove'));
  await expectInViewport(page, tooltipOf(remove));
  await page.keyboard.press('Escape');
  await expect(tooltipOf(remove)).toBeHidden();
  await expect(remove).toBeFocused();
});
