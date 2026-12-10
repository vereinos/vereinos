import type { Page } from '@playwright/test';
import { expect, test } from '../../src/check.ts';
import { texts } from '../../src/i18n.ts';
import { desktopView } from '../../src/desktop.ts';

// The tick for postal addresses (core.register.address) in the dialogs of
// /verwaltung/module: a box of its own below the rights, and "Install" or
// "Update" wait for it. The core of --core runs without vos-supervisor, so
// the test plays the core like modul-gaeste.spec.ts with page.route; the
// real CSP of the core page applies throughout. Nothing is sent.
const t = texts('app');

const IMAGE = 'codeberg.org/oerm/vereinos-spenden';

const catalogEntry = (installed: boolean) => ({
  id: 'spenden',
  name: { de: 'Spenden', en: 'Donations' },
  version: '2026.11.9',
  database: 'sqlite',
  egress: false,
  ingress: true,
  resources: { memory_mb: 64, cpu: 0.5 },
  permissions: ['core.register.read', 'core.register.address'],
  installed,
  publisher: 'vereinos',
  manifest_sha256: 'c'.repeat(64),
  installed_version: installed ? '2026.11.8' : '',
  update_available: installed,
  consent: installed ? ['permissions'] : [],
  address_consented: false,
  image: IMAGE,
  ingress_path: '/',
  unsupported: [],
  previous: installed
    ? { version: '2026.11.8', image: IMAGE, egress: false, ingress_path: '/', permissions: ['core.register.read'], guest_rights: [] }
    : null,
  role_hints: [],
  guest_rights: [],
  guest_right_names: {},
});
const spenden = {
  id: 'spenden',
  name: { de: 'Spenden', en: 'Donations' },
  version: '2026.11.8',
  managed: true,
  installed_at: '2026-11-20T09:01:00Z',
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

test('Anschriften beim Hinzufügen', async ({ page, vos }) => {
  await playCore(page, false);
  await page.goto('/verwaltung/module');
  await desktopView(page, 'modules', { played: true });
  // The tab "Add": one card per module of the catalog, "Add" opens its confirmation.
  await page.locator('[role="tab"][data-tab="add"]').click();
  await page.locator('button[data-add]').first().click();
  const dialog = page.getByRole('dialog');
  const box = dialog.locator('[data-address-consent]');
  await expect(box.getByText(t('modules.permissions.core_register_address'))).toBeVisible();
  const check = box.getByRole('checkbox', { name: t('modules.addDialog.addressConsent') });
  await expect(check).not.toBeChecked();
  // The first step of the assistant: "Next" waits for the tick, with the reason.
  const next = dialog.locator('button[data-wizard-next]');
  await expect(next).toHaveAttribute('aria-disabled', 'true');
  await expect(dialog.locator('[data-address-consent-waiting]')).toHaveText(t('modules.addDialog.addressConsentNeeded'));
  await box.scrollIntoViewIfNeeded();
  await vos.check('Hinzufügen ohne Häkchen');
  await check.check();
  await expect(next).not.toHaveAttribute('aria-disabled');
  await vos.check('Hinzufügen mit Häkchen');
});

test('Anschriften beim Update', async ({ page, vos }) => {
  await playCore(page, true);
  await page.goto('/verwaltung/module');
  await desktopView(page, 'modules', { played: true });
  await page
    .getByRole('article', { name: 'Spenden' })
    .locator('button[data-update]')
    .click();
  const dialog = page.getByRole('dialog', { name: t('modules.update.title', { name: 'Spenden' }) });
  const box = dialog.locator('[data-address-consent]');
  await expect(box.getByText(t('modules.permissions.core_register_address'))).toBeVisible();
  const submit = dialog.locator('[data-update-submit]');
  await expect(submit).toHaveAttribute('aria-disabled', 'true');
  await box.getByRole('checkbox', { name: t('modules.addDialog.addressConsent') }).check();
  await expect(submit).not.toHaveAttribute('aria-disabled');
  await box.scrollIntoViewIfNeeded();
  await vos.check('Update mit Häkchen');
});

test('Anschriften beim Einrichten', async ({ page, vos }) => {
  // After a move: installed, without sign-in and without consent.
  const entry = {
    ...catalogEntry(true),
    version: '2026.11.8',
    update_available: false,
    consent: [],
    previous: { version: '2026.11.8', image: IMAGE, egress: false, ingress_path: '/', permissions: catalogEntry(true).permissions, guest_rights: [] },
  };
  await page.route('**/api/v1/modules', (route) =>
    route.fulfill({ json: { supervisor: 'ok', modules: [{ ...spenden, sign_in: false }] } }),
  );
  await page.route('**/api/v1/modules/publishers/refresh', (route) => route.fulfill({ json: { results: {} } }));
  await page.route('**/api/v1/modules/catalog', (route) => route.fulfill({ json: { modules: [entry] } }));
  await page.route('**/api/v1/modules/jobs', (route) => route.fulfill({ json: { jobs: [] } }));
  await page.goto('/verwaltung/module');
  await desktopView(page, 'modules', { played: true });
  const card = page.getByRole('article', { name: 'Spenden' });
  const box = card.locator('[data-address-consent]');
  await expect(box.getByText(t('modules.permissions.core_register_address'))).toBeVisible();
  const setUp = card.locator('[data-set-up]');
  await expect(setUp).toHaveAttribute('aria-disabled', 'true');
  await expect(card.locator('[data-address-consent-waiting]')).toHaveText(t('modules.addDialog.addressConsentNeeded'));
  // The card at the top: half under the fixed app bar, the buttons of the
  // page head would count as too small targets (axe), an artefact of scrolling.
  await card.evaluate((e) => e.scrollIntoView({ block: 'start' }));
  await expect(box).toBeInViewport();
  await vos.check('Einrichten ohne Häkchen');
  await box.getByRole('checkbox', { name: t('modules.addDialog.addressConsent') }).check();
  await expect(setUp).not.toHaveAttribute('aria-disabled');
  await vos.check('Einrichten mit Häkchen');
});
