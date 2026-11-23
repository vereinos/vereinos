import { expect, test } from '../../src/check.ts';
import { texts } from '../../src/i18n.ts';

// Administration → Club mail (docs/e-mail.md, "Rundmail"). The core of
// --core has no mailbox, so its real answer shows the hint first. Then the
// flow plays a ready mailbox on top of the real targets, the preview and
// the send with page.route: nothing is queued and no mail leaves, and the
// send needs no fresh confirmation.
const t = texts('app');
const API = '/api/v1/mail/broadcasts';

const RUN = {
  id: '00000000-0000-4000-8000-0000000000b1',
  created_by: 'browsercheck',
  target: { kind: 'department', id: 'd-played' },
  target_name: 'Fußball / Jugend',
  lang: 'de',
  status: 'sending',
  recipients: 24,
  sent: 7,
  failed: 1,
  skipped_objection: 2,
  skipped_no_address: 3,
  created_at: '2026-11-20T10:00:00Z',
  finished_at: null,
  mandatory: true,
  retry_at: '2026-11-20T10:05:00Z',
};

// A second run, paused by its sender: the mark and "Fortsetzen".
const PAUSED = {
  ...RUN,
  id: '00000000-0000-4000-8000-0000000000b2',
  target_name: 'Tennis',
  mandatory: false,
  retry_at: null,
  sent: 3,
  created_at: '2026-11-20T09:00:00Z',
  paused_at: '2026-11-20T09:30:00Z',
};

test('Rundmail', async ({ page, vos }) => {
  await page.goto('/verwaltung');
  await page.locator('main a[href="/verwaltung/rundmail"]').first().click();
  await expect(page).toHaveURL(/\/verwaltung\/rundmail$/);
  await expect(page.getByRole('heading', { level: 1, name: t('broadcast.title') })).toBeVisible();
  const intro = page.getByRole('region', { name: t('broadcast.wizard.title') });
  await expect(intro.getByRole('button', { name: t('broadcast.wizard.later') })).toBeVisible();
  await expect(intro.getByRole('button', { name: t('broadcast.wizard.notNow') })).toBeVisible();
  await vos.check('Assistent');

  await intro.getByRole('button', { name: t('broadcast.wizard.notNow') }).click();
  await expect(page.locator('[data-mailbox-hint]')).toContainText(t('broadcast.mailbox.notConfigured'));
  await vos.check('Ohne Postfach');

  // From here a ready mailbox, a preview and a send, played.
  let sent = false;
  await page.route(`**${API}/targets`, async (route) => {
    const real = (await (await route.fetch()).json()) as { departments: { id: string; name: string }[]; groups: unknown[] };
    const departments = real.departments.length > 0 ? real.departments : [{ id: 'd-played', name: 'Fußball / Jugend' }];
    return route.fulfill({ json: { ...real, departments, mailbox: 'ready' } });
  });
  await page.route(`**${API}/preview`, (route) => route.fulfill({ json: { recipients: 24, no_address: 3, objected: 2 } }));
  await page.route(`**${API}`, (route) => {
    if (route.request().method() === 'POST') {
      sent = true;
      return route.fulfill({ status: 202, json: { id: RUN.id } });
    }
    return route.fulfill({ json: { runs: sent ? [RUN, PAUSED] : [] } });
  });
  await page.reload();
  const target = page.getByLabel(t('broadcast.target.label'));
  await expect(target).toBeVisible();
  await vos.check('Schritt 1: Ziel');
  // The administrator holds the right club-wide: the mandatory notice.
  const mandatory = page.getByRole('switch', { name: t('broadcast.mandatory.label') });
  await mandatory.check();
  await expect(target.locator('option', { hasText: t('broadcast.target.club') })).toHaveCount(1);
  await vos.check('Pflichtmitteilung');
  await mandatory.uncheck();
  const first = await target.locator('option').nth(1).getAttribute('value');
  await target.selectOption(first ?? '');
  await page.getByRole('button', { name: t('broadcast.next') }).click();

  await page.getByLabel(t('broadcast.text.subject')).fill('Training am Samstag fällt aus');
  await page.getByLabel(t('broadcast.text.text')).fill('Hallo zusammen,\n\ndas Training am Samstag fällt wegen des Platzes aus.\n\nViele Grüße');
  await vos.check('Schritt 2: Text');
  await page.getByRole('button', { name: t('broadcast.toPreview') }).click();
  await expect(page.locator('[data-counts]')).toContainText('24');
  await vos.check('Schritt 3: Vorschau');

  await page.getByRole('button', { name: t('broadcast.send'), exact: true }).click();
  const confirm = page.getByRole('alertdialog', { name: t('broadcast.confirm.title') });
  await expect(confirm).toBeVisible();
  await vos.check('Bestätigung');
  await confirm.getByRole('button', { name: t('broadcast.confirm.send') }).click();
  await expect(page.locator('[data-message]')).toHaveText(t('broadcast.sent'));
  await expect(page.locator('[data-run]').first()).toContainText('7');
  await expect(page.locator('[data-run]').first().getByRole('button', { name: t('broadcast.runs.pause') })).toBeVisible();
  const paused = page.locator('[data-run]').nth(1);
  await expect(paused.locator('[data-run-paused]')).toHaveText(t('broadcast.runs.pausedBadge'));
  await expect(paused.getByRole('button', { name: t('broadcast.runs.resume') })).toBeVisible();
  await vos.check('Läufe');

  // A department leader with core.mail.mandatory for one department
  // (K5-ii-d), played: the switch, only that department, the basis and the
  // number of members who unsubscribed in the confirmation.
  await page.unroute(`**${API}/targets`);
  await page.route(`**${API}/targets`, (route) =>
    route.fulfill({
      json: {
        departments: [
          { id: 'd-played', name: 'Fußball / Jugend', mandatory: true },
          { id: 'd-other', name: 'Tennis', mandatory: false },
        ],
        groups: [],
        mailbox: 'ready',
        mandatory: 'departments',
      },
    }),
  );
  await page.reload();
  const scopedSwitch = page.getByRole('switch', { name: t('broadcast.mandatory.label') });
  await scopedSwitch.check();
  await expect(target.locator('option', { hasText: t('broadcast.target.club') })).toHaveCount(0);
  await expect(target.locator('option', { hasText: 'Tennis' })).toHaveCount(0);
  await target.selectOption('department:d-played');
  await vos.check('Pflichtmitteilung im Bereich');
  await page.getByRole('button', { name: t('broadcast.next') }).click();
  const basis = page.getByLabel(t('broadcast.text.basis'), { exact: true });
  await expect(basis).toHaveAttribute('placeholder', t('broadcast.text.basisPlaceholder'));
  await basis.fill('§ 9 Abteilungsordnung');
  await page.getByLabel(t('broadcast.text.subject')).fill('Einladung zur Abteilungsversammlung');
  await page.getByLabel(t('broadcast.text.text')).fill('Hallo zusammen,\n\ndie Abteilungsversammlung ist am 5. Dezember um 19 Uhr.');
  await vos.check('Grundlage');
  await page.getByRole('button', { name: t('broadcast.toPreview') }).click();
  await expect(page.locator('[data-counts]')).toContainText('24');
  await expect(page.locator('[data-footer-text]')).toContainText('nach Satzung oder Abteilungsordnung');
  await page.getByRole('button', { name: t('broadcast.send'), exact: true }).click();
  const scopedConfirm = page.getByRole('alertdialog', { name: t('broadcast.confirm.title') });
  await expect(scopedConfirm).toContainText('Fußball / Jugend');
  await expect(scopedConfirm.locator('[data-confirm-objected]')).toHaveText(t('broadcast.confirm.objected_other', { count: 2 }));
  await vos.check('Bestätigung Pflichtmitteilung im Bereich');
  await scopedConfirm.getByRole('button', { name: t('broadcast.cancel') }).click();
  await expect(scopedConfirm).toBeHidden();
});
