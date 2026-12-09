import type { Locator, Page } from '@playwright/test';
import { expect, test } from '../../src/check.ts';
import { startsWith, texts } from '../../src/i18n.ts';
import { desktopView } from '../../src/desktop.ts';

// Suggested roles when adding a module (/verwaltung/module): the section
// in the dialog "Add module" for the Imkerei with a new role (preselected),
// an extension of an existing role (highlighted and preselected too) and one
// the person may not take over (disabled with the reason); after the
// install the roles are taken over, and when a role changed meanwhile the
// suggestions come once more. The core of --core runs without
// vos-supervisor, so the test plays the core like module-update.spec.ts:
// page.route answers the overview, the catalog, the jobs and the POSTs. The
// real CSP of the core page applies throughout. The 409 answer is wanted
// (vos.expectAnswer).
const t = texts('app');

const JOB_ID = '0123456789abcdef0123456789abcdef';
const RIGHT_NAMES = {
  'imkerei.staende.lesen': { de: 'Stände und Völker ansehen', en: 'View apiaries and hives' },
  'imkerei.staende.schreiben': { de: 'Stände, Völker und Durchsichten pflegen', en: 'Manage apiaries, hives and inspections' },
  'imkerei.nachweise.drucken': { de: 'Bestandsbuch und Nachweise drucken', en: 'Print medicine records and proofs' },
};
const hints = (changed: boolean) => [
  {
    role: 'imkerei-lesen',
    name: { de: 'Imkerei ansehen', en: 'View beekeeping' },
    rights: ['imkerei.staende.lesen'],
    right_names: { 'imkerei.staende.lesen': RIGHT_NAMES['imkerei.staende.lesen'] },
    state: 'create',
    missing: ['imkerei.staende.lesen'],
    role_name: '',
    role_rights: [],
    holders: 0,
    allowed: true,
    reason: '',
  },
  {
    role: 'imker',
    name: { de: 'Imker', en: 'Beekeeper' },
    rights: Object.keys(RIGHT_NAMES),
    right_names: RIGHT_NAMES,
    state: 'extend',
    missing: changed ? ['imkerei.nachweise.drucken'] : ['imkerei.staende.schreiben', 'imkerei.nachweise.drucken'],
    role_name: 'Imkerinnen und Imker mit einem recht langen Namen für die Rolle',
    role_rights: changed ? ['imkerei.staende.lesen', 'imkerei.staende.schreiben'] : ['imkerei.staende.lesen'],
    holders: 3,
    allowed: true,
    reason: '',
  },
  {
    role: 'imkerei-drucken',
    name: { de: 'Nachweise drucken', en: 'Print proofs' },
    rights: ['imkerei.nachweise.drucken'],
    right_names: {},
    state: 'create',
    missing: ['imkerei.nachweise.drucken'],
    role_name: '',
    role_rights: [],
    holders: 0,
    allowed: false,
    reason: 'escalation',
  },
];
const catalogEntry = (installed: boolean, changed: boolean) => ({
  id: 'imkerei',
  name: { de: 'Imkerei', en: 'Beekeeping' },
  version: '2026.11.7',
  database: 'sqlite',
  egress: false,
  ingress: true,
  resources: { memory_mb: 64, cpu: 0.5 },
  permissions: ['core.members.read'],
  installed,
  publisher: 'vereinos',
  manifest_sha256: 'b'.repeat(64),
  installed_version: installed ? '2026.11.7' : '',
  update_available: false,
  consent: [],
  image: 'codeberg.org/oerm/vereinos-imkerei',
  ingress_path: '/',
  unsupported: [],
  previous: installed
    ? { version: '2026.11.7', image: 'codeberg.org/oerm/vereinos-imkerei', egress: false, ingress_path: '/', permissions: ['core.members.read'] }
    : null,
  role_hints: hints(changed),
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
const installJob = (state: 'running' | 'succeeded') => ({
  id: JOB_ID,
  action: 'install',
  module: 'imkerei',
  purge: false,
  state,
  code: '',
  // Fresh, so the bar shows a few seconds as in real use.
  started_at: new Date(Date.now() - 20_000).toISOString(),
  finished_at: state === 'running' ? null : '2026-11-17T09:01:00Z',
});

/** Plays the core; hintAnswers answer the POSTs of role-hints in turn. */
async function playCore(page: Page, hintAnswers: number[]) {
  const state = { started: false, finished: false, hintBodies: [] as unknown[], catalogReads: 0 };
  await page.route('**/api/v1/modules', (route) =>
    route.fulfill({ json: { supervisor: 'ok', modules: state.finished ? [imkerei] : [] } }),
  );
  await page.route('**/api/v1/modules/publishers/refresh', (route) => route.fulfill({ json: { results: {} } }));
  await page.route('**/api/v1/modules/catalog', (route) => {
    state.catalogReads++;
    return route.fulfill({ json: { modules: [catalogEntry(state.finished, state.hintBodies.length > 0)] } });
  });
  await page.route('**/api/v1/modules/jobs', (route) =>
    route.fulfill({ json: { jobs: state.started ? [installJob(state.finished ? 'succeeded' : 'running')] : [] } }),
  );
  await page.route('**/api/v1/modules/imkerei/install', (route) => {
    state.started = true;
    return route.fulfill({ status: 202, json: { job: installJob('running') } });
  });
  // Nobody holds the new roles yet (the finish asks, it has core.roles.read).
  await page.route('**/api/v1/roles/*/principals', (route) => route.fulfill({ json: { principals: [] } }));
  await page.route('**/api/v1/roles/*/groups', (route) => route.fulfill({ json: { groups: [] } }));
  await page.route('**/api/v1/modules/imkerei/role-hints', (route) => {
    state.hintBodies.push(route.request().postDataJSON());
    const status = hintAnswers[Math.min(state.hintBodies.length - 1, hintAnswers.length - 1)]!;
    return status === 204 ? route.fulfill({ status }) : route.fulfill({ status, json: { error: 'changed' } });
  });
  return state;
}

test('Vorgeschlagene Rollen beim Hinzufügen', async ({ page, vos }) => {
  vos.expectAnswer('/api/v1/modules/imkerei/role-hints', 409);
  const core = await playCore(page, [409, 204]);
  await page.goto('/verwaltung/module');
  await desktopView(page, 'modules', { played: true });
  await expect(page.getByRole('heading', { level: 1, name: t('modules.title') })).toBeVisible();
  // The tab "Add": one card per module of the catalog, "Add" opens its confirmation.
  await page.locator('[role="tab"][data-tab="add"]').click();
  await page.locator('button[data-add]').first().click();
  const dialog = page.getByRole('dialog', { name: t('modules.catalog.dialogTitle', { name: 'Imkerei' }) });
  // The assistant: the rights first, then the roles in a step of their own.
  await expect(dialog.locator('[data-wizard-step]')).toHaveText(t('modules.wizard.step', { n: 1, m: 3 }));
  await dialog.getByRole('button', { name: t('modules.wizard.next') }).click();
  await expect(dialog.getByRole('heading', { name: t('modules.wizard.roles') })).toBeFocused();
  await expect(dialog.getByText(t('modules.wizard.rolesIntro', { name: 'Imkerei' }))).toBeVisible();
  const section = dialog.getByRole('group', { name: t('modules.roleHints.title') });
  await expect(section).toBeVisible();
  const create = section.getByRole('checkbox', { name: /Imkerei ansehen/ });
  const extend = section.getByRole('checkbox', { name: /Imkerinnen und Imker/ });
  const forbidden = section.getByRole('checkbox', { name: /Nachweise drucken/ });
  await expect(create).toBeChecked();
  await expect(extend).toBeChecked();
  await expect(forbidden).toBeDisabled();
  await expect(section.locator('[data-role-hint="imker"] [data-role-hint-text]')).toContainText(
    t('modules.roleHints.holders_other', { count: 3 }),
  );
  await expect(section.getByText(t('modules.roleHints.reason.escalation'))).toBeVisible();
  await section.locator('[data-role-hint="imker"]').scrollIntoViewIfNeeded();
  await vos.check('Hinzufügen mit vorgeschlagenen Rollen');

  // The keyboard focus is never hidden behind the fixed buttons (WCAG 2.4.11), at 360 px too:
  // from the top of the step, Tab past the last role to its help, "Details" and the help of adding.
  const footer = dialog.locator('[data-wizard-footer]');
  const clearOfFooter = async (focused: Locator) => {
    await expect(focused).toBeFocused();
    const [box, bar] = await Promise.all([focused.boundingBox(), footer.boundingBox()]);
    expect(box!.y + box!.height, 'the focused element ends above the fixed buttons').toBeLessThanOrEqual(bar!.y + 1);
  };
  await dialog.evaluate((d) => d.scrollTo(0, 0));
  await extend.focus();
  await page.keyboard.press('Tab');
  await clearOfFooter(section.getByRole('link', { name: startsWith(t('modules.roleHints.help')) }));
  await page.keyboard.press('Tab');
  await clearOfFooter(dialog.locator('[data-wizard-details] > summary'));
  await page.keyboard.press('Tab');
  await clearOfFooter(dialog.getByRole('link', { name: startsWith(t('modules.catalog.help')) }));

  await dialog.getByRole('button', { name: t('modules.wizard.next') }).click();
  await expect(dialog.locator('[data-wizard-role]')).toHaveCount(2);
  await vos.check('Zusammenfassung mit Rollen');
  await dialog.locator('button[data-install]').click();
  await expect(dialog.locator('[data-job-progress]')).toBeVisible();

  // The role imker changed meanwhile: the suggestions come once more.
  core.finished = true;
  const review = page.getByRole('dialog', { name: t('modules.roleHints.dialogTitle', { name: 'Imkerei' }) });
  await expect(review).toBeVisible();
  expect(core.hintBodies[0]).toEqual({
    lang: 'de',
    apply: [
      { role: 'imkerei-lesen', rights: ['imkerei.staende.lesen'] },
      { role: 'imker', rights: Object.keys(RIGHT_NAMES), from_name: 'Imkerinnen und Imker mit einem recht langen Namen für die Rolle', from_rights: ['imkerei.staende.lesen'] },
    ],
  });
  await expect(review.getByText(t('modules.roleHints.changed'))).toBeVisible();
  await vos.check('Vorschläge nach Änderung');

  // Only the new role this time: the extension is unticked.
  await review.getByRole('checkbox', { name: /Imkerinnen und Imker/ }).uncheck();
  await review.getByRole('button', { name: t('modules.roleHints.apply') }).click();
  await expect(review).toBeHidden();
  // Back in the finish of the assistant: the role is there, nobody has it yet.
  await expect(dialog.locator('[data-finish-roles="applied"]')).toHaveText(t('modules.finish.rolesCreated_one', { count: 1 }));
  expect(core.hintBodies[1]).toEqual({ lang: 'de', apply: [{ role: 'imkerei-lesen', rights: ['imkerei.staende.lesen'] }] });
  const roles = dialog.locator('[data-next-step="roles"]');
  await expect(roles.getByRole('link', { name: t('modules.finish.toAccounts') })).toHaveAttribute('href', '/verwaltung/personen');
  await expect(roles).toHaveAttribute('data-done', 'false');
  await vos.check('Rollen übernommen');
});
