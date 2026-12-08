import type { Page } from '@playwright/test';
import { expect, test } from '../../src/check.ts';
import { startsWith, texts } from '../../src/i18n.ts';
import { desktopView } from '../../src/desktop.ts';

// Updating a module in the module overview (/verwaltung/module): the hint
// on the card, the tab "Updates", the comparison old → new, consent, progress and outcome,
// failed jobs in everyday words, and an update that is not possible. The
// core of --core runs without vos-supervisor, so the test plays the core
// like module-aktionen.spec.ts: page.route answers the overview, the
// catalog, the jobs and the POST. The real CSP of the core page applies
// throughout. The 409 answers are wanted (vos.expectAnswer).
const t = texts('app');

const JOB_ID = '0123456789abcdef0123456789abcdef';
const SHA = 'b'.repeat(64);
const IMAGE = 'codeberg.org/oerm/vereinos-imkerei';
const resources = { memory_limit_mb: 384, cpu_limit: 1, memory_used_bytes: 120 * 1024 * 1024, cpu_percent: 3.2 };
const imkerei = (version: string) => ({
  id: 'imkerei',
  name: { de: 'Imkerei', en: 'Beekeeping' },
  version,
  managed: true,
  installed_at: '2026-10-23T10:00:00Z',
  state: 'running',
  sign_in: true,
  disturbed: false,
  resources,
  update: '',
});
const kasse = {
  id: 'kasse',
  name: { de: 'Vereinskasse', en: 'Till' },
  version: '2026.10.1',
  managed: true,
  installed_at: '2026-10-26T09:01:00Z',
  state: 'running',
  sign_in: true,
  disturbed: false,
  resources: { memory_limit_mb: 256, cpu_limit: 0.5, memory_used_bytes: 64 * 1024 * 1024, cpu_percent: 1 },
  update: '',
};
/** imkerei 2026.11.0 over the installed 2026.10.0: other rights, internet access and source. */
const imkereiOffer = (updateAvailable: boolean) => ({
  id: 'imkerei',
  name: { de: 'Imkerei', en: 'Beekeeping' },
  version: '2026.11.0',
  database: 'sqlite',
  egress: true,
  ingress: false,
  image: `${IMAGE}-neu`,
  ingress_path: '',
  resources: { memory_mb: 384, cpu: 1 },
  permissions: ['core.members.read', 'core.mail.send'],
  installed: true,
  // From another publisher: the dialog names it and warns briefly.
  publisher: 'acme',
  manifest_sha256: SHA,
  installed_version: updateAvailable ? '2026.10.0' : '2026.11.0',
  update_available: updateAvailable,
  consent: updateAvailable ? ['permissions', 'egress', 'image'] : [],
  unsupported: [],
  previous: {
    version: updateAvailable ? '2026.10.0' : '2026.11.0',
    image: updateAvailable ? IMAGE : `${IMAGE}-neu`,
    egress: !updateAvailable,
    ingress_path: '',
    permissions: updateAvailable ? ['core.members.read', 'core.ai.use'] : ['core.members.read', 'core.mail.send'],
  },
});
/** kasse 2026.11.0 needs PostgreSQL instead of SQLite: no update can do that. */
const kasseOffer = {
  id: 'kasse',
  name: { de: 'Vereinskasse', en: 'Till' },
  version: '2026.11.0',
  database: 'postgres',
  egress: false,
  ingress: false,
  image: 'codeberg.org/oerm/vereinos-kasse',
  ingress_path: '',
  resources: { memory_mb: 256, cpu: 0.5 },
  permissions: [],
  installed: true,
  publisher: 'vereinos',
  manifest_sha256: 'c'.repeat(64),
  installed_version: '2026.10.1',
  update_available: true,
  consent: ['database'],
  unsupported: ['database'],
  previous: { version: '2026.10.1', image: 'codeberg.org/oerm/vereinos-kasse', egress: false, ingress_path: '', permissions: [] },
};
const updateJob = (state: 'running' | 'succeeded' | 'failed', code = '') => ({
  id: JOB_ID,
  action: 'update',
  module: 'imkerei',
  purge: false,
  state,
  code,
  // Fresh, so the bar shows a few seconds as in real use.
  started_at: new Date(Date.now() - 20_000).toISOString(),
  finished_at: state === 'running' ? null : '2026-11-12T09:01:00Z',
});

/**
 * Plays the core for one update: end is how the job ends; until finish()
 * it runs. Returns the POST bodies and how often the catalog was read.
 */
async function playCore(page: Page, end: { state: 'succeeded' | 'failed'; code?: string }, post: () => { status: number; error?: string }) {
  const state = { started: false, finished: false, bodies: [] as unknown[], catalogReads: 0 };
  const updated = () => state.finished && end.state === 'succeeded';
  await page.route('**/api/v1/modules', (route) =>
    route.fulfill({ json: { supervisor: 'ok', modules: [imkerei(updated() ? '2026.11.0' : '2026.10.0'), kasse] } }),
  );
  await page.route('**/api/v1/modules/publishers/refresh', (route) => route.fulfill({ json: { results: {} } }));
  await page.route('**/api/v1/modules/catalog', (route) => {
    state.catalogReads++;
    return route.fulfill({ json: { modules: [imkereiOffer(!updated()), kasseOffer] } });
  });
  await page.route('**/api/v1/modules/jobs', (route) =>
    route.fulfill({
      json: { jobs: state.started ? [state.finished ? updateJob(end.state, end.code) : updateJob('running')] : [] },
    }),
  );
  await page.route('**/api/v1/modules/imkerei/update', (route) => {
    state.bodies.push(route.request().postDataJSON());
    const answer = post();
    if (answer.error) return route.fulfill({ status: answer.status, json: { error: answer.error } });
    state.started = true;
    return route.fulfill({ status: 202, json: { job: updateJob('running') } });
  });
  return state;
}

const imkereiCard = (page: Page) => page.getByRole('article', { name: 'Imkerei' });
const updateButton = (page: Page) => imkereiCard(page).locator('button[data-update]');
const dialogOf = (page: Page, name: string) => page.getByRole('dialog', { name: t('modules.update.title', { name }) });

/**
 * At 360 px a much longer label (a long translation) wraps inside its
 * button: every button of the dialog stays within the dialog and nothing
 * runs out of it. The labels are put back afterwards.
 */
async function buttonsWrapAt360(page: Page, dialog: ReturnType<typeof dialogOf>, count: number) {
  const size = page.viewportSize();
  await page.setViewportSize({ width: 360, height: 640 });
  const buttons = dialog.locator('button[data-later], button[data-not-now], button[data-update-submit], button[data-close]');
  await expect(buttons).toHaveCount(count);
  const box = (await dialog.boundingBox())!;
  const fits = await buttons.evaluateAll((list, box) => {
    return list.map((b) => {
      const label = b.textContent;
      b.textContent = 'Sehr lange Übersetzung eines Knopfes, die nicht in eine Zeile passt';
      const r = b.getBoundingClientRect();
      const ok = r.left >= box.x && r.right <= box.x + box.width && b.scrollWidth <= b.clientWidth;
      b.textContent = label;
      return ok;
    });
  }, box);
  expect(fits).toEqual(Array(count).fill(true));
  if (size) await page.setViewportSize(size);
}

test('Modul mit Zustimmung aktualisieren', async ({ page, vos }) => {
  let busy = true;
  vos.expectAnswer('/api/v1/modules/imkerei/update', 409);
  const core = await playCore(page, { state: 'succeeded' }, () => (busy ? { status: 409, error: 'catalog_differs' } : { status: 202 }));

  await page.goto('/verwaltung/module');
  await desktopView(page, 'modules', { played: true });
  await expect(page.getByRole('heading', { level: 1, name: t('modules.title') })).toBeVisible();
  await expect(imkereiCard(page).locator('[data-version]')).toHaveText(t('modules.version', { version: '2026.10.0' }));
  await expect(imkereiCard(page).getByText(t('modules.hint.update', { version: '2026.11.0' }))).toBeVisible();
  await expect(updateButton(page)).toBeVisible();
  await expect(updateButton(page)).toHaveText(t('modules.update.toUpdate'));
  // The reload of the page is an icon button that names the time of the state.
  await expect(page.locator('button[data-refresh]')).toBeVisible();
  await vos.check('Übersicht mit Update');

  // The tab "Updates" counts both offers and lists them with "View".
  const updatesTab = page.getByRole('tab', { name: t('modules.tabs.updatesCount', { n: 2 }) });
  await expect(updatesTab.locator('[data-updates-badge]')).toHaveText('2');
  await updatesTab.click();
  await expect(page).toHaveURL(/\?tab=updates$/);
  await expect(page.locator('article[data-update-item]')).toHaveCount(2);
  await expect(page.locator('article[data-update-item]').first().locator('[data-update-view]')).toHaveText(t('modules.updates.view'));
  await vos.check('Reiter Updates');
  await page.goBack();
  await expect(updateButton(page)).toBeVisible();

  await updateButton(page).click();
  const dialog = dialogOf(page, 'Imkerei');
  await expect(dialog).toBeVisible();
  await expect(dialog.getByRole('heading', { name: t('modules.update.title', { name: 'Imkerei' }) })).toBeFocused();
  await expect(dialog.getByText(t('modules.update.versions', { from: '2026.10.0', to: '2026.11.0' }))).toBeVisible();
  await expect(dialog.getByText(t('modules.update.restart', { name: 'Imkerei' }))).toBeVisible();
  await expect(dialog.locator('[data-third-party-warning]')).toContainText(t('modules.publisher.warningUpdate', { name: 'acme' }));
  await expect(dialog.locator('[data-permissions="gains"]')).toHaveText(t('modules.permissions.core_mail_send'));
  await expect(dialog.locator('[data-permissions="losses"]')).toHaveText(t('modules.permissions.core_ai_use'));
  await expect(dialog.getByText(t('modules.update.egressOn'))).toBeVisible();
  await expect(dialog.locator('[data-change="image"] code')).toHaveText([IMAGE, `${IMAGE}-neu`]);
  await expect(dialog.getByRole('link', { name: startsWith(t('modules.update.help')) })).toHaveAttribute('href', '/hilfe/module#aktualisieren');
  const submit = dialog.getByRole('button', { name: t('modules.update.submitConsent') });
  await expect(dialog.getByRole('button', { name: t('modules.update.later') })).toBeVisible();
  await expect(dialog.getByRole('button', { name: t('modules.update.notNow') })).toBeVisible();
  await vos.check('Vergleich alt und neu');

  // The catalog changed meanwhile: the dialog stays, says so and has read the catalog again.
  await submit.click();
  const error = dialog.locator('[data-update-error]');
  await expect(error).toHaveText(t('modules.errors.catalog_differs'));
  await expect(error).toBeFocused();
  await expect.poll(() => core.catalogReads).toBe(2);
  await vos.check('Katalog geändert');

  busy = false;
  await submit.click();
  await expect(dialog).toBeHidden();
  expect(core.bodies.at(-1)).toEqual({ version: '2026.11.0', manifest_sha256: SHA, publisher: 'acme', consent: ['permissions', 'egress', 'image'] });
  const progress = page.getByRole('region', { name: t('modules.job.update', { name: 'Imkerei' }) });
  await expect(progress).toBeVisible();
  await expect(progress).toBeFocused();
  await expect(updateButton(page)).toHaveAttribute('aria-disabled', 'true');
  await vos.check('Fortschritt');

  core.finished = true;
  await expect(page.getByText(t('modules.job.updated', { name: 'Imkerei' }))).toBeVisible();
  // The catalog is read again: the update is done, the hint goes.
  await expect(updateButton(page)).toHaveCount(0);
  expect(core.catalogReads).toBeGreaterThanOrEqual(3);
  await vos.check('Ergebnis');
});

test('Später, Jetzt nicht und nicht mögliches Update', async ({ page, vos }) => {
  await playCore(page, { state: 'succeeded' }, () => ({ status: 202 }));
  await page.goto('/verwaltung/module');
  await desktopView(page, 'modules', { played: true });
  await expect(updateButton(page)).toBeVisible();

  await updateButton(page).click();
  const dialog = dialogOf(page, 'Imkerei');
  await dialog.getByRole('button', { name: t('modules.update.later') }).click();
  await expect(dialog).toBeHidden();
  await expect(updateButton(page)).toBeFocused();

  await updateButton(page).click();
  await dialog.getByRole('button', { name: t('modules.update.notNow') }).click();
  await expect(dialog).toBeHidden();
  await expect(updateButton(page)).toHaveCount(0);
  const menu = imkereiCard(page).getByRole('button', { name: t('modules.menu', { name: 'Imkerei' }) });
  await expect(menu).toBeFocused();
  await menu.click();
  // The menu opens on its first item, "Details"; the update follows further down.
  await expect(page.getByRole('menuitem', { name: t('modules.menuItems.details') })).toBeFocused();
  const item = page.getByRole('menuitem', { name: t('modules.update.action', { version: '2026.11.0' }) });
  await expect(item).toBeVisible();
  await vos.check('Update im Menü');
  await item.click();
  await expect(dialog).toBeVisible();
  await buttonsWrapAt360(page, dialog, 3);
  await dialog.getByRole('button', { name: t('modules.update.later') }).click();
  await expect(dialog).toBeHidden();

  // Another database: explained, no button to start it.
  const kasseCard = page.getByRole('article', { name: 'Vereinskasse' });
  await kasseCard.locator('button[data-update]').click();
  const kasseDialog = dialogOf(page, 'Vereinskasse');
  await expect(kasseDialog.getByText(t('modules.update.unsupportedTitle'))).toBeVisible();
  await expect(kasseDialog.getByText(t('modules.update.unsupported.database'))).toBeVisible();
  await expect(kasseDialog.getByRole('button', { name: t('modules.update.submit') })).toHaveCount(0);
  await expect(kasseDialog.getByRole('button', { name: t('modules.update.submitConsent') })).toHaveCount(0);
  await expect(kasseDialog.getByRole('button', { name: t('modules.update.notNow') })).toBeVisible();
  await vos.check('Update nicht möglich');
  await buttonsWrapAt360(page, kasseDialog, 2);
  await kasseDialog.getByRole('button', { name: t('modules.update.close') }).click();
  await expect(kasseDialog).toBeHidden();
  const kasseUpdate = kasseCard.locator('button[data-update]');
  await expect(kasseUpdate).toBeVisible();

  // "Not now" puts that version aside as well: the hint leaves the card.
  await kasseUpdate.click();
  await kasseDialog.getByRole('button', { name: t('modules.update.notNow') }).click();
  await expect(kasseDialog).toBeHidden();
  await expect(kasseUpdate).toHaveCount(0);
  await expect(kasseCard.getByRole('button', { name: t('modules.menu', { name: 'Vereinskasse' }) })).toBeFocused();
});

for (const code of ['consent_required', 'not_newer', 'publisher_differs'] as const) {
  test(`Update scheitert mit ${code}`, async ({ page, vos }) => {
    const core = await playCore(page, { state: 'failed', code }, () => ({ status: 202 }));
    await page.goto('/verwaltung/module');
    await desktopView(page, 'modules', { played: true });
    await updateButton(page).click();
    await dialogOf(page, 'Imkerei').getByRole('button', { name: t('modules.update.submitConsent') }).click();
    await expect(page.getByRole('region', { name: t('modules.job.update', { name: 'Imkerei' }) })).toBeVisible();
    core.finished = true;
    const text = t('modules.job.updateFailed', { name: 'Imkerei', reason: t(`modules.jobCodes.${code}`) });
    // The first paragraph: publisher_differs adds a link to the help below it.
    await expect(page.locator('[data-outcome="failed"] p').first()).toHaveText(text);
    // The installed version stays and the update is offered again.
    await expect(updateButton(page)).toBeVisible();
    // At the scroll position after the job the fixed bar covers the menu of
    // the card (axe target-size), an artefact of scrolling, not of the page.
    await page.evaluate(() => window.scrollTo(0, 0));
    await vos.check(`Fehlgeschlagen ${code}`);
  });
}
