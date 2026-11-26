import type { BrowserContext, Page, TestInfo } from '@playwright/test';
import { expect, test } from '../../src/check.ts';
import { day } from '../../src/i18n.ts';
import { confirmRestore, giveAs, member, signIn, slot, t } from './steps.ts';

// The test person of a browser context (vos-testcore PersonCookie): "ida"
// is member 1001 of the register with an account and without any right of
// the module. Like the guests of imkerei/gast-handy the cookie needs
// SameSite=None and Secure: the module asks the core from its own host.
const PERSON_COOKIE = 'vos_testcore_person';

/** The host of the test core: the module host without its first label. */
function coreHost(info: TestInfo): string {
  return new URL(String(info.project.use.baseURL)).hostname.split('.').slice(1).join('.');
}

async function signInAsIda(context: BrowserContext, info: TestInfo): Promise<void> {
  await context.clearCookies();
  await context.addCookies([{ name: PERSON_COOKIE, value: 'ida', domain: coreHost(info), path: '/', sameSite: 'None', secure: true }]);
}

/** Issues a receipt for the open donation of donor over cents through the API, as the dialog would; returns its number. */
async function issueFor(page: Page, donor: string, cents: number): Promise<string> {
  const out = await page.evaluate(
    async ({ donor, cents }) => {
      const json = { 'Content-Type': 'application/json' };
      const list = (await (await fetch(`/api/donations?donor_id=${encodeURIComponent(donor)}`)).json()) as { id: string; amount_cents: number; covered: unknown }[];
      const d = list.find((x) => x.amount_cents === cents && x.covered === null);
      if (!d) return { error: 'donation missing' };
      const r = await fetch('/api/receipts', {
        method: 'POST',
        headers: json,
        body: JSON.stringify({ donation_id: d.id, recipient: { street: 'Apfelweg 1', postcode: '09113', city: 'Chemnitz' }, confirm: true, liability_ack: true }),
      });
      if (!r.ok) return { error: `receipt ${r.status}` };
      return { number: r.headers.get('X-Receipt-Number') ?? '' };
    },
    { donor, cents },
  );
  if ('error' in out) throw new Error(`issueFor: ${out.error}`);
  return out.number!;
}

// "Meine Spenden" (S5-i): the treasurer Anna enters a donation of member
// 1001 and issues a receipt (through the API, after the numbers of the
// restore); then Ida, that member, signs in without any right of the
// module: "/" leads to /mine, no menu, the hints on the copy and the audit log, her receipt
// and donation; "Abschrift ansehen" opens the copy in a new window with
// the footer of a copy, never "Zweitschrift". The four projects share
// Ida: each looks only for its own number and amount.
test('Meine Spenden', async ({ page, context, vos }, info) => {
  test.setTimeout(180_000);
  const n = slot(info);
  const cents = 5100 + n * 100;
  const amount = `${51 + n},00`;
  await signIn(page, vos);
  await confirmRestore(page, vos);
  const donor = await giveAs(page, member(0), [[day(), cents]]);
  const number = await issueFor(page, donor, cents);
  expect(number).toMatch(/^\d{4}-\d{4}$/);

  await signInAsIda(context, info);
  await page.goto('/login');
  await expect(page.getByRole('heading', { level: 1, name: t('mine.title') })).toBeVisible();
  await expect(page).toHaveURL(/\/mine$/);
  await expect(page.getByRole('navigation', { name: t('app.name') })).toHaveCount(0);
  await expect(page.getByText(t('mine.copyNote'), { exact: true })).toBeVisible();
  await expect(page.getByText(t('mine.privacy'), { exact: true })).toBeVisible();
  const receipts = page.getByRole('region', { name: t('mine.receipts') });
  await expect(receipts.getByText(t('mine.number', { number }), { exact: true })).toBeVisible();
  const donations = page.getByRole('region', { name: t('mine.donations') });
  await expect(donations.getByText(t('mine.covered.receipt', { number }), { exact: true }).first()).toBeVisible();
  await expect(donations).toContainText(amount);
  await vos.check('Ida: Meine Spenden');

  const popup = page.waitForEvent('popup');
  await receipts.getByRole('button', { name: t('mine.copyLabel', { number }), exact: true }).click();
  const win = await popup;
  await win.waitForURL(/^blob:/);
  await win.waitForLoadState('load');
  expect(await win.evaluate(() => window.opener)).toBeNull();
  await expect(win.locator('footer')).toContainText(`Abschrift für deine Unterlagen – keine Zuwendungsbestätigung · Nr. ${number}`);
  await expect(win.locator('body')).not.toContainText('Zweitschrift');
  await win.close();
  await vos.check('Ida: Abschrift geöffnet');
});
