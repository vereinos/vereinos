import { expect, test } from '../../src/check.ts';
import { startsWith } from '../../src/i18n.ts';
import { createApiary, createHive, names, signIn, t } from './steps.ts';

// 2f-ii: the history on the hive page. Two completed inspections with a
// strength on different days, made through the API; the hive page draws
// "Volksstärke" as an SVG chart with title and description, and its table
// opens under "Als Tabelle zeigen".
test('Verlauf', async ({ page, vos }, info) => {
  const n = names(info, 'Verlauf');
  await signIn(page, vos);
  await createApiary(page, vos, n.apiary);
  await createHive(page, vos, n.hive);
  const hiveId = new URL(page.url()).pathname.split('/').pop()!;

  const day = 24 * 60 * 60 * 1000;
  const statuses = await page.evaluate(
    async ({ hiveId, dates }) => {
      const out: number[] = [];
      for (const [i, date] of dates.entries()) {
        const r = await fetch('/api/inspections', {
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify({
            id: crypto.randomUUID(),
            hiveId,
            date,
            isAllDay: true,
            status: 'COMPLETED',
            notes: '',
            observations: { strength: 4 + 2 * i },
          }),
        });
        // Read every answer to the end: an unread body keeps the request open,
        // and every later check would wait for network idle until its time runs out.
        await r.text();
        out.push(r.status);
      }
      return out;
    },
    { hiveId, dates: [new Date(Date.now() - 20 * day).toISOString(), new Date(Date.now() - 5 * day).toISOString()] },
  );
  expect(statuses).toEqual([201, 201]);

  await page.reload();
  await expect(page.getByRole('heading', { level: 1, name: n.hive })).toBeVisible();
  const history = page.getByRole('region', { name: t('charts.title') });
  await expect(history.getByRole('heading', { level: 3, name: t('charts.chart.strength') })).toBeVisible();
  await expect(history.getByRole('radio', { name: t('charts.periods.12m') })).toBeChecked();
  // Its name is the title and the description; that of "Bewertung" names "Volksstärke" too.
  const chart = history.getByRole('img', { name: startsWith(`${t('charts.chart.strength')} `) });
  await expect(chart).toBeVisible();
  // The chart fits the width: no horizontal scrolling of the page.
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true);
  await vos.check('Volk mit Verlauf');

  const table = history.getByRole('table', { name: t('charts.chart.strength'), exact: true });
  // The table of a chart is in the <details> after its heading.
  await history
    .getByRole('heading', { level: 3, name: t('charts.chart.strength'), exact: true })
    .locator('xpath=following-sibling::details[1]').getByText(t('charts.showTable'), { exact: true }).click();
  await expect(table).toBeVisible();
  await expect(table.getByRole('columnheader', { name: t('observation.strength') })).toBeVisible();
  await expect(table.getByRole('row')).toHaveCount(3);
  await vos.check('Verlauf als Tabelle');

  await history.getByRole('radio', { name: t('charts.periods.all') }).check();
  await expect(chart).toBeVisible();
});
