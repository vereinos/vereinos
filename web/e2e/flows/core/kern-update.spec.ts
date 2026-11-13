import { expect, test } from '../../src/check.ts';
import { texts } from '../../src/i18n.ts';

// The core update of a transport (/verwaltung/transport, docs/stand.md,
// "Kern-Update in der Oberfläche"). The core of --core has no vos-upgrade,
// so the flow plays it with page.route: a plan with the step core_update,
// the release (202), the progress with a core that does not answer while
// it restarts (503, wanted: vos.expectAnswer), then the result of a
// rollback with log and erasures, the card on the start page of the
// administration and "Got it". Nothing is updated.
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
const update = (outcome: string) => ({
  id: ID,
  from: FROM,
  to: TO,
  outcome,
  code: outcome ? 'core_failed' : '',
  step: outcome ? 'health' : '',
  replays: outcome ? 2 : -1,
  requested_at: '2026-11-13T08:59:50Z',
  finished_at: outcome ? '2026-11-13T09:01:30Z' : '',
  acknowledged_at: '',
});
const status = (phase: string, step = '', outcome = '') => ({
  phase,
  step,
  available: true,
  no_backup_recipients: true,
  source: 'https://codeberg.org/oerm/vereinos/releases/download',
  update: phase ? update(outcome) : null,
  log: outcome ? LOG : '',
});

test('Kern-Update', async ({ page, vos }) => {
  vos.expectAnswer('/api/v1/modules/jobs', 503);
  vos.expectAnswer(PATH, 503);

  // What GET core-update answers: idle, then a run whose core goes down.
  type State = 'idle' | 'requested' | 'down' | 'health' | 'rolled_back' | 'acked';
  let state: State = 'idle';
  const acked: unknown[] = [];
  await page.route('**/api/v1/transport/plan', (route) => route.fulfill({ json: plan }));
  await page.route(`**${PATH}`, (route) => {
    if (route.request().method() === 'POST') {
      state = 'requested';
      return route.fulfill({ status: 202, json: { id: ID } });
    }
    switch (state) {
      case 'down':
        return route.fulfill({ status: 503, json: { error: 'unavailable' } });
      case 'requested':
        return route.fulfill({ json: status('requested') });
      case 'health':
        return route.fulfill({ json: status('running', 'health') });
      case 'rolled_back':
        return route.fulfill({ json: status('finished', '', 'rolled_back') });
      case 'acked':
        return route.fulfill({ json: { ...status('finished', '', 'rolled_back'), update: { ...update('rolled_back'), acknowledged_at: '2026-11-13T09:05:00Z' } } });
      default:
        return route.fulfill({ json: status('') });
    }
  });
  await page.route(`**${PATH}/ack`, (route) => {
    acked.push(route.request().postDataJSON());
    state = 'acked';
    return route.fulfill({ status: 204 });
  });

  await page.goto('/verwaltung/transport');
  await expect(page.getByRole('heading', { level: 1, name: t('transport.file.title') })).toBeVisible();
  await page.getByLabel(t('transport.file.label')).setInputFiles({ name: 'test.json', mimeType: 'application/json', buffer: Buffer.from('{"format":"vereinos-stand/1"}') });
  await page.getByRole('button', { name: t('transport.next'), exact: true }).click();
  await expect(page.getByRole('heading', { level: 1, name: t('transport.plan.title') })).toBeVisible();

  const section = page.getByRole('region', { name: t('transport.core.title') });
  await expect(section.getByText(t('transport.core.versions', { from: FROM, to: TO }))).toBeVisible();
  await expect(section.getByText(`https://codeberg.org/oerm/vereinos/releases/download/v${TO}/`)).toBeVisible();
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

  state = 'down';
  await expect(page.locator('[data-core-restarting]')).toHaveText(t('transport.core.restarting'));
  await vos.check('Kern startet neu');

  state = 'health';
  await expect(steps.locator('[aria-current="step"]')).toContainText(t('transport.core.steps.health'));

  state = 'rolled_back';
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
  expect(acked).toEqual([{ id: ID }]);

  await page.goto('/verwaltung');
  await expect(page.getByRole('heading', { level: 1, name: t('admin.home.title') })).toBeVisible();
  await expect(page.getByRole('region', { name: t('transport.core.outcome.rolled_back.title') })).toHaveCount(0);
});
