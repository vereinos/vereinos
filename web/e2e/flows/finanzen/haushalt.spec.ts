import { expect, test } from '../../src/check.ts';
import { withLock } from '../../src/core.ts';
import { day } from '../../src/i18n.ts';
import { planView, printWindow } from '../../src/printout.ts';
import { adopt, addLine, areaBlock, AREAS, euro, shownVersion } from './haushalt.ts';
import { expectHelp, menu, openMenuEntry, plain, signIn, slot, status, t } from './steps.ts';

// The budget of the running year through its page: reached from the
// overview, drawn up (or, after another project, a supplement of the
// valid version), two lines in the area of the project, adopted, a
// supplement with a changed amount, adopted again, and the version before
// it still readable. All four projects share one database and one budget
// per year, so they take turns on the draft (lock finanzen-budget); a
// change refused because another window changed the draft meanwhile is
// made again on the new state. The earlier version and its printout are
// adopted, so they are checked after the turn. A fresh run starts with
// an empty one (docs/browserpruefung.md).
test('Haushaltsplan', async ({ page, vos }, info) => {
  // The limit counts the wait for the lock too, so the last of the four
  // projects waits for three turns. Measured on 2026-11-30 at load 1: a
  // turn holds the lock 3.3-4.4 s, a whole test 10-21 s. 4 × 5 s plus the
  // steps outside the lock stays far below 240 s, which leaves room for a
  // machine under heavy load (factor 10) and still notices a hang.
  test.setTimeout(240_000);
  const n = slot(info);
  const area = AREAS[n]!;
  const year = Number(day().slice(0, 4));
  const phone = !!info.project.use.hasTouch;
  await signIn(page, vos);
  await openMenuEntry(page, 'nav.overview');
  await page.getByRole('link', { name: t('overview.budget', { year }), exact: true }).click();
  await expect(page).toHaveURL(new RegExp(`/budget\\?year=${year}$`));
  await expect(page.getByRole('heading', { level: 1, name: t('budget.titleYear', { year }) })).toBeVisible();
  await expect(menu(page).getByRole('link', { name: t('nav.overview'), exact: true })).toHaveAttribute('aria-current', 'page');
  await expectHelp(page.locator('header'), 'aufstellen', t('help.link'), 'finanzen-haushalt');

  let first = 0;
  await withLock('finanzen-budget', async () => {
    await page.reload();
    const create = page.getByRole('button', { name: t('budget.create.button'), exact: true });
    const supplement = page.getByRole('button', { name: t('budget.supplement.button'), exact: true });
    const discard = page.getByRole('button', { name: t('budget.discard.button'), exact: true });
    // After some runs on one server the year has all its versions: say so instead of waiting for a button that never comes.
    const full = page.getByText(t('budget.full', { max: 20 }), { exact: true });
    const notFull = async () => expect(await full.isVisible(), 'frischer Server nötig, 20 Versionen erreicht').toBe(false);
    await expect(create.or(supplement).or(discard).or(full).first()).toBeVisible();
    await notFull();
    // A draft left by a turn that failed: discarded, so this turn starts from the valid version.
    if (await discard.isVisible()) {
      await discard.click();
      await page.getByRole('dialog').getByRole('button', { name: t('budget.discard.confirm'), exact: true }).click();
      await expect(supplement.or(create).first()).toBeVisible();
    }
    if (await create.isVisible()) {
      await expect(page.getByText(t('budget.emptyTitle', { year }), { exact: true })).toBeVisible();
      // The year before is no fiscal year here: nothing to copy (finanzen-vorjahr/haushalt copies).
      await expect(page.getByRole('button', { name: t('budget.copy.empty'), exact: true })).toHaveCount(0);
      await vos.check('Haushaltsplan leer');
      await create.click();
    } else {
      await supplement.click();
    }
    await expect(discard).toBeVisible();
    first = await shownVersion(page);
    await expect(page.locator(`[data-version="${first}"] [data-state="draft"]`)).toHaveText(t('budget.state.draft'));

    await addLine(page, 'Spenden', 'donations', area, `1${n}0,00`);
    await expect(status(page, t('budget.line.added', { name: 'Spenden' }))).toBeVisible();
    await addLine(page, 'Versicherungen', 'insurance', area, `5${n},00`);
    const block = areaBlock(page, area);
    await expect(block).toContainText('Spenden');
    await expect(block).toContainText('Versicherungen');
    await expect(block).toContainText(t('budget.areaBalance'));

    // Another window changes the draft while this page shows it: the next
    // change here is refused, the page says so and shows the other state;
    // made again on it, the change goes through.
    const other = await page.evaluate(
      async ({ year, area, cents }) => {
        const json = { 'Content-Type': 'application/json' };
        const list = (await (await fetch(`/api/years/${year}/budgets`)).json()) as { budgets: { id: string; state: string }[] };
        const id = list.budgets.find((b) => b.state === 'DRAFT')!.id;
        type Line = { category_id: string; key: string; area: string; direction: string; amount_cents: number };
        const d = (await (await fetch(`/api/budgets/${id}`)).json()) as { lines: Line[]; lines_sha256: string };
        const lines = d.lines.map(({ category_id, area: a, direction, amount_cents, key }) => ({
          category_id,
          area: a,
          direction,
          amount_cents: key === 'insurance' && a === area && direction === 'OUT' ? cents : amount_cents,
        }));
        const r = await fetch(`/api/budgets/${id}/lines`, { method: 'PUT', headers: json, body: JSON.stringify({ lines, lines_sha256: d.lines_sha256 }) });
        // Read to the end: an unread body keeps the request open, and every
        // later check would wait for network idle until its time runs out.
        await r.text();
        return { status: r.status, id };
      },
      { year, area, cents: Number(`7${n}00`) },
    );
    expect(other.status).toBe(200);
    vos.expectAnswer(`/api/budgets/${other.id}/lines`, 409);
    const insurance = page.getByRole('button', { name: t('budget.line.editLabel', { name: 'Versicherungen', area: t(`area.name.${area}`), direction: t('form.kindName.OUT') }), exact: true });
    const changeInsurance = async () => {
      await insurance.click();
      const dialog = page.getByRole('dialog');
      await dialog.getByLabel(t('form.amount'), { exact: true }).fill(`6${n},00`);
      await dialog.getByRole('button', { name: t('action.save'), exact: true }).click();
      await expect(dialog).toBeHidden();
    };
    await changeInsurance();
    const changed = page.getByRole('alert').filter({ hasText: t('error.code.budget_changed_budgetLines') });
    await expect(changed).toBeVisible();
    await expect.poll(async () => plain(await block.innerText())).toContain(euro(Number(`7${n}00`)));
    // The shot shows the notice itself, clear of the fixed top bar at 360 px.
    await changed.evaluate((el) => el.scrollIntoView({ block: 'center' }));
    await vos.check('Haushaltsplan anderswo geändert');
    await changeInsurance();
    await expect(status(page, t('budget.line.changed', { name: 'Versicherungen' }))).toBeVisible();
    await expect.poll(async () => plain(await block.innerText())).toContain(euro(Number(`6${n}00`)));
    await expect(page.getByText(t('error.code.budget_changed_budgetLines'), { exact: true })).toHaveCount(0);
    if (!phone) {
      // The tables of income and expenses of the area share their columns: the amounts line up.
      const lefts = await block.locator('table').evaluateAll((tables) => tables.map((tb) => tb.querySelector('thead th:nth-child(3)')!.getBoundingClientRect().left));
      expect(lefts).toHaveLength(2);
      expect(Math.abs(lefts[0]! - lefts[1]!), `columns ${lefts.join(' / ')}`).toBeLessThanOrEqual(1);
      // Both buttons of a line side by side in their column.
      const tops = await block.locator('tbody tr').first().locator('button').evaluateAll((bs) => bs.map((el) => el.getBoundingClientRect().top));
      expect(tops).toHaveLength(2);
      expect(tops[0], 'Ändern and Entfernen in one row').toBe(tops[1]);
    }
    await vos.check('Haushaltsplan Entwurf');

    await adopt(page, vos, 'BOARD', `Haushalt-Probe ${n}, TOP 4`, 'Beschluss eintragen');
    await expect(status(page, t('budget.adopt.done', { n: first }))).toBeVisible();
    await expect(page.locator(`[data-version="${first}"] [data-state="current"]`)).toHaveText(t('budget.state.current'));
    await expect(discard).toHaveCount(0);
    await expect(page.getByRole('button', { name: t('budget.line.add'), exact: true })).toHaveCount(0);

    await expect(supplement.or(full).first()).toBeVisible();
    await notFull();
    await supplement.click();
    await expect(page.locator(`[data-version="${first + 1}"] [data-state="draft"]`)).toBeVisible();
    await expect(supplement).toHaveCount(0);
    await expect(areaBlock(page, area)).toContainText('Spenden');
    const edit = page.getByRole('button', { name: t('budget.line.editLabel', { name: 'Spenden', area: t(`area.name.${area}`), direction: t('form.kindName.IN') }), exact: true });
    await edit.click();
    const dialog = page.getByRole('dialog');
    await dialog.getByLabel(t('form.amount'), { exact: true }).fill(`2${n}0,00`);
    await dialog.getByRole('button', { name: t('action.save'), exact: true }).click();
    await expect(dialog).toBeHidden();
    await expect.poll(async () => plain(await areaBlock(page, area).innerText())).toContain(euro(Number(`2${n}000`)));
    await adopt(page, vos, 'MEMBERS_MEETING', '');
    await expect(page.locator(`[data-version="${first + 1}"] [data-state="current"]`)).toBeVisible();
    await expect(page.locator(`[data-version="${first}"] [data-state="adopted"]`)).toHaveText(t('budget.state.adopted'));
    await vos.check('Haushaltsplan Nachtrag beschlossen');
  });

  await page.getByRole('link', { name: t('budget.showVersion', { n: first }), exact: true }).click();
  await expect(page).toHaveURL(new RegExp(`/budget\\?year=${year}&version=${first}$`));
  await expect.poll(() => shownVersion(page)).toBe(first);
  await expect.poll(async () => plain(await areaBlock(page, area).innerText())).toContain(euro(Number(`1${n}000`)));
  await expect(page.locator('[data-print-budget]')).toContainText(`Haushalt-Probe ${n}, TOP 4`);
  await expect(page.getByRole('button', { name: t('budget.print'), exact: true })).toBeVisible();
  await expectHelp(page.locator('main'), 'drucken', t('budget.printHelp'), 'finanzen-haushalt');
  await vos.check('Haushaltsplan frühere Version');

  // On paper, in the light and the dark project alike: the head with the
  // club, the version and its decision, no control, dark on white,
  // nothing wider than the sheet.
  await page.emulateMedia({ media: 'print' });
  const sheet = page.locator('[data-print-budget]');
  await expect(page.locator('[data-print-club]')).toHaveText('Musterverein Testhausen e. V.');
  await expect(sheet.getByRole('heading', { level: 2, name: t('budget.printTitle', { year, n: first }), exact: true })).toBeVisible();
  await expect(sheet).toContainText(`Haushalt-Probe ${n}, TOP 4`);
  await expect(page.locator('[data-printed-at]')).toBeVisible();
  await expect(areaBlock(page, area)).toBeVisible();
  await expect(page.locator('#budget-year')).toBeHidden();
  await expect(page.locator('a[href$="/hilfe/finanzen-haushalt#aufstellen"]')).toBeAttached();
  const controls = page.locator('a:visible, button:visible, select:visible, input:visible');
  await expect.poll(() => controls.evaluateAll((els) => els.map((el) => el.outerHTML.slice(0, 160)))).toEqual([]);
  const look = await page.evaluate(() => {
    const css = (el: Element) => getComputedStyle(el);
    const total = document.querySelector('#budget-total')!.closest('section')!;
    return {
      scheme: css(document.documentElement).colorScheme,
      body: css(document.body).backgroundColor,
      total: css(total).backgroundColor,
      text: css(document.querySelector('#budget-shown')!).color,
      overflow: document.documentElement.scrollWidth - document.documentElement.clientWidth,
    };
  });
  expect(look).toEqual({ scheme: 'light', body: 'rgb(255, 255, 255)', total: 'rgba(0, 0, 0, 0)', text: 'rgb(0, 0, 0)', overflow: 0 });
  await page.evaluate(() => window.scrollTo(0, 0));
  await vos.check('Haushaltsplan Druckansicht');
  await page.emulateMedia({ media: 'screen' });
  await expect(page.locator('[data-print-club]')).toBeHidden();

  // Soll und Ist in the overview (F5-iii): the valid version against the
  // actual figures, a card per area with "Spenden" planned in the area of
  // this project, no table, nothing wider than the page at 360 px.
  await openMenuEntry(page, 'nav.overview');
  const compare = page.locator('section[aria-labelledby="overview-budget"]');
  await expect(compare.getByRole('heading', { level: 2, name: t('overview.plan.title', { year }), exact: true })).toBeVisible();
  // Another project may have adopted a later version meanwhile: only the start of the head is fixed.
  await expect(compare).toContainText(t('overview.plan.head', { version: '#', day: '', body: '' }).split('#')[0]!);
  const card = compare.locator(':scope > ul > li').filter({ has: page.getByRole('heading', { level: 3, name: t(`area.name.${area}`), exact: true }) });
  await expect(card.getByRole('heading', { level: 4, name: 'Spenden', exact: true })).toBeVisible();
  await expect(card).toContainText(t('overview.plan.diff'));
  await expect(compare.locator('table')).toHaveCount(0);
  await expect(compare.getByRole('link', { name: t('overview.plan.show', { year }), exact: true })).toHaveAttribute('href', new RegExp(`/budget\\?year=${year}$`));
  await expectHelp(compare, 'soll-ist', t('help.link'), 'finanzen-haushalt');
  await compare.scrollIntoViewIfNeeded();
  expect(await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth)).toBe(0);
  await vos.check('Übersicht Soll und Ist');

  // On paper (F5-iii-b): the cash report and the working state carry the
  // section too. At 360 px every row stacks its cells below each other and
  // nothing scrolls sideways; at the desktop and printed it is a table of
  // four columns, light also in the dark project.
  for (const [button, step] of [
    ['overview.report', 'Kassenbericht mit Soll und Ist'],
    ['overview.print', 'Arbeitsstand mit Soll und Ist'],
  ] as const) {
    await printWindow(page, vos, () => page.getByRole('button', { name: t(button), exact: true }).click(), step, async (win) => {
      const screen = await planView(win);
      expect(screen.found, 'section Soll und Ist').toBe(true);
      expect(screen.tables.length).toBeGreaterThan(0);
      expect(screen.overflow, 'the section scrolls sideways').toBe(0);
      expect(screen.pageOverflow, 'the page scrolls sideways').toBe(0);
      for (const tb of screen.tables) {
        expect(tb.labelled, 'every cell has data-label').toBe(true);
        expect(tb).toMatchObject(phone ? { display: 'block', heads: 0, stacked: true } : { display: 'table', heads: 4, stacked: false });
      }
      await vos.axeWindow(win, step);
      if (phone && button === 'overview.report') {
        // The shot of the window shows the top of the report only; this one the section itself.
        await win.getByRole('heading', { level: 2, name: /^Soll und Ist / }).evaluate((h) => h.scrollIntoView({ block: 'start' }));
        await vos.checkWindow(win, `${step}, Abschnitt Soll und Ist`);
      }
      if (!phone) {
        await win.emulateMedia({ media: 'print' });
        const paper = await planView(win);
        expect(paper.tables.every((tb) => tb.display === 'table' && tb.heads === 4)).toBe(true);
        expect({ scheme: paper.scheme, color: paper.color }).toEqual({ scheme: 'light', color: 'rgb(0, 0, 0)' });
        await vos.checkWindow(win, `${step}, Druck`);
      }
    });
  }
});
