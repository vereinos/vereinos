import type { Page } from '@playwright/test';
import { expect, test } from '../../src/check.ts';
import { desktopView, onPhone } from '../../src/desktop.ts';
import { startsWith, texts } from '../../src/i18n.ts';
import { expectPaper } from './print.ts';

// Administration → Backup (docs/backup.md, "Einrichten in der Verwaltung"
// and "Status in der Verwaltung"). The core of --core has no recipients
// file, so its real answer is "off" and keygen really makes a key pair (a
// throwaway one: nothing is stored). Entering the public key needs root
// (vos-backup-key.path), which the container lacks: the flow plays that
// answer and the state afterwards with page.route. The second test plays a
// state with a warning to show the table.
const t = texts('app');
const API = '/api/v1/system/backup';

const part = (p: string, over: Record<string, unknown> = {}) => ({
  part: p,
  last_ok: '2026-11-19T03:15:00Z',
  last_run: '2026-11-19T03:15:00Z',
  result: 'ok',
  code: '',
  age_hours: 9,
  warning: false,
  ...over,
});

/** Plays the root service: after the request, the core reports the key. */
async function playInstall(page: Page) {
  const run = { requested: 0 };
  await page.route(`**${API}/recipient`, (route) => {
    run.requested++;
    return route.fulfill({ status: 202, json: {} });
  });
  await page.route(`**${API}`, async (route) => {
    if (run.requested === 0) return route.fallback();
    return route.fulfill({ json: { level: 'ok', key: 'ok', supervisor: 'off', grace: true, parts: [part('core', { last_ok: null, last_run: null, result: '', age_hours: null })] } });
  });
  return run;
}

test('Backup einrichten', async ({ page, vos }) => {
  const run = await playInstall(page);
  await page.goto('/verwaltung');
  const card = page.locator('[data-backup-reminder]');
  await expect(card.getByRole('heading', { name: t('admin.home.backupTitle') })).toBeVisible();
  await vos.check('Startseite mit Erinnerung');

  await card.getByRole('link', { name: t('admin.home.backupStart') }).click();
  await expect(page).toHaveURL(/\/verwaltung\/backup$/);
  await expect(page.getByRole('heading', { level: 1, name: t('backup.title') })).toBeVisible();
  const banner = page.locator('[data-backup-banner="off"]');
  await expect(banner.getByRole('heading', { name: t('backup.banner.offTitle') })).toBeVisible();
  await expect(page.locator('[data-backup-part="core"]')).toContainText(t('backup.parts.none'));
  if (onPhone()) {
    // Reading stays, setting up waits for the exception.
    await expect(banner.getByRole('button', { name: t('backup.setUp') })).toHaveCount(0);
    await vos.check('Am Handy nur lesen');
    await desktopView(page, 'backup');
  }

  // The card opens the assistant at once.
  const dialog = page.getByRole('dialog', { name: t('backup.setup.title.intro') });
  await expect(dialog).toBeVisible();
  await expect(dialog.getByRole('button', { name: t('backup.setup.later') })).toBeVisible();
  await expect(dialog.getByRole('button', { name: t('backup.setup.notNow') })).toBeVisible();
  await vos.check('Assistent: Erklärung');

  await dialog.getByRole('button', { name: t('backup.setup.next') }).click();
  const key = page.getByRole('dialog', { name: t('backup.setup.title.key') });
  await key.getByRole('button', { name: t('backup.setup.key.generate') }).click();
  const identity = key.locator('[data-backup-identity]');
  await expect(identity).toHaveText(/^AGE-SECRET-KEY-PQ-1[0-9A-Z]+$/);
  const line0 = (await identity.textContent()) ?? '';
  await expect(key.locator('[data-backup-warning]')).toHaveText(t('backup.setup.key.warning'));
  await expect(key.getByRole('button', { name: t('backup.setup.key.save') })).toBeVisible();
  await expect(key.getByRole('button', { name: t('backup.setup.key.print') })).toBeVisible();
  // Nothing of it in the storage of the browser.
  const stored = await page.evaluate(() => JSON.stringify({ ...window.localStorage, ...window.sessionStorage }));
  expect(stored).not.toContain('AGE-SECRET');
  await vos.check('Assistent: Identität');
  // On paper only the key sheet, dark on light (no screenshot: it shows the key).
  await expectPaper(page, page.locator('body > [data-print-backup-key]'), () => expect(key).toBeHidden());

  // "Later" with an identity whose last 4 characters are not confirmed asks first.
  await key.getByRole('button', { name: t('backup.setup.later') }).click();
  const discard = page.getByRole('dialog', { name: t('backup.setup.title.discard') });
  await expect(discard.getByRole('button', { name: t('backup.setup.discard.close') })).toBeVisible();
  await vos.check('Assistent: Rückfrage vor dem Verwerfen');
  await discard.getByRole('button', { name: t('backup.setup.discard.back') }).click();
  await expect(identity).toHaveText(line0);

  const line = (await identity.textContent()) ?? '';
  await key.getByRole('button', { name: t('backup.setup.next') }).click();
  const confirm = page.getByRole('dialog', { name: t('backup.setup.title.confirm') });
  await confirm.getByLabel(t('backup.setup.confirm.label')).fill('0000');
  await confirm.getByRole('button', { name: t('backup.setup.next') }).click();
  await expect(confirm.getByText(t('backup.setup.confirm.wrong'))).toBeVisible();
  await vos.check('Assistent: falsche Zeichen');
  await confirm.getByLabel(t('backup.setup.confirm.label')).fill(line.slice(-4));
  await confirm.getByRole('button', { name: t('backup.setup.next') }).click();
  expect(run.requested).toBe(0);

  const install = page.getByRole('dialog', { name: t('backup.setup.title.install') });
  await install.getByRole('button', { name: t('backup.setup.install.enter') }).click();
  await expect(install.locator('[data-backup-install="done"]')).toHaveText(t('backup.setup.install.done'));
  expect(run.requested).toBe(1);
  await vos.check('Assistent: eingetragen');
  await install.getByRole('button', { name: t('backup.setup.finish') }).click();
  await expect(page.locator('[data-backup-level="ok"]')).toContainText(t('backup.level.ok'));
  await expect(page.locator('[data-backup-banner]')).toHaveCount(0);
  await expect(page.getByText(t('backup.grace', { hours: 48 }))).toBeVisible();
});

test('Backup: Server übernimmt den Schlüssel nicht', async ({ page, vos }) => {
  // The request is taken, but the root service never answers: after 30 s the
  // assistant names the way through the terminal.
  await page.clock.install();
  await page.route(`**${API}/recipient`, (route) => route.fulfill({ status: 202, json: {} }));
  await page.goto('/verwaltung/backup');
  if (onPhone()) await desktopView(page, 'backup');
  await page.locator('[data-backup-setup]').click();
  const dialog = page.getByRole('dialog', { name: t('backup.setup.title.intro') });
  await dialog.getByRole('button', { name: t('backup.setup.next') }).click();
  const key = page.getByRole('dialog', { name: t('backup.setup.title.key') });
  await key.getByRole('button', { name: t('backup.setup.key.generate') }).click();
  const line = (await key.locator('[data-backup-identity]').textContent()) ?? '';
  expect(line).toMatch(/^AGE-SECRET-KEY-PQ-1/);
  await key.getByRole('button', { name: t('backup.setup.next') }).click();
  const confirm = page.getByRole('dialog', { name: t('backup.setup.title.confirm') });
  await confirm.getByLabel(t('backup.setup.confirm.label')).fill(line.slice(-4));
  await confirm.getByRole('button', { name: t('backup.setup.next') }).click();
  const install = page.getByRole('dialog', { name: t('backup.setup.title.install') });
  // "Waiting" shows while the POST is still on its way. Jumping 31 s then
  // would fire the 15 s limit of that request and end in the general error;
  // the first question for the state comes only once the POST is answered.
  const polled = page.waitForResponse((r) => r.request().method() === 'GET' && new URL(r.url()).pathname === API);
  await install.getByRole('button', { name: t('backup.setup.install.enter') }).click();
  await expect(install.locator('[data-backup-install="waiting"]')).toBeVisible();
  await polled;
  await page.clock.fastForward(31_000);
  await expect(install.locator('[data-backup-problem="timeout"]')).toHaveText(t('backup.setup.error.timeout'));
  await expect(install.getByText('sudo vos-core backup keygen')).toBeVisible();
  await expect(install.getByRole('link', { name: startsWith(t('backup.setup.error.timeoutHelp')) })).toHaveAttribute('href', '/hilfe/backup#schluessel');
  await expect(install.getByRole('button', { name: t('backup.setup.reload') })).toBeVisible();
  await expect(install.getByRole('button', { name: t('backup.setup.later') })).toBeVisible();
  await vos.check('Assistent: Zeit abgelaufen');
});

test('Backup: Stand', async ({ page, vos }) => {
  await page.route(`**${API}`, (route) =>
    route.fulfill({
      json: {
        level: 'warning',
        key: 'ok',
        supervisor: 'ok',
        grace: false,
        parts: [
          part('core', { age_hours: 0 }),
          part('chat', { result: 'failed', code: 'locked', warning: true, age_hours: 50 }),
          part('imkerei', { last_ok: null, age_hours: null, result: 'failed', code: 'failed', warning: true }),
        ],
      },
    }),
  );
  await page.route('**/api/v1/modules/jobs', (route) => route.fulfill({ json: { jobs: [] } }));
  await page.goto('/verwaltung/backup');
  await expect(page.getByRole('heading', { level: 1, name: t('backup.title') })).toBeVisible();
  await expect(page.locator('[data-backup-banner="warning"]')).toContainText(t('backup.banner.warningTitle'));
  await expect(page.locator('[data-backup-part="chat"]')).toContainText(t('backup.parts.failed', { reason: t('backup.code.locked') }));
  await expect(page.locator('[data-backup-part="chat"]')).toContainText(t('backup.age.days_other', { count: 2 }));
  await expect(page.locator('[data-backup-part="imkerei"]')).toContainText(t('backup.code.failed'));
  await expect(page.getByRole('link', { name: startsWith(t('backup.help')) })).toHaveAttribute('href', '/hilfe/backup');
  // With a key in place there is nothing to set up, on a phone neither. The
  // restore (core/backup-wiederherstellen) keeps its own notice on a phone.
  await expect(page.locator('[data-backup-setup]')).toHaveCount(0);
  await expect(page.locator('[data-desktop-only]:not([data-restore-section] *)')).toHaveCount(0);
  await vos.check('Warnung je Teil');
});

test('Backup: Alle Module sichern', async ({ page, vos }) => {
  // The core of --core runs without vos-supervisor: the flow plays the jobs
  // and the start of the backup of all modules.
  const job = (state: 'running' | 'succeeded') => ({
    id: 'a'.repeat(32),
    action: 'backup',
    module: '',
    all: true,
    purge: false,
    state,
    code: '',
    started_at: new Date().toISOString(),
    finished_at: state === 'running' ? null : new Date().toISOString(),
  });
  const run = { started: false, finished: false };
  await page.route(`**${API}`, (route) =>
    route.fulfill({ json: { level: 'ok', key: 'ok', supervisor: 'ok', grace: false, parts: [part('core'), part('imkerei')] } }),
  );
  await page.route('**/api/v1/modules/jobs', (route) =>
    route.fulfill({ json: { jobs: run.started ? [job(run.finished ? 'succeeded' : 'running')] : [] } }),
  );
  await page.route('**/api/v1/modules/backups', (route) => {
    run.started = true;
    return route.fulfill({ status: 202, json: { job: job('running') } });
  });
  await page.goto('/verwaltung/backup');
  const section = page.getByRole('region', { name: t('backup.modules.title') });
  await expect(section).toBeVisible();
  const button = section.getByRole('button', { name: t('modules.actions.backupAll') });
  if (onPhone()) {
    // Reading works; backing up waits for a computer, said in place.
    await expect(button).toHaveAttribute('aria-disabled', 'true');
    await expect(section.locator('[data-locked="phone"]')).toHaveText(t('backup.modules.locked.phone'));
    await section.scrollIntoViewIfNeeded();
    await vos.check('Alle Module sichern am Handy');
    return;
  }
  await expect(button).not.toHaveAttribute('aria-disabled');
  await section.scrollIntoViewIfNeeded();
  await vos.check('Alle Module sichern');
  await button.click();
  const question = page.getByRole('dialog', { name: t('modules.backupAllDialog.title') });
  await expect(question.getByText(t('modules.backupAllDialog.text'))).toBeVisible();
  await vos.check('Alle Module sichern: Rückfrage');
  await question.getByRole('button', { name: t('modules.backupAllDialog.confirm') }).click();
  await expect(question).toBeHidden();
  await expect(section.getByRole('region', { name: t('modules.job.backupAll') })).toBeVisible();
  await expect(button).toHaveAttribute('aria-disabled', 'true');
  run.finished = true;
  await expect(section.locator('[data-outcome="succeeded"]')).toContainText(t('modules.job.backedUpAll'));
  await vos.check('Alle Module sichern: Ergebnis');
});

test('Backup: Kopie außer Haus', async ({ page, vos }) => {
  // The core of --core has no backup-offsite.json: its real answer is "off".
  await page.goto('/verwaltung/backup');
  const section = page.locator('[data-offsite]');
  await expect(section).toHaveAttribute('data-offsite', 'off');
  await expect(section.getByRole('heading', { name: t('backup.offsite.title') })).toBeVisible();
  await expect(section.getByRole('link', { name: startsWith(t('backup.offsite.setupHelp')) })).toHaveAttribute('href', '/hilfe/backup-ausser-haus');
  await vos.check('Außer Haus: nicht eingerichtet');

  // A failed upload after a success, played.
  const ago = (hours: number) => new Date(Date.now() - hours * 3_600_000).toISOString();
  await page.route(`**${API}`, (route) =>
    route.fulfill({
      json: {
        level: 'ok',
        key: 'ok',
        supervisor: 'ok',
        grace: false,
        parts: [part('core', { age_hours: 2 })],
        offsite: { configured: true, last_run: ago(1), result: 'failed', code: 'quota', last_ok: ago(25), unreadable: false },
      },
    }),
  );
  await page.reload();
  await expect(section).toHaveAttribute('data-offsite', 'failed');
  await expect(section.getByRole('alert')).toHaveText(t('backup.offsite.failed', { reason: t('backup.offsite.code.quota') }));
  await expect(section.getByText('sudo journalctl -u vos-backup-offsite')).toBeVisible();
  await vos.check('Außer Haus: Fehler');
});

test('Backup: Kopie außer Haus einrichten', async ({ page, vos }) => {
  // The connection test of the core is real as long as it refuses the
  // address itself (loopback); a working fake target and the root service
  // vos-backup-offsite-setup.path, which the container lacks, are played
  // with page.route.
  const run = { saved: 0, body: {} as Record<string, unknown> };
  await page.route(`**${API}/offsite`, async (route) => {
    run.saved++;
    run.body = route.request().postDataJSON() as Record<string, unknown>;
    return route.fulfill({ status: 202, json: { id: 'f'.repeat(32) } });
  });
  await page.route(`**${API}`, async (route) => {
    if (run.saved === 0) return route.fallback();
    const response = await route.fetch();
    const real = (await response.json()) as Record<string, unknown>;
    return route.fulfill({
      json: {
        ...real,
        offsite: {
          ...(real.offsite as object),
          configured: true,
          target: { host: 'cloud.example.org', keep_days: 30 },
          setup: { id: 'f'.repeat(32), state: 'ok', code: 'ok' },
        },
      },
    });
  });
  await page.goto('/verwaltung/backup');
  const section = page.locator('[data-offsite]');
  await expect(section).toHaveAttribute('data-offsite', 'off');
  // "Later" before a password was entered closes without a note.
  await section.locator('[data-offsite-setup]').click();
  await page
    .getByRole('dialog', { name: t('backup.offsite.wizard.title.target') })
    .getByRole('button', { name: t('backup.offsite.wizard.later') })
    .click();
  await expect(section.locator('[data-offsite-password-note]')).toHaveText('');
  await section.locator('[data-offsite-setup]').click();

  const target = page.getByRole('dialog', { name: t('backup.offsite.wizard.title.target') });
  await expect(target.getByRole('button', { name: t('backup.offsite.wizard.later') })).toBeVisible();
  await expect(target.getByRole('button', { name: t('backup.offsite.wizard.notNow') })).toBeVisible();
  await vos.check('Außer Haus: Ziel');
  await target.getByLabel(t('backup.offsite.wizard.target.label')).fill('https://127.0.0.1/vereinos-backups/');
  await target.getByRole('button', { name: t('backup.offsite.wizard.next') }).click();

  const access = page.getByRole('dialog', { name: t('backup.offsite.wizard.title.access') });
  await access.getByLabel(t('backup.offsite.wizard.access.user')).fill('verein');
  await access.getByLabel(t('backup.offsite.wizard.access.password'), { exact: true }).fill('nur-ein-Test-Passwort');
  await vos.check('Außer Haus: Zugang');
  // "Later" with a password: the section says once that it is to be entered again.
  await access.getByRole('button', { name: t('backup.offsite.wizard.later') }).click();
  await expect(section.locator('[data-offsite-password-note]')).toHaveText(t('backup.offsite.passwordNote'));
  await vos.check('Außer Haus: nach Später');
  await section.locator('[data-offsite-setup]').click();
  await target.getByRole('button', { name: t('backup.offsite.wizard.next') }).click();
  await expect(access.getByLabel(t('backup.offsite.wizard.access.user'))).toHaveValue('verein');
  await access.getByLabel(t('backup.offsite.wizard.access.password'), { exact: true }).fill('nur-ein-Test-Passwort');
  await access.getByRole('button', { name: t('backup.offsite.wizard.next') }).click();

  const testStep = page.getByRole('dialog', { name: t('backup.offsite.wizard.title.test') });
  await expect(testStep.locator('[data-offsite-save]')).toHaveAttribute('aria-disabled', 'true');
  // The real core refuses loopback before it connects.
  await testStep.getByRole('button', { name: t('backup.offsite.wizard.test.run') }).click();
  await expect(testStep.locator('[data-offsite-problem="address_refused"]')).toHaveText(t('backup.offsite.wizard.code.address_refused'));
  await vos.check('Außer Haus: Adresse abgelehnt');

  // A target that answers, played.
  await page.route(`**${API}/offsite/test`, (route) => route.fulfill({ json: { code: 'ok' } }));
  await testStep.getByRole('button', { name: t('backup.offsite.wizard.test.run') }).click();
  await expect(testStep.locator('[data-offsite-test="ok"]')).toHaveText(t('backup.offsite.wizard.test.ok'));
  await expect(testStep.locator('[data-offsite-save]')).not.toHaveAttribute('aria-disabled');
  await vos.check('Außer Haus: Test gelungen');
  expect(run.saved).toBe(0);
  await testStep.locator('[data-offsite-save]').click();

  const save = page.getByRole('dialog', { name: t('backup.offsite.wizard.title.save') });
  await expect(save.locator('[data-offsite-saving="done"]')).toHaveText(t('backup.offsite.wizard.saving.done'));
  expect(run.saved).toBe(1);
  expect(run.body).toMatchObject({ user: 'verein', keep_days: 30, replace: false });
  const stored = await page.evaluate(() => JSON.stringify({ ...window.localStorage, ...window.sessionStorage }));
  expect(stored).not.toContain('nur-ein-Test-Passwort');
  await vos.check('Außer Haus: gespeichert');
  await save.getByRole('button', { name: t('backup.offsite.wizard.finish') }).click();
  await expect(section.locator('[data-offsite-target]')).toHaveText(t('backup.offsite.target_other', { host: 'cloud.example.org', count: 30 }));
  await expect(section.locator('[data-offsite-change]')).toBeVisible();
  await section.locator('[data-offsite-off]').click();
  await expect(page.getByRole('alertdialog', { name: t('backup.offsite.offDialog.title') })).toBeVisible();
  await vos.check('Außer Haus: Abschalten fragen');
});
