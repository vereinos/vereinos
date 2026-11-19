import { readFileSync } from 'node:fs';
import type { Page } from '@playwright/test';
import { expect, test } from '../../src/check.ts';
import { startsWith } from '../../src/i18n.ts';
import { expectMenuActive, openMenuEntry, signIn, t } from './steps.ts';

// 3e-ii: selling in the surface. Two items of the stock (other goods; the
// honey of fillings is the flow honig) → prices → the quick sale online
// with more than in stock → two sales without network ("Nummer folgt"),
// sent once the network is back, each booked once → the list, a reversal
// after asking → a customer created, exported and deleted → report and
// settings → 3e-iii: commercial, DATEV accounts checked, the DATEV file
// of the list. Everything belongs to Anna, whom all projects share: names are
// unique per project, and the tiles of the other projects show too.

/** Creates an item of other goods in the stock and books quantity in. */
async function stockItem(page: Page, name: string, quantity: string): Promise<void> {
  await page.getByRole('button', { name: t('inventory.create'), exact: true }).first().click();
  const create = page.getByRole('dialog', { name: t('inventory.createTitle') });
  await create.getByLabel(t('inventory.field.category'), { exact: true }).selectOption('OTHER');
  await create.getByLabel(t('inventory.field.name'), { exact: true }).fill(name);
  await create.getByLabel(t('inventory.field.unit'), { exact: true }).selectOption('pcs');
  await create.getByRole('button', { name: t('action.save'), exact: true }).click();
  await expect(create).toBeHidden();
  await page.getByRole('button', { name: t('inventory.bookFor', { name }), exact: true }).click();
  const book = page.getByRole('dialog', { name: t('inventory.movement.title', { name }) });
  await book.getByLabel(t('inventory.movement.quantity'), { exact: true }).fill(quantity);
  await book.getByRole('button', { name: t('inventory.movement.save'), exact: true }).click();
  await expect(book).toBeHidden();
}

/** The sub-page of "Verkauf" from its row. */
async function salesPage(page: Page, key: string): Promise<void> {
  await page.getByRole('navigation', { name: t('sales.nav.label') }).getByRole('link', { name: t(key), exact: true }).click();
}

/** Sets the price of an item on "Preise". */
async function price(page: Page, name: string, value: string): Promise<void> {
  const row = page.getByRole('listitem').filter({ has: page.getByRole('heading', { level: 2, name, exact: true }) });
  await row.getByLabel(t('sales.prices.price'), { exact: true }).fill(value);
  await row.getByRole('button', { name: t('sales.prices.saveFor', { name }), exact: true }).click();
  await expect(row.getByText(t('sales.prices.saved'), { exact: true })).toBeVisible();
}

test('Verkauf', async ({ page, vos }, info) => {
  const candle = `Kerze ${info.project.name}`;
  const cloth = `Wachstuch ${info.project.name}`;
  const buyer = `Kundin ${info.project.name}`;
  // A tile is named by its text: name, price, rate, stock and "eins dazu".
  const tileName = (name: string) => new RegExp(`^${name}(?![a-z-]).*${t('sales.quick.addOne')}$`);
  const add = (name: string) => page.getByRole('button', { name: tileName(name) });
  const sell = page.getByRole('button', { name: t('sales.quick.sell'), exact: true });
  const next = page.getByRole('button', { name: t('sales.receipt.next'), exact: true });
  const stockOf = (name: string) =>
    page.getByRole('listitem').filter({ has: page.getByRole('button', { name: tileName(name) }) });
  await signIn(page, vos);

  // Two items in the stock: 5 candles, 2 cloths.
  await openMenuEntry(page, 'nav.inventory');
  await expect(page.getByRole('heading', { level: 1, name: t('inventory.title') })).toBeVisible();
  await stockItem(page, candle, '5');
  await stockItem(page, cloth, '2');

  // The quick sale; the setup shows only while no item has a price, so maybe not in this project.
  await openMenuEntry(page, 'nav.sales');
  await expect(page.getByRole('heading', { level: 1, name: t('sales.quick.title'), exact: true })).toBeVisible();
  await expectMenuActive(page, 'nav.sales');
  const later = page.getByRole('button', { name: t('sales.setup.later'), exact: true });
  if (await later.isVisible()) {
    await vos.check('Verkauf einrichten');
    await later.click();
  }
  await expect(add(candle)).toBeDisabled();
  await vos.check('Schnellverkauf ohne Preise');

  // Prices: the default rate of other goods says "bitte prüfen".
  await salesPage(page, 'sales.nav.prices');
  await expect(page.getByRole('heading', { level: 1, name: t('sales.prices.title'), exact: true })).toBeVisible();
  const candleRow = page.getByRole('listitem').filter({ has: page.getByRole('heading', { level: 2, name: candle, exact: true }) });
  await expect(candleRow.getByText(t('sales.prices.check'), { exact: true })).toBeVisible();
  await price(page, candle, '4,00');
  await price(page, cloth, '7,50');
  await vos.check('Preise');

  // Online: 2 candles and 3 cloths (one more than in stock), cashless.
  await salesPage(page, 'sales.nav.quick');
  await add(candle).click();
  await add(candle).click();
  for (let i = 0; i < 3; i++) await add(cloth).click();
  await expect(page.getByText(t('sales.quick.overStockSummary', { items: cloth }), { exact: true })).toBeVisible();
  await page.getByText(t('sales.quick.paymentCARD'), { exact: true }).click();
  await expect(page.getByText(t('sales.quick.total', { total: '30,50 €' }), { exact: true })).toBeVisible();
  await expect(sell).toBeInViewport();
  await vos.check('Schnellverkauf mit Warnung');
  await sell.click();
  const receipt = page.getByText(/^Beleg B\d{4}-\d{5}$/);
  await expect(receipt).toBeVisible();
  const number = (await receipt.textContent())!.slice('Beleg '.length);
  await expect(page.getByText(startsWith(t('sales.receipt.stockWarning', { items: '\u0000' }).split('\u0000')[0]!))).toBeVisible();
  await vos.check('Bon');
  await next.click();
  await expect(stockOf(candle).getByText(t('sales.quick.stock', { quantity: '3', unit: t('inventory.unit.pcs') }), { exact: true })).toBeVisible();

  // Without network: customers say why, two sales wait.
  await vos.offline(true);
  await expect(page.getByText(t('offline.banner'))).toBeVisible();
  await expect(page.getByLabel(t('sales.quick.customer'), { exact: true })).toBeDisabled();
  await expect(page.getByText(t('sales.quick.customerOffline'), { exact: true })).toBeVisible();
  await add(candle).click();
  await sell.click();
  await expect(page.getByText(t('sales.receipt.numberLater'), { exact: true })).toBeVisible();
  await vos.check('Ohne Netz: Nummer folgt');
  await next.click();
  await expect(stockOf(candle).getByText(t('sales.quick.stock', { quantity: '2', unit: t('inventory.unit.pcs') }), { exact: true })).toBeVisible();
  await add(candle).click();
  await sell.click();
  await expect(page.getByText(t('sales.receipt.numberLater'), { exact: true })).toBeVisible();
  await next.click();
  const chip = page.getByRole('link', { name: startsWith(t('queue.chip.waiting_other', { count: 2 })) });
  await expect(chip).toBeVisible();
  await chip.click();
  await expect(page.getByRole('heading', { level: 1, name: t('queue.title') })).toBeVisible();
  await expect(page.getByText(t('queue.sale_one', { count: 1, total: '4,00 €' }), { exact: true })).toHaveCount(2);
  await vos.check('Warteschlange mit Verkäufen');
  // Prices need the network and say so.
  await openMenuEntry(page, 'nav.sales');
  await salesPage(page, 'sales.nav.prices');
  await expect(page.getByRole('button', { name: t('sales.prices.saveFor', { name: candle }), exact: true })).toBeDisabled();
  await expect(page.getByText(t('sales.offlineOnly'), { exact: true })).toBeVisible();
  await vos.check('Preise ohne Netz');

  // The network is back: both go out, each once (the stock of the server agrees).
  await vos.offline(false);
  await expect(chip).toHaveCount(0, { timeout: 30_000 });
  await salesPage(page, 'sales.nav.quick');
  await expect(stockOf(candle).getByText(t('sales.quick.stock', { quantity: '1', unit: t('inventory.unit.pcs') }), { exact: true })).toBeVisible();

  // The list of this month, cashless only; the reversal asks first.
  await salesPage(page, 'sales.nav.list');
  await expect(page.getByRole('heading', { level: 1, name: t('sales.list.title'), exact: true })).toBeVisible();
  await page.getByLabel(t('sales.list.payment'), { exact: true }).selectOption('CARD');
  const row = page.getByRole('link', { name: startsWith(number) });
  await expect(row).toBeVisible();
  await expect(page.getByRole('link', { name: t('sales.list.csv'), exact: true })).toHaveAttribute('href', /^\/api\/sales\/csv\?from=/);
  await vos.check('Verkäufe');
  await row.click();
  await expect(page.getByRole('heading', { level: 1, name: t('sales.detail.title', { number }) })).toBeVisible();
  await page.getByRole('button', { name: t('sales.detail.reverse'), exact: true }).click();
  const ask = page.getByRole('dialog', { name: t('sales.detail.reverseTitle', { number }) });
  await expect(ask.getByText(t('sales.detail.reverseText'), { exact: true })).toBeVisible();
  await vos.check('Stornieren?');
  await ask.getByRole('button', { name: t('sales.detail.reverse'), exact: true }).click();
  await expect(page.getByText(t('sales.detail.reversedBy'), { exact: true })).toBeVisible();
  await expect(page.getByRole('button', { name: t('sales.detail.reverse'), exact: true })).toHaveCount(0);
  await vos.check('Storniert');

  // A customer: created, exported, deleted.
  await openMenuEntry(page, 'nav.sales');
  await salesPage(page, 'sales.nav.customers');
  await page.getByRole('button', { name: t('sales.customers.create'), exact: true }).click();
  const form = page.getByRole('dialog', { name: t('sales.customers.createTitle') });
  await form.getByLabel(t('sales.customers.field.name'), { exact: true }).fill(buyer);
  await form.getByLabel(t('sales.customers.field.city'), { exact: true }).fill('Chemnitz');
  await vos.check('Kunde anlegen');
  await form.getByRole('button', { name: t('action.save'), exact: true }).click();
  await expect(form).toBeHidden();
  await page.getByRole('link', { name: startsWith(buyer) }).click();
  await expect(page.getByRole('heading', { level: 1, name: buyer })).toBeVisible();
  const exportLink = page.getByRole('link', { name: t('sales.customers.export'), exact: true });
  const file = await page.evaluate(async (path) => {
    const r = await fetch(path, { credentials: 'same-origin' });
    return { status: r.status, body: (await r.json()) as { customer: { name: string } } };
  }, (await exportLink.getAttribute('href'))!);
  expect(file.status).toBe(200);
  expect(file.body.customer.name).toBe(buyer);
  await vos.check('Kunde');
  await page.getByRole('button', { name: t('action.delete'), exact: true }).click();
  const remove = page.getByRole('dialog', { name: t('sales.customers.deleteTitle', { name: buyer }) });
  await vos.check('Kunde löschen?');
  await remove.getByRole('button', { name: t('action.delete'), exact: true }).click();
  await expect(page.getByText(t('sales.customers.deletedNone'), { exact: true })).toBeVisible();
  await vos.check('Kunde gelöscht');

  // Report and settings.
  await salesPage(page, 'sales.nav.report');
  await expect(page.getByRole('heading', { level: 2, name: t('sales.report.byMonth'), exact: true })).toBeVisible();
  await expect(page.getByRole('heading', { level: 2, name: t('sales.report.byPayment'), exact: true })).toBeVisible();
  await vos.check('Auswertung');
  await salesPage(page, 'sales.nav.settings');
  const commercial = page.getByRole('switch', { name: t('sales.settings.commercial') });
  await expect(commercial).toBeVisible();
  await vos.check('Einstellungen');
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true);

  // 3e-iii: selling commercially, the DATEV accounts saved as checked, the
  // DATEV file of the list (all projects share Anna: the switch may be on).
  if (!(await commercial.isChecked())) await commercial.click();
  await expect(commercial).toBeChecked();
  await expect(page.getByRole('heading', { level: 2, name: t('sales.datev.title'), exact: true })).toBeVisible();
  await expect(page.getByLabel(t('sales.datev.cash'), { exact: true })).toHaveValue('1000');
  await page.getByRole('button', { name: t('sales.datev.save'), exact: true }).click();
  await expect(page.getByText(t('sales.datev.confirmed'), { exact: true })).toBeVisible();
  await vos.check('DATEV');
  await salesPage(page, 'sales.nav.list');
  await expect(page.getByText(t('sales.datev.uncheckedList'))).toHaveCount(0);
  const datev = page.getByRole('button', { name: t('sales.datev.link'), exact: true });
  const [download] = await Promise.all([page.waitForEvent('download'), datev.click()]);
  expect(download.suggestedFilename()).toMatch(/^EXTF_Buchungsstapel_\d{4}-\d{2}-\d{2}_\d{4}-\d{2}-\d{2}\.csv$/);
  const head = new TextDecoder('windows-1252').decode(readFileSync((await download.path())!).subarray(0, 40));
  expect(head.startsWith('"EXTF";700;21;"Buchungsstapel";13;')).toBe(true);
  await expect(page.getByText(t('sales.datev.done'), { exact: true })).toBeVisible();
  await vos.check('Verkäufe mit DATEV');
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true);
});
