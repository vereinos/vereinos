import type { BrowserContext, Page } from '@playwright/test';
import { expect, test } from '../../src/check.ts';
import { ADMIN, pace, removeAuthenticator, savePasskey, usePasskey, withLock } from '../../src/core.ts';
import { texts } from '../../src/i18n.ts';

// Guests (docs/konzept-gastkonten.md): the administrator, linked with a
// member by the set-up, allows guests and invites a helper through the
// assistant of "My helpers". The same page, without the cookie of the
// administrator, redeems the link as the phone of the guest would: name,
// "Accept", "Later" for the passkey, the waiting page, "My guest access".
// With the cookie back, the helper stands in the list with its device,
// and "End access" ends it. Every project invites its own helper; the
// core allows 10 links a day and 5 open invitations per member, enough
// for the four projects of this flow and the one of gaeste-messenger.
const t = texts('app');

type Cookies = Awaited<ReturnType<BrowserContext['cookies']>>;

/** Puts next in place of the cookies of page's context and returns the old ones. */
async function swapCookies(page: Page, next: Cookies): Promise<Cookies> {
  const before = await page.context().cookies();
  await page.context().clearCookies();
  if (next.length > 0) await page.context().addCookies(next);
  return before;
}

/**
 * Clicks action, which needs a fresh confirmation: the reauth dialog of
 * the page asks for the passkey of the administrator unless another view
 * confirmed the shared session a moment ago.
 */
async function withFreshConfirmation(page: Page, action: () => Promise<void>, done: () => Promise<void>) {
  await withLock('passkey-admin', async () => {
    const passkey = await usePasskey(page, 'admin');
    try {
      await action();
      const confirm = page.getByRole('button', { name: t('auth.security.reauth.passkey') });
      await expect(confirm.or(page.getByRole('heading', { name: t('helpers.invite.title.link') }))).toBeVisible();
      if (await confirm.isVisible()) {
        await pace(2);
        await confirm.click();
      }
      await done();
      await savePasskey(passkey, 'admin');
    } finally {
      await removeAuthenticator(passkey);
    }
  });
}

test('Gäste', async ({ page, vos }, info) => {
  const helper = `Helfer ${info.project.name}`;
  const note = `Notiz ${info.project.name}`;

  // 1. Allow guests (only switched on, never off: the other projects need it too).
  await page.goto('/verwaltung/verein');
  const allow = page.getByRole('switch', { name: t('admin.club.guests.label') });
  await expect(allow).toBeVisible();
  if (!(await allow.isChecked())) await allow.click();
  await expect(allow).toBeChecked();
  await vos.check('Gäste zulassen');

  // 2. Invite with the assistant.
  await page.goto('/konto/helfer');
  await expect(page.getByRole('heading', { level: 1, name: t('helpers.title') })).toBeVisible();
  await vos.check('Meine Helfer');
  await page.getByRole('button', { name: t('helpers.invite.button') }).click();
  const wizard = page.getByRole('dialog');
  await expect(wizard.getByRole('heading', { name: t('helpers.invite.title.intro') })).toBeFocused();
  await expect(wizard.getByRole('button', { name: t('helpers.invite.later') })).toBeVisible();
  await expect(wizard.getByRole('button', { name: t('helpers.invite.notNow') })).toBeVisible();
  await vos.check('Assistent: Erklärung');
  await wizard.getByRole('button', { name: t('helpers.invite.next') }).click();
  await wizard.getByLabel(t('helpers.invite.labelLabel')).fill(note);
  await vos.check('Assistent: Notiz');
  let link = '';
  await withFreshConfirmation(
    page,
    () => wizard.getByRole('button', { name: t('helpers.invite.create') }).click(),
    async () => {
      const share = page.getByRole('dialog').filter({ has: page.getByRole('heading', { name: t('helpers.invite.title.link') }) });
      await expect(share.getByRole('img', { name: t('helpers.share.qrLabel') })).toBeVisible();
      link = await share.getByLabel(t('helpers.share.linkLabel'), { exact: true }).inputValue();
    },
  );
  expect(link).toMatch(/\/gast#.+/);
  await vos.check('Assistent: Link teilen');
  await page.getByRole('button', { name: t('helpers.invite.done') }).click();
  await expect(page.getByText(note)).toBeVisible();

  // 3. The phone of the guest: no session of the administrator. Signed
  // out, the app asks GET /api/v1/me whether a guest is signed in.
  vos.expectAnswer('/api/v1/me', 401);
  const admin = await swapCookies(page, []);
  await pace(1);
  await page.goto(link);
  await expect(page.getByRole('heading', { level: 1, name: t('guests.accept.invite.title', { host: ADMIN }) })).toBeVisible();
  await expect(page).toHaveURL(/\/gast$/);
  await expect(page.getByText(t('guests.privacy.age'))).toBeVisible();
  await vos.check('Einladung');
  await page.getByLabel(t('guests.accept.invite.nameLabel')).fill(helper);
  await pace(1);
  await page.getByRole('button', { name: t('guests.accept.invite.submit'), exact: true }).click();
  const passkey = page.getByRole('dialog', { name: t('guests.passkey.title') });
  await expect(passkey.getByRole('button', { name: t('guests.passkey.later') })).toBeVisible();
  await vos.check('Passkey einrichten?');
  await passkey.getByRole('button', { name: t('guests.passkey.later') }).click();
  await expect(page).toHaveURL(/\/gast\/start$/);
  await expect(page.getByRole('heading', { level: 1, name: t('guestStart.title') })).toBeVisible();
  await expect(page.getByText(t('guestStart.oneHost', { name: ADMIN }))).toBeVisible();
  await vos.check('Warteseite');

  await page.getByRole('button', { name: t('guestAccess.menu.label') }).click();
  await vos.check('Menü Abmelden');
  await page.locator('[data-guest-menu]').getByRole('link', { name: t('guestAccess.menu.access') }).click();
  await expect(page.getByRole('heading', { level: 1, name: t('guestAccess.title') })).toBeVisible();
  await expect(page.getByLabel(t('guestAccess.name.label'))).toHaveValue(helper);
  await expect(page.getByRole('heading', { name: t('guestAccess.hosts.title') })).toBeVisible();
  await expect(page.getByText(ADMIN, { exact: true })).toBeVisible();
  await vos.check('Mein Gastzugang');

  // 4. Back as the administrator: the helper with its device, then end the access.
  await swapCookies(page, admin);
  await page.goto('/konto/helfer');
  const item = page.getByRole('listitem').filter({ hasText: helper });
  await expect(item.getByText(t('helpers.list.passkeyNo'))).toBeVisible();
  // A device such as "Windows · Chrome, seit …" instead of "No device signed in".
  await expect(item.getByText(t('helpers.list.device', { device: '', date: '' }))).toBeVisible();
  await expect(item.getByText(t('helpers.list.noDevice'))).toHaveCount(0);
  await vos.check('Helfer mit Gerät');
  await item.getByRole('button', { name: t('helpers.remove.label', { name: helper }) }).click();
  const confirm = page.getByRole('dialog', { name: t('helpers.remove.title') });
  await vos.check('Zugang beenden?');
  await confirm.getByRole('button', { name: t('helpers.remove.confirm') }).click();
  await expect(page.getByText(t('helpers.remove.done', { name: helper }))).toBeVisible();
  await expect(page.getByRole('listitem').filter({ hasText: helper })).toHaveCount(0);
  await vos.check('Zugang beendet');
});
