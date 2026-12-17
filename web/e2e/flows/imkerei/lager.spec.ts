import { expect, test } from '../../src/check.ts';
import { pageFetch } from '../../src/fetch.ts';
import { day } from '../../src/i18n.ts';
import { createApiary, createHive, expectMenuActive, names, openMenuEntry, signIn, t } from './steps.ts';

// 2d-ii-a: the stock of veterinary medicines (working material:
// lager-material.spec.ts). An own product (on its page,
// reached from the stock) goes in as an item and out again (no movements:
// delete); an item from the catalog gets a purchase of 1,1 l with supplier
// and lot (expiring soon) and a removal, shows both in its history with
// the lot, changes its note, goes offline (buttons off with the reason)
// and is archived. 2d-ii-b: a treatment with the product of the item
// offers its open lot (free text without network) and books on it; the
// archived item comes back. A taken name or product (409) is in the unit
// tests. 3d: the purchase gets a receipt (protected), also offline.
// Name and product are unique per person and all projects share one
// person: each project takes its own medicine of the catalog.
const CATALOG: Record<string, string> = {
  'mobile-hell': 'formivar-60',
  'mobile-dunkel': 'oxuvar-5-7',
  'desktop-hell': 'oxybee',
  'desktop-dunkel': 'varromed',
};

test('Lager', async ({ page, vos }, info) => {
  const product = `Lagermittel ${info.project.name}`;
  const catalogId = CATALOG[info.project.name] ?? 'formivar-60';
  await signIn(page, vos);

  await openMenuEntry(page, 'nav.inventory');
  await expect(page.getByRole('heading', { level: 1, name: t('inventory.title') })).toBeVisible();
  await expectMenuActive(page, 'nav.inventory');
  await vos.check('Lager');

  // An own product, then an item of it, deleted again while it has no movements.
  await page.getByRole('link', { name: t('inventory.manageProducts'), exact: true }).click();
  await expect(page.getByRole('heading', { level: 1, name: t('treatmentProducts.title') })).toBeVisible();
  await expectMenuActive(page, 'nav.inventory');
  await page.getByRole('button', { name: t('treatmentProducts.create'), exact: true }).click();
  const newProduct = page.getByRole('dialog', { name: t('treatmentProducts.createTitle') });
  await newProduct.getByLabel(t('treatmentProducts.field.name'), { exact: true }).fill(product);
  await newProduct.getByRole('button', { name: t('action.save'), exact: true }).click();
  await expect(newProduct).toBeHidden();
  await page.getByRole('navigation', { name: t('nav.breadcrumbs') }).getByRole('link', { name: t('nav.inventory'), exact: true }).click();
  await expect(page.getByRole('heading', { level: 1, name: t('inventory.title') })).toBeVisible();

  await page.getByRole('button', { name: t('inventory.create'), exact: true }).first().click();
  const create = page.getByRole('dialog', { name: t('inventory.createTitle') });
  // The category comes first.
  await create.getByLabel(t('inventory.field.category'), { exact: true }).selectOption('TREATMENT');
  await create.getByLabel(t('inventory.field.fromProduct'), { exact: true }).check();
  await create.getByLabel(t('inventory.field.product'), { exact: true }).selectOption({ label: product });
  await expect(create.getByLabel(t('inventory.field.name'), { exact: true })).toHaveValue(product);
  await expect(create.getByLabel(t('inventory.field.unit'), { exact: true })).toHaveValue('ml');
  await vos.check('Posten aus eigenem Mittel');
  await create.getByRole('button', { name: t('action.save'), exact: true }).click();
  await expect(create).toBeHidden();
  await expect(page.getByRole('heading', { level: 3, name: product })).toBeVisible();
  await page.getByRole('button', { name: t('inventory.delete', { name: product }), exact: true }).click();
  const remove = page.getByRole('dialog', { name: t('inventory.deleteTitle', { name: product }) });
  await vos.check('Posten löschen');
  await remove.getByRole('button', { name: t('action.delete'), exact: true }).click();
  await expect(page.getByRole('heading', { level: 3, name: product })).toBeHidden();

  // An item from the catalog: unit fixed, withdrawal period from the leaflet.
  await page.getByRole('button', { name: t('inventory.create'), exact: true }).first().click();
  await create.getByLabel(t('inventory.field.category'), { exact: true }).selectOption('TREATMENT');
  await expect(create.getByLabel(t('inventory.field.fromCatalog'), { exact: true })).toBeChecked();
  await create.getByLabel(t('inventory.field.catalog'), { exact: true }).selectOption(catalogId);
  const name = await create.getByLabel(t('inventory.field.name'), { exact: true }).inputValue();
  expect(name).not.toBe('');
  await create.getByLabel(t('inventory.field.withdrawal'), { exact: true }).fill('0');
  await create.getByLabel(t('inventory.field.minQuantity'), { exact: true }).fill('2');
  await create.getByLabel(t('inventory.field.minUnit'), { exact: true }).selectOption('l');
  await vos.check('Posten aus dem Katalog');
  await create.getByRole('button', { name: t('action.save'), exact: true }).click();
  await expect(create).toBeHidden();
  const item = page.getByRole('listitem').filter({ has: page.getByRole('heading', { level: 3, name, exact: true }) });
  await expect(item.getByText(t('inventory.stock', { quantity: `0 ${t('inventory.unit.ml')}` }))).toBeVisible();
  await expect(item.getByText(t('inventory.belowMin'))).toBeVisible();

  // A purchase of 1,1 l with supplier and a lot that expires soon.
  await page.getByRole('button', { name: t('inventory.bookFor', { name }), exact: true }).click();
  const book = page.getByRole('dialog', { name: t('inventory.movement.title', { name }) });
  await book.getByLabel(t('inventory.movement.quantity'), { exact: true }).fill('1,1');
  await book.getByLabel(t('inventory.movement.unit'), { exact: true }).selectOption('l');
  await book.getByLabel(t('inventory.movement.supplier'), { exact: true }).fill('Apotheke am Markt');
  await book.getByLabel(t('inventory.movement.lot'), { exact: true }).fill('AB12');
  await book.getByLabel(t('inventory.movement.expiry'), { exact: true }).fill(day(20));
  await vos.check('Erwerb buchen');
  await book.getByRole('button', { name: t('inventory.movement.save'), exact: true }).click();
  await expect(book).toBeHidden();
  await expect(item.getByText(t('inventory.stock', { quantity: '1,1 l' }))).toBeVisible();

  // A removal of 100 ml from the lot.
  await page.getByRole('button', { name: t('inventory.bookFor', { name }), exact: true }).click();
  await book.getByLabel(t('inventory.movement.ADJUSTMENT'), { exact: true }).check();
  await book.getByLabel(t('inventory.movement.out'), { exact: true }).check();
  await book.getByLabel(t('inventory.movement.quantity'), { exact: true }).fill('100');
  await book.getByLabel(t('inventory.movement.lotOptional'), { exact: true }).fill('AB12');
  await vos.check('Korrektur buchen');
  await book.getByRole('button', { name: t('inventory.movement.save'), exact: true }).click();
  await expect(book).toBeHidden();
  await expect(item.getByText(t('inventory.stock', { quantity: '1 l' }))).toBeVisible();

  await page.getByRole('button', { name: t('inventory.historyOf', { name }), exact: true }).click();
  const history = page.getByRole('dialog', { name: t('inventory.detail.title', { name }) });
  await expect(history.getByText(t('inventory.detail.lot', { lot: 'AB12' })).first()).toBeVisible();
  await expect(history.getByText(t('inventory.detail.expiresSoon'), { exact: true })).toBeVisible();
  await expect(history.getByText(new RegExp(`^${t('inventory.movement.ADJUSTMENT')} · `))).toBeVisible();
  await vos.check('Verlauf');

  // 3d: a receipt at the purchase, kept like the medicine record (a lock, no delete); on the phone also the camera.
  const purchase = history.getByRole('listitem').filter({ hasText: new RegExp(`^${t('inventory.movement.PURCHASE')} · `) }).first();
  await purchase.getByText(t('attachments.title'), { exact: true }).click();
  await expect(purchase.getByText(t('attachments.empty'), { exact: true })).toBeVisible();
  await expect(purchase.getByText(t('attachments.medicineHint', { years: 5 }), { exact: true })).toBeVisible();
  await expect(purchase.getByRole('button', { name: t('attachments.takePhoto'), exact: true })).toHaveCount(info.project.name.startsWith('mobile') ? 1 : 0);
  await expect(purchase.getByRole('button', { name: t('attachments.chooseFile'), exact: true })).toBeVisible();
  await purchase.locator('input[type="file"][capture]').evaluate((el) => {
    if (el.getAttribute('capture') !== 'environment') throw new Error('camera input without capture="environment"');
  });
  await purchase.locator('input[type="file"]:not([capture])').setInputFiles({
    name: 'Rechnung Apotheke.pdf',
    mimeType: 'application/pdf',
    buffer: Buffer.from('%PDF-1.4\n1 0 obj << >> endobj\ntrailer << >>\n%%EOF\n'),
  });
  // A receipt of a medicine cannot be deleted later, so the panel asks first.
  const ask = page.getByRole('dialog', { name: t('attachments.attachTitle', { name: 'Rechnung Apotheke.pdf' }) });
  await expect(ask).toBeVisible();
  await vos.check('Beleg anhängen?');
  await ask.getByRole('button', { name: t('attachments.attach'), exact: true }).click();
  const receipt = purchase.getByRole('link', { name: 'Rechnung Apotheke.pdf', exact: true });
  await expect(receipt).toBeVisible();
  await expect(receipt).toHaveAttribute('target', '_blank');
  await expect(purchase.getByText(t('attachments.protected'), { exact: true })).toBeVisible();
  await expect(purchase.getByRole('button', { name: t('attachments.delete', { name: 'Rechnung Apotheke.pdf' }) })).toHaveCount(0);
  const download = await pageFetch(page, 'GET', (await receipt.getAttribute('href'))!);
  expect(download.status).toBe(200);
  expect(download.headers['content-disposition'] ?? '').toMatch(/^attachment;/);
  // The policy of the module first, then the ceiling of the core (docs/ingress.md); fetch joins both with a comma.
  expect(download.headers['content-security-policy'] ?? '').toMatch(/^default-src 'none'; sandbox, default-src 'self'; .*; frame-ancestors 'none'$/);
  await vos.check('Beleg am Erwerb');

  // Without network the receipts are off and say why.
  await vos.offline(true);
  await expect(purchase.getByText(t('attachments.offline'), { exact: true })).toBeVisible();
  await vos.check('Belege ohne Netz');
  await vos.offline(false);
  await history.getByRole('button', { name: t('inventory.detail.close'), exact: true }).click();
  await expect(history).toBeHidden();

  // A treatment with the product of the item offers its open lot with what is left.
  const n = names(info, 'Lager');
  await openMenuEntry(page, 'nav.apiaries');
  await createApiary(page, vos, n.apiary);
  await createHive(page, vos, n.hive);
  await page.getByRole('button', { name: t('actionList.create'), exact: true }).click();
  const treat = page.getByRole('dialog', { name: t('actionForm.createTitle') });
  await treat.getByLabel(t('actionForm.type'), { exact: true }).selectOption('TREATMENT');
  // The product of the catalog item is an own one ("VarroMed" is built in too).
  const productChoice = treat.getByLabel(t('actionForm.treatment.product'), { exact: true });
  const productId = await productChoice.locator(`optgroup[label="${t('actionForm.treatment.own')}"] > option`, { hasText: name }).getAttribute('value');
  await productChoice.selectOption(productId!);
  const lot = treat.getByLabel(t('actionForm.treatment.lot'), { exact: true });
  await expect(lot.locator('option', { hasText: t('actionForm.treatment.lotOption', { lot: 'AB12', quantity: '1 l' }) })).toHaveCount(1);
  await expect(treat.getByText(t('actionForm.treatment.inStock', { quantity: '1 l' }), { exact: false })).toBeVisible();
  await lot.selectOption('AB12');
  await treat.getByLabel(t('actionForm.treatment.amount'), { exact: true }).fill('10');
  await vos.check('Behandlung mit Charge des Mittels aus dem Lager');
  await treat.getByRole('button', { name: t('action.save'), exact: true }).click();
  await expect(treat).toBeHidden();
  await expect(page.getByText(`10 ml ${name} Ch.-B. AB12`)).toBeVisible();

  // It books on the item, with the lot.
  await openMenuEntry(page, 'nav.inventory');
  await page.getByRole('button', { name: t('inventory.historyOf', { name }), exact: true }).click();
  const used = history.getByRole('listitem').filter({ hasText: t('inventory.movement.CONSUMPTION') });
  await expect(used.getByRole('link', { name: n.hive, exact: true })).toBeVisible();
  await expect(used.getByText(t('inventory.detail.lot', { lot: 'AB12' }))).toBeVisible();
  await vos.check('Verlauf mit Verbrauch');
  await history.getByRole('button', { name: t('inventory.detail.close'), exact: true }).click();
  await expect(history).toBeHidden();

  // Without network the lot is free text: nothing of the stock is asked.
  await page.goBack();
  await expect(page.getByRole('heading', { level: 1, name: n.hive })).toBeVisible();
  await vos.offline(true);
  await page.getByRole('button', { name: t('actionList.create'), exact: true }).click();
  await treat.getByLabel(t('actionForm.type'), { exact: true }).selectOption('TREATMENT');
  await productChoice.selectOption(productId!);
  await expect(treat.getByRole('textbox', { name: t('actionForm.treatment.lot'), exact: true })).toBeVisible();
  await vos.check('Behandlung ohne Netz');
  await treat.getByRole('button', { name: t('action.cancel'), exact: true }).click();
  await expect(treat).toBeHidden();
  await vos.offline(false);
  await openMenuEntry(page, 'nav.inventory');
  await expect(page.getByRole('heading', { level: 1, name: t('inventory.title') })).toBeVisible();

  await page.getByRole('button', { name: t('inventory.edit', { name }), exact: true }).click();
  const edit = page.getByRole('dialog', { name: t('inventory.editTitle') });
  await expect(edit.getByLabel(t('inventory.field.minQuantity'), { exact: true })).toHaveValue('2');
  await expect(edit.getByLabel(t('inventory.field.minUnit'), { exact: true })).toHaveValue('l');
  await edit.getByLabel(t('inventory.field.notes'), { exact: true }).fill('Im Keller');
  await vos.check('Posten bearbeiten');
  await edit.getByRole('button', { name: t('action.save'), exact: true }).click();
  await expect(edit).toBeHidden();

  // Without network nothing writes, and the buttons say why.
  await vos.offline(true);
  const offlineBook = page.getByRole('button', { name: t('inventory.bookFor', { name }), exact: true });
  await expect(offlineBook).toBeDisabled();
  await expect(offlineBook).toHaveAccessibleDescription(t('inventory.offline'));
  await vos.check('Lager ohne Netz');
  await vos.offline(false);
  await expect(offlineBook).toBeEnabled();

  await page.getByRole('button', { name: t('inventory.archive', { name }), exact: true }).click();
  const archive = page.getByRole('dialog', { name: t('inventory.archiveTitle', { name }) });
  await expect(archive.getByText(t('inventory.archiveText'))).toBeVisible();
  await vos.check('Archivieren');
  await archive.getByRole('button', { name: t('inventory.archiveConfirm'), exact: true }).click();
  await expect(item).toBeHidden();
  await page.getByLabel(t('inventory.showArchived'), { exact: true }).check();
  await expect(item).toBeVisible();
  await expect(item.getByText(t('inventory.archivedBadge'), { exact: true })).toBeVisible();
  await expect(item.getByRole('button', { name: t('inventory.bookFor', { name }) })).toHaveCount(0);
  await vos.check('Archivierte Posten');

  // Restoring links the product again: the item books once more.
  await item.getByRole('button', { name: t('inventory.restoreFor', { name }), exact: true }).click();
  const restore = page.getByRole('dialog', { name: t('inventory.restoreTitle', { name }) });
  await expect(restore.getByText(t('inventory.restoreText'))).toBeVisible();
  await vos.check('Zurückholen');
  await restore.getByRole('button', { name: t('inventory.restore'), exact: true }).click();
  await expect(restore).toBeHidden();
  await expect(item.getByRole('button', { name: t('inventory.bookFor', { name }), exact: true })).toBeEnabled();
  await expect(item.getByText(t('inventory.archivedBadge'), { exact: true })).toBeHidden();
  await vos.check('Zurückgeholt');
});
