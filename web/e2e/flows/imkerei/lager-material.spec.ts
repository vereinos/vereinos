import { expect, test } from '../../src/check.ts';
import { createApiary, createHive, names, openMenuEntry, signIn, t } from './steps.ts';

// 3b: working material in the stock. A packaging item with a minimum is
// bought (no lot: only medicines have one) and consumed by hand (below the minimum then), the chips show
// one category, and a feed item with a built-in feed type is booked by a
// feeding at a hive ("aus Fütterung" in its history).
// Name and feed type are unique per person and all projects share one
// person: each project takes its own built-in feed type.
const FEED_TYPE: Record<string, string> = {
  'mobile-hell': 'SYRUP_1_1',
  'mobile-dunkel': 'SYRUP_3_2',
  'desktop-hell': 'SYRUP_2_1',
  'desktop-dunkel': 'APIINVERT',
};

test('Lager für Arbeitsmaterial', async ({ page, vos }, info) => {
  const jars = `Gläser ${info.project.name}`;
  const syrup = `Sirup ${info.project.name}`;
  const feedType = FEED_TYPE[info.project.name] ?? 'SYRUP_1_1';
  await signIn(page, vos);
  await openMenuEntry(page, 'nav.inventory');
  await expect(page.getByRole('heading', { level: 1, name: t('inventory.title') })).toBeVisible();

  // Packaging with a minimum of 100 pieces.
  await page.getByRole('button', { name: t('inventory.create'), exact: true }).first().click();
  const create = page.getByRole('dialog', { name: t('inventory.createTitle') });
  await create.getByLabel(t('inventory.field.category'), { exact: true }).selectOption('PACKAGING');
  await expect(create.getByLabel(t('inventory.field.feedType'), { exact: true })).toHaveCount(0);
  await create.getByLabel(t('inventory.field.name'), { exact: true }).fill(jars);
  await create.getByLabel(t('inventory.field.unit'), { exact: true }).selectOption('pcs');
  await create.getByLabel(t('inventory.field.minQuantity'), { exact: true }).fill('100');
  await vos.check('Verpackung anlegen');
  await create.getByRole('button', { name: t('action.save'), exact: true }).click();
  await expect(create).toBeHidden();
  const item = page.getByRole('listitem').filter({ has: page.getByRole('heading', { level: 3, name: jars, exact: true }) });

  // Bought without supplier and lot, then 50 consumed by hand.
  const book = page.getByRole('dialog', { name: t('inventory.movement.title', { name: jars }) });
  await page.getByRole('button', { name: t('inventory.bookFor', { name: jars }), exact: true }).click();
  await book.getByLabel(t('inventory.movement.quantity'), { exact: true }).fill('120');
  await expect(book.getByLabel(t('inventory.movement.lotOptional'), { exact: true })).toHaveCount(0);
  await expect(book.getByLabel(t('inventory.movement.lot'), { exact: true })).toHaveCount(0);
  await vos.check('Verpackung kaufen');
  await book.getByRole('button', { name: t('inventory.movement.save'), exact: true }).click();
  await expect(book).toBeHidden();
  await page.getByRole('button', { name: t('inventory.bookFor', { name: jars }), exact: true }).click();
  await book.getByLabel(t('inventory.movement.CONSUMPTION'), { exact: true }).check();
  await book.getByLabel(t('inventory.movement.quantity'), { exact: true }).fill('50');
  await vos.check('Verbrauch buchen');
  await book.getByRole('button', { name: t('inventory.movement.save'), exact: true }).click();
  await expect(book).toBeHidden();
  await expect(item.getByText(t('inventory.stock', { quantity: `70 ${t('inventory.unit.pcs')}` }))).toBeVisible();
  await expect(item.getByText(t('inventory.belowMin'))).toBeVisible();

  // The chip "Verpackung" shows only that category.
  await page.getByRole('button', { name: t('inventory.filter.PACKAGING'), exact: true }).click();
  await expect(page.getByRole('button', { name: t('inventory.filter.PACKAGING'), exact: true })).toHaveAttribute('aria-pressed', 'true');
  await expect(page.getByRole('heading', { level: 2, name: t('inventory.category.TREATMENT'), exact: true })).toHaveCount(0);
  await expect(item).toBeVisible();
  await vos.check('Filter Verpackung');

  // Feed with a built-in feed type.
  await page.getByRole('button', { name: t('inventory.filter.FEED'), exact: true }).click();
  await page.getByRole('button', { name: t('inventory.create'), exact: true }).first().click();
  await expect(create.getByLabel(t('inventory.field.category'), { exact: true })).toHaveValue('FEED');
  await create.getByLabel(t('inventory.field.feedType'), { exact: true }).selectOption(feedType);
  await create.getByLabel(t('inventory.field.name'), { exact: true }).fill(syrup);
  await create.getByLabel(t('inventory.field.unit'), { exact: true }).selectOption('g');
  await vos.check('Futter anlegen');
  await create.getByRole('button', { name: t('action.save'), exact: true }).click();
  await expect(create).toBeHidden();
  await expect(page.getByRole('heading', { level: 3, name: syrup, exact: true })).toBeVisible();

  // A feeding of 1 kg of that feed type books on the item.
  const n = names(info, 'Material');
  await openMenuEntry(page, 'nav.apiaries');
  await createApiary(page, vos, n.apiary);
  await createHive(page, vos, n.hive);
  await page.getByRole('button', { name: t('actionList.create'), exact: true }).click();
  const feed = page.getByRole('dialog', { name: t('actionForm.createTitle') });
  await feed.getByLabel(t('actionForm.type'), { exact: true }).selectOption('FEEDING');
  await feed.getByLabel(t('actionForm.feeding.feedType'), { exact: true }).selectOption(feedType);
  await feed.getByLabel(t('actionForm.feeding.amount'), { exact: true }).fill('1');
  await feed.getByLabel(t('actionForm.feeding.unit'), { exact: true }).selectOption('kg');
  await feed.getByRole('button', { name: t('action.save'), exact: true }).click();
  await expect(feed).toBeHidden();

  await openMenuEntry(page, 'nav.inventory');
  await page.getByRole('button', { name: t('inventory.historyOf', { name: syrup }), exact: true }).click();
  const history = page.getByRole('dialog', { name: t('inventory.detail.title', { name: syrup }) });
  const used = history.getByRole('listitem').filter({ hasText: t('inventory.detail.fromFeeding') });
  await expect(used.getByRole('link', { name: n.hive, exact: true })).toBeVisible();
  await vos.check('Verlauf mit Fütterung');
  await history.getByRole('button', { name: t('inventory.detail.close'), exact: true }).click();
  await expect(history).toBeHidden();
});
