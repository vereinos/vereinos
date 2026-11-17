import { expect, test } from '../../src/check.ts';
import { startsWith } from '../../src/i18n.ts';
import { createApiary, createHive, expectMenuActive, names, openMenuEntry, signIn, t, upToDate } from './steps.ts';

// 2f-i: the overview. An inspection planned for today shows under "Heute"
// at its apiary and opens the form from there; an item below its minimum
// shows as a note linking to the stock; reloaded without network the due
// inspections come from the snapshot and the notes say they need a network.
// All projects share one person: the overview may show more apiaries and
// notes than this flow's, so it looks at its own only.
test('Übersicht', async ({ page, vos }, info) => {
  const n = names(info, 'Uebersicht');
  const product = `Übersichtmittel ${info.project.name}`;
  await signIn(page, vos);
  await createApiary(page, vos, n.apiary);
  await createHive(page, vos, n.hive);

  // How often: 3 days; then plan for today (no inspection yet, so the suggestion is today).
  const planned = page.getByRole('region', { name: t('planning.title') });
  await page.getByRole('button', { name: startsWith(t('planning.changeFrequency')) }).click();
  const often = page.getByRole('dialog', { name: t('planning.frequencyTitle', { name: n.hive }) });
  await often.getByLabel(t('planning.field.frequency')).fill('3');
  await often.getByRole('button', { name: t('action.save'), exact: true }).click();
  await expect(often).toBeHidden();
  await planned.getByRole('button', { name: t('planning.plan'), exact: true }).click();
  const plan = page.getByRole('dialog', { name: t('planning.planTitle', { name: n.hive }) });
  await expect(plan.getByText(t('planning.suggestNone'))).toBeVisible();
  await plan.getByRole('button', { name: t('planning.plan'), exact: true }).click();
  await expect(plan).toBeHidden();
  await expect(planned.getByRole('list', { name: t('planning.group.today') })).toBeVisible();

  // The apiary with network keeps its hives and plans on the device (the
  // overview without network shows these; the snapshots of all apiaries of
  // the shared person may not reach this one).
  await page.getByRole('navigation', { name: t('nav.breadcrumbs') }).getByRole('link', { name: n.apiary }).click();
  await expect(page.getByRole('heading', { level: 1, name: n.apiary })).toBeVisible();
  await expect(page.getByRole('region', { name: t('planning.dueTitle') }).getByRole('link', { name: n.hive, exact: true })).toBeVisible();

  // The overview from the menu: today at this apiary.
  await openMenuEntry(page, 'nav.overview');
  await expect(page.getByRole('heading', { level: 1, name: t('overview.title') })).toBeVisible();
  await expectMenuActive(page, 'nav.overview');
  const due = page.getByRole('region', { name: t('planning.dueTitle') });
  const here = due.getByRole('region', { name: n.apiary, exact: true });
  const today = here.getByRole('list', { name: t('planning.group.today') });
  await expect(today.getByRole('link', { name: n.hive, exact: true })).toBeVisible();
  await vos.check('Übersicht: heute fällig');

  // "Durchsicht erfassen" opens the form of the planned inspection.
  await today.getByRole('link', { name: upToDate('planning.recordNamed', { name: n.hive }) }).click();
  await expect(page.getByRole('heading', { level: 1, name: t('inspection.recordTitle') })).toBeVisible();
  await vos.check('Formular aus der Übersicht');

  // An item below its minimum: own product, item with minimum 1 and no stock.
  await openMenuEntry(page, 'nav.inventory');
  await expect(page.getByRole('heading', { level: 1, name: t('inventory.title') })).toBeVisible();
  await page.getByRole('link', { name: t('inventory.manageProducts'), exact: true }).click();
  await page.getByRole('button', { name: t('treatmentProducts.create'), exact: true }).click();
  const newProduct = page.getByRole('dialog', { name: t('treatmentProducts.createTitle') });
  await newProduct.getByLabel(t('treatmentProducts.field.name'), { exact: true }).fill(product);
  await newProduct.getByRole('button', { name: t('action.save'), exact: true }).click();
  await expect(newProduct).toBeHidden();
  await openMenuEntry(page, 'nav.inventory');
  await page.getByRole('button', { name: t('inventory.create'), exact: true }).first().click();
  const create = page.getByRole('dialog', { name: t('inventory.createTitle') });
  await create.getByLabel(t('inventory.field.category'), { exact: true }).selectOption('TREATMENT');
  await create.getByLabel(t('inventory.field.fromProduct'), { exact: true }).check();
  await create.getByLabel(t('inventory.field.product'), { exact: true }).selectOption({ label: product });
  await create.getByLabel(t('inventory.field.minQuantity'), { exact: true }).fill('1');
  await create.getByRole('button', { name: t('action.save'), exact: true }).click();
  await expect(create).toBeHidden();

  // The note on the overview links to the stock.
  await openMenuEntry(page, 'nav.overview');
  const hints = page.getByRole('region', { name: t('overview.hintsTitle') });
  const low = hints.getByRole('link', { name: startsWith(`${product}:`) });
  await expect(low).toBeVisible();
  await expect(low).toHaveAttribute('href', '/inventory');
  await expect(hints.getByText(t('overview.kind.minimum'), { exact: true }).first()).toBeVisible();
  await vos.check('Übersicht: Hinweis Mindestbestand');

  // Reloaded without network: the shell from the service worker, the due inspections from the snapshot.
  await page.evaluate(async () => {
    await navigator.serviceWorker.ready;
  });
  await page.reload();
  await expect.poll(() => page.evaluate(() => !!navigator.serviceWorker.controller)).toBe(true);
  await expect(today.getByRole('link', { name: n.hive, exact: true })).toBeVisible();
  await vos.offline(true);
  await page.reload();
  await expect(page.getByRole('heading', { level: 1, name: t('overview.title') })).toBeVisible();
  await expect(page.getByText(startsWith(t('offline.snapshot', { time: '\u0000' }).split('\u0000')[0]!))).toBeVisible();
  await expect(today.getByRole('link', { name: n.hive, exact: true })).toBeVisible();
  await expect(page.getByText(t('overview.hintsOffline'), { exact: true })).toBeVisible();
  await vos.check('Übersicht ohne Netz');
  await vos.offline(false);
});
