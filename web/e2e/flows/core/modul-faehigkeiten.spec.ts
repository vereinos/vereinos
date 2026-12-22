import type { Locator, Page } from '@playwright/test';
import { expect, test } from '../../src/check.ts';
import { texts } from '../../src/i18n.ts';
import { desktopView } from '../../src/desktop.ts';

// Capabilities of a module (contract 2): the consent dialogs in the update
// (module of the project, foreign module with the tick), the hints of the
// takeover of the offline mode (running, lapsed, not from the catalog),
// the warning for a module installed by hand or of unknown origin,
// allowing and switching off in the module view, the warning of the
// update dialog for contract 2 and the emergency exit of the way back.
// The core of --core runs without vos-supervisor, so the test plays the
// core like module-update.spec.ts with page.route; all data is made up.
const t = texts('app');

const JOB_ID = '0123456789abcdef0123456789abcdef';
const SHA = 'd'.repeat(64);
const SINCE = '2026-12-20T09:00:00Z';
const UNTIL = '2026-12-27T09:02:00Z';
const GRACE_UNTIL = '2026-12-22T08:00:00Z';
const resources = { memory_limit_mb: 384, cpu_limit: 1, memory_used_bytes: 120 * 1024 * 1024, cpu_percent: 3.2 };
const none = { requested: [], granted: [], effective: [] };

const installed = (id: string, name: Record<string, string>, over: Record<string, unknown> = {}) => ({
  id,
  name,
  version: '2026.12.0',
  managed: true,
  installed_at: '2026-10-23T10:00:00Z',
  state: 'running',
  sign_in: true,
  disturbed: false,
  resources,
  update: '',
  publisher: 'vereinos',
  origin: 'project',
  too_new: false,
  capabilities: none,
  offline_hint: '',
  ...over,
});
const imkerei = (over: Record<string, unknown> = {}) => installed('imkerei', { de: 'Imkerei', en: 'Beekeeping' }, over);
const kegelbahn = (over: Record<string, unknown> = {}) =>
  installed('kegelbahn', { de: 'Kegelbahn', en: 'Bowling alley' }, { publisher: 'acme', origin: 'publisher', ...over });

/** An update to contract 2 of module id that asks for caps. */
const offer = (id: string, name: Record<string, string>, publisher: string, caps: string[]) => ({
  id,
  name,
  version: '2026.12.1',
  database: 'sqlite',
  egress: false,
  ingress: false,
  image: `ghcr.io/${publisher}/${id}`,
  ingress_path: '',
  resources: { memory_mb: 384, cpu: 1 },
  permissions: ['core.members.read'],
  installed: true,
  publisher,
  manifest_sha256: SHA,
  installed_version: '2026.12.0',
  update_available: true,
  consent: [],
  unsupported: [],
  contract: 2,
  capabilities: caps,
  capabilities_granted: [],
  previous: {
    version: '2026.12.0',
    image: `ghcr.io/${publisher}/${id}`,
    egress: false,
    ingress_path: '',
    permissions: ['core.members.read'],
    contract: 1,
    capabilities: [],
  },
});

const updateJob = (module: string) => ({
  id: JOB_ID,
  action: 'update',
  module,
  purge: false,
  state: 'running',
  code: '',
  started_at: new Date(Date.now() - 20_000).toISOString(),
  finished_at: null,
});

interface Played {
  bodies: { url: string; method: string; body: unknown }[];
}

/** Plays the core: overview() is read on every call. */
async function playCore(page: Page, overview: () => Record<string, unknown>, catalog: unknown[] = []): Promise<Played> {
  const state: Played = { bodies: [] };
  let started = '';
  await page.route('**/api/v1/modules', (route) => route.fulfill({ json: overview() }));
  await page.route('**/api/v1/modules/publishers/refresh', (route) => route.fulfill({ json: { results: {} } }));
  await page.route('**/api/v1/modules/catalog', (route) => route.fulfill({ json: { modules: catalog } }));
  await page.route('**/api/v1/modules/jobs', (route) => route.fulfill({ json: { jobs: started ? [updateJob(started)] : [] } }));
  await page.route(/\/api\/v1\/modules\/[a-z]+\/update$/, (route) => {
    const module = new URL(route.request().url()).pathname.split('/')[4] ?? '';
    state.bodies.push({ url: route.request().url(), method: 'POST', body: route.request().postDataJSON() });
    started = module;
    return route.fulfill({ status: 202, json: { job: updateJob(module) } });
  });
  await page.route(/\/api\/v1\/modules\/[a-z]+\/capabilities\/[a-z]+$/, (route) => {
    state.bodies.push({ url: route.request().url(), method: route.request().method(), body: route.request().postDataJSON() });
    return route.fulfill({ status: 204 });
  });
  return state;
}

const card = (page: Page, name: string) => page.getByRole('article', { name });
const consent = (page: Page, title: string) => page.getByRole('alertdialog', { name: title });
/** The text of the consent dialog, paragraph by paragraph. */
const expectText = (ask: Locator, text: string) => expect(ask.locator('[data-capability-text] p')).toHaveText(text.split('\n\n'));

test('Aktualisieren auf Vertrag 2 mit Offline-Betrieb (Projektmodul)', async ({ page, vos }) => {
  const core = await playCore(page, () => ({ supervisor: 'ok', modules: [imkerei()] }), [offer('imkerei', { de: 'Imkerei', en: 'Beekeeping' }, 'vereinos', ['offline'])]);
  await page.goto('/verwaltung/module');
  await desktopView(page, 'modules', { played: true });
  await card(page, 'Imkerei').locator('button[data-update]').click();
  const dialog = page.getByRole('dialog', { name: t('modules.update.title', { name: 'Imkerei' }) });
  await expect(dialog).toBeVisible();
  const warning = dialog.locator('[data-contract-warning]');
  await expect(warning).toContainText(t('modules.update.noWayBack'));
  await expect(warning).toContainText(t('modules.update.emergencyExit'));
  await expect(warning.getByRole('link', { name: t('modules.rollback.help') })).toHaveAttribute('href', /\/hilfe\/module#vorige-version$/);
  // The second paragraph starts under the text beside the icon, not under the icon.
  const textLeft = await warning.getByText(t('modules.update.noWayBack')).evaluate((el) => el.getBoundingClientRect().left);
  const exitLeft = await warning.locator('[data-emergency-exit]').evaluate((el) => {
    const r = document.createRange();
    r.selectNodeContents(el);
    return r.getClientRects()[0]?.left ?? Number.NaN;
  });
  expect(Math.abs(exitLeft - textLeft)).toBeLessThanOrEqual(2);
  await warning.scrollIntoViewIfNeeded();
  await vos.check('Modul aktualisieren mit Vertrag 2');

  await dialog.locator('button[data-update-submit]').click();
  const ask = consent(page, t('modules.capabilities.offline.projectTitle', { module: 'Imkerei' }));
  await expect(ask).toBeVisible();
  await expectText(ask, t('modules.capabilities.offline.projectText', { module: 'Imkerei' }));
  await expect(ask.locator('[data-capability-check]')).toHaveCount(0);
  await vos.check('Zustimmung Offline Projektmodul');

  await ask.getByRole('button', { name: t('modules.capabilities.allow'), exact: true }).click();
  await expect(ask).toBeHidden();
  await expect.poll(() => core.bodies.length).toBe(1);
  expect(core.bodies[0]?.body).toEqual({ version: '2026.12.1', manifest_sha256: SHA, publisher: 'vereinos', consent: [], capability_consent: ['offline'] });
});

test('Fremdmodul will WebAssembly: Erlauben erst mit Häkchen', async ({ page, vos }) => {
  const core = await playCore(page, () => ({ supervisor: 'ok', modules: [kegelbahn()] }), [offer('kegelbahn', { de: 'Kegelbahn', en: 'Bowling alley' }, 'acme', ['wasm'])]);
  await page.goto('/verwaltung/module');
  await desktopView(page, 'modules', { played: true });
  await card(page, 'Kegelbahn').locator('button[data-update]').click();
  const dialog = page.getByRole('dialog', { name: t('modules.update.title', { name: 'Kegelbahn' }) });
  await dialog.locator('button[data-update-submit]').click();
  const ask = consent(page, t('modules.capabilities.wasm.foreignTitle', { module: 'Kegelbahn' }));
  await expect(ask).toBeVisible();
  await expectText(ask, t('modules.capabilities.wasm.foreignText', { module: 'Kegelbahn', publisher: 'acme' }));
  const allow = ask.locator('button[data-capability-allow]');
  await expect(allow).toHaveAttribute('aria-disabled', 'true');
  await vos.check('Zustimmung WebAssembly Fremdmodul ohne Häkchen');

  await ask.getByLabel(t('modules.capabilities.wasm.foreignCheck', { publisher: 'acme' })).check();
  await expect(allow).not.toHaveAttribute('aria-disabled', 'true');
  await vos.check('Zustimmung WebAssembly Fremdmodul mit Häkchen');

  // "Do not allow" goes on with the update, without the capability.
  await ask.getByRole('button', { name: t('modules.capabilities.deny') }).click();
  await expect.poll(() => core.bodies.length).toBe(1);
  expect(core.bodies[0]?.body).toEqual({ version: '2026.12.1', manifest_sha256: SHA, publisher: 'acme', consent: [] });
});

test('Übergangsschutz läuft und ist abgelaufen', async ({ page, vos }) => {
  let expired = false;
  const offline = { requested: ['offline'], granted: [], effective: ['offline'] };
  await playCore(page, () => ({
    supervisor: 'ok',
    modules: [
      imkerei({ capabilities: expired ? { ...offline, effective: [] } : offline, offline_hint: expired ? 'lapsed' : 'grace' }),
      installed('spenden', { de: 'Spenden', en: 'Donations' }, { capabilities: expired ? { ...offline, effective: [] } : offline, offline_hint: expired ? 'lapsed' : 'grace' }),
    ],
    capability_grace: { until: GRACE_UNTIL, expired, modules: ['imkerei', 'spenden'] },
    grandfathered: [],
  }));
  await page.goto('/verwaltung/module');
  await desktopView(page, 'modules', { played: true });
  await expect(page.locator('[data-capability-grace="running"]')).toContainText('Imkerei und Spenden');
  await vos.check('Übergangsschutz läuft (Modulliste)');

  await page.goto('/verwaltung/module/imkerei');
  await expect(page.locator('[data-offline-hint="grace"]')).toBeVisible();
  await page.locator('[data-section="capabilities"]').scrollIntoViewIfNeeded();
  await vos.check('Übergangsschutz läuft (Modulansicht)');

  expired = true;
  await page.goto('/verwaltung/module');
  await expect(page.locator('[data-capability-grace="expired"]')).toContainText(t('modules.capabilities.lapsed', { module: 'Imkerei' }));
  await vos.check('Übergangsschutz abgelaufen (Modulliste)');
  await page.goto('/verwaltung/module/imkerei');
  await expect(page.locator('[data-offline-hint="lapsed"]')).toBeVisible();
  await page.locator('[data-section="capabilities"]').scrollIntoViewIfNeeded();
  await vos.check('Übergangsschutz abgelaufen (Modulansicht)');
});

test('Modulansicht: ausschalten, erlauben, von Hand installiert', async ({ page, vos }) => {
  let on = true;
  const core = await playCore(page, () => ({
    supervisor: 'ok',
    modules: [
      imkerei({ capabilities: { requested: ['offline'], granted: on ? ['offline'] : [], effective: on ? ['offline'] : [] } }),
      installed('finanzen', { de: 'Finanzen', en: 'Finances' }, { origin: 'manual', capabilities: { requested: ['offline'], granted: [], effective: [] }, offline_hint: 'not_from_catalog' }),
      installed('karte', { de: 'Karte', en: 'Map' }, { capabilities: { requested: ['wasm'], granted: [], effective: [] } }),
    ],
  }));
  await page.goto('/verwaltung/module/imkerei');
  await desktopView(page, 'modules', { played: true });
  const section = page.locator('[data-section="capabilities"]');
  await expect(section.locator('[data-capability="offline"]')).toHaveAttribute('data-capability-state', 'on');
  await section.scrollIntoViewIfNeeded();
  await vos.check('Fähigkeiten in der Modulansicht');

  await section.getByRole('button', { name: t('modules.capabilities.switchOff') }).click();
  const off = page.getByRole('dialog', { name: t('modules.capabilities.offline.offTitle', { module: 'Imkerei' }) });
  await expect(off.getByText(t('modules.capabilities.offline.offText', { module: 'Imkerei' }))).toBeVisible();
  await vos.check('Offline-Betrieb ausschalten');
  on = false;
  await off.locator('button[data-capability-off-confirm]').click();
  await expect(off).toBeHidden();
  expect(core.bodies.at(-1)).toMatchObject({ method: 'DELETE' });
  await expect(section.locator('[data-capability="offline"]')).toHaveAttribute('data-capability-state', 'off');

  // By hand: "Allow" opens the dialog for a foreign module.
  await page.goto('/verwaltung/module/finanzen');
  const hand = page.locator('[data-section="capabilities"]');
  await expect(hand.locator('[data-offline-hint="not_from_catalog"]')).toHaveText(t('modules.capabilities.installedByHand'));
  await hand.scrollIntoViewIfNeeded();
  await vos.check('Von Hand installiert');
  await hand.getByRole('button', { name: t('modules.capabilities.allow') }).click();
  const foreign = consent(page, t('modules.capabilities.offline.foreignTitle', { module: 'Finanzen' }));
  await expectText(foreign, t('modules.capabilities.offline.manualText', { module: 'Finanzen' }));
  await expect(foreign.locator('[data-capability-check]')).toBeVisible();
  await vos.check('Zustimmung Offline Fremd-Dialog');
  await foreign.locator('[data-capability-check]').check();
  await foreign.locator('button[data-capability-allow]').click();
  await expect(foreign).toBeHidden();
  expect(core.bodies.at(-1)).toMatchObject({ method: 'PUT', body: { publisher: 'vereinos', origin: 'manual' } });

  // WebAssembly of a module of the project.
  await page.goto('/verwaltung/module/karte');
  await page.locator('[data-section="capabilities"]').getByRole('button', { name: t('modules.capabilities.allow') }).click();
  const wasm = consent(page, t('modules.capabilities.wasm.projectTitle', { module: 'Karte' }));
  await expectText(wasm, t('modules.capabilities.wasm.projectText', { module: 'Karte' }));
  await vos.check('Zustimmung WebAssembly Projektmodul');
  await wasm.getByRole('button', { name: t('modules.capabilities.deny') }).click();
  await expect(wasm).toBeHidden();
});

test('Herkunft: von Hand mit fremder Kennung und unbekannt', async ({ page, vos }) => {
  const asks = { capabilities: { requested: ['offline', 'wasm'], granted: [], effective: [] } };
  const core = await playCore(page, () => ({
    supervisor: 'ok',
    modules: [
      kegelbahn({ publisher: 'vereinos', origin: 'manual', ...asks }),
      installed('spenden', { de: 'Spenden', en: 'Donations' }, { origin: 'unknown', ...asks, offline_hint: 'not_from_catalog' }),
    ],
  }));
  for (const [id, name, text] of [
    ['kegelbahn', 'Kegelbahn', 'manualText'],
    ['spenden', 'Spenden', 'unknownText'],
  ] as const) {
    await page.goto(`/verwaltung/module/${id}`);
    // The note for phones comes once per session.
    if (id === 'kegelbahn') await desktopView(page, 'modules', { played: true });
    const section = page.locator('[data-section="capabilities"]');
    if (id === 'spenden') await expect(section.locator('[data-offline-hint]')).toHaveText(t('modules.capabilities.originUnknown'));
    for (const c of ['offline', 'wasm'] as const) {
      await section.locator(`[data-capability="${c}"]`).getByRole('button', { name: t('modules.capabilities.allow') }).click();
      const ask = consent(page, t(`modules.capabilities.${c}.foreignTitle`, { module: name }));
      await expectText(ask, t(`modules.capabilities.${c}.${text}`, { module: name }));
      await expect(ask).not.toContainText('vereinos');
      const allow = ask.locator('button[data-capability-allow]');
      await expect(allow).toHaveAttribute('aria-disabled', 'true');
      await expect(ask.locator('[data-capability-waiting]')).toHaveText(t('modules.capabilities.checkNeededOrigin'));
      await vos.check(`Zustimmung ${c} ${id === 'kegelbahn' ? 'von Hand, fremde Kennung' : 'Herkunft unbekannt'}`);
      await ask.getByLabel(t(`modules.capabilities.${c}.originCheck`, { module: name })).check();
      await allow.click();
      await expect(ask).toBeHidden();
      expect(core.bodies.at(-1)).toMatchObject({ method: 'PUT', body: { publisher: 'vereinos', origin: id === 'kegelbahn' ? 'manual' : 'unknown' } });
      expect(core.bodies.at(-1)?.url).toContain(`/${id}/capabilities/${c}`);
    }
  }
});

test('Zur Vorversion zurück: Notausgang', async ({ page, vos }) => {
  await playCore(page, () => ({
    supervisor: 'ok',
    modules: [imkerei({ version: '2026.12.1', rollback: { kind: 'completed', version: '2026.12.0', with_data: true, since: SINCE, until: UNTIL } })],
  }));
  await page.goto('/verwaltung/module/imkerei');
  await desktopView(page, 'modules', { played: true });
  const previous = page.locator('[data-section="previous"]');
  await expect(previous).toContainText(t('modules.rollback.completedIntro', { version: '2026.12.0' }));
  await previous.scrollIntoViewIfNeeded();
  await vos.check('Vorige Version mit Notausgang');
  await previous.getByRole('button', { name: t('modules.rollback.action', { version: '2026.12.0' }) }).click();
  const dialog = page.getByRole('dialog', { name: t('modules.rollback.dialog.title', { name: 'Imkerei', version: '2026.12.0' }) });
  await expect(dialog.locator('[data-rollback-loss]')).toBeVisible();
  await vos.check('Dialog zur Vorversion zurück');
});
