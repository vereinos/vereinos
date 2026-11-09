import { expect, test } from '../../src/check.ts';
import { texts } from '../../src/i18n.ts';

// Alerts on this device (web push): the consent dialog, first as when
// turning it on, then as when asked again after a new version of the text.
// Nothing is subscribed: the flow only opens and closes the dialog. For the
// second one the list answers with this device as one that consented to an
// older version (the browser in the runner reaches no push service). The
// headless browser of the runner denies notifications for good, even with
// grantPermissions, so the flow lets the page see "not decided yet".
const t = texts('app');
const DEVICE = '00000000-0000-4000-8000-0000000000aa';

test('Mitteilungen', async ({ page, vos }) => {
  await page.addInitScript(() => Object.defineProperty(Notification, 'permission', { get: () => 'default' }));
  await page.goto('/einstellungen/benachrichtigungen');
  await expect(page.getByRole('heading', { level: 2, name: t('notifications.push.title') })).toBeVisible();
  await page.getByRole('button', { name: t('notifications.push.enable') }).click();
  let dialog = page.getByRole('dialog', { name: t('notifications.push.dialog.title') });
  await expect(dialog).toBeVisible();
  const allow = dialog.getByRole('button', { name: t('notifications.push.dialog.allow') });
  const consent = t('notifications.push.dialog.consent', { button: t('notifications.push.dialog.allow') });
  await expect(allow).toHaveAccessibleDescription(new RegExp(consent.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')));
  await vos.check('Dialog Mitteilungen');
  await page.keyboard.press('Escape');
  await expect(dialog).toBeHidden();

  await page.route('**/api/v1/notifications/push/devices', (route) =>
    route.request().method() === 'GET'
      ? route.fulfill({
          json: { devices: [{ id: DEVICE, label: 'Chrome auf Linux', createdAt: '2026-10-20T08:00:00Z', consentAt: '2026-10-20T08:00:00Z', consentCurrent: false }] },
        })
      : route.continue(),
  );
  await page.evaluate((id) => window.localStorage.setItem('vereinos.pushDevice', id), DEVICE);
  await page.reload();
  const item = page.getByRole('listitem').filter({ hasText: 'Chrome auf Linux' });
  await expect(item).toContainText(t('notifications.push.consentNeeded'));
  await item.getByRole('button', { name: t('notifications.push.consentAgain') }).click();
  dialog = page.getByRole('dialog', { name: t('notifications.push.dialog.title') });
  await expect(dialog).toContainText(t('notifications.push.dialog.renewIntro'));
  await vos.check('Dialog Mitteilungen erneut');
  await page.keyboard.press('Escape');
  await expect(dialog).toBeHidden();
  await page.evaluate(() => window.localStorage.removeItem('vereinos.pushDevice'));
});
