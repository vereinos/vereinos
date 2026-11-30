import type { Locator, Page } from '@playwright/test';
import { expect, test } from '../../src/check.ts';
import { VIEWS, withLock } from '../../src/core.ts';
import { addLine, adopt, areaBlock, AREAS, euro, shownVersion } from '../finanzen/haushalt.ts';
import { plain, slot, status, t } from '../finanzen/steps.ts';
import { auditedYear, signIn } from './years.ts';

interface Plan {
  id: string;
  version: number;
  adopted_on: string | null;
  in_cents: number;
  out_cents: number;
  lines_sha256: string;
  lines: unknown[];
}

/** The valid version of year with its lines as GET /api/budgets/{id} has it, null without one (reading only). */
async function validPlan(page: Page, year: number): Promise<Plan | null> {
  return page.evaluate(async (y) => {
    const list = (await (await fetch(`/api/years/${y}/budgets`)).json()) as { current: string | null };
    return list.current ? ((await (await fetch(`/api/budgets/${list.current}`)).json()) as Plan) : null;
  }, year);
}

/**
 * The category with the longest name a category may have (MAX_NAME, 60
 * characters), an expense of the ideal area, made up. The first turn makes
 * it, plans it in Y-3 and deactivates it after the decision; every later
 * version of Y-3 and the copy into Y-2 carry the line on.
 */
const LONG = { name: 'Ausgaben Übungsleitung Kinder- und Jugendbereich mit Fahrten', key: 'probe_lang', area: 'IDEELL', amount: '1.234.567,89', shown: '−1.234.567,89 €' };

/** Opens the category LONG in /categories, inactive ones shown, and returns its dialog; null without it. */
async function openLong(page: Page): Promise<Locator | null> {
  await page.goto('/categories');
  await expect(page.getByRole('heading', { level: 1, name: t('categories.title') })).toBeVisible();
  await page.getByRole('checkbox', { name: new RegExp(`^${t('categories.list.showInactive', { count: 0 }).split(' (')[0]}`) }).check();
  await expect(page.getByRole('button', { name: t('categories.editLabel', { name: 'Spenden' }), exact: true })).toBeVisible();
  const edit = page.getByRole('button', { name: t('categories.editLabel', { name: LONG.name }), exact: true });
  if ((await edit.count()) === 0) return null;
  await edit.click();
  return page.getByRole('dialog', { name: t('categories.form.editTitle', { name: LONG.name }) });
}

/** Makes LONG active: created when missing, reactivated when deactivated. */
async function longActive(page: Page): Promise<void> {
  const dialog = await openLong(page);
  if (dialog !== null) return setActive(page, dialog, true);
  await page.getByRole('button', { name: t('categories.create'), exact: true }).click();
  const create = page.getByRole('dialog', { name: t('categories.form.createTitle') });
  await create.getByLabel(t('categories.form.nameDe'), { exact: true }).fill(LONG.name);
  await create.getByLabel(t('categories.form.key'), { exact: true }).fill(LONG.key);
  await create.getByRole('radio', { name: t('categories.directionName.OUT'), exact: true }).check();
  await create.getByLabel(t('categories.form.area'), { exact: true }).selectOption(LONG.area);
  await create.getByRole('button', { name: t('categories.form.create'), exact: true }).click();
  await expect(status(page, t('categories.created', { name: LONG.name }))).toBeVisible();
}

/** Deactivates LONG if it is active. */
async function longInactive(page: Page): Promise<void> {
  const dialog = await openLong(page);
  expect(dialog, LONG.name).not.toBeNull();
  await setActive(page, dialog!, false);
}

/** Switches the category of dialog to active or not, after the question; only closes the dialog when it is so already. */
async function setActive(page: Page, dialog: Locator, active: boolean): Promise<void> {
  const verb = active ? 'reactivate' : 'deactivate';
  const button = dialog.getByRole('button', { name: t(`action.${verb}`), exact: true });
  if ((await button.count()) === 0) {
    await dialog.getByRole('button', { name: t('action.cancel'), exact: true }).click();
    await expect(dialog).toBeHidden();
    return;
  }
  await button.click();
  const question = page.getByRole('dialog', { name: t(`categories.${verb}Title`, { name: LONG.name }) });
  await question.getByRole('button', { name: t(`action.${verb}`), exact: true }).click();
  await expect(status(page, t(active ? 'categories.reactivated' : 'categories.deactivated', { name: LONG.name }))).toBeVisible();
}

/** Scrolls el to the top of the window, below the top bar, for the shot at 360 px. */
async function toTop(el: Locator): Promise<void> {
  await el.evaluate((e) => window.scrollBy(0, e.getBoundingClientRect().top - 80));
}

/** The page scrolls sideways by this many pixels. */
function overflow(page: Page): Promise<number> {
  return page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth);
}

/** A day as the page shows it (formatDay of de). */
function shownDay(iso: string): string {
  const [y, m, d] = iso.split('-');
  return `${d}.${m}.${y}`;
}

// The first version of a year as a copy of the plan of the year before
// (F5-iv), in the pass "Vorjahr" (docs/browserpruefung.md): only there
// are two fiscal years in a row, the first pass has the year of today
// alone. The source is the audited third year back (Y-3), the target the
// year before last (Y-2); both are closed, which the plan may be anyway,
// and no other flow reads their plan. Every project takes one turn under
// the lock finanzen-vorjahr-budget: a version of Y-3 with a line of its
// own, adopted; then Y-2, still empty, offers it with what it holds;
// "Aus Haushaltsplan Y-3 übernehmen" makes version 1, an amount changes.
// The copy can be made only while Y-2 has no version, so every turn but
// the last discards it again; the last one (Y-3 has as many versions as
// there are projects) adopts it. Y-3 stays as it was. That decision needs
// a fresh module database: a second run finds Y-2 adopted already, with
// no copy to offer (docs/browserpruefung.md).
//
// The first turn also plans LONG in Y-3 and deactivates it after the
// decision: Y-3 compares it with no actual figure (a large minus beside a
// long name at 360 px), the copy into Y-2 marks it deactivated.
test('Haushaltsplan aus dem Vorjahr', async ({ page, vos }, info) => {
  test.setTimeout(240_000);
  const n = slot(info);
  const area = AREAS[n]!;
  const phone = !!info.project.use.hasTouch;
  await signIn(page);
  const source = await auditedYear(page);
  const target = source + 1;
  const discard = page.getByRole('button', { name: t('budget.discard.button'), exact: true });
  const empty = page.getByRole('button', { name: t('budget.copy.empty'), exact: true });

  await withLock('finanzen-vorjahr-budget', async () => {
    await page.goto(`/budget?year=${source}`);
    const create = page.getByRole('button', { name: t('budget.create.button'), exact: true });
    const supplement = page.getByRole('button', { name: t('budget.supplement.button'), exact: true });
    await expect(create.or(supplement).or(discard).first()).toBeVisible();
    if (await discard.isVisible()) {
      await discard.click();
      await page.getByRole('dialog').getByRole('button', { name: t('budget.discard.confirm'), exact: true }).click();
      await expect(supplement.or(create).first()).toBeVisible();
    }
    // The year before Y-3 is no fiscal year: nothing to copy there.
    await expect(empty).toHaveCount(0);
    await (await create.isVisible() ? create : supplement).click();
    await expect(discard).toBeVisible();
    const version = await shownVersion(page);
    // Only a turn whose draft lacks LONG (the first one) plans it.
    if ((await page.locator(`[data-line="${LONG.key}"]`).count()) === 0) {
      await longActive(page);
      await page.goto(`/budget?year=${source}`);
      await expect(discard).toBeVisible();
      await addLine(page, LONG.name, LONG.key, LONG.area, LONG.amount);
    }
    await addLine(page, 'Spenden', 'donations', area, `1${n}0,00`);
    await adopt(page, vos, 'BOARD', `Haushalt Vorjahr ${n}`);
    await expect(page.locator(`[data-version="${version}"] [data-state="current"]`)).toHaveText(t('budget.state.current'));
    const before = await validPlan(page, source);
    expect(before?.version).toBe(version);
    await longInactive(page);

    // Y-3 compares LONG without an actual figure: the whole plan as a minus, in one line beside the long name.
    await page.goto(`/overview?year=${source}`);
    const long = page.locator('section[aria-labelledby="overview-budget"]').getByRole('heading', { level: 4, name: LONG.name, exact: true }).locator('xpath=..');
    const amount = long.locator('[data-budget-compare] dd span.whitespace-nowrap').last();
    await expect(amount).toHaveText(LONG.shown);
    const height = await amount.evaluate((e) => e.getBoundingClientRect().height / parseFloat(getComputedStyle(e).lineHeight));
    expect(height, 'the amount in one line').toBeLessThan(1.5);
    await toTop(long);
    expect(await overflow(page)).toBe(0);
    await vos.check('Soll und Ist mit langem Kategorienamen');

    // Y-2 has no adopted plan before the copy (on a fresh database, see above).
    await page.goto(`/overview?year=${target}`);
    const none = page.locator('[data-budget-none]');
    await expect(none).toContainText(t('overview.plan.none', { year: target }));
    await toTop(none);
    expect(await overflow(page)).toBe(0);
    await vos.check('Übersicht ohne beschlossenen Plan');

    await page.goto(`/budget?year=${target}`);
    await expect(page.getByRole('heading', { level: 1, name: t('budget.titleYear', { year: target }) })).toBeVisible();
    const copy = page.getByRole('button', { name: t('budget.copy.button', { prev: source }), exact: true });
    await expect(copy.or(discard).first()).toBeVisible();
    // A draft left by a turn that failed: discarded, so the year is empty again.
    if (await discard.isVisible()) {
      await discard.click();
      await page.getByRole('dialog').getByRole('button', { name: t('budget.discard.confirm'), exact: true }).click();
    }
    await expect(copy).toBeVisible();
    await expect(empty).toBeVisible();
    const summary = t(before!.lines.length === 1 ? 'budget.copy.summary_one' : 'budget.copy.summary_other', {
      v: version,
      date: shownDay(before!.adopted_on!),
      count: before!.lines.length,
      in: euro(before!.in_cents),
      out: euro(before!.out_cents),
    });
    await expect.poll(async () => plain(await page.locator('main').innerText())).toContain(summary);
    // One below the other at 360 px, nothing wider than the page.
    const [a, b] = [await copy.boundingBox(), await empty.boundingBox()];
    expect(a!.height).toBeGreaterThanOrEqual(48);
    expect(b!.height).toBeGreaterThanOrEqual(48);
    if (phone) expect(b!.y, 'Leer aufstellen below the copy').toBeGreaterThanOrEqual(a!.y + a!.height);
    // The summary under the copy and "Leer aufstellen" stand apart.
    const said = await page.locator(`[id="${await copy.getAttribute('aria-describedby')}"]`).boundingBox();
    expect(b!.y - (said!.y + said!.height), 'gap above Leer aufstellen').toBeGreaterThanOrEqual(16);
    expect(await overflow(page)).toBe(0);
    await vos.check('Haushaltsplan aus dem Vorjahr angeboten');

    await copy.click();
    const done = status(page, t('budget.copy.done', { prev: source }));
    await expect(done).toBeFocused();
    await expect(done).toBeInViewport();
    await vos.check('Haushaltsplan aus dem Vorjahr: Meldung');
    await expect.poll(() => shownVersion(page)).toBe(1);
    await expect(page.locator('[data-version="1"] [data-state="draft"]')).toHaveText(t('budget.state.draft'));
    await expect(copy).toHaveCount(0);
    await expect.poll(async () => plain(await areaBlock(page, area).innerText())).toContain(euro(Number(`1${n}000`)));
    // LONG came along, marked deactivated.
    const line = page.locator(`[data-print-budget] [data-line="${LONG.key}"]`);
    await expect(line.locator('[data-inactive]')).toHaveText(t('categories.mark.inactive'));
    await toTop(line);
    await expect(line.locator('[data-inactive]')).toBeInViewport();
    expect(await overflow(page)).toBe(0);
    await vos.check('Haushaltsplan mit deaktivierter Kategorie');
    // A narrow desktop window (tables from 840 px): the long name keeps a column of its own, the buttons stay in theirs.
    if (!phone) {
      const size = page.viewportSize()!;
      await page.setViewportSize({ width: 900, height: size.height });
      const name = line.locator('td').nth(1);
      await expect(name.locator('[data-inactive]')).toBeVisible();
      expect((await name.boundingBox())!.width, 'room for the category').toBeGreaterThanOrEqual(300);
      const spill = await line.locator('td').evaluateAll((cells) =>
        cells.flatMap((c) => {
          const box = c.getBoundingClientRect();
          return [...c.querySelectorAll('*')].filter((e) => {
            const r = e.getBoundingClientRect();
            return r.left < box.left - 0.5 || r.right > box.right + 0.5;
          }).map((e) => e.textContent);
        }),
      );
      expect(spill, 'nothing wider than its cell').toEqual([]);
      await toTop(line);
      expect(await overflow(page)).toBe(0);
      await vos.check('Haushaltsplan mit deaktivierter Kategorie bei 900 px');
      await page.setViewportSize(size);
    }
    const edit = page.getByRole('button', { name: t('budget.line.editLabel', { name: 'Spenden', area: t(`area.name.${area}`), direction: t('form.kindName.IN') }), exact: true });
    await edit.click();
    const dialog = page.getByRole('dialog');
    await dialog.getByLabel(t('form.amount'), { exact: true }).fill(`3${n}0,00`);
    await dialog.getByRole('button', { name: t('action.save'), exact: true }).click();
    await expect(dialog).toBeHidden();
    await expect.poll(async () => plain(await areaBlock(page, area).innerText())).toContain(euro(Number(`3${n}000`)));
    await vos.check('Haushaltsplan aus dem Vorjahr übernommen');

    if (version === VIEWS.length) {
      await adopt(page, vos, 'MEMBERS_MEETING', '');
      await expect(page.locator('[data-version="1"] [data-state="current"]')).toHaveText(t('budget.state.current'));
      await vos.check('Übernommener Haushaltsplan beschlossen');
    } else {
      await discard.click();
      await page.getByRole('dialog').getByRole('button', { name: t('budget.discard.confirm'), exact: true }).click();
      await expect(copy).toBeVisible();
    }

    // The plan of Y-3 as it was, still readable.
    expect((await validPlan(page, source))?.lines_sha256).toBe(before!.lines_sha256);
    await page.goto(`/budget?year=${source}&version=${version}`);
    await expect.poll(() => shownVersion(page)).toBe(version);
    await expect(page.locator(`[data-version="${version}"] [data-state="current"]`)).toBeVisible();
    await expect.poll(async () => plain(await areaBlock(page, area).innerText())).toContain(euro(Number(`1${n}000`)));
  });
});
