import type { Page } from '@playwright/test';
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
// there are projects) adopts it. Y-3 stays as it was.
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
    await addLine(page, 'Spenden', 'donations', area, `1${n}0,00`);
    await adopt(page, vos, 'BOARD', `Haushalt Vorjahr ${n}`);
    await expect(page.locator(`[data-version="${version}"] [data-state="current"]`)).toHaveText(t('budget.state.current'));
    const before = await validPlan(page, source);
    expect(before?.version).toBe(version);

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
    expect(await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth)).toBe(0);
    await vos.check('Haushaltsplan aus dem Vorjahr angeboten');

    await copy.click();
    await expect(status(page, t('budget.copy.done', { prev: source }))).toBeVisible();
    await expect.poll(() => shownVersion(page)).toBe(1);
    await expect(page.locator('[data-version="1"] [data-state="draft"]')).toHaveText(t('budget.state.draft'));
    await expect(copy).toHaveCount(0);
    await expect.poll(async () => plain(await areaBlock(page, area).innerText())).toContain(euro(Number(`1${n}000`)));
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
