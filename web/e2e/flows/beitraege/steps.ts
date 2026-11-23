import { createHash } from 'node:crypto';
import { mkdirSync, readFileSync, rmSync, writeFileSync } from 'node:fs';
import path from 'node:path';
import type { Locator, Page, TestInfo } from '@playwright/test';
import { expect, type Vos } from '../../src/check.ts';
import { VIEWS } from '../../src/core.ts';
import { texts } from '../../src/i18n.ts';

/** Texts of the surface and of the top bar. */
export const t = texts('beitraege');
export const bar = texts('topbar');

// The made-up register of the test core (core/cmd/vos-testcore/register.go),
// in the order of the member numbers 1001…: the first twelve pay
// "Erwachsene", the last four "Jugend", the fifth to eighth "Tennis" too.
const NAMES = [
  ['Ida', 'Apfel'], ['Jonas', 'Birnbaum'], ['Karla', 'Kirsch'], ['Lukas', 'Pflaume'],
  ['Mia', 'Quitte'], ['Noah', 'Holunder'], ['Olga', 'Hagebutte'], ['Paul', 'Mispel'],
  ['Rosa', 'Schlehe'], ['Sven', 'Eberesche'], ['Tilda', 'Walnuss'], ['Udo', 'Haselnuss'],
  ['Vera', 'Kastanie'], ['Willi', 'Linde'], ['Xenia', 'Ahorn'], ['Yusuf', 'Eiche'],
] as const;

export interface RegisterMember {
  given: string;
  family: string;
  name: string;
  number: string;
  /** The pseudonym the test core gives the member. */
  pseudonym: string;
}

/** Member i of the register of the test core (0-based). */
export function member(i: number): RegisterMember {
  const [given, family] = NAMES[i]!;
  const pseudonym = createHash('sha256').update(`vos-testcore member ${i}`).digest('base64url');
  return { given, family, name: `${given} ${family}`, number: String(1001 + i), pseudonym };
}

/**
 * The slot of a project, 0 to 3: all four projects share one module and
 * one database, so each takes its own members, months and years.
 */
export function slot(info: TestInfo): number {
  return Math.max(0, (VIEWS as readonly string[]).indexOf(info.project.name));
}

/** Text with the spaces of Intl (no-break spaces in "1.440,00 €") as plain ones. */
export function plain(s: string): string {
  return s.replace(/\s/g, ' ');
}

/** The module menu <vos-nav> (sdk/nav.md). */
export function menu(page: Page): Locator {
  return page.getByRole('navigation', { name: t('app.name') });
}

/**
 * Opens an entry of the module menu. <vos-nav> shows four entries and puts
 * the rest under "Mehr" (sdk/nav.md): such an entry is reached through
 * "Mehr" and checked by the address, the others by aria-current.
 */
export async function openMenuEntry(page: Page, key: string): Promise<void> {
  const inBar = menu(page).getByRole('link', { name: t(key), exact: true });
  const shown = await inBar.isVisible();
  let entry = inBar;
  if (!shown) {
    await menu(page).getByRole('button', { name: bar('navMore') }).click();
    entry = page.getByRole('dialog', { name: bar('navMore') }).getByRole('link', { name: t(key), exact: true });
  }
  await expect(entry).toBeVisible();
  const href = (await entry.getAttribute('href')) ?? '';
  await entry.click();
  if (shown) await expect(inBar).toHaveAttribute('aria-current', 'page');
  else await expect(page).toHaveURL(new RegExp(`${href.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')}$`));
}

/** Signs the test person in (the test core asks nothing) and checks the Sollliste with the top bar, where the flows begin. */
export async function signIn(page: Page, vos: Vos): Promise<void> {
  await page.goto('/login');
  await expect(page.getByRole('heading', { level: 1, name: t('charges.title') })).toBeVisible();
  await expect(page.getByRole('button', { name: bar('apps') })).toBeVisible();
  await expect(menu(page)).toBeVisible();
  await vos.check('Angemeldet, Sollliste mit Leiste');
}

/** The help link of the page points at its section at the core. */
export async function expectHelp(page: Page, section: string): Promise<void> {
  const help = page.getByRole('link', { name: t('help.link'), exact: true });
  await expect(help).toHaveAttribute('href', new RegExp(`/hilfe/beitraege#${section}$`));
  await expect(help).toHaveAttribute('target', '_blank');
}

/** Picks member in a member picker: search by family name, then the entry with the number. */
export async function pickMember(scope: Locator, label: string, m: RegisterMember): Promise<void> {
  await scope.getByLabel(t('member.search'), { exact: true }).fill(m.family);
  await scope.getByLabel(label, { exact: true }).selectOption({ label: t('member.withNumber', { name: m.name, number: m.number }) });
}

/** Creates a rate for feeType from month (YYYY-MM) in the dialog of the page Sätze. */
export async function createRate(page: Page, feeType: string, kind: 'YEAR' | 'QUARTER' | 'MONTH', month: string, amount: string, days: number): Promise<void> {
  await openMenuEntry(page, 'nav.rates');
  await page.getByRole('button', { name: t('rates.createFor', { feeType }), exact: true }).click();
  const dialog = page.getByRole('dialog', { name: t('rates.createTitle', { feeType }) });
  await dialog.getByLabel(t('rates.field.amount'), { exact: true }).fill(amount);
  await dialog.getByLabel(t('rates.field.kind'), { exact: true }).selectOption(kind);
  await dialog.getByLabel(t('rates.field.validFrom'), { exact: true }).fill(month);
  await dialog.getByLabel(t('rates.field.dueDays'), { exact: true }).fill(String(days));
  await dialog.getByRole('button', { name: t('action.save'), exact: true }).click();
  await expect(dialog).toBeHidden();
}

/** Runs the charges of period (2026, 2026-Q2, 2027-03) from preview to confirmation; ends on the Sollliste of the period. */
export async function runCharges(page: Page, period: string): Promise<void> {
  await page.goto(`/charge-run?period=${period}`);
  await page.getByRole('button', { name: t('run.preview'), exact: true }).click();
  await page.getByRole('button', { name: t('run.create'), exact: true }).click();
  const confirm = page.getByRole('dialog', { name: t('run.confirmTitle') });
  await confirm.getByRole('button', { name: t('run.confirm'), exact: true }).click();
  await expect(page).toHaveURL(new RegExp(`/\\?period=${period}$`));
}

/** From the Sollliste of a period, filtered by m, to the page of the item of m. */
export async function openItem(page: Page, m: RegisterMember): Promise<void> {
  await pickMember(page.locator('main'), t('charges.member'), m);
  await page.getByRole('link', { name: m.name, exact: true }).click();
  await expect(page.getByRole('heading', { level: 1, name: m.name })).toBeVisible();
  await expect(page.getByRole('heading', { level: 2, name: t('item.history') })).toBeVisible();
}

/** The text of the main part of the page, with plain spaces. */
export async function mainText(page: Page): Promise<string> {
  return plain((await page.locator('main').textContent()) ?? '');
}

/**
 * Mandates and collections share one module: a collection takes every
 * open charge of every active mandate. The flows mandat and einzug of all
 * four projects therefore take turns, so no collection takes a mandate
 * another flow is changing (409 file_changed) and no new mandate ends one
 * in use. The turn is a directory only one worker can create, with the
 * process of its holder: it is broken only when that process is gone,
 * never by its age (a turn of a phone project takes its time).
 */
export async function collectTurn<T>(fn: () => Promise<T>): Promise<T> {
  const owner = path.join(TURN, 'owner');
  for (;;) {
    try {
      mkdirSync(TURN);
      writeFileSync(owner, String(process.pid));
      break;
    } catch (e) {
      if ((e as NodeJS.ErrnoException).code !== 'EEXIST') throw e;
      try {
        const pid = Number(readFileSync(owner, 'utf8'));
        if (pid > 0 && !alive(pid)) rmSync(TURN, { recursive: true, force: true });
      } catch {
        // Just taken, the holder has not written its process yet.
      }
      await new Promise((r) => setTimeout(r, 200));
    }
  }
  try {
    return await fn();
  } finally {
    rmSync(TURN, { recursive: true, force: true });
  }
}

const TURN = '/tmp/vos-e2e-beitraege-collect.lock';

function alive(pid: number): boolean {
  try {
    process.kill(pid, 0);
    return true;
  } catch (e) {
    return (e as NodeJS.ErrnoException).code === 'EPERM';
  }
}

/** The test may wait for its turn: four projects of mandat and einzug before it. */
export const COLLECT_TIMEOUT = 600_000;

/** A German IBAN of the test with its check digits (ISO 13616, mod 97): bank code 37040044, account n. */
export function testIBAN(n: number): string {
  const bban = `37040044${String(n).padStart(10, '0')}`;
  const digits = `${bban}131400`; // D=13, E=14, 00
  let rest = 0;
  for (const d of digits) rest = (rest * 10 + Number(d)) % 97;
  return `DE${String(98 - rest).padStart(2, '0')}${bban}`;
}

/**
 * What a direct debit needs, written once from the page as the wizard
 * would (same origin, JSON): the prefix TSV and the creditor. The flow
 * einrichtung writes the same prefix; the creditor is only written when
 * there is none, so its time of change stays.
 */
export async function ensureDebitSetup(page: Page): Promise<void> {
  const failed = await page.evaluate(async () => {
    const json = { 'Content-Type': 'application/json' };
    const settings = (await (await fetch('/api/settings')).json()) as { mandate_prefix: string | null; creditor: unknown };
    if (settings.mandate_prefix === null) {
      const r = await fetch('/api/settings', {
        method: 'PUT',
        headers: json,
        body: JSON.stringify({ proration: 'MONTHS', lead_days: 2, prenotice_days: 14, mandate_prefix: 'TSV' }),
      });
      if (!r.ok) return `settings ${r.status}`;
    }
    if (settings.creditor === null) {
      const r = await fetch('/api/settings/creditor', {
        method: 'PUT',
        headers: json,
        body: JSON.stringify({ name: 'TSV Musterstadt e. V.', address: 'Sportweg 1\n09111 Chemnitz', creditor_id: 'DE98ZZZ09999999999', iban: 'DE02120300000000202051' }),
      });
      if (!r.ok) return `creditor ${r.status}`;
    }
    return '';
  });
  expect(failed).toBe('');
}

/** Whether the restore marker locks collections (GET /api/settings). */
export async function restoreLocked(page: Page): Promise<boolean> {
  return page.evaluate(async () => ((await (await fetch('/api/settings')).json()) as { restore?: { locked: boolean } }).restore?.locked === true);
}

/** Creates a mandate of holder for holder from the list of mandates; ends on its page and returns its reference. */
export async function createMandate(page: Page, holder: RegisterMember, iban: string, signedOn: string): Promise<string> {
  await page.getByRole('button', { name: t('mandates.create'), exact: true }).click();
  const dialog = page.getByRole('dialog', { name: t('mandates.createTitle') });
  await pickMember(dialog.getByRole('group', { name: t('mandates.form.holderKind') }), t('mandates.form.holder'), holder);
  await expect(dialog.getByLabel(t('mandates.form.name'), { exact: true })).toHaveValue(holder.name);
  await dialog.getByLabel(t('mandates.form.iban'), { exact: true }).fill(iban);
  await dialog.getByLabel(t('mandates.form.signed'), { exact: true }).fill(signedOn);
  const payers = dialog.getByRole('group', { name: t('mandates.form.members') });
  await pickMember(payers, t('memberList.add'), holder);
  await payers.getByRole('button', { name: t('memberList.addButton'), exact: true }).click();
  await expect(payers.getByRole('button', { name: t('memberList.removeLabel', { name: holder.name }) })).toBeVisible();
  return createdReference(page, dialog);
}

async function createdReference(page: Page, dialog: Locator): Promise<string> {
  await dialog.getByRole('button', { name: t('mandates.createSubmit'), exact: true }).click();
  await expect(page).toHaveURL(/\/mandate\?id=/);
  const before = t('mandate.titleRef', { reference: '' });
  const heading = page.getByRole('heading', { level: 1, name: new RegExp(`^${before}[A-Z0-9]+-\\d+$`) });
  await expect(heading).toBeVisible();
  return ((await heading.textContent()) ?? '').slice(before.length);
}
