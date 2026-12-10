import { expect, test } from '../../src/check.ts';
import { api } from '../../src/core.ts';
import { texts } from '../../src/i18n.ts';
import { desktopView } from '../../src/desktop.ts';

// The transport wizard (/verwaltung/transport). First against the real
// core of the run, which has no supervisor: its own stand has no modules,
// so a file with one module plans to the blocker modules_unknown (a real
// answer of POST /api/v1/transport/plan). Then the flow plays the core
// with page.route: first a plan the core refuses as config_by_hand (a
// shorter retention and a larger inbox, with their commands), then a
// plan with the club structure (long keys and names, every note, a
// binding with a sensitive right, the boxes of the reach), then a
// plan with two updates and two role steps (one of
// them loses a right, held by 3 accounts), the release (202, roles
// applied) and the job, running and then succeeded, up to "Transport
// verified". Nothing is applied. The core answers GET /api/v1/modules/jobs with 503
// supervisor_off on opening (vos.expectAnswer).
const t = texts('app');

const PLAN_ID = 'a'.repeat(64);
const JOB_ID = '0123456789abcdef0123456789abcdef';
const step0 = { kind: '', module: '', from: '', to: '', role: '', name: '', add: [] as string[], remove: [] as string[], key: '' };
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
const configSet = (key: string, from: string, to: string) => ({ ...step0, kind: 'config_set', key, from, to });
const configPlan = {
  ...plan,
  applicable: false,
  refusal: 'config_by_hand',
  steps: [{ ...step0, kind: 'backup' }, configSet('inbox_quota_mb', '2048', '4096'), configSet('member_retention_years', '3', '2'), update('imkerei', '2026.10.0'), { ...step0, kind: 'verify' }],
  notes: [
    { code: 'config', path: 'config.log_level' },
    { code: 'retention_shorter', path: 'config.member_retention_years' },
  ],
};
/** A key as long as the core takes it: the page must break it. */
const LONG = `abteilung-${'x'.repeat(54)}`;
const LONG_ROLE = `jugendleitung-${'y'.repeat(40)}`;
const structurePlan = {
  ...plan,
  steps: [
    { ...step0, kind: 'department_create', department: LONG, name: `Abteilung mit einem sehr langen Namen ${'z'.repeat(60)}`, parent: '' },
    { ...step0, kind: 'fee_type_create', department: LONG, fee_type: 'jugend', name: 'Jugend' },
    { ...step0, kind: 'group_create', group: 'fb-alle', name: 'Fußball alle\u202e', group_kind: 'rule', rule: [{ department: LONG, subtree: true, fee_type: 'jugend' }] },
    { ...step0, kind: 'group_update', group: 'aktive', name: 'Aktive', rule: [{ department: 'fussball', subtree: false, fee_type: '' }], reach: 0, confirm: 'group:aktive' },
    { ...step0, kind: 'role_group_bind', role: LONG_ROLE, group: 'fb-alle', reach: 3, confirm: `${LONG_ROLE}@fb-alle` },
    { ...step0, kind: 'verify' },
  ],
  notes: ['department_moved', 'group_kind_differs', 'key_missing', 'binding_only_current', 'binding_admin', 'binding_role_missing'].map((code) => ({
    code,
    path: `groups.${LONG}.${code}`,
  })),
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
  await desktopView(page, 'transport', { played: true });
  await expect(page.getByRole('button', { name: t('transport.file.download') })).toBeVisible();
  await vos.check('Ziel-Stand');

  // The stand of this core with one module: the core knows no modules.
  const own = (await api(page, 'GET', '/api/v1/stand')) as Record<string, unknown>;
  expect(own.modules, 'the core of the run has no supervisor').toBeNull();
  const ownRoles = (own.roles as unknown[]) ?? [];
  // A role of the file with a sensitive right: the binding to a rule group warns.
  const target = JSON.stringify(
    {
      ...own,
      modules: [{ id: 'imkerei', version: '2026.11.0', digest: '' }],
      roles: [...ownRoles, { id: LONG_ROLE, name: 'Jugendleitung', builtin: false, rights: ['core.members.read', 'core.roles.write'] }],
    },
    null,
    2,
  );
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
  let byHand = true;
  let structure = false;
  await page.route('**/api/v1/transport/plan', (route) => route.fulfill({ json: applied ? nothing : byHand ? configPlan : structure ? structurePlan : plan }));
  await page.route('**/api/v1/transport/apply', (route) => {
    applied = true;
    return route.fulfill({ status: 202, json: { job: job('running'), roles_applied: true } });
  });
  await page.route('**/api/v1/modules/jobs', (route) => route.fulfill({ json: { jobs: applied ? [job(done ? 'succeeded' : 'running')] : [] } }));

  const replan = async () => {
    await page.getByRole('button', { name: t('transport.back') }).click();
    await expect(page.getByRole('heading', { level: 1, name: t('transport.file.title') })).toBeVisible();
    await page.getByRole('button', { name: t('transport.next'), exact: true }).click();
    await expect(page.getByRole('heading', { level: 1, name: t('transport.plan.title') })).toBeVisible();
  };

  // Settings the core does not write: commands for the server, no release.
  await replan();
  await expect(page.getByText(t('transport.refusal.config_by_hand'))).toBeVisible();
  const config = page.getByRole('list', { name: t('transport.config.title') });
  await expect(config.getByRole('listitem')).toHaveCount(2);
  await expect(config.getByText('sudo vos-core config set member_retention_years 2')).toBeVisible();
  // The core backup comes first: the plan's backup step does not run for config_set.
  await expect(config.locator('pre').filter({ hasText: 'member_retention_years' })).toHaveText(
    'sudo -u vereinos vos-core backup create &&\nsudo vos-core config set member_retention_years 2 &&\nsudo systemctl restart vos-core',
  );
  await expect(config.getByText(t('transport.config.shorter', { command: 'sudo -u vereinos vos-core backup create' }))).toBeVisible();
  await expect(page.getByRole('button', { name: t('transport.config.copyLabel', { key: 'member_retention_years' }) })).toBeVisible();
  await expect(page.getByRole('link', { name: t('transport.config.help') })).toHaveAttribute('href', '/hilfe/transport#konfiguration');
  await expect(page.getByRole('button', { name: t('transport.next'), exact: true })).toHaveCount(0);
  await expect(page.getByRole('button', { name: t('transport.release.start') })).toHaveCount(0);
  await vos.check('Konfiguration von Hand');

  // The club structure: every reach is confirmed before the release.
  byHand = false;
  structure = true;
  await replan();
  await expect(page.getByRole('switch', { name: t('transport.structure.withDepartments') })).not.toBeChecked();
  const struct = page.getByRole('list', { name: t('transport.structure.title_other', { count: 5 }) });
  await expect(struct.getByRole('listitem')).toHaveCount(5);
  await expect(struct.getByText(t('transport.structure.groupCreateRule', { name: 'Fußball alle\\u202e', group: 'fb-alle' }))).toBeVisible();
  const reachBoxes = struct.getByRole('checkbox');
  await expect(reachBoxes).toHaveCount(2);
  await expect(page.getByRole('checkbox', { name: t('transport.structure.reachNone') })).not.toBeChecked();
  await expect(page.getByRole('checkbox', { name: t('transport.structure.reach_other', { count: 3 }) })).not.toBeChecked();
  await expect(struct.locator('[data-structure-warning]')).toContainText(t('roles.rightShort.core_roles_write'));
  for (const code of ['department_moved', 'key_missing', 'binding_role_missing']) {
    await expect(page.getByText(t(`transport.noteAdvice.${code}`))).toBeVisible();
  }
  await vos.check('Vereinsstruktur');

  await page.getByRole('button', { name: t('transport.next'), exact: true }).click();
  await expect(page.getByRole('heading', { level: 1, name: t('transport.release.title') })).toBeVisible();
  const start = page.getByRole('button', { name: t('transport.release.start') });
  await expect(start).toHaveAttribute('aria-disabled', 'true');
  // The reason below the buttons, not the hidden tooltip that repeats it.
  await expect(page.locator('[data-transport-confirm-first]')).toHaveText(t('transport.structure.confirmFirst'));
  await expect(start).toHaveAccessibleDescription(t('transport.structure.confirmFirst'));
  await page.getByRole('checkbox', { name: t('transport.structure.reachNone') }).check();
  await page.getByRole('checkbox', { name: t('transport.structure.reach_other', { count: 3 }) }).check();
  await expect(page.getByRole('button', { name: t('transport.release.start') })).not.toHaveAttribute('aria-disabled', 'true');
  await vos.check('Vereinsstruktur bestätigt');

  structure = false;
  await page.getByRole('button', { name: t('transport.back') }).click();
  await replan();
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
