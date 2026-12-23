import { expect, test } from '../../src/check.ts';
import { texts } from '../../src/i18n.ts';

// Verwaltung → Module, the filter by origin above "Installiert" and
// "Hinzufügen": modules of VereinOS and of three other publishers, one
// with a long short name, so the chips have to wrap at 360 px instead of
// scrolling sideways. The core of --core runs without vos-supervisor, so
// the test plays the core like module-aktionen.spec.ts: page.route
// answers the overview, the catalog and the jobs. Only reading: no
// exception for the phone is needed. The real CSP of the core page applies.
const t = texts('app');

const LONG = 'landesverband-der-imker-sachsen';

const installed = (id: string, de: string, en: string, origin: 'project' | 'publisher') => ({
  id,
  name: { de, en },
  version: '2026.11.0',
  managed: true,
  origin,
  installed_at: '2026-11-23T10:00:00Z',
  state: 'running',
  sign_in: false,
  disturbed: false,
  resources: { memory_limit_mb: 128, cpu_limit: 0.5, memory_used_bytes: 40 * 1024 * 1024, cpu_percent: 0.4 },
  update: '',
});
const entry = (id: string, de: string, en: string, publisher: string, isInstalled: boolean) => ({
  id,
  name: { de, en },
  version: '2026.11.0',
  database: '',
  egress: false,
  ingress: false,
  resources: { memory_mb: 128, cpu: 0.5 },
  permissions: [],
  installed: isInstalled,
  publisher,
  manifest_sha256: '0'.repeat(64),
  installed_version: isInstalled ? '2026.11.0' : '',
  update_available: false,
  consent: [],
  image: `registry.example/${publisher}/${id}`,
  ingress_path: '',
  unsupported: [],
  previous: isInstalled
    ? { version: '2026.11.0', image: `registry.example/${publisher}/${id}`, egress: false, ingress_path: '', permissions: [] }
    : null,
});

const MODULES = [
  installed('imkerei', 'Imkerei', 'Beekeeping', 'project'),
  installed('acme-lager', 'Lager', 'Storage', 'publisher'),
  installed('stockkarte', 'Stockkarte', 'Hive card', 'publisher'),
  installed('lvs-wanderung', 'Wanderung', 'Moving hives', 'publisher'),
];
const CATALOG = [
  entry('imkerei', 'Imkerei', 'Beekeeping', 'vereinos', true),
  entry('acme-lager', 'Lager', 'Storage', 'acme', true),
  entry('stockkarte', 'Stockkarte', 'Hive card', 'imkerbund', true),
  entry('lvs-wanderung', 'Wanderung', 'Moving hives', LONG, true),
  entry('spenden', 'Spenden', 'Donations', 'vereinos', false),
  entry('acme-boot', 'Bootshaus', 'Boathouse', 'acme', false),
  entry('lvs-honig', 'Honigprüfung', 'Honey check', LONG, false),
];

test('Module nach Herkunft filtern', async ({ page, vos }) => {
  await page.route('**/api/v1/modules', (route) => route.fulfill({ json: { supervisor: 'ok', modules: MODULES } }));
  await page.route('**/api/v1/modules/publishers/refresh', (route) => route.fulfill({ json: { results: {} } }));
  await page.route('**/api/v1/modules/catalog', (route) => route.fulfill({ json: { modules: CATALOG } }));
  await page.route('**/api/v1/modules/jobs', (route) => route.fulfill({ json: { jobs: [] } }));

  await page.goto('/verwaltung/module');
  const group = page.getByRole('group', { name: t('modules.origin.label') });
  await expect(group.getByRole('button')).toHaveText([t('modules.origin.all'), t('modules.origin.vereinos'), 'acme', 'imkerbund', LONG]);
  await expect(group.getByRole('button', { name: t('modules.origin.all') })).toHaveAttribute('aria-pressed', 'true');
  // The row wraps: nothing in it scrolls sideways, also at 360 px.
  expect(await group.evaluate((el) => el.scrollWidth <= el.clientWidth)).toBe(true);
  await vos.check('Installiert: alle');

  await group.getByRole('button', { name: LONG }).click();
  await expect(page).toHaveURL(new RegExp(`[?]tab=installed&from=${LONG}$`));
  await expect(page.locator('article[data-module]')).toHaveCount(1);
  await expect(page.locator('[data-origin-count]')).toHaveText(t('modules.origin.shown_other', { shown: 1, count: 4 }));
  await vos.check('Installiert: ein Anbieter');

  await page.getByRole('tab', { name: new RegExp(`^${t('modules.tabs.addPlain')}`) }).click();
  await expect(page).toHaveURL(/[?]tab=add$/);
  const addGroup = page.getByRole('group', { name: t('modules.origin.label') });
  await expect(addGroup.getByRole('button')).toHaveText([t('modules.origin.all'), t('modules.origin.vereinos'), 'acme', LONG]);
  await addGroup.getByRole('button', { name: 'acme' }).click();
  await expect(page.locator('article[data-catalog]')).toHaveCount(1);
  await expect(page.locator('article[data-catalog="acme-boot"]')).toBeVisible();
  expect(await addGroup.evaluate((el) => el.scrollWidth <= el.clientWidth)).toBe(true);
  await vos.check('Hinzufügen: ein Anbieter');

  await page.goBack();
  await expect(page).toHaveURL(/[?]tab=add$/);
  await expect(page.locator('article[data-catalog]')).toHaveCount(3);
});
