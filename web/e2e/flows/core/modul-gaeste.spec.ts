import type { Page } from '@playwright/test';
import { expect, test } from '../../src/check.ts';
import { texts } from '../../src/i18n.ts';
import { desktopView } from '../../src/desktop.ts';

// Guest rights in the consent of a module (/verwaltung/module): the
// section "Gäste" in the dialog "Add module" with the names of the guest
// rights and the text of core.helpers.read, and in the update dialog the
// new guest rights under "provides". The core of --core runs without
// vos-supervisor, so the test plays the core like modul-rollen.spec.ts:
// page.route answers the overview, the catalog and the jobs. The real CSP
// of the core page applies throughout.
const t = texts('app');

const IMAGE = 'codeberg.org/oerm/vereinos-imkerei';
const GUEST_NAMES = {
  'imkerei.helfen': { de: 'Bei freigegebenen Völkern mithelfen und Durchsichten eintragen', en: 'Help with shared hives and record inspections' },
};
const PERMISSIONS = ['core.members.read', 'core.helpers.read'];

const catalogEntry = (installed: boolean) => ({
  id: 'imkerei',
  name: { de: 'Imkerei', en: 'Beekeeping' },
  version: '2026.11.8',
  database: 'sqlite',
  egress: false,
  ingress: true,
  resources: { memory_mb: 64, cpu: 0.5 },
  permissions: PERMISSIONS,
  installed,
  publisher: 'vereinos',
  manifest_sha256: 'b'.repeat(64),
  installed_version: installed ? '2026.11.7' : '',
  update_available: installed,
  consent: installed ? ['permissions', 'provides'] : [],
  image: IMAGE,
  ingress_path: '/',
  unsupported: [],
  previous: installed
    ? { version: '2026.11.7', image: IMAGE, egress: false, ingress_path: '/', permissions: ['core.members.read'], guest_rights: [] }
    : null,
  role_hints: [],
  guest_rights: ['imkerei.helfen', 'imkerei.ohne-namen'],
  guest_right_names: GUEST_NAMES,
});
const imkerei = {
  id: 'imkerei',
  name: { de: 'Imkerei', en: 'Beekeeping' },
  version: '2026.11.7',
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
    route.fulfill({ json: { supervisor: 'ok', modules: installed ? [imkerei] : [] } }),
  );
  await page.route('**/api/v1/modules/publishers/refresh', (route) => route.fulfill({ json: { results: {} } }));
  await page.route('**/api/v1/modules/catalog', (route) => route.fulfill({ json: { modules: [catalogEntry(installed)] } }));
  await page.route('**/api/v1/modules/jobs', (route) => route.fulfill({ json: { jobs: [] } }));
}

test('Gast-Rechte beim Hinzufügen', async ({ page, vos }) => {
  await playCore(page, false);
  await page.goto('/verwaltung/module');
  await desktopView(page, 'modules', { played: true });
  await expect(page.getByRole('heading', { level: 1, name: t('modules.title') })).toBeVisible();
  // The tab "Add": one card per module of the catalog, "Add" opens its confirmation.
  await page.locator('[role="tab"][data-tab="add"]').click();
  await page.locator('button[data-add]').first().click();
  const dialog = page.getByRole('dialog');
  await expect(dialog.getByText(t('modules.permissions.core_helpers_read'))).toBeVisible();
  const section = dialog.getByRole('region', { name: t('modules.guestRights.title') });
  await expect(section).toBeVisible();
  await expect(section.getByText(t('modules.guestRights.intro'))).toBeVisible();
  await expect(section.getByText(GUEST_NAMES['imkerei.helfen'].de)).toBeVisible();
  // A right without a name: by what it is, its ID only under "Details" elsewhere in the dialog.
  await expect(section.getByText(t('modules.wizard.otherRight'), { exact: true })).toBeVisible();
  await expect(section.getByText('imkerei.ohne-namen')).toHaveCount(0);
  await section.scrollIntoViewIfNeeded();
  await vos.check('Hinzufügen mit Gast-Rechten');
});

test('Neue Gast-Rechte beim Update', async ({ page, vos }) => {
  await playCore(page, true);
  await page.goto('/verwaltung/module');
  await desktopView(page, 'modules', { played: true });
  await page
    .getByRole('article', { name: 'Imkerei' })
    .locator('button[data-update]')
    .click();
  const dialog = page.getByRole('dialog', { name: t('modules.update.title', { name: 'Imkerei' }) });
  const provides = dialog.locator('[data-change="provides"]');
  await expect(provides.getByText(t('modules.update.guestRights'))).toBeVisible();
  await expect(provides.getByText(GUEST_NAMES['imkerei.helfen'].de)).toBeVisible();
  await expect(dialog.locator('[data-permissions="gains"]').getByText(t('modules.permissions.core_helpers_read'))).toBeVisible();
  await provides.scrollIntoViewIfNeeded();
  await vos.check('Update mit neuen Gast-Rechten');
});
