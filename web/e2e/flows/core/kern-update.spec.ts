import type { Page } from '@playwright/test';
import { expect, test, type Vos } from '../../src/check.ts';
import { texts } from '../../src/i18n.ts';
import { desktopView } from '../../src/desktop.ts';

// The core update of a transport (/verwaltung/transport, docs/stand.md,
// "Kern-Update in der Oberfläche"). The core of --core has no vos-upgrade,
// so the flows play it with page.route: a plan with the step core_update,
// the release (202), the progress with a core that does not answer while
// it restarts (503, wanted: vos.expectAnswer), then one result each: a
// rollback with log and erasures, the card on the start page of the
// administration and "Got it"; a core that does not answer for too long;
// a refusal; an update with the reload of the page. The flows with a
// simulated clock (page.clock) jump over the minutes of a restart. Nothing
// is updated.
const t = texts('app');

const PLAN_ID = 'c'.repeat(64);
const ID = '0123456789abcdef';
const FROM = '2026.11.1';
const TO = '2026.11.2';
const PATH = '/api/v1/transport/core-update';
const step0 = { kind: '', module: '', from: '', to: '', role: '', name: '', add: [] as string[], remove: [] as string[], key: '' };
const plan = {
  plan_id: PLAN_ID,
  applicable: false,
  refusal: 'core_update_required',
  steps: [
    { ...step0, kind: 'backup' },
    { ...step0, kind: 'core_update', from: FROM, to: TO },
    { ...step0, kind: 'module_update', module: 'imkerei', from: '2026.10.0', to: '2026.11.0' },
    { ...step0, kind: 'verify' },
  ],
  blockers: [],
  notes: [],
};
const LOG = [
  '2026-11-13T09:00:00Z check: signature of 2026.11.2 and 2026.11.1: ok',
  '2026-11-13T09:00:02Z snapshot: /usr/bin/runuser -u vereinos -- /usr/bin/vos-core update snapshot: exit 0',
  '2026-11-13T09:00:09Z install: /usr/bin/apt-get install -y ./vereinos_2026.11.2_amd64.deb: exit 0',
  '2026-11-13T09:00:40Z health: vos-core failed (journalctl -u vos-core)',
  '2026-11-13T09:01:10Z rollback: /usr/bin/apt-get install -y --allow-downgrades ./vereinos_2026.11.1_amd64.deb: exit 0',
  '2026-11-13T09:01:20Z rollback: restore-snapshot: exit 0, 2 erasure(s) queued again',
  '',
].join('\n');
const modulesPlan = {
  ...plan,
  applicable: true,
  refusal: '',
  steps: [{ ...step0, kind: 'backup' }, { ...step0, kind: 'module_update', module: 'imkerei', from: '2026.10.0', to: '2026.11.0' }, { ...step0, kind: 'verify' }],
};
const CODES: Record<string, string> = { rolled_back: 'core_failed', refused: 'release_unavailable', updated: '' };
const update = (outcome: string) => ({
  id: ID,
  from: FROM,
  to: TO,
  outcome,
  code: CODES[outcome] ?? '',
  step: outcome === 'rolled_back' ? 'health' : '',
  replays: outcome === 'rolled_back' ? 2 : -1,
  requested_at: '2026-11-13T08:59:50Z',
  finished_at: outcome ? '2026-11-13T09:01:30Z' : '',
  acknowledged_at: '',
});
const status = (phase: string, step = '', outcome = '') => ({
  phase,
  step,
  available: true,
  no_backup_recipients: true,
  source: 'https://github.com/vereinos/vereinos/releases/download',
  update: phase ? update(outcome) : null,
  log: outcome === 'rolled_back' ? LOG : '',
});

/** Minutes of a restart in a few real seconds; installed before the first page. */
const RESTART = '10:00';

type State = 'idle' | 'requested' | 'down' | 'health' | 'rolled_back' | 'refused' | 'updated';

/**
 * Plays plan, release, status and "Got it" of the core update: state is
 * what GET core-update answers next, asked counts those questions, acked
 * the confirmations. After a confirmed update the plan has only the modules.
 */
async function play(page: Page, vos: Vos) {
  vos.expectAnswer('/api/v1/modules/jobs', 503);
  vos.expectAnswer(PATH, 503);
  const run = { state: 'idle' as State, asked: 0, acked: [] as unknown[] };
  await page.route('**/api/v1/transport/plan', (route) =>
    route.fulfill({ json: run.state === 'updated' && run.acked.length > 0 ? modulesPlan : plan }),
  );
  await page.route(`**${PATH}`, (route) => {
    if (route.request().method() === 'POST') {
      run.state = 'requested';
      return route.fulfill({ status: 202, json: { id: ID } });
    }
    run.asked++;
    const s = run.state;
    switch (s) {
      case 'down':
        return route.fulfill({ status: 503, json: { error: 'unavailable' } });
      case 'requested':
        return route.fulfill({ json: status('requested') });
      case 'health':
        return route.fulfill({ json: status('running', 'health') });
      case 'rolled_back':
      case 'refused':
      case 'updated': {
        const done = status('finished', '', s);
        if (run.acked.length === 0) return route.fulfill({ json: done });
        return route.fulfill({ json: { ...done, update: { ...update(s), acknowledged_at: '2026-11-13T09:05:00Z' } } });
      }
      default:
        return route.fulfill({ json: status('') });
    }
  });
  await page.route(`**${PATH}/ack`, (route) => {
    run.acked.push(route.request().postDataJSON());
    return route.fulfill({ status: 204 });
  });
  return run;
}

/** From the file to the progress of the released core update. */
async function release(page: Page) {
  await page.goto('/verwaltung/transport');
  await expect(page.getByRole('heading', { level: 1, name: t('transport.file.title') })).toBeVisible();
  await desktopView(page, 'transport', { played: true });
  await page.getByLabel(t('transport.file.label')).setInputFiles({ name: 'test.json', mimeType: 'application/json', buffer: Buffer.from('{"format":"vereinos-stand/1"}') });
  await page.getByRole('button', { name: t('transport.next'), exact: true }).click();
  await expect(page.getByRole('heading', { level: 1, name: t('transport.plan.title') })).toBeVisible();
  const section = page.getByRole('region', { name: t('transport.core.title') });
  await section.getByRole('button', { name: t('transport.core.start') }).click();
  await expect(page.getByRole('heading', { level: 1, name: t('transport.progress.title') })).toBeVisible();
  return section;
}

test('Kern-Update', async ({ page, vos }) => {
  const run = await play(page, vos);

  await page.goto('/verwaltung/transport');
  await expect(page.getByRole('heading', { level: 1, name: t('transport.file.title') })).toBeVisible();
  await desktopView(page, 'transport', { played: true });
  await page.getByLabel(t('transport.file.label')).setInputFiles({ name: 'test.json', mimeType: 'application/json', buffer: Buffer.from('{"format":"vereinos-stand/1"}') });
  await page.getByRole('button', { name: t('transport.next'), exact: true }).click();
  await expect(page.getByRole('heading', { level: 1, name: t('transport.plan.title') })).toBeVisible();

  const section = page.getByRole('region', { name: t('transport.core.title') });
  await expect(section.getByText(t('transport.core.versions', { from: FROM, to: TO }))).toBeVisible();
  await expect(section.getByText(`https://github.com/vereinos/vereinos/releases/download/v${TO}/`)).toBeVisible();
  await expect(section.getByText(t('transport.core.noBackup'))).toBeVisible();
  await expect(section.getByText(t('transport.core.rollback', { from: FROM }))).toBeVisible();
  await expect(page.getByRole('button', { name: t('transport.next'), exact: true })).toHaveCount(0);
  await vos.check('Abschnitt Kern-Update');

  await section.getByRole('button', { name: t('transport.core.start') }).click();
  await expect(page.getByRole('heading', { level: 1, name: t('transport.progress.title') })).toBeVisible();
  const steps = page.getByRole('list', { name: t('transport.progress.listTitle') });
  await expect(steps.getByRole('listitem')).toHaveCount(6);
  await expect(steps.locator('[aria-current="step"]')).toContainText(t('transport.core.steps.check'));
  await vos.check('Fortschritt Kern-Update');

  run.state = 'down';
  await expect(page.locator('[data-core-restarting]')).toHaveText(t('transport.core.restarting'));
  await vos.check('Kern startet neu');

  run.state = 'health';
  await expect(steps.locator('[aria-current="step"]')).toContainText(t('transport.core.steps.health'));

  run.state = 'rolled_back';
  const card = page.getByRole('region', { name: t('transport.core.outcome.rolled_back.title') });
  await expect(card).toBeVisible();
  await expect(card.getByText(t('transport.core.code.core_failed'), { exact: false })).toBeVisible();
  await expect(card.getByText(t('transport.core.replays_other', { count: 2 }))).toBeVisible();
  await expect(card.getByRole('link', { name: t('transport.core.toErasures') })).toHaveAttribute('href', '/verwaltung/loeschungen');
  await card.getByText(t('transport.core.logShow')).click();
  await expect(card.locator('pre')).toContainText('restore-snapshot: exit 0');
  const download = page.waitForEvent('download');
  await card.getByRole('button', { name: t('transport.core.logDownload') }).click();
  expect((await download).suggestedFilename()).toBe(`vos-upgrade-${ID}.log`);
  await vos.check('Rückweg mit Protokoll');

  // Until someone confirms it, the start page of the administration shows it.
  await page.goto('/verwaltung');
  const notice = page.getByRole('region', { name: t('transport.core.outcome.rolled_back.title') });
  await expect(notice.getByText(t('admin.home.coreUpdateText', { from: FROM, to: TO }))).toBeVisible();
  await vos.check('Hinweis in der Verwaltung');

  await notice.getByRole('link', { name: t('admin.home.coreUpdateShow') }).click();
  await expect(page).toHaveURL(/\/verwaltung\/transport$/);
  await page.getByRole('region', { name: t('transport.core.outcome.rolled_back.title') }).getByRole('button', { name: t('transport.core.ack') }).click();
  // After "Got it" the plan of the same file comes again.
  await expect(page.getByRole('heading', { level: 1, name: t('transport.plan.title') })).toBeVisible();
  expect(run.acked).toEqual([{ id: ID }]);

  await page.goto('/verwaltung');
  await expect(page.getByRole('heading', { level: 1, name: t('admin.home.title') })).toBeVisible();
  await expect(page.getByRole('region', { name: t('transport.core.outcome.rolled_back.title') })).toHaveCount(0);
});

test('Kern-Update: Kern antwortet zu lange nicht', async ({ page, vos }) => {
  await page.clock.install();
  const run = await play(page, vos);
  await release(page);

  run.state = 'down';
  await expect(page.locator('[data-core-restarting]')).toHaveText(t('transport.core.restarting'));
  await page.clock.fastForward(RESTART);
  await expect(page.locator('[data-core-lost]')).toHaveText(t('transport.core.lost'));
  const retry = page.getByRole('button', { name: t('transport.core.retry') });
  await expect(retry).toBeVisible();
  await vos.check('Kern antwortet nicht');

  // From now on every 30 s only: 20 s later no question yet, a click asks at once.
  const before = run.asked;
  await page.clock.fastForward('00:20');
  await page.waitForTimeout(500);
  expect(run.asked).toBe(before);
  await retry.click();
  await expect.poll(() => run.asked).toBe(before + 1);
  await expect(page.locator('[data-core-lost]')).toBeVisible();

  run.state = 'health';
  await page.clock.fastForward('00:30');
  await expect(page.locator('[data-core-lost]')).toHaveCount(0);
  await expect(page.getByRole('list', { name: t('transport.progress.listTitle') }).locator('[aria-current="step"]')).toContainText(
    t('transport.core.steps.health'),
  );
});

test('Kern-Update: abgelehnt', async ({ page, vos }) => {
  await page.clock.install();
  const run = await play(page, vos);
  await release(page);

  run.state = 'refused';
  const card = page.getByRole('region', { name: t('transport.core.outcome.refused.title') });
  await expect(card).toBeVisible();
  await expect(card.getByText(t('transport.core.outcome.refused.text', { from: FROM, to: TO }))).toBeVisible();
  await expect(card.getByText(t('transport.core.code.release_unavailable'), { exact: false })).toBeVisible();
  // Nothing changed: a calm card, not the colour of an error.
  await expect(card).toHaveClass(/bg-tertiary-container/);
  await expect(card).not.toHaveClass(/bg-error-container/);
  await vos.check('Kern-Update abgelehnt');
  await expect(card.getByRole('link', { name: t('transport.core.resultHelp') })).toHaveAttribute('href', '/hilfe/kern-update#rueckweg');

  await card.getByRole('button', { name: t('transport.core.ack') }).click();
  await expect(page.getByRole('heading', { level: 1, name: t('transport.plan.title') })).toBeVisible();
  await expect(page.getByRole('region', { name: t('transport.core.title') })).toBeVisible();
  expect(run.acked).toEqual([{ id: ID }]);

  // The help of the core update has a page of its own.
  for (const section of ['ablauf', 'rueckweg']) {
    await page.goto(`/hilfe/kern-update#${section}`);
    await expect(page.locator(`h2#${section}`)).toBeVisible();
  }
  await vos.check('Hilfe: Kern aktualisieren');
});

test('Kern-Update: aktualisiert, Seite neu geladen', async ({ page, vos }) => {
  await page.clock.install();
  const run = await play(page, vos);
  await release(page);

  run.state = 'down';
  await expect(page.locator('[data-core-restarting]')).toHaveText(t('transport.core.restarting'));
  run.state = 'updated';
  await page.clock.fastForward('00:02');
  const card = page.getByRole('region', { name: t('transport.core.updatedTitle') });
  await expect(card.getByText(t('transport.core.updated', { to: TO }))).toBeVisible();
  await vos.check('Kern aktualisiert');

  // The new core brings a new bundle: the page loads it and plans the same file.
  const loaded = page.waitForEvent('load');
  await card.getByRole('button', { name: t('transport.core.continue') }).click();
  await loaded;
  expect(run.acked).toEqual([{ id: ID }]);
  await expect(page.getByRole('heading', { level: 1, name: t('transport.plan.title') })).toBeVisible();
  await expect(page.getByText(t('transport.plan.update', { module: 'imkerei', from: '2026.10.0', to: '2026.11.0' }))).toBeVisible();
  await expect(page.getByRole('region', { name: t('transport.core.title') })).toHaveCount(0);
  await expect(page.getByRole('button', { name: t('transport.next'), exact: true })).toBeVisible();
  expect(await page.evaluate(() => window.sessionStorage.getItem('vos-transport-replan'))).toBeNull();
  await vos.check('Plan nach dem Kern-Update');
});
