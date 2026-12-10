import type { Locator, Page } from '@playwright/test';
import { expect, test } from '../../src/check.ts';
import { api, GROUPS } from '../../src/core.ts';
import { onPhone } from '../../src/desktop.ts';
import { texts } from '../../src/i18n.ts';
import { pdfPages } from '../../src/pdf.ts';
import { expectPaper } from './print.ts';

// "Wer darf was?" (spec personen-uebersichten, part 3a): the administrator
// has given Anna "Kassenwart" directly and Bert "Schriftführung" through
// the group by hand. The flow plays both with page.route on top of the
// real core (holders and accounts): giving them for real would change
// what the other flows and the four projects read.
const t = texts('app');

const ANNA = { id: 'e2e-wdw-anna', name: 'Anna Kasse' };
const BERT = { id: 'e2e-wdw-bert', name: 'Bert Schrift' };
const KASSE = { id: 'e2e-wdw-kasse', name: 'Kassenwart', rights: ['core.members.read'] };
const SCHRIFT = { id: 'e2e-wdw-schrift', name: 'Schriftführung', rights: ['core.members.read'] };

const account = (a: { id: string; name: string }) => ({
  id: a.id,
  display_name: a.name,
  created_at: '2026-10-01T08:00:00Z',
  member_id: null,
  status: 'active',
  disabled_at: null,
  disabled_reason: null,
  locked_roles: [],
  kind: 'regular',
});

/** Not wider than the viewport and fully inside it from left to right. */
async function expectWithinWidth(page: Page, what: Locator): Promise<void> {
  const box = await what.boundingBox();
  const width = page.viewportSize()!.width;
  expect(box, 'not rendered').not.toBeNull();
  expect(box!.x).toBeGreaterThanOrEqual(0);
  expect(box!.x + box!.width).toBeLessThanOrEqual(width);
}

async function play(page: Page): Promise<void> {
  const { groups } = (await api(page, 'GET', '/api/v1/groups')) as { groups: { id: string; name: string }[] };
  const group = groups.find((g) => g.name === GROUPS.manual)?.id;
  if (!group) throw new Error(`group ${GROUPS.manual} missing from the set-up`);
  const stamp = { builtin: false, created_at: '2026-10-22T09:30:00Z', updated_at: '2026-10-22T09:30:00Z' };
  await page.route(
    (url) => url.pathname === '/api/v1/roles' && url.searchParams.get('holders') === '1',
    (route) =>
      route.fulfill({
        json: {
          roles: [
            { ...KASSE, ...stamp },
            { ...SCHRIFT, ...stamp },
          ],
          holders: [
            { principal: ANNA.id, role: KASSE.id, origins: ['direct'] },
            { principal: BERT.id, role: SCHRIFT.id, origins: [`group:${group}`] },
          ],
          scoped: [],
        },
      }),
  );
  await page.route('**/api/v1/accounts', (route) => route.fulfill({ json: { accounts: [account(ANNA), account(BERT)] } }));
}

test('Wer darf was?', async ({ page, vos }) => {
  await page.goto('/verwaltung/personen');
  await play(page);
  await page.getByRole('link', { name: t('whoMayWhat.link') }).click();
  await expect(page).toHaveURL(/\/verwaltung\/wer-darf-was$/);
  await expect(page.getByRole('heading', { level: 1, name: t('whoMayWhat.title') })).toBeVisible();
  await expect(page).toHaveTitle(new RegExp(`^${t('whoMayWhat.title').replace('?', '\\?')} – `));

  const direct = t('whoMayWhat.origin.direct');
  const viaGroup = t('whoMayWhat.origin.group', { group: GROUPS.manual });
  if (onPhone()) {
    // A list per person instead of the table.
    const list = page.locator('[data-overview-list]');
    await expect(list).toBeVisible();
    await expect(page.locator('[data-overview-table]')).toBeHidden();
    await expect(list.locator(`[data-overview-list-role="${KASSE.id}"]`)).toContainText(direct);
    await expect(list.locator(`[data-overview-list-role="${SCHRIFT.id}"]`)).toContainText(viaGroup);
    // A tap on a function opens what it can do, on the phone too.
    await list.getByRole('button', { name: KASSE.name }).first().click();
    const panel = page.locator(`[data-overview-panel="${KASSE.id}"]`);
    await expect(panel.locator('h2')).toBeFocused();
    // 360 px: no sideways scrolling; list, open panel and "Print" lie inside, the button at least 48 px high.
    const printButton = page.getByRole('button', { name: t('whoMayWhat.print') });
    expect(await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth)).toBeLessThanOrEqual(0);
    for (const what of [list, panel, printButton]) await expectWithinWidth(page, what);
    expect((await printButton.boundingBox())!.height).toBeGreaterThanOrEqual(48);
    await vos.check('Wer darf was? auf dem Handy');
  } else {
    const table = page.locator('[data-overview-table] table');
    await expect(table.getByRole('rowheader')).toHaveText([ANNA.name, BERT.name]);
    await expect(table.locator(`[data-overview-cell="${KASSE.id}"]`).first()).toHaveText(direct);
    await expect(table.locator(`[data-overview-cell="${SCHRIFT.id}"]`).nth(1)).toHaveText(viaGroup);
    await table.getByRole('button', { name: KASSE.name }).click();
    await expect(page.locator(`[data-overview-panel="${KASSE.id}"] h2`)).toHaveText(t('whoMayWhat.can', { role: KASSE.name }));
    await vos.check('Wer darf was?');
  }

  // On paper: club, day, the table with both rows and the note; no navigation, no buttons.
  const sheet = page.locator('[data-overview-table] table');
  const print = page.getByRole('button', { name: t('whoMayWhat.print') });
  await expectPaper(page, sheet, async () => {
    await expect(print).toBeHidden();
    await expect(sheet.locator('tbody tr')).toHaveCount(2);
    await expect(sheet.getByRole('rowheader')).toHaveText([ANNA.name, BERT.name]);
    await expect(page.locator('[data-print-head]')).toContainText(t('whoMayWhat.asOf', { date: '' }).trim());
    await expect(page.locator('[data-print-note]')).toHaveText(t('whoMayWhat.internal'));
    const paper = await page.locator('main').innerText();
    expect(paper).not.toMatch(/@|e2e-wdw-|core\./);
    await page.evaluate(() => window.scrollTo(0, 0));
    await vos.check('Wer darf was? auf Papier');
  });
  await expect(print).toBeVisible();
  if (!onPhone()) {
    // Really printed: one landscape page (@page wide), no empty first page.
    // page.pdf ignores the viewport, so the phone projects leave it out; the PDF stays in memory.
    const pages = pdfPages(await page.pdf({ preferCSSPageSize: true }));
    expect(pages, 'pages of the PDF').toHaveLength(1);
    expect(pages[0]!.width, 'landscape').toBeGreaterThan(pages[0]!.height);
  }
  await expect(page).not.toHaveTitle(new RegExp(`${ANNA.name}|${BERT.name}`));
});
