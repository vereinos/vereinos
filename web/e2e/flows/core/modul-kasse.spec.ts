import type { Page } from '@playwright/test';
import { expect, test } from '../../src/check.ts';
import { texts } from '../../src/i18n.ts';
import { desktopView } from '../../src/desktop.ts';

// Booking suggestions for the cash book in the consent of a module
// (/verwaltung/module): the section "Buchungsvorschläge für die Kasse" in
// the dialog "Add module" with the names of the kinds and the note on
// personal kinds, and in the update dialog only the new kinds and those
// that become personal under "provides". The core of --core runs without
// vos-supervisor, so the test plays the core like modul-gaeste.spec.ts:
// page.route answers the overview, the catalog and the jobs. The real CSP
// of the core page applies throughout.
const t = texts('app');

const IMAGE = 'codeberg.org/oerm/vereinos-spenden';
const SINGLE = { kind: 'donations.single', name: { de: 'Einzelspende', en: 'Single donation' }, personal: true };
const DAILY = { kind: 'donations.daily', name: { de: 'Tagessumme der Spenden', en: 'Daily total of donations' }, personal: false };
const STANDING = { kind: 'donations.standing-order', name: { de: 'Dauerspende', en: 'Standing donation' }, personal: false };
const RETURN = { kind: 'donations.return', name: { de: 'Rückbuchung einer Spende', en: 'Returned donation' }, personal: true };

const catalogEntry = (installed: boolean) => ({
  id: 'spenden',
  name: { de: 'Spenden', en: 'Donations' },
  version: '2026.12.1',
  database: 'sqlite',
  egress: false,
  ingress: true,
  resources: { memory_mb: 64, cpu: 0.5 },
  permissions: ['core.members.read'],
  installed,
  publisher: 'vereinos',
  manifest_sha256: 'c'.repeat(64),
  installed_version: installed ? '2026.12.0' : '',
  update_available: installed,
  consent: installed ? ['provides'] : [],
  image: IMAGE,
  ingress_path: '/',
  unsupported: [],
  // Before: the daily total, and the standing donation not yet personal.
  previous: installed
    ? {
        version: '2026.12.0',
        image: IMAGE,
        egress: false,
        ingress_path: '/',
        permissions: ['core.members.read'],
        guest_rights: [],
        ledger: [DAILY, { ...STANDING, personal: false }],
      }
    : null,
  role_hints: [],
  guest_rights: [],
  guest_right_names: {},
  ledger: [DAILY, SINGLE, { ...STANDING, personal: true }, RETURN],
});
const spenden = {
  id: 'spenden',
  name: { de: 'Spenden', en: 'Donations' },
  version: '2026.12.0',
  managed: true,
  installed_at: '2026-11-17T09:01:00Z',
  state: 'running',
  sign_in: true,
  disturbed: false,
  resources: { memory_limit_mb: 64, cpu_limit: 0.5, memory_used_bytes: 20 * 1024 * 1024, cpu_percent: 1 },
  update: '',
};

async function playCore(page: Page, installed: boolean) {
  await page.route('**/api/v1/modules', (route) =>
    route.fulfill({ json: { supervisor: 'ok', modules: installed ? [spenden] : [] } }),
  );
  await page.route('**/api/v1/modules/publishers/refresh', (route) => route.fulfill({ json: { results: {} } }));
  await page.route('**/api/v1/modules/catalog', (route) => route.fulfill({ json: { modules: [catalogEntry(installed)] } }));
  await page.route('**/api/v1/modules/jobs', (route) => route.fulfill({ json: { jobs: [] } }));
}

test('Buchungsvorschläge beim Hinzufügen', async ({ page, vos }) => {
  await playCore(page, false);
  await page.goto('/verwaltung/module');
  await desktopView(page, 'modules', { played: true });
  await expect(page.getByRole('heading', { level: 1, name: t('modules.title') })).toBeVisible();
  // The tab "Add": one card per module of the catalog, "Add" opens its confirmation.
  await page.locator('[role="tab"][data-tab="add"]').click();
  await page.locator('button[data-add]').first().click();
  const dialog = page.getByRole('dialog');
  const section = dialog.getByRole('region', { name: t('modules.ledger.title') });
  await expect(section).toBeVisible();
  await expect(section.getByText(t('modules.ledger.intro', { module: 'Spenden' }))).toBeVisible();
  for (const k of [DAILY, SINGLE, STANDING, RETURN]) {
    await expect(section.locator(`[data-ledger-kind="${k.kind}"]`).getByText(k.name.de)).toBeVisible();
  }
  await expect(section.locator('[data-ledger-personal]')).toHaveCount(3);
  await expect(section.locator(`[data-ledger-kind="${DAILY.kind}"] [data-ledger-personal]`)).toHaveCount(0);
  await section.scrollIntoViewIfNeeded();
  await vos.check('Hinzufügen mit Buchungsvorschlägen');
});

test('Neue Buchungsvorschläge beim Update', async ({ page, vos }) => {
  await playCore(page, true);
  await page.goto('/verwaltung/module');
  await desktopView(page, 'modules', { played: true });
  await page
    .getByRole('article', { name: 'Spenden' })
    .locator('button[data-update]')
    .click();
  const dialog = page.getByRole('dialog', { name: t('modules.update.title', { name: 'Spenden' }) });
  const provides = dialog.locator('[data-change="provides"]');
  await expect(provides.getByText(t('modules.update.ledger'))).toBeVisible();
  // New kinds and the one that becomes personal; not the unchanged daily total.
  await expect(provides.locator('[data-ledger-kind]')).toHaveCount(3);
  for (const k of [SINGLE, STANDING, RETURN]) {
    await expect(provides.locator(`[data-ledger-kind="${k.kind}"]`).getByText(k.name.de)).toBeVisible();
  }
  await expect(provides.locator(`[data-ledger-kind="${DAILY.kind}"]`)).toHaveCount(0);
  await provides.scrollIntoViewIfNeeded();
  await vos.check('Update mit neuen Buchungsvorschlägen');
});
