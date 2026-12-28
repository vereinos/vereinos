import { expect, test } from '../../src/check.ts';
import { texts } from '../../src/i18n.ts';

// Hints that say what to do next: the tile of the setup wizard once the
// club is set up, a module that needs a newer VereinOS, where guests come
// from, and the help pages they lead to. The core of --core has no
// supervisor and its wizard may be open, so page.route answers those two;
// the help comes from the real core. Reads only.
const t = texts('app');

const imkerei = {
  id: 'imkerei',
  name: { de: 'Imkerei', en: 'Beekeeping' },
  version: '2026.12.1',
  managed: true,
  publisher: 'vereinos',
  installed_at: '2026-10-23T10:00:00Z',
  state: 'running',
  sign_in: true,
  disturbed: false,
  resources: { memory_limit_mb: 384, cpu_limit: 1, memory_used_bytes: 120 * 1024 * 1024, cpu_percent: 3.2 },
  update: '',
};

test('Kachel des Einrichtungsassistenten', async ({ page, vos }) => {
  let state = 'open';
  await page.route('**/api/v1/club/wizard', (route) => route.fulfill({ json: { state, step: 0 } }));
  const tile = page.locator('main a[href="/verwaltung/verein/einrichten"]');
  await page.goto('/verwaltung/verein');
  await expect(tile).toContainText(t('clubWizard.menu'));
  await vos.check('Vor der Einrichtung');

  state = 'done';
  await page.reload();
  await expect(tile).toContainText(t('admin.club.change'));
  await expect(tile).toContainText(t('admin.club.changeHint'));
  await vos.check('Nach der Einrichtung');
  await tile.focus();
  await page.keyboard.press('Enter');
  await expect(page).toHaveURL(/\/verwaltung\/verein\/einrichten$/);
  await expect(page.getByRole('heading', { level: 1 })).toBeFocused();
});

test('Modul braucht neuere Version', async ({ page, vos }) => {
  await page.route('**/api/v1/modules', (route) => route.fulfill({ json: { supervisor: 'ok', modules: [imkerei] } }));
  await page.route('**/api/v1/modules/publishers/refresh', (route) => route.fulfill({ json: { results: {} } }));
  await page.route('**/api/v1/modules/jobs', (route) => route.fulfill({ json: { jobs: [] } }));
  await page.route('**/api/v1/modules/catalog', (route) =>
    route.fulfill({ json: { modules: [], too_new: [{ id: 'imkerei', version: '2027.4.0', publisher: 'vereinos' }] } }),
  );
  const help = '/hilfe/kern-update#einzelner-server';
  await page.goto('/verwaltung/module?tab=add');
  await expect(page.locator(`[data-too-new-list] a[href="${help}"]`)).toBeVisible();
  await expect(page.locator('[data-too-new="imkerei"]')).toContainText('Imkerei 2027.4.0');
  await vos.check('Hinzufügen');
  await page.goto('/verwaltung/module?tab=updates');
  const row = page.locator('[data-update-too-new="imkerei"]');
  await expect(row).toContainText(t('modules.updates.tooNew', { name: 'Imkerei', version: '2027.4.0' }));
  await expect(page.locator(`main a[href="${help}"]`)).toHaveCount(1);
  await expect(page.locator('[data-updates-none]')).toHaveCount(0);
  await vos.check('Updates');
  await page.goto(help);
  await expect(page.locator('#einzelner-server')).toBeInViewport();
  await vos.check('Hilfe zum Update');
});

test('Gäste, Helfer und Terminal', async ({ page, vos }) => {
  await page.goto('/verwaltung/konten');
  await expect(page.getByText(t('accounts.list.intro'))).toBeVisible();
  await vos.check('Weitere Zugänge');
  for (const [path, name] of [
    ['/hilfe/gaeste#erlauben', 'Hilfe Einladen erlauben'],
    ['/hilfe/imkerei-helfer', 'Hilfe Helfer in der Imkerei'],
    ['/hilfe/terminal', 'Hilfe Terminal'],
  ] as const) {
    await page.goto(path);
    await expect(page.getByRole('heading', { level: 1 })).toBeVisible();
    await vos.check(name);
  }
  await page.goto('/verwaltung/terminal');
  await expect(page.locator('main a[href="/hilfe/terminal"]')).toBeVisible();
  await vos.check('Terminal');
});
