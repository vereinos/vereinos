import { expect, test } from '../../src/check.ts';
import { startsWith, texts } from '../../src/i18n.ts';
import { desktopView } from '../../src/desktop.ts';

// Adding a module while its page waits for its certificate (tls "acme").
// The core of --core runs with tls "off" and without vos-supervisor, so
// the test plays the core with page.route like module-aktionen.spec.ts:
// the catalog says address_wait, GET …/address answers "waiting" until
// the flow lets the certificate arrive, then "ready". The real CSP of the
// core page applies throughout.
const t = texts('app');

const NAME = { de: 'Geräteausleihe', en: 'Equipment loan' };
const URL = 'http://ausleihe-q8z3k1wd.localhost:8300/';
const JOB_ID = 'fedcba9876543210fedcba9876543210';
const resources = { memory_limit_mb: 256, cpu_limit: 0.5, memory_used_bytes: 60 * 1024 * 1024, cpu_percent: 1.2 };

const entry = (installed: boolean) => ({
  id: 'ausleihe',
  name: NAME,
  version: '2026.12.0',
  database: 'sqlite',
  egress: false,
  ingress: true,
  resources: { memory_mb: 256, cpu: 0.5 },
  permissions: ['core.members.read'],
  installed,
  publisher: 'vereinos',
  manifest_sha256: '0'.repeat(64),
  installed_version: installed ? '2026.12.0' : '',
  update_available: false,
  consent: [],
  image: 'ghcr.io/vereinos/vereinos-ausleihe',
  ingress_path: '/',
  unsupported: [],
  previous: null,
  role_hints: [],
});
const ausleihe = {
  id: 'ausleihe',
  name: NAME,
  version: '2026.12.0',
  managed: true,
  installed_at: '2026-12-18T09:01:00Z',
  state: 'running',
  sign_in: true,
  url: URL,
  disturbed: false,
  resources,
  update: '',
  setup: { state: 'unknown', url: `${URL}einrichten`, allowed: true },
};
const job = (state: 'running' | 'succeeded') => ({
  id: JOB_ID,
  action: 'install',
  module: 'ausleihe',
  purge: false,
  state,
  code: '',
  started_at: new Date(Date.now() - 20_000).toISOString(),
  finished_at: state === 'running' ? null : '2026-12-18T09:01:00Z',
});

test('Modul hinzufügen, während seine Seite auf das Zertifikat wartet', async ({ page, vos }) => {
  let added = false;
  let certificate = false;
  // Every request to the page of the module, from any tab: none may come while it waits.
  const opened: string[] = [];
  page.context().on('request', (r) => {
    if (r.url().startsWith(URL)) opened.push(r.url());
  });
  await page.route('**/api/v1/modules', (route) =>
    route.fulfill({ json: { supervisor: 'ok', modules: added ? [ausleihe] : [] } }),
  );
  await page.route('**/api/v1/modules/publishers/refresh', (route) => route.fulfill({ json: { results: {} } }));
  await page.route('**/api/v1/modules/catalog', (route) =>
    route.fulfill({ json: { modules: [entry(added)], too_new: [], address_wait: true } }),
  );
  await page.route('**/api/v1/modules/jobs', (route) => route.fulfill({ json: { jobs: added ? [job('succeeded')] : [] } }));
  await page.route('**/api/v1/modules/ausleihe/install', (route) => {
    added = true;
    return route.fulfill({ status: 202, json: { job: job('running') } });
  });
  await page.route('**/api/v1/modules/ausleihe/address', (route) =>
    route.fulfill({ json: { tls: 'acme', state: certificate ? 'ready' : 'waiting' } }),
  );

  await page.goto('/verwaltung/module');
  await desktopView(page, 'modules', { played: true });
  await page.getByRole('tab', { name: startsWith(t('modules.tabs.addPlain')) }).click();
  await page.getByRole('article', { name: NAME.de }).getByRole('button', { name: t('modules.catalog.add') }).click();
  const add = page.getByRole('dialog', { name: t('modules.catalog.dialogTitle', { name: NAME.de }) });
  await add.getByRole('button', { name: t('modules.wizard.next') }).click();
  await expect(add.getByRole('heading', { name: t('modules.wizard.summary') })).toBeFocused();

  // Before "Add": the hint, "Why does this take a while?" unfolded, the help.
  const hint = add.locator('[data-wizard-address-wait]');
  await expect(hint).toContainText(t('modules.wizard.addressWait.title', { name: NAME.de }));
  const why = hint.getByRole('button', { name: t('modules.wizard.addressWait.why') });
  await expect(why).toHaveAttribute('aria-expanded', 'false');
  await why.click();
  await expect(why).toHaveAttribute('aria-expanded', 'true');
  await expect(hint.getByText(t('modules.wizard.addressWait.whyText'))).toBeVisible();
  await expect(hint.getByRole('link', { name: startsWith(t('modules.wizard.addressWait.help')) })).toHaveAttribute(
    'href',
    '/hilfe/domain#modulseite',
  );
  await vos.check('Assistent: Hinweis auf die Wartezeit');

  // After "Add": the module runs, its page waits; settings and "Open" are blocked.
  await add.locator('button[data-install]').click();
  const running = add.getByRole('heading', { name: t('modules.finish.running', { name: NAME.de }) });
  await expect(running).toBeFocused();
  await expect(add.locator('[data-address-status]')).toHaveText(t('modules.finish.address.waiting'));
  const openButton = add.locator('[data-next-open]');
  await expect(openButton).toHaveAttribute('aria-disabled', 'true');
  await expect(openButton).not.toHaveAttribute('href');
  await expect(add.locator('[data-setup-now] [data-blocked]')).toHaveAttribute('aria-disabled', 'true');
  await expect(add.locator('[data-address-locked]')).toHaveText(t('modules.finish.address.locked'));
  // Playwright counts aria-disabled as disabled: force the click a person could still make.
  await openButton.click({ force: true });
  await add.locator('[data-setup-now] [data-blocked]').click({ force: true });
  await vos.check('Abschluss: Seite wartet');

  // The certificate arrives: the next request frees both, the focus stays.
  certificate = true;
  await expect(add.getByRole('heading', { name: t('modules.finish.ready', { name: NAME.de }) })).toBeVisible({ timeout: 10_000 });
  await expect(add.locator('[data-address-status]')).toHaveText(t('modules.finish.address.ready', { name: NAME.de }));
  await expect(add.locator('[data-next-open]')).toHaveAttribute('href', URL);
  await expect(add.locator('[data-setup-now] a')).toHaveAttribute('href', `${URL}einrichten`);
  await vos.check('Abschluss: Seite bereit');
  expect(opened, 'nothing opened the page while it waited').toEqual([]);

  await add.getByRole('button', { name: t('modules.finish.later') }).click();
  await expect(add).toBeHidden();
});
