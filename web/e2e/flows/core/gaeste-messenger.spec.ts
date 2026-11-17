import { devices } from '@playwright/test';
import { expect, test } from '../../src/check.ts';
import { ADMIN, api, pace, removeAuthenticator, savePasskey, usePasskey, withLock } from '../../src/core.ts';
import { texts } from '../../src/i18n.ts';

// A guest link in the built-in browser of a messenger: the core sees
// "WhatsApp" in the User-Agent (peek answers in_app), so /gast first
// shows "Open in the browser" with the steps, "Copy link" and "Continue
// here anyway", which leads to the invitation. Nothing is redeemed: the
// administrator creates the invitation through the API and revokes it at
// the end. One project at a time holds such an invitation (lock), so with
// the flow gaeste no member has more than 5 open invitations.
const t = texts('app');

test.use({ userAgent: `${devices['Pixel 7'].userAgent} WhatsApp/2.24.1` });

test('Gäste im Messenger-Browser', async ({ page, vos }) => {
  await page.goto('/konto/helfer');
  await expect(page.getByRole('heading', { level: 1, name: t('helpers.title') })).toBeVisible();
  await api(page, 'PUT', '/api/v1/club', { guests_enabled: true });

  await withLock('guest-messenger', async () => {
    const invite = await withLock('passkey-admin', async () => {
      const passkey = await usePasskey(page, 'admin');
      try {
        const issued = (await api(page, 'POST', '/api/v1/me/helpers/invites', { label: 'Messenger' })) as { id: string; link: string };
        await savePasskey(passkey, 'admin');
        return issued;
      } finally {
        await removeAuthenticator(passkey);
      }
    });

    const admin = await page.context().cookies();
    await page.context().clearCookies();
    // Signed out, the app asks GET /api/v1/me whether a guest is signed in.
    vos.expectAnswer('/api/v1/me', 401);
    await pace(1);
    await page.goto(invite.link);
    await expect(page.getByRole('heading', { level: 1, name: t('guests.accept.inApp.title') })).toBeVisible();
    await expect(page.getByText(t('guests.accept.inApp.step2'))).toBeVisible();
    await expect(page.getByRole('button', { name: t('guests.accept.inApp.copy') })).toBeVisible();
    await expect(page.getByRole('button', { name: t('guests.accept.invite.submit'), exact: true })).toHaveCount(0);
    await vos.check('Im Browser öffnen');

    await page.getByRole('button', { name: t('guests.accept.inApp.continue') }).click();
    const heading = page.getByRole('heading', { level: 1, name: t('guests.accept.invite.title', { host: ADMIN }) });
    await expect(heading).toBeFocused();
    await expect(page.getByRole('button', { name: t('guests.accept.invite.submit'), exact: true })).toBeVisible();
    await vos.check('Trotzdem hier weiter');

    await page.context().addCookies(admin);
    await api(page, 'DELETE', `/api/v1/me/helpers/invites/${encodeURIComponent(invite.id)}`);
  });
});
