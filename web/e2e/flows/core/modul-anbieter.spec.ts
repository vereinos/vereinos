import { expect, test } from '../../src/check.ts';
import { texts } from '../../src/i18n.ts';
import { desktopView } from '../../src/desktop.ts';

// Verwaltung → Module → Anbieter: the list (one subscribed in the browser,
// one whose last fetch failed with "Jetzt abrufen", one entered on the
// server), "Jetzt abrufen" with its result, the assistant "Anbieter hinzufügen" through its three steps to
// a failed first fetch, "Angaben korrigieren", "Später" and "Fortsetzen",
// and "Abo beenden" with the installed module and its "Entfernen". The core of --core runs
// without vos-supervisor, so the test plays the core like
// module-aktionen.spec.ts: page.route answers the overview, the catalog,
// the jobs and the publishers. The real CSP of the core page applies.
const t = texts('app');

const KEY = 'ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIAECAwQFBgcICQoLDA0ODxAREhMUFRYXGBkaGxwdHh8g';
const FINGERPRINT = 'SHA256:mKqU+0K8OhKmA8bBQi9Rz0Q5l7/g160hIP+rJYSTNj4';
const URL_ = 'https://katalog.imkerbund.example/vereinos/catalog.json';

const stock = {
  id: 'stockkarte',
  name: { de: 'Stockkarte', en: 'Hive card' },
  version: '2026.11.0',
  managed: true,
  installed_at: '2026-11-23T10:00:00Z',
  state: 'running',
  sign_in: false,
  disturbed: false,
  resources: { memory_limit_mb: 128, cpu_limit: 0.5, memory_used_bytes: 40 * 1024 * 1024, cpu_percent: 0.4 },
  update: '',
};
const imkerbund = {
  publisher: 'imkerbund',
  source: 'browser',
  url: URL_,
  fingerprint: FINGERPRINT,
  issued: '2026-12-06T00:00:00Z',
  last_fetch_at: '2026-12-07T03:12:00Z',
  last_fetch_result: 'ok',
  modules: [{ id: 'stockkarte', name: stock.name }],
};
const bienenhof = {
  ...imkerbund,
  publisher: 'bienenhof',
  url: 'https://bienenhof.example/katalog/catalog.json',
  issued: null,
  last_fetch_result: 'unreachable',
  modules: [],
};
const acme = {
  publisher: 'acme',
  source: 'server',
  url: '',
  fingerprint: 'SHA256:Zx0f9kq2Lr7mWb3NvY8tHcJ1sPdE6uGaQ4oXiK5yR2M',
  issued: null,
  last_fetch_at: null,
  last_fetch_result: '',
  modules: [],
};

test('Anbieter hinzufügen und Abo beenden', async ({ page, vos }) => {
  let added = false;
  let fetched = false;
  await page.route('**/api/v1/modules', (route) => route.fulfill({ json: { supervisor: 'ok', modules: [stock] } }));
  await page.route('**/api/v1/modules/publishers/refresh', (route) => route.fulfill({ json: { results: {} } }));
  await page.route('**/api/v1/modules/catalog', (route) => route.fulfill({ json: { modules: [] } }));
  await page.route('**/api/v1/modules/jobs', (route) => route.fulfill({ json: { jobs: [] } }));
  await page.route('**/api/v1/modules/publishers/bienenhof/fetch', (route) => {
    fetched = true;
    return route.fulfill({ json: { result: 'ok' } });
  });
  await page.route('**/api/v1/modules/publishers', (route) => {
    if (route.request().method() === 'POST') {
      added = true;
      return route.fulfill({
        status: 201,
        json: { publisher: { ...imkerbund, publisher: 'landesverband', modules: [] }, first_fetch: 'unreachable' },
      });
    }
    const extra = added ? [{ ...imkerbund, publisher: 'landesverband', modules: [] }] : [];
    const hof = fetched ? { ...bienenhof, issued: '2026-12-08T00:00:00Z', last_fetch_at: '2026-12-08T09:00:00Z', last_fetch_result: 'ok' } : bienenhof;
    return route.fulfill({ json: { publishers: [hof, imkerbund, acme, ...extra] } });
  });

  await page.goto('/verwaltung/module?tab=publishers');
  await desktopView(page, 'modules', { played: true });
  const list = page.locator('[data-publishers="ready"]');
  await expect(list).toBeVisible();
  const bund = page.getByRole('article', { name: 'imkerbund' });
  await expect(bund.locator('[data-last-fetch="ok"]')).toContainText(t('modules.publishers.result.ok'));
  await expect(page.getByRole('article', { name: 'acme' }).locator('[data-server-managed]')).toHaveText(t('modules.publishers.serverManaged'));
  const failed = page.getByRole('article', { name: 'bienenhof' });
  await expect(failed.locator('[data-fix-hint]')).toHaveText(t('modules.publishers.fixHint'));
  await expect(failed.getByRole('button', { name: t('modules.publishers.fetchNow') })).toBeVisible();
  await vos.check('Liste');

  await failed.getByRole('button', { name: t('modules.publishers.fetchNow') }).click();
  await expect(failed.locator('[data-fetch-note]')).toHaveText(t('modules.publishers.fetchedOk'));
  await expect(failed.locator('[data-last-fetch="ok"]')).toBeVisible();
  await expect(failed.locator('[data-fix-hint]')).toBeHidden();
  await vos.check('Jetzt abrufen');

  await page.getByRole('button', { name: t('modules.publishers.addButton') }).click();
  const wizard = page.getByRole('dialog', { name: t('modules.publishers.wizard.title.explain') });
  await expect(wizard.locator('[data-wizard-step="explain"]')).toBeVisible();
  await vos.check('Assistent: Erklärung');

  await wizard.getByRole('button', { name: t('modules.publishers.wizard.next') }).click();
  const details = page.getByRole('dialog', { name: t('modules.publishers.wizard.title.details') });
  await details.getByLabel(t('modules.publishers.wizard.name')).fill('landesverband');
  await details.getByLabel(t('modules.publishers.url')).fill('http://katalog.example/c.json');
  await details.getByLabel(t('modules.publishers.wizard.key')).fill('ssh-rsa AAAA');
  await details.getByRole('button', { name: t('modules.publishers.wizard.next') }).click();
  await expect(details.getByText(t('modules.publishers.wizard.problem.url.https'))).toBeVisible();
  await vos.check('Assistent: Angaben mit Fehlern');

  await details.getByLabel(t('modules.publishers.url')).fill(URL_);
  await details.getByLabel(t('modules.publishers.wizard.key')).fill(`${KEY} landesverband@example`);
  await expect(details.locator('[data-wizard-fingerprint]')).toContainText('SHA256: mKqU +0K8');
  await vos.check('Assistent: Angaben mit Fingerabdruck');

  await details.getByRole('button', { name: t('modules.publishers.wizard.next') }).click();
  const confirm = page.getByRole('dialog', { name: t('modules.publishers.wizard.title.confirm') });
  await expect(confirm.locator('[data-wizard-step="confirm"]')).toBeVisible();
  await vos.check('Assistent: Bestätigen');

  await confirm.getByRole('button', { name: t('modules.publishers.wizard.add') }).click();
  const done = page.getByRole('dialog', { name: t('modules.publishers.wizard.title.done') });
  await expect(done.locator('[data-first-fetch="unreachable"]')).toBeVisible();
  await vos.check('Assistent: erster Abruf gescheitert');
  await done.getByRole('button', { name: t('modules.publishers.wizard.correct') }).click();
  await expect(details.getByLabel(t('modules.publishers.url'))).toHaveValue(URL_);
  await details.getByRole('button', { name: t('modules.publishers.wizard.later') }).click();
  await expect(page.getByRole('article', { name: 'landesverband' })).toBeVisible();
  const resume = page.locator('[data-wizard-resume]');
  await expect(resume).toContainText(t('modules.publishers.resume.named', { publisher: 'landesverband' }));
  await vos.check('Fortsetzen');
  await resume.getByRole('button', { name: t('modules.publishers.resume.button') }).click();
  await expect(details.getByLabel(t('modules.publishers.wizard.name'))).toHaveValue('landesverband');
  await details.getByRole('button', { name: t('modules.publishers.wizard.notNow') }).click();
  await expect(resume).toBeHidden();

  await bund.getByRole('button', { name: t('modules.publishers.end.button') }).click();
  const end = page.getByRole('alertdialog', { name: t('modules.publishers.end.title', { publisher: 'imkerbund' }) });
  await expect(end.locator('[data-end-modules]')).toContainText('Stockkarte');
  await vos.check('Abo beenden');
  await end.getByRole('button', { name: t('modules.publishers.end.cancel') }).click();
  await expect(end).toBeHidden();
});
