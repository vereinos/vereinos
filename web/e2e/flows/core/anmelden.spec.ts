import { expect, test } from '../../src/check.ts';
import { ADMIN, pace, savePasskey, usePasskey, withLock } from '../../src/core.ts';
import { texts } from '../../src/i18n.ts';

// Sign-in with a passkey in a fresh context, without the session of the
// set-up: sign-in page with "Stay signed in on this device" (ticked),
// "Sign in with passkey" (the passkey of the set-up in a virtual
// authenticator), desk, the devices on the security page, sign out. Signs out its own session
// only. The views sign in one after the other (see usePasskey). No trace:
// the passkey goes in through CDP.
const t = texts('app');
const top = texts('topbar');

test.use({ storageState: { cookies: [], origins: [] }, trace: 'off' });

test('Anmelden', async ({ page, vos }) => {
  // Signed out, the app asks GET /api/v1/me whether a guest is signed in.
  vos.expectAnswer('/api/v1/me', 401);
  await page.goto('/');
  await expect(page).toHaveURL(/\/anmelden$/);
  await expect(page.getByRole('heading', { level: 1, name: t('auth.signIn.title') })).toBeVisible();
  await expect(page.getByRole('checkbox', { name: t('auth.signIn.remember') })).toBeChecked();
  await vos.check('Anmeldeseite');

  // Under another address than public_url the core sends the browser there.
  await page.goto('http://127.0.0.1:8300/anmelden?x=1');
  await expect(page).toHaveURL('http://localhost:8300/anmelden?x=1');

  await withLock('passkey-admin', async () => {
    const passkey = await usePasskey(page, 'admin');
    await pace(2);
    await page.getByRole('button', { name: t('auth.signIn.submit') }).click();
    await expect(page).toHaveURL(/\/$/);
    await savePasskey(passkey, 'admin');
  });
  await expect(page.getByRole('navigation', { name: t('nav.label') })).toBeVisible();
  await vos.check('Schreibtisch nach der Anmeldung');

  await page.goto('/konto/sicherheit');
  const devices = page.getByRole('region', { name: t('auth.security.devices.title') });
  // Other flows may be signed in as well; this device is listed once.
  const current = devices.getByRole('listitem').filter({ hasText: t('auth.security.devices.thisDevice') });
  await expect(current).toHaveCount(1);
  await expect(current.getByText(t('auth.security.devices.stays'))).toBeVisible();
  await vos.check('Geräte');

  await page.getByRole('button', { name: new RegExp(top('profileSettings')) }).click();
  await expect(page.getByText(t('auth.account.signedInAs', { name: ADMIN }))).toBeVisible();
  await vos.check('Profil und Einstellungen');
  await page.getByRole('button', { name: t('auth.account.signOut'), exact: true }).click();
  await expect(page).toHaveURL(/\/anmelden$/);
  await expect(page.getByRole('button', { name: t('auth.signIn.submit') })).toBeVisible();
  await vos.check('Abgemeldet');
});
