import { expect, test } from '../../src/check.ts';
import { api } from '../../src/core.ts';
import { texts } from '../../src/i18n.ts';

// The transport wizard (/verwaltung/transport). First against the real
// core of the run, which has no supervisor: its own stand has no modules,
// so a file with one module plans to the blocker modules_unknown (a real
// answer of POST /api/v1/transport/plan). Then the flow plays the core
// with page.route: a plan with two updates and two role steps (one of
// them loses a right, held by 3 accounts), the release (202, roles
// applied) and the job, running and then succeeded, up to "Transport
// verified". Nothing is applied. The core answers GET /api/v1/modules/jobs with 503
// supervisor_off on opening (vos.expectAnswer).
const t = texts('app');

const PLAN_ID = 'a'.repeat(64);
const JOB_ID = '0123456789abcdef0123456789abcdef';
const step0 = { kind: '', module: '', from: '', to: '', role: '', name: '', add: [] as string[], remove: [] as string[] };
const update = (module: string, from: string) => ({ ...step0, kind: 'module_update', module, from, to: '2026.11.0' });
const plan = {
  plan_id: PLAN_ID,
  applicable: true,
  refusal: '',
  steps: [
    { ...step0, kind: 'backup' },
    update('imkerei', '2026.10.0'),
    update('kasse', '2026.10.1'),
    { ...step0, kind: 'role_create', role: 'jugend', name: 'Jugendwart', add: ['core.members.read'] },
    { ...step0, kind: 'role_update', role: 'kasse', name: 'Kassenwart', add: ['kasse.bookings.read'], remove: ['kasse.bookings.write', 'core.members.write'], holders: 3 },
    { ...step0, kind: 'verify' },
  ],
  blockers: [],
  notes: [
    { code: 'config', path: 'config.log_level' },
    { code: 'role_only_current', path: 'roles.vorstand' },
  ],
};
const nothing = { ...plan, applicable: false, refusal: 'nothing_to_transport', steps: [], notes: [] };
const step = (module: string, from: string, state: string) => ({ module, from, to: '2026.11.0', state, code: '' });
const job = (state: 'running' | 'succeeded') => ({
  id: JOB_ID,
  action: 'transport',
  module: '',
  all: false,
  purge: false,
  state,
  code: '',
  started_at: '2026-11-11T09:00:00Z',
  finished_at: state === 'running' ? null : '2026-11-11T09:04:00Z',
  steps: state === 'running' ? [step('imkerei', '2026.10.0', 'succeeded'), step('kasse', '2026.10.1', 'running')] : [step('imkerei', '2026.10.0', 'succeeded'), step('kasse', '2026.10.1', 'succeeded')],
});

test('Transport', async ({ page, vos }) => {
  vos.expectAnswer('/api/v1/modules/jobs', 503);
  await page.goto('/verwaltung');
  await page.getByRole('link', { name: new RegExp(t('nav.transport')) }).click();
  await expect(page).toHaveURL(/\/verwaltung\/transport$/);
  await expect(page.getByRole('heading', { level: 1, name: t('transport.file.title') })).toBeVisible();
  await expect(page.getByRole('button', { name: t('transport.file.download') })).toBeVisible();
  await vos.check('Ziel-Stand');

  // The stand of this core with one module: the core knows no modules.
  const own = (await api(page, 'GET', '/api/v1/stand')) as Record<string, unknown>;
  expect(own.modules, 'the core of the run has no supervisor').toBeNull();
  const target = JSON.stringify({ ...own, modules: [{ id: 'imkerei', version: '2026.11.0', digest: '' }] }, null, 2);
  await page.getByLabel(t('transport.file.label')).setInputFiles({ name: 'test.json', mimeType: 'application/json', buffer: Buffer.from(target) });
  await expect(page.getByText(t('transport.file.chosen', { name: 'test.json' }))).toBeVisible();
  await page.getByRole('button', { name: t('transport.next'), exact: true }).click();
  await expect(page.getByRole('heading', { level: 1, name: t('transport.plan.title') })).toBeVisible();
  const blockers = page.getByRole('list', { name: t('transport.plan.blockersTitle') });
  await expect(blockers.getByText(t('transport.blocker.modules_unknown', { where: t('transport.blocker.here') }))).toBeVisible();
  await expect(page.getByText(t('transport.refusal.blocked'))).toBeVisible();
  await expect(page.getByRole('button', { name: t('transport.next'), exact: true })).toHaveCount(0);
  await vos.check('Plan mit Hindernis');

  // From here the flow plays the core.
  let applied = false;
  let done = false;
  await page.route('**/api/v1/transport/plan', (route) => route.fulfill({ json: applied ? nothing : plan }));
  await page.route('**/api/v1/transport/apply', (route) => {
    applied = true;
    return route.fulfill({ status: 202, json: { job: job('running'), roles_applied: true } });
  });
  await page.route('**/api/v1/modules/jobs', (route) => route.fulfill({ json: { jobs: applied ? [job(done ? 'succeeded' : 'running')] : [] } }));

  await page.getByRole('button', { name: t('transport.back') }).click();
  await expect(page.getByRole('heading', { level: 1, name: t('transport.file.title') })).toBeVisible();
  await page.getByRole('button', { name: t('transport.next'), exact: true }).click();
  await expect(page.getByRole('heading', { level: 1, name: t('transport.plan.title') })).toBeVisible();
  const updates = page.getByRole('list', { name: t('transport.plan.updatesTitle_other', { count: 2 }) });
  await expect(updates.getByRole('listitem')).toHaveText(['imkerei: 2026.10.0 → 2026.11.0', 'kasse: 2026.10.1 → 2026.11.0']);
  await expect(page.getByText(t('transport.plan.backup'))).toBeVisible();
  const roles = page.getByRole('list', { name: t('transport.plan.rolesTitle_other', { count: 2 }) });
  await expect(roles.getByText(t('transport.roles.create', { role: 'jugend', name: 'Jugendwart' }))).toBeVisible();
  await expect(roles.getByText(t('transport.roles.rename', { role: 'kasse', name: 'Kassenwart' }))).toBeVisible();
  const lost = page.getByRole('list', { name: t('transport.roles.removeTitle') });
  await expect(lost.getByRole('listitem')).toHaveText(['kasse.bookings.write', 'core.members.write']);
  await expect(page.getByText(t('transport.roles.lost_other', { count: 3 }))).toBeVisible();
  await vos.check('Plan');

  await page.getByRole('button', { name: t('transport.next'), exact: true }).click();
  await expect(page.getByRole('heading', { level: 1, name: t('transport.release.title') })).toBeVisible();
  await expect(page.getByRole('heading', { level: 1, name: t('transport.release.title') })).toBeFocused();
  await vos.check('Freigeben');

  await page.getByRole('button', { name: t('transport.release.start') }).click();
  await expect(page.getByRole('heading', { level: 1, name: t('transport.progress.title') })).toBeVisible();
  const modules = page.getByRole('list', { name: t('transport.progress.listTitle') });
  await expect(modules.getByRole('listitem')).toHaveText([
    t('transport.progress.rolesApplied'),
    `imkerei: 2026.10.0 → 2026.11.0: ${t('transport.progress.state.succeeded')}`,
    `kasse: 2026.10.1 → 2026.11.0: ${t('transport.progress.state.running')}`,
  ]);
  await expect(page.getByText(t('transport.progress.keepsRunning'))).toBeVisible();
  await vos.check('Fortschritt');

  done = true;
  await expect(page.locator('[data-transport-verified]')).toHaveText(t('transport.progress.verified'));
  await expect(modules.getByRole('listitem').last()).toHaveText(`kasse: 2026.10.1 → 2026.11.0: ${t('transport.progress.state.succeeded')}`);
  await vos.check('Bestätigt');

  // Opened again, nothing runs: the wizard starts over; "Not now" leads back.
  await page.goto('/verwaltung/transport');
  await expect(page.getByRole('heading', { level: 1, name: t('transport.file.title') })).toBeVisible();
  await page.getByRole('button', { name: t('transport.notNow') }).click();
  await expect(page).toHaveURL(/\/verwaltung$/);
  expect(await page.evaluate(() => window.sessionStorage.getItem('vos-transport'))).toBeNull();
});
