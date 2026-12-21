import { expect, test } from '../../src/check.ts';
import { onPhone } from '../../src/desktop.ts';
import { texts } from '../../src/i18n.ts';

// Step 5 of the club wizard sets up the backup key in place, with the
// assistant of Administration → Backup (docs/backup.md). The wizard answers
// (page.route) at that step, and "Finish" is never clicked, so its state
// stays. The core of --core has no recipients file: keygen is real (a
// throwaway pair, nothing is stored); entering the public key needs root,
// which the container lacks, so that answer and the state afterwards are
// played, as in backup.spec.ts. The clipboard is played too: the headless
// browser has no clipboard to read back.
const t = texts('app');
const API = '/api/v1/system/backup';

test('Einrichtung: Backup-Schlüssel', async ({ page, vos }) => {
  await page.route('**/api/v1/club/wizard', (route) =>
    route.request().method() === 'GET' ? route.fulfill({ json: { state: 'open', step: 4 } }) : route.continue(),
  );
  const run = { requested: 0 };
  await page.route(`**${API}/recipient`, (route) => {
    run.requested++;
    return route.fulfill({ status: 202, json: {} });
  });
  await page.route(`**${API}`, async (route) => {
    if (run.requested === 0) return route.fallback();
    return route.fulfill({ json: { level: 'ok', key: 'ok', supervisor: 'off', grace: true, parts: [] } });
  });
  await page.addInitScript(() => {
    const copied: string[] = [];
    Object.defineProperty(window, '__copied', { value: copied });
    Object.defineProperty(navigator, 'clipboard', {
      configurable: true,
      value: { writeText: (text: string) => (copied.push(text), Promise.resolve()) },
    });
  });

  await page.goto('/verwaltung/verein/einrichten');
  await expect(page.getByRole('heading', { level: 1, name: t('clubWizard.security.title') })).toBeVisible();
  const card = page.getByRole('region', { name: t('clubWizard.security.backupTitle') });
  await expect(card.getByText(t('clubWizard.security.backupText'))).toBeVisible();
  await expect(page.locator('main')).not.toContainText('vos-core');
  await expect(page.getByRole('button', { name: t('clubWizard.later') })).toBeVisible();
  await expect(page.getByRole('button', { name: t('clubWizard.notNow') })).toBeVisible();
  const start = card.getByRole('button', { name: t('clubWizard.security.backupStart') });
  if (onPhone()) {
    // Setting up waits for a computer, said in place; the wizard goes on without it.
    await expect(card.locator('[data-desktop-only="backup"]')).toBeVisible();
    await expect(start).toHaveCount(0);
    await card.scrollIntoViewIfNeeded();
    await vos.check('Schritt 5 am Handy');
    return;
  }
  await card.scrollIntoViewIfNeeded();
  await vos.check('Schritt 5 ohne Schlüssel');

  await start.click();
  const intro = page.getByRole('dialog', { name: t('backup.setup.title.intro') });
  await expect(intro.getByRole('button', { name: t('backup.setup.notNow') })).toBeVisible();
  await intro.getByRole('button', { name: t('backup.setup.next') }).click();
  const key = page.getByRole('dialog', { name: t('backup.setup.title.key') });
  await key.getByRole('button', { name: t('backup.setup.key.generate') }).click();
  const identity = key.locator('[data-backup-identity]');
  await expect(identity).toHaveText(/^AGE-SECRET-KEY-PQ-1[0-9A-Z]+$/);
  const line = (await identity.textContent()) ?? '';

  await key.getByRole('button', { name: t('backup.setup.key.copy') }).click();
  await expect(key.getByRole('status').filter({ hasText: t('backup.setup.key.copied') })).toBeVisible();
  expect(await page.evaluate(() => (window as unknown as { __copied: string[] }).__copied)).toEqual([line]);
  const download = page.waitForEvent('download');
  await key.getByRole('button', { name: t('backup.setup.key.save') }).click();
  expect((await download).suggestedFilename()).toMatch(/^vereinos-backup-identitaet-\d{4}-\d{2}-\d{2}\.txt$/);
  await vos.check('Schritt 5: Identität');

  await key.getByRole('button', { name: t('backup.setup.next') }).click();
  const confirm = page.getByRole('dialog', { name: t('backup.setup.title.confirm') });
  await confirm.getByLabel(t('backup.setup.confirm.label')).fill(line.slice(-4));
  await confirm.getByRole('button', { name: t('backup.setup.next') }).click();
  const install = page.getByRole('dialog', { name: t('backup.setup.title.install') });
  await install.getByRole('button', { name: t('backup.setup.install.enter') }).click();
  await expect(install.locator('[data-backup-install="done"]')).toHaveText(t('backup.setup.install.done'));
  expect(run.requested).toBe(1);
  await install.getByRole('button', { name: t('backup.setup.finish') }).click();

  // Back in the wizard, still at step 5.
  await expect(page).toHaveURL(/\/verwaltung\/verein\/einrichten$/);
  await expect(card.getByText(t('clubWizard.security.backupDone'))).toBeVisible();
  await expect(card.getByRole('button')).toHaveCount(0);
  await expect(page.locator('body')).not.toContainText('AGE-SECRET');
  const stored = await page.evaluate(() => JSON.stringify({ ...window.localStorage, ...window.sessionStorage }));
  expect(stored).not.toContain('AGE-SECRET');
  await card.scrollIntoViewIfNeeded();
  await vos.check('Schritt 5: eingerichtet');
});
