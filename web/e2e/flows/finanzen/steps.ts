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

/**
 * The name of the menu group "finanzen" in the core (core/internal/menugroup).
 * The module is its anchor, so its menu is named after the group once the
 * top bar has loaded.
 */
export const GROUP = 'Finanzen';

/** The page of the fixture "gruppentest" in the group (sdk/testdata/group): the test core serves it with every module. */
export const GROUP_TEST = 'Gruppentest';

/**
 * The module menu <vos-nav group="finanzen"> (sdk/nav.md), with the pages of the group.
 * Found by element and role, not by name: gruppe.spec.ts checks the name. If it fails
 * in every flow, look at the bar or the group first.
 */
export function menu(page: Page): Locator {
  return page.locator('vos-nav[group="finanzen"]').getByRole('navigation');
}

/**
 * Opens an entry of the module menu. <vos-nav> shows four entries and puts
 * the rest under "Mehr" (sdk/nav.md; with the group page of the test core
 * that is the inbox and the setup): such an entry is reached through
 * "Mehr" and checked by the address, the others by aria-current.
 */
export async function openMenuEntry(page: Page, key: string): Promise<void> {
  const inBar = menu(page).getByRole('link', { name: t(key), exact: true });
  const more = menu(page).getByRole('button', { name: bar('navMore') });
  // <vos-nav> draws the bar at once: wait for it before choosing the way.
  await expect(inBar.or(more).first()).toBeVisible();
  const shown = await inBar.isVisible();
  let entry = inBar;
  if (!shown) {
    await more.click();
    entry = page.getByRole('dialog', { name: bar('navMore') }).getByRole('link', { name: t(key), exact: true });
  }
  await expect(entry).toBeVisible();
  const href = (await entry.getAttribute('href')) ?? '';
  await entry.click();
  if (shown) await expect(inBar).toHaveAttribute('aria-current', 'page');
  else await expect(page).toHaveURL(new RegExp(`${href.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')}$`));
  await expectMenuCurrent(page, key);
}

/**
 * The entry of key is the current one: marked in the bar, or under "Mehr",
 * which is then marked, and in its panel the entry itself.
 */
export async function expectMenuCurrent(page: Page, key: string): Promise<void> {
  const inBar = menu(page).getByRole('link', { name: t(key), exact: true });
  const more = menu(page).getByRole('button', { name: bar('navMore') });
  await expect(inBar.or(more).first()).toBeVisible();
  if (await inBar.isVisible()) {
    await expect(inBar).toHaveAttribute('aria-current', 'page');
    return;
  }
  await expect(more).toHaveAttribute('data-active', 'true');
  await more.click();
  const panel = page.getByRole('dialog', { name: bar('navMore') });
  await expect(panel.getByRole('link', { name: t(key), exact: true })).toHaveAttribute('aria-current', 'page');
  await page.keyboard.press('Escape');
  await expect(panel).toBeHidden();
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

/** The setup wizard shows step of 5 with the title of key, "Später" and "Jetzt nicht", the step in the address and, after a change of step, the focus on its heading. */
export async function atStep(page: Page, step: number, key: string, focused = step > 1): Promise<void> {
  const heading = page.getByRole('heading', { level: 1, name: t(`setup.${key}.title`), exact: true });
  await expect(heading).toBeVisible();
  await expect(page.getByText(t('setup.step', { step, steps: 5 }), { exact: true })).toBeVisible();
  await expect(page.getByRole('button', { name: t('setup.later'), exact: true })).toBeVisible();
  await expect(page.getByRole('button', { name: t('setup.notNow'), exact: true })).toBeVisible();
  await expect(page).toHaveURL(new RegExp(`/setup(\\?step=${step})?$`));
  if (focused) await expect(heading).toBeFocused();
}

/** "Weiter" of the wizard, then the next step. */
export async function nextStep(page: Page, step: number, key: string): Promise<void> {
  await page.getByRole('button', { name: t('action.next'), exact: true }).click();
  await atStep(page, step, key);
}

/**
 * "Konto anlegen" on the page (the wizard or /accounts) and the dialog:
 * the bank account with the area IDEELL, the cash box with a ledger.
 */
export async function createAccount(page: Page, a: typeof BANK | typeof CASH): Promise<void> {
  await page.getByRole('button', { name: t('accounts.create'), exact: true }).click();
  const dialog = page.getByRole('dialog', { name: t('accounts.form.createTitle') });
  await dialog.getByLabel(t('accounts.form.code'), { exact: true }).fill(a.code);
  await dialog.getByLabel(t('accounts.form.name'), { exact: true }).fill(a.name);
  if (a === BANK) {
    await dialog.getByRole('radio', { name: t('accounts.kind.BANK'), exact: true }).check();
    await dialog.getByLabel(t('accounts.form.area'), { exact: true }).selectOption('IDEELL');
  } else {
    await dialog.getByRole('radio', { name: t('accounts.kind.CASH'), exact: true }).check();
    await dialog.getByRole('radio', { name: t('accounts.cashMode.LEDGER'), exact: true }).check();
  }
  await dialog.getByRole('button', { name: t('accounts.form.create'), exact: true }).click();
  await expect(dialog).toBeHidden();
}

/** The progress of the setup as GET /api/setup has it (reading only). */
async function setupState(page: Page): Promise<{ state: string; steps: Record<string, boolean>; codes: string[] }> {
  return page.evaluate(async () => {
    const setup = (await (await fetch('/api/setup')).json()) as { state: string; steps: Record<string, boolean> };
    const accounts = (await (await fetch('/api/accounts')).json()) as { accounts: { code: string }[] };
    return { ...setup, codes: accounts.accounts.map((a) => a.code) };
  });
}

/**
 * What the flows need, set up through the setup wizard as a person
 * would, in turns and only the steps still open: the fiscal year of
 * today, the template SPORT, the accounts K1 and B1 with their opening
 * balances, the settings; then "Fertig". The steps of the wizard
 * themselves are checked by the flow einrichtung.
 */
export async function setupByWizard(page: Page): Promise<void> {
  const year = Number(day().slice(0, 4));
  await withLock('finanzen-setup', async () => {
    const before = await setupState(page);
    const missing = [BANK, CASH].filter((a) => !before.codes.includes(a.code));
    const open = {
      fiscal_year: !before.steps.fiscal_year,
      accounts: !before.steps.accounts || missing.length > 0,
      categories: !before.steps.categories,
      settings: !before.steps.settings,
    };
    if (!Object.values(open).some(Boolean) && before.state === 'done') return;

    if (open.fiscal_year) {
      await page.goto('/setup?step=1');
      await atStep(page, 1, 'fiscal_year', false);
      await page.getByRole('button', { name: t('settings.years.openFirst'), exact: true }).click();
      await page.getByRole('dialog').getByRole('button', { name: t('settings.years.confirm', { year }), exact: true }).click();
      await expect(page.getByText(t('setup.fiscal_year.done', { year }), { exact: true })).toBeVisible();
    }
    if (open.accounts) {
      await page.goto('/setup?step=2');
      await atStep(page, 2, 'accounts', false);
      for (const a of missing) await createAccount(page, a);
      for (const [a, amount] of [
        [BANK, '1000,00'],
        [CASH, '50,00'],
      ] as const) {
        const set = page.getByRole('button', { name: t('accounts.openingLabel', { code: a.code, year }), exact: true });
        const row = page.locator('main li, main tr').filter({ has: set });
        if ((await set.count()) === 0 || (await row.filter({ hasText: t('accounts.openingUnset') }).count()) === 0) continue;
        await set.click();
        const dialog = page.getByRole('dialog', { name: t('accounts.form.openingTitle', { code: a.code, year }) });
        await dialog.getByLabel(t('form.amount'), { exact: true }).fill(amount);
        await dialog.getByRole('button', { name: t('action.save'), exact: true }).click();
        await expect(dialog).toBeHidden();
        await expect(row.filter({ hasText: t('accounts.openingUnset') })).toHaveCount(0);
      }
    }
    if (open.categories) {
      await page.goto('/setup?step=3');
      await atStep(page, 3, 'categories', false);
      await page.getByRole('radio', { name: t('categories.template.name.SPORT'), exact: true }).check();
      await page.getByRole('button', { name: t('categories.template.submit'), exact: true }).click();
      await expect(page.getByText(t('categories.template.applied', { name: t('categories.template.name.SPORT') }), { exact: true })).toBeVisible();
    }
    if (open.settings) {
      await page.goto('/setup?step=4');
      await atStep(page, 4, 'settings', false);
      await nextStep(page, 5, 'summary');
    } else {
      await page.goto('/setup?step=5');
      await atStep(page, 5, 'summary', false);
    }
    await page.getByRole('button', { name: t('setup.finish'), exact: true }).click();
    await expect(page.getByRole('heading', { level: 1, name: t('ledger.title') })).toBeVisible();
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

/** Signs the test person in, sets the treasury up through the wizard where needed and confirms the restore: the cash book, where the flows begin. */
export async function signIn(page: Page, vos: Vos): Promise<void> {
  await page.goto('/login');
  await expect(page.getByRole('heading', { level: 1, name: t('ledger.title') })).toBeVisible();
  await expect(page.getByRole('button', { name: bar('apps') })).toBeVisible();
  await expect(menu(page)).toBeVisible();
  await setupByWizard(page);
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
