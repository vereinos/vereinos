import type { Locator, Page, TestInfo } from '@playwright/test';
import { expect, type Vos } from '../../src/check.ts';
import { VIEWS, withLock } from '../../src/core.ts';
import { day, texts } from '../../src/i18n.ts';

/** Texts of the surface and of the top bar. */
export const t = texts('finanzen');
export const bar = texts('topbar');

/** The accounts the flows set up (made up): a bank account and a cash box with a ledger. */
export const BANK = { code: 'K1', name: 'Girokonto' };
export const CASH = { code: 'B1', name: 'Barkasse' };

/** The label of an account as chip and option ("K1 · Girokonto"). */
export function accountLabel(a: { code: string; name: string }): string {
  return t('ledger.accountChip', a);
}

/**
 * The slot of a project, 0 to 3: all four projects share one module and
 * one database, so each takes its own texts and amounts.
 */
export function slot(info: TestInfo): number {
  return Math.max(0, (VIEWS as readonly string[]).indexOf(info.project.name));
}

/** Text with the spaces of Intl (no-break spaces in "12,50 €") as plain ones. */
export function plain(s: string): string {
  return s.replace(/\s/g, ' ');
}

/** The module menu <vos-nav> (sdk/nav.md). */
export function menu(page: Page): Locator {
  return page.getByRole('navigation', { name: t('app.name') });
}

/** Opens an entry of the module menu (three entries, all in the bar). */
export async function openMenuEntry(page: Page, key: string): Promise<void> {
  const entry = menu(page).getByRole('link', { name: t(key), exact: true });
  await entry.click();
  await expect(entry).toHaveAttribute('aria-current', 'page');
}

/** The status line of the page with text. */
export function status(page: Page, text: string): Locator {
  return page.getByRole('status').filter({ hasText: text });
}

/** The help link of the scope points at its section of /hilfe/<help> (finanzen or finanzen-einrichten), or at the page itself without a section. */
export async function expectHelp(scope: Page | Locator, section: string, name = t('help.link'), help = 'finanzen'): Promise<void> {
  const link = scope.getByRole('link', { name, exact: true });
  await expect(link).toHaveAttribute('href', new RegExp(`/hilfe/${help}${section ? `#${section}` : ''}$`));
  await expect(link).toHaveAttribute('target', '_blank');
}

/**
 * What the flows need, written from the page as the setup would (same
 * origin, JSON), only where missing and in turns: the fiscal year of
 * today, the template SPORT, the accounts and their opening balances.
 * The setup wizard takes this over with F2a-iii; the pages of the setup
 * are checked by the flow einrichtung. Throws with the status of a
 * failed call.
 */
export async function ensureSetup(page: Page): Promise<void> {
  const year = Number(day().slice(0, 4));
  await withLock('finanzen-setup', async () => {
    const failed = await page.evaluate(
      async ({ year, bank, cash }) => {
        const json = { 'Content-Type': 'application/json' };
        const send = async (method: string, path: string, body: unknown) => {
          const r = await fetch(path, { method, headers: json, body: JSON.stringify(body) });
          return r.ok ? '' : `${method} ${path} ${r.status}`;
        };
        const years = (await (await fetch('/api/years')).json()) as { year: number }[];
        if (!years.some((y) => y.year === year)) {
          const e = await send('POST', '/api/years', { year });
          if (e) return e;
        }
        const settings = (await (await fetch('/api/settings')).json()) as { template: string | null };
        if (settings.template === null) {
          const e = await send('POST', '/api/categories/template', { template: 'SPORT' });
          if (e) return e;
        }
        type Account = { id: string; code: string; opening_cents: number | null };
        const list = async () => ((await (await fetch(`/api/accounts?year=${year}`)).json()) as { accounts: Account[] }).accounts;
        let accounts = await list();
        if (!accounts.some((a) => a.code === bank.code)) {
          const e = await send('POST', '/api/accounts', { ...bank, kind: 'BANK', default_area: 'IDEELL' });
          if (e) return e;
        }
        if (!accounts.some((a) => a.code === cash.code)) {
          const e = await send('POST', '/api/accounts', { ...cash, kind: 'CASH', cash_mode: 'LEDGER' });
          if (e) return e;
        }
        accounts = await list();
        for (const a of accounts) {
          if (a.opening_cents !== null) continue;
          const e = await send('PUT', `/api/accounts/${a.id}/opening/${year}`, { amount_cents: a.code === bank.code ? 100000 : 5000 });
          if (e) return e;
        }
        return '';
      },
      { year, bank: BANK, cash: CASH },
    );
    if (failed) throw new Error(`setup of the treasury failed: ${failed}`);
  });
}

/** Whether the restore still locks booking (GET /api/restore). */
export async function restoreLocked(page: Page): Promise<boolean> {
  return page.evaluate(async () => ((await (await fetch('/api/restore')).json()) as { locked: boolean }).locked);
}

/**
 * The restore marker of scripts/browsercheck locks booking until the next
 * numbers are confirmed. The projects take turns; whoever finds the lock
 * confirms it in the dialog on the cash book: a value under the
 * suggestion and a missing tick stay at their field, then the
 * suggestions. Afterwards the banner is gone.
 */
export async function confirmRestore(page: Page, vos: Vos): Promise<void> {
  await withLock('finanzen-restore', async () => {
    await page.reload();
    await expect(page.getByRole('heading', { level: 1, name: t('ledger.title') })).toBeVisible();
    const banner = page.getByRole('region', { name: t('restore.title') });
    if (await restoreLocked(page)) {
      await expect(banner).toBeVisible();
      await expectHelp(banner, 'wiederherstellung', t('restore.help'));
      await vos.check('Kassenbuch, Wiederherstellung gesperrt');
      await banner.getByRole('button', { name: t('restore.confirm'), exact: true }).click();
      const dialog = page.getByRole('dialog', { name: t('restore.dialogTitle') });
      await expect(dialog).toBeVisible();
      await expect.poll(() => dialog.evaluate((d) => d.contains(document.activeElement))).toBe(true);
      // Whichever project comes first confirms; the open dialog is checked at 360 px in any case.
      const size = page.viewportSize();
      if (size && size.width > 360) await page.setViewportSize({ width: 360, height: 780 });
      await vos.check('Nummern bestätigen bei 360 px');
      if (size && size.width > 360) await page.setViewportSize(size);
      const year = Number(day().slice(0, 4));
      const field = dialog.getByLabel(t('restore.field', { code: BANK.code, year }), { exact: true });
      const suggested = await field.inputValue();
      expect(Number(suggested)).toBeGreaterThanOrEqual(1);
      await field.fill(String(Number(suggested) - 1));
      await dialog.getByRole('button', { name: t('restore.send'), exact: true }).click();
      await expect(field).toHaveAttribute('aria-invalid', 'true');
      await expect(field).toBeFocused();
      await field.fill(suggested);
      await dialog.getByRole('button', { name: t('restore.send'), exact: true }).click();
      const box = dialog.getByRole('checkbox', { name: t('restore.check') });
      await expect(box).toHaveAttribute('aria-invalid', 'true');
      await vos.check('Nummern bestätigen, Häkchen fehlt');
      await box.check();
      await dialog.getByRole('button', { name: t('restore.send'), exact: true }).click();
      await expect(dialog).toBeHidden();
      await expect(status(page, t('restore.done'))).toBeVisible();
    }
    await expect(banner).toHaveCount(0);
  });
}

/** Signs the test person in, sets the treasury up where needed and confirms the restore: the cash book, where the flows begin. */
export async function signIn(page: Page, vos: Vos): Promise<void> {
  await page.goto('/login');
  await expect(page.getByRole('heading', { level: 1, name: t('ledger.title') })).toBeVisible();
  await expect(page.getByRole('button', { name: bar('apps') })).toBeVisible();
  await expect(menu(page)).toBeVisible();
  await ensureSetup(page);
  await confirmRestore(page, vos);
}

/** The form of /book. */
export function form(page: Page): Locator {
  return page.locator('main form');
}

/** The area chip of the form; n names the line of a split booking. */
export function chip(page: Page, n?: number): Locator {
  const name = n === undefined ? t('area.chip') : `${t('area.chip')}${t('form.lineSuffix', { n })}`;
  return form(page).getByLabel(name, { exact: true });
}

/** A field of the form by its label; n names the line of a split booking. */
export function input(page: Page, key: string, n?: number): Locator {
  const name = n === undefined ? t(key) : `${t(key)}${t('form.lineSuffix', { n })}`;
  return form(page).getByLabel(name, { exact: true });
}

/** Chooses the kind of booking. */
export async function kind(page: Page, k: 'IN' | 'OUT' | 'TRANSFER'): Promise<void> {
  await form(page).getByRole('radio', { name: t(`form.kindName.${k}`), exact: true }).check();
}

/** Books with "Buchen" (or name) and returns the numbers that stand large afterwards. */
export async function bookIt(page: Page, name = t('book.submit')): Promise<string[]> {
  await form(page).getByRole('button', { name, exact: true }).click();
  await expect(page.getByRole('heading', { level: 1, name: t('book.done') })).toBeVisible();
  const numbers = await page.locator('main .text-display-small').allTextContents();
  expect(numbers.length).toBeGreaterThan(0);
  return numbers;
}
