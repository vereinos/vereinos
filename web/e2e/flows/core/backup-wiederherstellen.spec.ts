import { existsSync, readFileSync, writeFileSync } from 'node:fs';
import path from 'node:path';
import type { Page } from '@playwright/test';
import { expect, test } from '../../src/check.ts';
import { CORE_DIR, DEPARTMENTS, api, request, withFreshConfirmation } from '../../src/core.ts';
import { onPhone } from '../../src/desktop.ts';
import { env } from '../../src/env.ts';
import { startsWith, texts } from '../../src/i18n.ts';
import { identityKeys } from '../../src/redact.ts';

// Restoring a core backup in the browser (docs/backup.md, "Im Browser";
// help docs/hilfe/de/backup-wiederherstellen.md) on the real core. After
// the set-up, scripts/browsercheck made a core backup of its data in
// VOS_BACKUP_DIR with a throwaway key pair; VOS_E2E_RESTORE_IDENTITY opens
// it, VOS_E2E_RESTORE_OTHER does not.
//
// The limit of the check: the exchange itself is the root service
// vos-core-restore (vos-upgrade, systemd), which the container lacks. The
// flow goes up to the order: the core takes it (202), the session stands
// at "requested" and the assistant shows the progress. Without the
// service the core drops the order after 60 s (not_taken); the flow does
// not wait for that. The exchange, the rollback and the result are Go
// tests (core/cmd/vos-upgrade, core/cmd/vos-core) and the run on Debian 13
// (docs/abnahme-debian-vm.md).
//
// One session at a time on the core, and a taken order holds it for 60 s:
// so only the desktop projects run the assistant, one after the other. The
// first to come (they start in any order) claims the run up to the preview
// and ends it with "Not now"; the second waits for it and goes on up to
// the order. The phones only see that it waits for a computer. No retry:
// a second try of the first would claim the run again while the second
// holds the session.
//
// No trace: it would keep the identities that the flow fills in (the
// reporter blacks out its texts, not the archive of a trace). For the same
// reason the field is emptied before the screenshot of a failed step.
const t = texts('app');

test.use({ trace: 'off' });
test.describe.configure({ retries: 0 });
const API = '/api/v1/system/backup/restore';
const CLAIM = path.join(CORE_DIR, 'restore-first');
const FIRST_DONE = path.join(CORE_DIR, 'restore-first.done');

/** Whether project comes first: the claim is made once, atomically. */
function first(project: string): boolean {
  try {
    writeFileSync(CLAIM, project, { flag: 'wx' });
    return true;
  } catch {
    return readFileSync(CLAIM, 'utf8') === project;
  }
}

interface Status {
  backups: { name: string; created_at: string }[];
  session: { id: string; state: string; code?: string; preview?: { members: number } } | null;
}

async function status(page: Page): Promise<Status> {
  const res = await request(page, 'GET', API);
  expect(res.status, `GET ${API}`).toBe(200);
  return res.body as Status;
}

test('Backup wiederherstellen', async ({ page, vos }, info) => {
  const project = info.project.name;
  await page.goto('/verwaltung/backup');
  const section = page.locator('[data-restore-section]');
  await expect(section.getByRole('heading', { name: t('backup.restore.title.section') })).toBeVisible();
  await expect(section.getByRole('link', { name: startsWith(t('backup.restore.help')) })).toHaveAttribute('href', '/hilfe/backup-wiederherstellen');

  if (onPhone()) {
    await expect(section.locator('[data-restore-desktop-only]')).toContainText(t('backup.restore.desktopOnly'));
    await section.scrollIntoViewIfNeeded();
    await vos.check('Am Handy: nur am Computer');
    return;
  }

  const dryRun = first(project);
  try {
    if (!dryRun) {
      // After the first project, whose session must be gone first.
      await expect.poll(() => existsSync(FIRST_DONE), { timeout: 45_000, intervals: [500] }).toBe(true);
      await page.reload();
    }
    const before = await status(page);
    expect(before.backups.length, 'the core backup of scripts/browsercheck').toBeGreaterThan(0);
    expect(before.session, 'no session left by another flow').toBeNull();
    const newest = before.backups[0]!;

    // Data changed after the backup: a member of this project, in a
    // department no other flow counts.
    const { departments } = (await api(page, 'GET', '/api/v1/departments')) as { departments: { id: string; name: string }[] };
    const turnen = departments.find((d) => d.name === DEPARTMENTS[1]!.name)!.id;
    await api(page, 'POST', '/api/v1/members', { given_name: 'Rita', family_name: `Rückweg-${project}`, joined_on: '2025-01-01', department_id: turnen });

    await section.locator('[data-restore-start]').click();
    const intro = page.getByRole('dialog', { name: t('backup.restore.title.intro') });
    await expect(intro.locator('[data-restore-later]')).toHaveText(t('backup.restore.later'));
    await expect(intro.locator('[data-restore-not-now]')).toHaveText(t('backup.restore.notNow'));
    await expect(intro.getByRole('link', { name: startsWith(t('backup.restore.help')) })).toHaveAttribute('href', '/hilfe/backup-wiederherstellen');
    await vos.check('Assistent: Erklärung');
    await intro.getByRole('button', { name: t('backup.restore.next') }).click();

    const source = page.getByRole('dialog', { name: t('backup.restore.title.source') });
    const option = source.locator(`[data-restore-backup="${newest.name}"]`);
    await expect(option).toContainText(t('backup.restore.source.newest'));
    await vos.check('Assistent: Backup wählen');
    await option.click();
    await source.locator('[data-restore-next]').click();

    // A wrong identity: the core says so, the choice stays.
    const identity = page.getByRole('dialog', { name: t('backup.restore.title.identity') });
    await expect(identity.locator('[data-restore-identity]')).toHaveAttribute('autocomplete', 'off');
    await expect(identity.getByRole('link', { name: startsWith(t('backup.restore.identity.help')) })).toHaveAttribute('href', '/hilfe/backup-wiederherstellen#identitaet');
    await vos.check('Assistent: Identität');
    expect(env.restoreOther, 'VOS_E2E_RESTORE_OTHER is missing (scripts/browsercheck --core)').not.toBe('');
    await identity.locator('[data-restore-identity]').fill(env.restoreOther);
    await identity.locator('[data-restore-check]').click();
    await expect(identity.locator('[data-restore-problem="no_identity_match"]')).toHaveText(t('backup.restore.code.no_identity_match'), { timeout: 30_000 });
    await expect(identity.locator('[data-restore-identity]')).toHaveValue('');
    await vos.check('Assistent: falsche Identität');

    // The right one: the preview of the backup.
    await identity.locator('[data-restore-identity]').fill(env.restoreIdentity);
    await identity.locator('[data-restore-check]').click();
    const preview = page.getByRole('dialog', { name: t('backup.restore.title.preview') });
    await expect(preview.locator('[data-restore-preview]')).toBeVisible({ timeout: 30_000 });
    const checked = await status(page);
    expect(checked.session?.state).toBe('ready');
    const members = checked.session!.preview!.members;
    await expect(preview.locator('[data-restore-counts]')).toContainText(t(`backup.restore.preview.members_${members === 1 ? 'one' : 'other'}`, { count: members }));
    const now = (await api(page, 'GET', '/api/v1/members?status=all&limit=500')) as { members: unknown[] };
    expect(members, 'the member added after the backup is not in it').toBeLessThan(now.members.length);
    await expect(preview.locator('[data-restore-version="same"]')).toHaveText(t('backup.restore.preview.version.same'));
    await expect(preview.locator('[data-restore-warning]')).toContainText(t('backup.restore.preview.replaceText'));
    await expect(preview.locator('[data-restore-pre-backup="off"]')).toHaveText(t('backup.restore.preview.preBackupOff'));
    await expect(preview.locator('[data-restore-you="yes"]')).toHaveText(t('backup.restore.preview.youExist'));
    await expect(preview.locator('[data-restore-other]')).toHaveCount(0);
    await expect(preview.getByText(t('backup.restore.preview.unavailable'))).toBeVisible();
    // Nothing of the identity in the page or the storage of the browser.
    const stored = await page.evaluate(() => JSON.stringify({ ...window.localStorage, ...window.sessionStorage }) + document.body.innerHTML);
    for (const key of identityKeys(env.restoreIdentity)) expect(stored.includes(key), 'identity in the page or the storage').toBe(false);
    await vos.check('Assistent: Was passiert');

    if (dryRun) {
      // "Not now" discards the checked backup on the server.
      await preview.locator('[data-restore-not-now]').click();
      await expect(preview).toBeHidden();
      await expect.poll(async () => (await status(page)).session).toBeNull();
      await expect(section.locator('[data-restore-start]')).toBeVisible();
      return;
    }

    // The order, confirmed with the passkey: the core takes it.
    const progress = page.getByRole('dialog', { name: t('backup.restore.title.progress') });
    await withFreshConfirmation(page, () => preview.locator('[data-restore-apply]').click(), progress);
    await expect(progress.locator('[data-restore-progress="waiting"]')).toBeVisible();
    await expect(progress.locator('[data-restore-steps] li')).toHaveCount(5);
    expect((await status(page)).session?.state).toBe('requested');
    await vos.check('Auftrag erteilt');
  } finally {
    const field = page.locator('[data-restore-identity]');
    if (!page.isClosed() && (await field.count()) > 0) await field.fill('', { timeout: 2_000 }).catch(() => undefined);
    if (dryRun) {
      // Also after a failure: the second project needs the core without a session.
      if (!page.isClosed()) {
        const left = await status(page).catch(() => null);
        if (left?.session) await request(page, 'DELETE', API).catch(() => undefined);
      }
      writeFileSync(FIRST_DONE, '');
    }
  }
});
