import { expect, test } from '../../src/check.ts';
import { MEMBERS } from '../../src/core.ts';
import { texts } from '../../src/i18n.ts';

// The invitation dialog of a member with the switch "Link per E-Mail
// senden" and then the result with link and QR code. page.route answers
// the advance query, the creation and the state of the mail in the
// background (queued, then a failed delivery), so nothing is stored and no
// mail leaves: the set-up has no mailbox, and a real invitation would need
// a fresh confirmation and change what other flows read. A second round
// plays "address_from_scope": a department leader set the address last,
// so the dialog asks to check it and the switch starts off.
const t = texts('app');

const LINK = 'http://localhost:8300/einladung#browsercheck-not-a-real-token';

test('Einladung per E-Mail', async ({ page, vos }) => {
  let fromScope = false;
  await page.route('**/api/v1/accounts/invites/mail?*', (route) =>
    route.fulfill({ json: { available: true, reason: null, address_from_scope: fromScope } }),
  );
  await page.route('**/api/v1/accounts/invites', async (route) => {
    if (route.request().method() !== 'POST') return route.fallback();
    const now = new Date();
    return route.fulfill({
      status: 201,
      json: {
        id: '00000000-0000-4000-8000-0000000000e1',
        member_id: '00000000-0000-4000-8000-0000000000e2',
        created_at: now.toISOString(),
        expires_at: new Date(now.getTime() + 7 * 24 * 3600 * 1000).toISOString(),
        link: LINK,
        // A 21 × 21 QR code of light modules is enough for the layout.
        qr: { size: 21, modules: 'A'.repeat(76) },
        mail: 'queued',
      },
    });
  });
  // The dialog asks every 3 s; the first answer says queued, the next one
  // the end of the mail.
  let polls = 0;
  await page.route('**/api/v1/accounts/invites/*/mail', (route) =>
    route.fulfill({ json: polls++ === 0 ? { status: 'queued', retry_at: null } : { status: 'timeout', retry_at: null } }),
  );

  const anna = MEMBERS[0]!;
  await page.goto('/verwaltung/mitglieder');
  await page
    .getByRole('list', { name: t('members.list.title') })
    .getByRole('link', { name: t('members.list.name', { family: anna.family_name, given: anna.given_name }) })
    .click();
  await expect(page.getByRole('heading', { level: 1, name: `${anna.given_name} ${anna.family_name}` })).toBeVisible();

  await page.getByRole('button', { name: t('accounts.access.invite'), exact: true }).click();
  const ask = page.getByRole('dialog', { name: t('accounts.inviteDialog.askTitle') });
  await expect(ask.getByRole('switch', { name: t('accounts.inviteDialog.sendMail') })).toBeChecked();
  await expect(ask.getByText(t('accounts.inviteDialog.addressFromScope'))).toHaveCount(0);
  await vos.check('Frage mit Schalter');

  await ask.getByRole('button', { name: t('accounts.inviteDialog.createAndSend') }).click();
  const issued = page.getByRole('dialog', { name: t('accounts.inviteDialog.title') });
  await expect(issued.getByRole('status').filter({ hasText: t('accounts.inviteDialog.mail.queued') })).toBeVisible();
  await expect(issued.getByLabel(t('accounts.inviteDialog.linkLabel'), { exact: true })).toHaveValue(LINK);
  await vos.check('Wird im Hintergrund gesendet');
  await expect(issued.getByRole('alert')).toContainText(t('accounts.inviteDialog.mail.passOn'), { timeout: 15_000 });
  await expect(issued.getByLabel(t('accounts.inviteDialog.linkLabel'), { exact: true })).toHaveValue(LINK);
  await expect(issued.getByRole('img', { name: t('accounts.inviteDialog.qrLabel') })).toBeVisible();
  await vos.check('Ergebnis mit Link');
  await issued.getByRole('button', { name: t('accounts.inviteDialog.done') }).click();
  await expect(issued).toBeHidden();

  // The address came from a department leader: a note, and the switch is off.
  fromScope = true;
  // With an open invitation, a new link is under "More actions".
  await page.locator('[data-more-actions] summary').click();
  await page.getByRole('button', { name: t('accounts.access.newLink'), exact: true }).click();
  await expect(ask.getByText(t('accounts.inviteDialog.addressFromScope'))).toBeVisible();
  await expect(ask.getByRole('switch', { name: t('accounts.inviteDialog.sendMail') })).not.toBeChecked();
  await vos.check('Adresse von der Abteilungsleitung');
  await ask.getByRole('button', { name: t('accounts.inviteDialog.cancel') }).click();
  await expect(ask).toBeHidden();
});
