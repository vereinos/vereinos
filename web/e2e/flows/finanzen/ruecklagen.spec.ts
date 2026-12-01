import type { BrowserContext, Locator, Page, TestInfo } from '@playwright/test';
import { expect, test } from '../../src/check.ts';
import { pageFetch } from '../../src/fetch.ts';
import { day } from '../../src/i18n.ts';
import { printWindow } from '../../src/printout.ts';
import { expectHelp, menu, openMenuEntry, plain, signIn, slot, status, t } from './steps.ts';

// The reserves of the running year through their page (F6-ii): reached
// from the overview, the empty state, a free reserve created and an
// allocation entered (the hint free_cap shows), the allocation reversed
// with a reason, a second reserve created and deleted, the printout, the
// history of the reserve with the CSV of its moves (F6-iv) and back to
// its year, the CSV (F6-iii), then Lea (finanzen.lesen without
// finanzen.abschliessen) reads the list without a button to change it.
// The four projects share one database: each takes names of its own
// (slot and a suffix, so a retry does not meet its first try).
const PERSON_COOKIE = 'vos_testcore_person';

function coreHost(info: TestInfo): string {
  return new URL(String(info.project.use.baseURL)).hostname.split('.').slice(1).join('.');
}

async function signInAsLea(context: BrowserContext, info: TestInfo): Promise<void> {
  await context.clearCookies();
  await context.addCookies([{ name: PERSON_COOKIE, value: 'lea', domain: coreHost(info), path: '/', sameSite: 'None', secure: true }]);
}

/** The card of a reserve by its name. */
function reserve(page: Page, name: string): Locator {
  return page.locator(`[data-reserve="${name}"]`);
}

/** "Rücklage anlegen" and the dialog with kind, name and planned year. */
async function create(page: Page, kind: string, name: string, planned = ''): Promise<void> {
  await page.getByRole('button', { name: t('reserves.create.button'), exact: true }).first().click();
  const dialog = page.getByRole('dialog');
  await dialog.getByRole('radio', { name: t(`reserves.kind.${kind}`), exact: true }).check();
  await dialog.getByLabel(t('reserves.create.name'), { exact: true }).fill(name);
  await dialog.getByLabel(t('reserves.create.purpose'), { exact: true }).fill(`Probe ${name}`);
  if (planned) await dialog.getByLabel(t('reserves.create.planned'), { exact: true }).fill(planned);
  await dialog.getByRole('button', { name: t('reserves.create.submit'), exact: true }).click();
  await expect(dialog).toBeHidden();
  await expect(status(page, t('reserves.create.done', { name }))).toBeVisible();
  await expect(reserve(page, name)).toBeVisible();
}

test('Rücklagen', async ({ page, context, vos }, info) => {
  test.setTimeout(180_000);
  const n = slot(info);
  const suffix = Date.now().toString(36).slice(-4);
  const free = `Freie Probe ${n}-${suffix}`;
  const typo = `Tippfehler ${n}-${suffix}`;
  const year = Number(day().slice(0, 4));
  const today = day();
  await signIn(page, vos);
  await openMenuEntry(page, 'nav.overview');
  await page.getByRole('link', { name: t('overview.reserves', { year }), exact: true }).click();
  await expect(page).toHaveURL(new RegExp(`/reserves\\?year=${year}$`));
  await expect(page.getByRole('heading', { level: 1, name: t('reserves.titleYear', { year }) })).toBeVisible();
  await expect(menu(page).getByRole('link', { name: t('nav.overview'), exact: true })).toHaveAttribute('aria-current', 'page');
  await expectHelp(page.locator('header'), '', t('help.link'), 'finanzen-ruecklagen');
  await expect(page.getByText(t('reserves.fixed'), { exact: true })).toBeVisible();

  // The empty state as a year without reserves shows it: the projects share
  // one list, so only the answer of this one view is emptied. The runner
  // cannot reach the module host itself (route.fetch): the page reads the
  // real answer, to the end of its body, and the route serves it emptied.
  const real = await page.evaluate(async (y) => {
    const r = await fetch(`/api/years/${y}/reserves`);
    return (await r.json()) as Record<string, unknown>;
  }, year);
  const zero = { opening_cents: 0, allocated_cents: 0, released_cents: 0, closing_cents: 0 };
  await page.route('**/api/years/*/reserves', (route) => route.fulfill({ json: { ...real, reserves: [], totals: zero, hints: [] } }));
  await page.reload();
  await expect(page.getByText(t('reserves.emptyTitle', { year }), { exact: true })).toBeVisible();
  await expectHelp(page.locator('main'), 'anlegen', t('reserves.create.help'), 'finanzen-ruecklagen');
  await vos.check('Rücklagen leer');
  await page.unroute('**/api/years/*/reserves');
  await page.reload();
  await expect(page.locator('[data-reserves-total]')).toBeVisible();

  await create(page, 'FREE', free);
  const card = reserve(page, free);
  await expect(card).toContainText(t('reserves.noMoves', { year }));
  await expect(card.getByRole('button', { name: t('reserves.move.releaseLabel', { name: free }), exact: true })).toHaveCount(0);

  await card.getByRole('button', { name: t('reserves.move.allocateLabel', { name: free }), exact: true }).click();
  const dialog = page.getByRole('dialog');
  const submit = dialog.getByRole('button', { name: t('reserves.move.submit'), exact: true });
  await expect(dialog.getByLabel(t('budget.adopt.day'), { exact: true })).toHaveValue(today);
  await expect(dialog.getByLabel(t('budget.adopt.day'), { exact: true })).toHaveAttribute('min', `${year}-01-01`);
  await dialog.getByLabel(t('form.amount'), { exact: true }).fill(`1${n}0,00`);
  await dialog.getByRole('radio', { name: t('budget.body.MEMBERS_MEETING'), exact: true }).check();
  await dialog.getByLabel(t('budget.adopt.ref'), { exact: true }).fill(`Protokoll MV ${n}, TOP 4`);
  await expect(submit).toBeDisabled();
  await dialog.getByRole('checkbox').check();
  await expect(submit).toBeEnabled();
  await vos.check('Dialog Zuführung');
  await submit.click();
  await expect(dialog).toBeHidden();
  await expect(status(page, t('reserves.move.allocateDone', { name: free, amount: '#' }).split('#')[1]!)).toBeVisible();
  await expect.poll(async () => plain(await card.innerText())).toContain(`Protokoll MV ${n}, TOP 4`);
  const hints = page.locator('[data-reserves-hints]');
  await expect(hints.locator('[data-hint="free_cap"]')).toHaveText(t('reserves.hint.free_cap', { year }));
  await expectHelp(hints, 'hinweise', t('reserves.hintsHelp'), 'finanzen-ruecklagen');
  await card.scrollIntoViewIfNeeded();
  // Nothing wider than the page, at 360 px too: the cards and the table of the moves stay inside.
  expect(await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth)).toBe(0);
  await vos.check('Rücklagen Liste');

  // The allocation is wrong: a reversal with a reason, the same amount counting negative.
  const reverseStart = t('reserves.reverse.label', { kind: t('reserves.moveKind.ALLOCATE'), day: '#', amount: '', name: '' }).split('#')[0]!;
  await card.getByRole('button', { name: new RegExp(`^${reverseStart}`) }).click();
  await expect(dialog.getByText(t('reserves.reverse.text'), { exact: true })).toBeVisible();
  const reverse = dialog.getByRole('button', { name: t('reserves.reverse.submit'), exact: true });
  await expect(reverse).toBeDisabled();
  await dialog.getByLabel(t('reserves.reverse.reason'), { exact: true }).fill(`Falsches Jahr ${n}`);
  await dialog.getByRole('checkbox').check();
  await vos.check('Dialog Gegeneintrag');
  await reverse.click();
  await expect(dialog).toBeHidden();
  await expect(status(page, t('reserves.reverse.done', { name: free }))).toBeVisible();
  await expect(card.locator('[data-reversed]')).toHaveText(t('reserves.reversed'));
  await expect(card).toContainText(t('reserves.reason', { reason: `Falsches Jahr ${n}` }));
  await expect(card.getByRole('button', { name: new RegExp(`^${reverseStart}`) })).toHaveCount(0);
  await expect.poll(async () => plain(await card.innerText())).toMatch(new RegExp(`${t('reserves.figures.closing').replace(/\./g, '\\.')}\\s*0,00 €`));
  await card.scrollIntoViewIfNeeded();
  await vos.check('Rücklage mit Gegeneintrag');

  // A typo before the first move: delete after a question.
  await create(page, 'PURPOSE', typo);
  await expect(reserve(page, typo).locator('[data-hint="no_plan"]')).toContainText(t('reserves.hint.no_plan'));
  await reserve(page, typo).getByRole('button', { name: t('reserves.delete.label', { name: typo }), exact: true }).click();
  await expect(dialog.getByText(t('reserves.delete.text', { name: typo }), { exact: true })).toBeVisible();
  await dialog.getByRole('button', { name: t('reserves.delete.confirm'), exact: true }).click();
  await expect(dialog).toBeHidden();
  await expect(status(page, t('reserves.delete.done', { name: typo }))).toBeVisible();
  await expect(reserve(page, typo)).toHaveCount(0);
  await expect(card.getByRole('button', { name: t('reserves.delete.label', { name: free }), exact: true })).toHaveCount(0);

  // On paper: the club, the year, the sentence, list and sums; no control, nothing wider than the sheet.
  await page.emulateMedia({ media: 'print' });
  await expect(page.locator('[data-print-club]')).toHaveText('Musterverein Testhausen e. V.');
  await expect(page.locator('[data-printed-at]')).toBeVisible();
  await expect(page.locator('[data-reserves-fixed]')).toBeVisible();
  await expect(page.locator('[data-reserves-total]')).toBeVisible();
  await expect(card).toContainText(`Probe ${free}`);
  await expect(page.locator('#reserves-year')).toBeHidden();
  const controls = page.locator('main a:visible, main button:visible, main select:visible, main input:visible');
  await expect.poll(() => controls.evaluateAll((els) => els.map((el) => el.outerHTML.slice(0, 160)))).toEqual([]);
  // Dark on white in the dark project too, nothing wider than the sheet.
  const look = await page.evaluate(() => {
    const css = (el: Element) => getComputedStyle(el);
    return {
      scheme: css(document.documentElement).colorScheme,
      body: css(document.body).backgroundColor,
      total: css(document.querySelector('[data-reserves-total]')!).backgroundColor,
      text: css(document.querySelector('#main h1')!).color,
      overflow: document.documentElement.scrollWidth - document.documentElement.clientWidth,
    };
  });
  expect(look).toEqual({ scheme: 'light', body: 'rgb(255, 255, 255)', total: 'rgba(0, 0, 0, 0)', text: 'rgb(0, 0, 0)', overflow: 0 });
  await page.evaluate(() => window.scrollTo(0, 0));
  await vos.check('Rücklagen Druckansicht');
  await page.emulateMedia({ media: 'screen' });

  // The history over every year (F6-iii): the name leads there, a year back to its list; the CSV of the year.
  await card.getByRole('link', { name: free, exact: true }).click();
  await expect(page).toHaveURL(new RegExp(`/reserves/[^/?]+\\?year=${year}$`));
  await expect(page.getByRole('heading', { level: 1, name: t('reserve.title') })).toBeVisible();
  await expect(menu(page).getByRole('link', { name: t('nav.overview'), exact: true })).toHaveAttribute('aria-current', 'page');
  const head = page.locator('[data-reserve-head]');
  await expect(head).toContainText(free);
  await expect(head).toContainText(`Probe ${free}`);
  const history = page.locator('[data-reserve-history]');
  await expect(history.locator(`[data-year="${year}"]`)).toBeVisible();
  const moves = page.locator(`[data-moves-year="${year}"]`);
  await expect(moves).toContainText(`Protokoll MV ${n}, TOP 4`);
  await expect(moves.locator('[data-reversed]')).toHaveText(t('reserves.reversed'));
  await expect(page.locator('main').getByRole('button', { name: /^(Zuführung|Auflösung|Gegeneintrag|Rücklage .* löschen)/ })).toHaveCount(0);
  await expectHelp(page.locator('header'), 'verlauf', t('help.link'), 'finanzen-ruecklagen-verlauf');
  expect(await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth)).toBe(0);
  await vos.check('Rücklage Verlauf');

  // The CSV of every move of the reserve (F6-iv): named after the id,
  // without name, purpose, reference or reason.
  const id = new URL(page.url()).pathname.split('/').at(-1)!;
  const movesName = `ruecklage-${id.slice(0, 8)}.csv`;
  const movesButton = page.getByRole('button', { name: t('reserve.csv'), exact: true });
  const [movesDownload] = await Promise.all([page.waitForEvent('download'), movesButton.click()]);
  expect(movesDownload.suggestedFilename()).toBe(movesName);
  await expect(status(page, t('overview.csvDone', { name: movesName }))).toBeVisible();
  const movesFile = await pageFetch(page, 'GET', `/api/reserves/${id}/moves.csv`);
  expect(movesFile.status).toBe(200);
  expect(movesFile.headers['content-disposition']).toContain(movesName);
  expect(movesFile.text).toContain('Gegeneintrag Zuführung');
  for (const never of [free, `Probe ${free}`, `Protokoll MV ${n}`, `Falsches Jahr ${n}`]) expect(movesFile.text).not.toContain(never);
  await movesButton.evaluate((el) => el.scrollIntoView({ block: 'center' }));
  expect(await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth)).toBe(0);
  await vos.check('Rücklage Verlauf CSV');

  // The mark "nach Prüfung eingetragen": the running year has no
  // audit note in the shared database, so the real answers are read
  // (pageFetch) and served with after_audit set on the moves of this reserve.
  const late = (body: string) => {
    const mark = (m: { reserve_id: string; after_audit: boolean }) => (m.reserve_id === id ? { ...m, after_audit: true } : m);
    const v = JSON.parse(body) as { moves?: { reserve_id: string; after_audit: boolean }[]; reserves?: { moves: { reserve_id: string; after_audit: boolean }[] }[] };
    return { ...v, ...(v.moves && { moves: v.moves.map(mark) }), ...(v.reserves && { reserves: v.reserves.map((r) => ({ ...r, moves: r.moves.map(mark) })) }) };
  };
  const detail = await pageFetch(page, 'GET', `/api/reserves/${id}`);
  await page.route(`**/api/reserves/${id}`, (route) => route.fulfill({ json: late(detail.text) }));
  await page.reload();
  const chips = page.locator(`[data-moves-year="${year}"] [data-after-audit]`);
  await expect(chips.first()).toHaveText(t('reserves.afterAudit'));
  await expectHelp(page.locator(`[data-moves-year="${year}"] [data-move]`).first(), 'nach-pruefung', t('reserves.afterAuditHelp'), 'finanzen-ruecklagen-verlauf');
  // The mark sits below the fold on a phone: put it in the middle of the photo.
  await chips.first().evaluate((el) => el.scrollIntoView({ block: 'center' }));
  expect(await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth)).toBe(0);
  await vos.check('Rücklage Verlauf Kennzeichen');
  await page.emulateMedia({ media: 'print' });
  await expect(chips.first()).toBeVisible();
  await expect(page.locator('main button:visible')).toHaveCount(0);
  await page.evaluate(() => window.scrollTo(0, 0));
  await vos.check('Rücklage Verlauf Druckansicht');
  await page.emulateMedia({ media: 'screen' });
  await page.unroute(`**/api/reserves/${id}`);
  await history.getByRole('link', { name: t('reserves.titleYear', { year }), exact: true }).click();
  await expect(page).toHaveURL(new RegExp(`/reserves\\?year=${year}$`));
  await expect(page.getByRole('heading', { level: 1, name: t('reserves.titleYear', { year }) })).toBeVisible();
  const csvName = `ruecklagen-${year}.csv`;
  const [download] = await Promise.all([page.waitForEvent('download'), page.getByRole('button', { name: t('reserves.csv'), exact: true }).click()]);
  expect(download.suggestedFilename()).toBe(csvName);
  await expect(status(page, t('overview.csvDone', { name: csvName }))).toBeVisible();
  const file = await pageFetch(page, 'GET', `/api/years/${year}/reserves.csv`);
  expect(file.status).toBe(200);
  expect(file.headers['content-disposition']).toContain(csvName);
  expect(file.text).toContain(free);
  expect(file.text).not.toContain(`Probe ${free}`);
  expect(file.text).not.toContain(`Protokoll MV ${n}`);

  const list = await pageFetch(page, 'GET', `/api/years/${year}/reserves`);
  await page.route('**/api/years/*/reserves', (route) => route.fulfill({ json: late(list.text) }));
  await page.reload();
  await expect(card.locator('[data-after-audit]').first()).toHaveText(t('reserves.afterAudit'));
  await card.locator('[data-after-audit]').first().scrollIntoViewIfNeeded();
  expect(await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth)).toBe(0);
  await vos.check('Rücklagen Kennzeichen');
  await page.unroute('**/api/years/*/reserves');

  // The printed annual overview has the section Rücklagen after Soll und Ist (F6-iii); on the overview the CSV too.
  await openMenuEntry(page, 'nav.overview');
  await expect(page.getByRole('button', { name: t('overview.reservesCsv'), exact: true })).toBeVisible();
  const phone = !!info.project.use.hasTouch;
  await printWindow(page, vos, () => page.getByRole('button', { name: t('overview.print'), exact: true }).click(), 'Arbeitsstand mit Rücklagen', async (win) => {
    const section = win.locator('section').filter({ has: win.getByRole('heading', { level: 2, name: 'Rücklagen (§ 62 AO)', exact: true }) });
    await expect(section).toContainText(free);
    await expect(section).toContainText('Die Rücklagen sind nicht Gegenstand der Kassenprüfung.');
    await expect(section).not.toContainText(`Probe ${free}`);
    expect(await win.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth)).toBe(0);
    await vos.axeWindow(win, 'Arbeitsstand mit Rücklagen');
    await section.evaluate((el) => el.scrollIntoView({ block: 'start' }));
    await vos.checkWindow(win, 'Arbeitsstand, Abschnitt Rücklagen');
    if (!phone) {
      await win.emulateMedia({ media: 'print' });
      await section.evaluate((el) => el.scrollIntoView({ block: 'start' }));
      await vos.checkWindow(win, 'Arbeitsstand mit Rücklagen, Druck');
    }
  });

  // Lea reads: the list without a button to change it, "Drucken" stays.
  await signInAsLea(context, info);
  await page.goto('/login');
  await expect(page.getByRole('heading', { level: 1, name: t('ledger.title') })).toBeVisible();
  await page.goto(`/reserves?year=${year}`);
  await expect(page.getByRole('heading', { level: 1, name: t('reserves.titleYear', { year }) })).toBeVisible();
  await expect(reserve(page, free)).toBeVisible();
  const main = page.locator('main');
  await expect(main.getByRole('button', { name: t('reserves.print'), exact: true })).toBeVisible();
  for (const name of [t('reserves.create.button'), t('reserves.move.allocateLabel', { name: free }), t('reserves.delete.button'), t('reserves.reverse.button')]) {
    await expect(main.getByRole('button', { name, exact: true })).toHaveCount(0);
  }
  await expect(main.getByRole('button', { name: /^(Zuführung|Auflösung|Gegeneintrag|Rücklage .* löschen)/ })).toHaveCount(0);
  await vos.check('Rücklagen lesend');
});
