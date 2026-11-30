import type { BrowserContext, Locator, Page, TestInfo } from '@playwright/test';
import { expect, test } from '../../src/check.ts';
import { day } from '../../src/i18n.ts';
import { expectHelp, menu, openMenuEntry, plain, signIn, slot, status, t } from './steps.ts';

// The reserves of the running year through their page (F6-ii): reached
// from the overview, the empty state, a free reserve created and an
// allocation entered (the hint free_cap shows), the allocation reversed
// with a reason, a second reserve created and deleted, the printout, then
// Lea (finanzen.lesen without finanzen.abschliessen) reads the list
// without a button to change it. The four projects share one database:
// each takes names of its own (slot and a suffix, so a retry does not
// meet its first try).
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
