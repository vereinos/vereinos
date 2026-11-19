import { expect, test } from '../../src/check.ts';
import { createApiary, createHive, expectMenuActive, names, openMenuEntry, signIn, t, upToDate } from './steps.ts';

// 3c-ii: honey in the surface. Glasses in the stock → a container (jar)
// with the glass as its part, and a hobbock of 25 kg typed in kg → a completed harvest at an own apiary → "Als Honigcharge
// einlagern" → fill 4 jars (the preview takes 4 glasses) → labels from the
// page of the server in a new tab → the trace with print and CSV → the
// finished goods with their lot in the stock, booked by hand only with a
// lot; a receipt at the lot (3d). Lot numbers and names are unique per person and all projects share
// one: each project has its own.
test('Honig', async ({ page, vos }, info) => {
  const n = names(info, 'Honig');
  const glasses = `Glas ${info.project.name}`;
  const jarType = `DIB ${info.project.name}`;
  const hobbock = `Hobbock ${info.project.name}`;
  const lotNumber = `L-${info.project.name}`;
  await signIn(page, vos);

  // Glasses in the stock.
  await openMenuEntry(page, 'nav.inventory');
  await expect(page.getByRole('heading', { level: 1, name: t('inventory.title') })).toBeVisible();
  await page.getByRole('button', { name: t('inventory.create'), exact: true }).first().click();
  const create = page.getByRole('dialog', { name: t('inventory.createTitle') });
  const categories = create.getByLabel(t('inventory.field.category'), { exact: true });
  await expect(categories.locator('option[value="HONEY"]')).toHaveCount(0);
  await categories.selectOption('PACKAGING');
  await create.getByLabel(t('inventory.field.name'), { exact: true }).fill(glasses);
  await create.getByLabel(t('inventory.field.unit'), { exact: true }).selectOption('pcs');
  await create.getByRole('button', { name: t('action.save'), exact: true }).click();
  await expect(create).toBeHidden();
  const book = page.getByRole('dialog', { name: t('inventory.movement.title', { name: glasses }) });
  await page.getByRole('button', { name: t('inventory.bookFor', { name: glasses }), exact: true }).click();
  await book.getByLabel(t('inventory.movement.quantity'), { exact: true }).fill('10');
  await book.getByRole('button', { name: t('inventory.movement.save'), exact: true }).click();
  await expect(book).toBeHidden();

  // A jar of 500 g with the glass, and a hobbock of 25 kg.
  await openMenuEntry(page, 'nav.honey');
  await expect(page.getByRole('heading', { level: 1, name: t('honey.title'), exact: true })).toBeVisible();
  await expectMenuActive(page, 'nav.honey');
  await vos.check('Honig');
  await page.getByRole('link', { name: t('honey.jarTypes'), exact: true }).click();
  await expect(page.getByRole('heading', { level: 1, name: t('honey.jarType.title'), exact: true })).toBeVisible();
  await page.getByRole('button', { name: t('honey.jarType.create'), exact: true }).click();
  const jarDialog = page.getByRole('dialog', { name: t('honey.jarType.createTitle') });
  await expect(jarDialog.getByLabel(t('honey.jarType.kind'), { exact: true })).toHaveValue('jar');
  await jarDialog.getByLabel(t('honey.jarType.name'), { exact: true }).fill(jarType);
  await jarDialog.getByLabel(t('honey.jarType.fillWeight'), { exact: true }).fill('500');
  await jarDialog.getByRole('button', { name: t('honey.jarType.addPart'), exact: true }).click();
  await jarDialog.getByLabel(t('honey.jarType.part', { n: 1 }), { exact: true }).selectOption({ label: glasses });
  await vos.check('Gebinde anlegen');
  await jarDialog.getByRole('button', { name: t('action.save'), exact: true }).click();
  await expect(jarDialog).toBeHidden();
  const jarCard = page.getByRole('listitem').filter({ has: page.getByRole('heading', { level: 3, name: jarType, exact: true }) });
  await expect(jarCard.getByText(t('honey.jarType.meta', { kind: t('honey.jarType.kinds.jar'), weight: '500 g' }), { exact: true })).toBeVisible();
  await page.getByRole('button', { name: t('honey.jarType.create'), exact: true }).click();
  await jarDialog.getByLabel(t('honey.jarType.kind'), { exact: true }).selectOption('hobbock');
  await jarDialog.getByLabel(t('honey.jarType.name'), { exact: true }).fill(hobbock);
  await jarDialog.getByLabel(t('honey.jarType.unit'), { exact: true }).selectOption('kg');
  await jarDialog.getByLabel(t('honey.jarType.fillWeight'), { exact: true }).fill('25');
  await jarDialog.getByRole('button', { name: t('action.save'), exact: true }).click();
  await expect(jarDialog).toBeHidden();
  const hobbockCard = page.getByRole('listitem').filter({ has: page.getByRole('heading', { level: 3, name: hobbock, exact: true }) });
  await expect(hobbockCard.getByText(t('honey.jarType.meta', { kind: t('honey.jarType.kinds.hobbock'), weight: '25 kg' }), { exact: true })).toBeVisible();
  await vos.check('Gebinde');

  // A completed harvest at an own apiary.
  await openMenuEntry(page, 'nav.apiaries');
  await createApiary(page, vos, n.apiary);
  await createHive(page, vos, n.hive);
  await page.getByRole('link', { name: n.apiary, exact: true }).click();
  await page.getByRole('button', { name: t('harvest.apiary.start'), exact: true }).click();
  await page.getByLabel(n.hive, { exact: true }).check();
  await page.getByRole('button', { name: t('harvest.wizard.next') }).click();
  await expect(page.getByRole('heading', { level: 2, name: t('harvest.wizard.step2.title') })).toBeFocused();
  await page.getByRole('button', { name: t('harvest.wizard.next') }).click();
  await expect(page.getByRole('heading', { level: 2, name: t('harvest.wizard.step3.title') })).toBeFocused();
  await page.getByLabel(t('harvest.field.honeyType'), { exact: true }).fill('Linde');
  await page.getByRole('button', { name: t('harvest.wizard.submit'), exact: true }).click();
  await expect(page.getByRole('heading', { level: 1, name: upToDate('harvest.detail.title') })).toBeVisible();
  await page.getByLabel(t('harvest.weight.total'), { exact: true }).fill('12,4');
  await page.getByRole('button', { name: t('harvest.weight.save'), exact: true }).click();
  await expect(page.getByRole('region', { name: t('harvest.weight.distribution') })).toBeVisible();
  await page.getByRole('button', { name: t('harvest.actions.finalize'), exact: true }).click();
  // W3: the follow-up wizard; "Jetzt nicht" adds no tasks.
  const next = page.getByRole('dialog', { name: t('tasks.followUp.title') });
  await next.getByRole('button', { name: t('tasks.followUp.notNow'), exact: true }).click();
  await expect(next).toBeHidden();
  // Changed one's mind: "Folgeschritte planen" offers it again; "Später" closes it.
  await page.getByRole('button', { name: t('tasks.followUp.plan'), exact: true }).click();
  await expect(next).toBeVisible();
  await next.getByRole('button', { name: t('tasks.followUp.later'), exact: true }).click();
  await expect(next).toBeHidden();
  await expect(page.getByRole('button', { name: t('harvest.actions.reopen'), exact: true })).toBeVisible();
  await vos.check('Ernte abgeschlossen, einlagern');

  // "Als Honigcharge einlagern": the harvest is chosen, the quantity its weight.
  await page.getByRole('button', { name: t('harvest.actions.toLot'), exact: true }).click();
  const lotDialog = page.getByRole('dialog', { name: t('honey.create.title') });
  await expect(lotDialog.getByRole('checkbox', { checked: true })).toHaveCount(1);
  await expect(lotDialog.getByLabel(t('honey.field.quantity'), { exact: true })).toHaveValue('12,4');
  await expect(lotDialog.getByLabel(t('honey.field.honeyType'), { exact: true })).toHaveValue('Linde');
  await expect(lotDialog.getByLabel(t('honey.field.lotNumber'), { exact: true })).toHaveValue(/^\d{4}-LI-\d{2}$/);
  await lotDialog.getByLabel(t('honey.field.lotNumber'), { exact: true }).fill(lotNumber);
  await lotDialog.getByLabel(t('honey.field.water'), { exact: true }).fill('17,5');
  await vos.check('Neue Honigcharge');
  await lotDialog.getByRole('button', { name: t('honey.create.save'), exact: true }).click();
  await expect(page.getByRole('heading', { level: 1, name: t('honey.lot.number', { lot: lotNumber }) })).toBeVisible();
  await expectMenuActive(page, 'nav.honey');
  await vos.check('Honigcharge');

  // Fill 4 jars: the preview takes 4 glasses, then the labels.
  await page.getByRole('button', { name: t('honey.fillings.fill'), exact: true }).click();
  const fill = page.getByRole('dialog', { name: t('honey.filling.title', { lot: lotNumber }) });
  await fill.getByLabel(t('honey.filling.jarType', { n: 1 }), { exact: true }).selectOption({ label: t('honey.jarType.option', { name: jarType, weight: '500 g' }) });
  await fill.getByLabel(t('honey.filling.count', { n: 1 }), { exact: true }).fill('4');
  await expect(fill.getByText(t('honey.filling.honey', { kg: '2' }), { exact: true })).toBeVisible();
  await expect(fill.getByText(new RegExp(`^${glasses}: 4 `))).toBeVisible();
  await vos.check('Abfüllen mit Vorschau');
  await fill.getByRole('button', { name: t('honey.filling.book'), exact: true }).click();
  await expect(fill.getByText(t('honey.filling.booked_one'), { exact: true })).toBeVisible();
  await vos.check('Abgefüllt');
  await fill.getByRole('button', { name: t('honey.filling.printLabels'), exact: true }).click();
  const labels = page.getByRole('dialog', { name: t('honey.labels.title', { lot: lotNumber }) });
  await expect(labels.getByLabel(t('honey.labels.count'), { exact: true })).toHaveValue('4');
  await labels.getByLabel(t('honey.labels.skip'), { exact: true }).fill('2');
  await vos.check('Etiketten');
  const open = labels.getByRole('link', { name: t('honey.labels.open'), exact: true });
  await expect(open).toHaveAttribute('target', '_blank');
  const [sheet] = await Promise.all([page.waitForEvent('popup'), open.click()]);
  await sheet.waitForLoadState();
  expect(new URL(sheet.url()).pathname).toMatch(/^\/api\/honey\/lots\/[^/]+\/labels$/);
  await expect(sheet.locator('#root')).toHaveCount(0);
  await expect(sheet.locator('.label')).toHaveCount(4);
  await expect(sheet.locator('.empty')).toHaveCount(2);
  await expect(sheet.locator('.lot').first()).toHaveText(`L ${lotNumber}`);
  await sheet.close();
  await labels.getByRole('button', { name: t('action.cancel'), exact: true }).click();
  await expect(labels).toBeHidden();

  // The trace with print and CSV of the server.
  const trace = page.getByRole('region', { name: t('honey.trace.title'), exact: true });
  await expect(trace.getByText(t('honey.trace.noTreatments'), { exact: true })).toBeVisible();
  await expect(trace.getByRole('link', { name: t('honey.trace.print'), exact: true })).toHaveAttribute('target', '_blank');
  const csv = trace.getByRole('link', { name: t('honey.trace.csv'), exact: true });
  const href = (await csv.getAttribute('href'))!;
  const file = await page.evaluate(async (path) => {
    const r = await fetch(path, { credentials: 'same-origin' });
    return { status: r.status, type: r.headers.get('Content-Type') ?? '' };
  }, href);
  expect(file.status).toBe(200);
  expect(file.type).toContain('text/csv');
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true);
  await vos.check('Honigcharge mit Abfüllung und Rückverfolgung');

  // 3d: a receipt at the lot (an image, shown inline), deleted again after asking.
  const receipts = page.locator('details').filter({ has: page.getByText(t('attachments.title'), { exact: true }) });
  await receipts.getByText(t('attachments.title'), { exact: true }).click();
  await receipts.locator('input[type="file"]:not([capture])').setInputFiles({
    name: 'Befund Wassergehalt.png',
    mimeType: 'image/png',
    buffer: Buffer.from('iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNk+M9QDwADhgGAWjR9awAAAABJRU5ErkJggg==', 'base64'),
  });
  await expect(receipts.getByRole('link', { name: 'Befund Wassergehalt.png', exact: true })).toBeVisible();
  await vos.check('Beleg an der Honigcharge');
  await receipts.getByRole('button', { name: t('attachments.delete', { name: 'Befund Wassergehalt.png' }), exact: true }).click();
  const removeReceipt = page.getByRole('dialog', { name: t('attachments.deleteTitle', { name: 'Befund Wassergehalt.png' }) });
  await vos.check('Beleg löschen');
  await removeReceipt.getByRole('button', { name: t('action.delete'), exact: true }).click();
  await expect(receipts.getByText(t('attachments.empty'), { exact: true })).toBeVisible();

  // The list of lots.
  await openMenuEntry(page, 'nav.honey');
  await expect(page.getByRole('link', { name: new RegExp(t('honey.lot.number', { lot: lotNumber })) })).toBeVisible();
  await vos.check('Honig mit Honigcharge');

  // The finished goods in the stock: by hand only with a lot.
  await openMenuEntry(page, 'nav.inventory');
  await page.getByRole('button', { name: t('inventory.filter.HONEY'), exact: true }).click();
  const goods = `Linde · ${jarType}`;
  const item = page.getByRole('listitem').filter({ has: page.getByRole('heading', { level: 3, name: goods, exact: true }) });
  await expect(item.getByText(t('inventory.honeyLots.lot', { lot: lotNumber }), { exact: true })).toBeVisible();
  await expect(item.getByText(t('inventory.honeyLots.jars_other', { quantity: '4' }), { exact: true })).toBeVisible();
  await vos.check('Fertigware im Lager');
  await page.getByRole('button', { name: t('inventory.bookFor', { name: goods }), exact: true }).click();
  const move = page.getByRole('dialog', { name: t('inventory.movement.title', { name: goods }) });
  await expect(move.getByLabel(t('inventory.movement.PURCHASE'), { exact: true })).toHaveCount(0);
  await move.getByLabel(t('honey.field.lotNumber'), { exact: true }).selectOption(lotNumber);
  await move.getByLabel(t('inventory.movement.quantity'), { exact: true }).fill('1');
  await vos.check('Fertigware buchen');
  await move.getByRole('button', { name: t('inventory.movement.save'), exact: true }).click();
  await expect(move).toBeHidden();
  await expect(item.getByText(t('inventory.honeyLots.jars_other', { quantity: '3' }), { exact: true })).toBeVisible();
});
