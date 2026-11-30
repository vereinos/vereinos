import type { Locator, Page, TestInfo } from '@playwright/test';
import { expect, type Vos } from '../../src/check.ts';
import { VIEWS, withLock } from '../../src/core.ts';
import { day, texts } from '../../src/i18n.ts';

/** Texts of the surface and of the top bar. */
export const t = texts('spenden');
export const bar = texts('topbar');

// The made-up register of the test core (core/cmd/vos-testcore/register.go),
// in the order of the member numbers 1001…
const NAMES = [
  ['Ida', 'Apfel'], ['Jonas', 'Birnbaum'], ['Karla', 'Kirsch'], ['Lukas', 'Pflaume'],
  ['Mia', 'Quitte'], ['Noah', 'Holunder'], ['Olga', 'Hagebutte'], ['Paul', 'Mispel'],
  ['Rosa', 'Schlehe'], ['Sven', 'Eberesche'], ['Tilda', 'Walnuss'], ['Udo', 'Haselnuss'],
  ['Vera', 'Kastanie'], ['Willi', 'Linde'], ['Xenia', 'Ahorn'], ['Yusuf', 'Eiche'],
] as const;

export interface RegisterMember {
  family: string;
  name: string;
  number: string;
}

/** Member i of the register of the test core (0-based). */
export function member(i: number): RegisterMember {
  const [given, family] = NAMES[i]!;
  return { family, name: `${given} ${family}`, number: String(1001 + i) };
}

/**
 * The slot of a project, 0 to 3: all four projects share one module and
 * one database, so each takes its own members, names and amounts.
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
 * Once the top bar has loaded, the menu is named after it.
 */
export const GROUP = 'Finanzen';

/** The page of the fixture "gruppentest" in the group (sdk/testdata/group): the test core serves it with every module. */
export const GROUP_TEST = 'Gruppentest';

/**
 * The module menu <vos-nav group="finanzen"> (sdk/nav.md), with the pages of the group.
 * Found by element and role, not by name: gruppe.spec.ts checks the name.
 */
export function menu(page: Page): Locator {
  return page.locator('vos-nav[group="finanzen"]').getByRole('navigation');
}

/**
 * Opens an entry of the module menu, once the pages of the group are in
 * it (before, the own entries stand alone and in other places). <vos-nav>
 * shows four entries and puts the rest under "Mehr" (sdk/nav.md; with the
 * group the own entries are there): such an entry is reached through
 * "Mehr" and checked by the address, the others by aria-current. The own
 * "/" gives way to the group page "Spenden": open it with key app.name.
 */
export async function openMenuEntry(page: Page, key: string): Promise<void> {
  await expect(menu(page)).toHaveAccessibleName(GROUP);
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

/** Signs the test person in and checks the donations with the top bar, where the flows begin. */
export async function signIn(page: Page, vos: Vos): Promise<void> {
  await page.goto('/login');
  await expect(page.getByRole('heading', { level: 1, name: t('donations.title') })).toBeVisible();
  await expect(page.getByRole('button', { name: bar('apps') })).toBeVisible();
  await expect(menu(page)).toHaveAccessibleName(GROUP);
  await vos.check('Angemeldet, Zuwendungen mit Leiste');
}

/** The help link of the page points at its section of /hilfe/<help> (spenden by default). */
export async function expectHelp(scope: Page | Locator, section: string, name = t('help.link'), help = 'spenden'): Promise<void> {
  const link = scope.getByRole('link', { name, exact: true });
  await expect(link).toHaveAttribute('href', new RegExp(`/hilfe/${help}#${section}$`));
  await expect(link).toHaveAttribute('target', '_blank');
}

/** Picks member in the dialog "Spender anlegen". */
export async function pickMember(dialog: Locator, m: RegisterMember): Promise<void> {
  await dialog.getByRole('radio', { name: t('donors.kind.member'), exact: true }).check();
  await dialog.getByLabel(t('member.search'), { exact: true }).fill(m.family);
  await dialog.getByLabel(t('donors.form.member'), { exact: true }).selectOption({ label: t('member.withNumber', { name: m.name, number: m.number }) });
}

/** The status line of the page with text. */
export function status(page: Page, text: string): Locator {
  return page.getByRole('status').filter({ hasText: text });
}

/** Answers a question of R11 with yes or no. */
export async function answer(scope: Locator, question: string, yes: boolean): Promise<void> {
  await scope.getByRole('group', { name: question }).getByRole('radio', { name: t(yes ? 'answer.yes' : 'answer.no'), exact: true }).check();
}

/**
 * The restore marker of scripts/browsercheck locks receipts until the
 * numbers are confirmed; the four projects of the flow bestaetigung take
 * turns, so only the first finds it and confirms it in the dialog.
 */
export function restoreTurn<T>(fn: () => Promise<T>): Promise<T> {
  return withLock('spenden-restore', fn);
}

/** Whether the restore still waits for its numbers (GET /api/settings). */
export async function restorePending(page: Page): Promise<boolean> {
  return page.evaluate(async () => ((await (await fetch('/api/settings')).json()) as { restore_pending: boolean }).restore_pending);
}

/**
 * What receipts need, written from the page as the settings would (same
 * origin, JSON), only where missing: the club data of the flow
 * einrichtung, the backup box and a notice of the tax office. Throws with
 * the status of a failed call.
 */
export async function ensureReceiptSetup(page: Page): Promise<void> {
  const failed = await page.evaluate(async () => {
    // Read every answer to the end: an unread body keeps the request open,
    // and every later check would wait for network idle until its time runs out.
    const json = { 'Content-Type': 'application/json' };
    const settings = (await (await fetch('/api/settings')).json()) as { tax_number: string | null; fee_clause: boolean | null; backup_confirmed_at: string | null };
    if (settings.tax_number === null || settings.fee_clause === null) {
      const r = await fetch('/api/settings', {
        method: 'PUT',
        headers: json,
        body: JSON.stringify({
          club_name: 'TSV Musterstadt e. V.',
          club_address: { street: 'Sportweg 1', postcode: '09111', city: 'Chemnitz' },
          tax_office: 'Chemnitz-Süd',
          tax_number: '215/123/45678',
          signer_name: 'Kassenwartin Muster',
          notify_role: null,
          fee_clause: true,
        }),
      });
      await r.text();
      if (!r.ok) return `settings ${r.status}`;
    }
    if (settings.backup_confirmed_at === null) {
      const r = await fetch('/api/settings/backup-confirmed', { method: 'POST', headers: json, body: JSON.stringify({ confirm: true }) });
      await r.text();
      if (!r.ok) return `backup ${r.status}`;
    }
    const status = (await (await fetch('/api/exemptions/status')).json()) as { state: string };
    if (status.state === 'missing' || status.state === 'expired') {
      const year = new Date().getFullYear();
      const r = await fetch('/api/exemptions', {
        method: 'POST',
        headers: json,
        body: JSON.stringify({ kind: 'FREISTELLUNG', office: 'Chemnitz-Süd', issued_on: `${year - 1}-03-01`, period_to: year - 3, purposes: ['des Sports'] }),
      });
      await r.text();
      if (!r.ok) return `exemption ${r.status}`;
    }
    return '';
  });
  if (failed) throw new Error(`setup of the receipts failed: ${failed}`);
}

/**
 * A donor for member m with donations (day, cents), entered through the
 * API as the dialogs would; returns the ID of the donor.
 */
export async function giveAs(page: Page, m: RegisterMember, donations: [string, number][]): Promise<string> {
  const out = await page.evaluate(
    async ({ number, donations }) => {
      // Read every answer to the end: an unread body keeps the request open,
      // and every later check would wait for network idle until its time runs out.
      const json = { 'Content-Type': 'application/json' };
      const members = (await (await fetch('/api/members')).json()) as { member: string; member_number: string | null }[];
      const member = members.find((x) => x.member_number === number)?.member;
      if (!member) return { error: 'member not in the register' };
      const d = await fetch('/api/donors', { method: 'POST', headers: json, body: JSON.stringify({ member }) });
      if (!d.ok) {
        await d.text();
        return { error: `donor ${d.status}` };
      }
      const donor = ((await d.json()) as { id: string }).id;
      for (const [day, cents] of donations) {
        const r = await fetch('/api/donations', {
          method: 'POST',
          headers: json,
          body: JSON.stringify({ donor_id: donor, received_on: day, amount_cents: cents, method: 'TRANSFER', earmark: null, consideration: false, member_obligation: false }),
        });
        await r.text();
        if (!r.ok) return { error: `donation ${r.status}` };
      }
      return { donor };
    },
    { number: m.number, donations },
  );
  if ('error' in out) throw new Error(`giveAs: ${out.error}`);
  return out.donor!;
}

/**
 * The receipts page with what receipts need (ensureReceiptSetup); confirms
 * the numbers after the restore marker of scripts/browsercheck in the
 * dialog, in turns, so whichever flow comes first does it.
 */
export async function confirmRestore(page: Page, vos: Vos): Promise<void> {
  const year = Number(day().slice(0, 4));
  await restoreTurn(async () => {
    await ensureReceiptSetup(page);
    // Another project may have confirmed the numbers since this page read the settings.
    await page.reload();
    await expect(menu(page).getByRole('link', { name: t('app.name'), exact: true })).toBeVisible();
    await openMenuEntry(page, 'nav.receipts');
    await expect(page.getByRole('heading', { level: 1, name: t('receipts.title') })).toBeVisible();
    await expectHelp(page.locator('header'), 'ausstellen', t('help.link'), 'spenden-bestaetigungen');
    const banner = page.getByRole('region', { name: t('restore.title') });
    if (await restorePending(page)) {
      await expect(banner).toBeVisible();
      await expect(page.getByText(t('lock.restore'), { exact: true })).toBeVisible();
      await vos.check('Bestätigungen, Wiederherstellung');
      await banner.getByRole('button', { name: t('restore.confirm'), exact: true }).click();
      const ack = page.getByRole('dialog', { name: t('restore.dialogTitle') });
      const field = ack.getByLabel(t('restore.field', { year }), { exact: true });
      // Empty at first: the number comes from the paper; sending it empty stops at the field.
      await expect(field).toHaveValue('');
      await ack.getByRole('button', { name: t('restore.send'), exact: true }).click();
      await expect(field).toHaveAttribute('aria-invalid', 'true');
      await expect(field).toBeFocused();
      await field.fill('0');
      await vos.check('Nummern bestätigen');
      await ack.getByRole('button', { name: t('restore.send'), exact: true }).click();
      await expect(ack).toBeHidden();
      await expect(status(page, t('restore.done'))).toBeVisible();
    }
    await expect(banner).toHaveCount(0);
  });
}
