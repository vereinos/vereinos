import type { Page } from '@playwright/test';
import { day } from '../../src/i18n.ts';
import { expect, test } from '../../src/check.ts';
import { accountLabel, BANK, bookIt, CASH, chip, expectHelp, form, input, kind, openMenuEntry, plain, signIn, slot, status, t } from './steps.ts';

// Booking on the phone first: an income with the chip filled in by the
// category and changed by hand, an expense split over two areas, a
// transfer bank → cash box, a cash expense above the balance
// (409 cash_negative with its day), and a draft saved and continued.
test('Buchen', async ({ page, vos }, info) => {
  test.setTimeout(180_000);
  const n = slot(info);
  await signIn(page, vos);
  await openMenuEntry(page, 'nav.book');
  await expect(page.getByRole('heading', { level: 1, name: t('book.title') })).toBeVisible();
  await expectHelp(page.locator('header'), 'buchen');
  await expectHelp(form(page), 'bereich', t('area.help'));
  await expect(input(page, 'form.day')).toHaveValue(day());
  // TT.MM.JJJJ: the browser itself runs in German (LANG in web/e2e/Dockerfile); locale alone sets only navigator.language and Intl.
  expect(await dateParts(page)).toEqual(day().split('-').reverse().map(Number));
  await expect(input(page, 'form.amount')).toHaveAttribute('inputmode', 'decimal');
  await expect(page.getByText(t('form.textHint'), { exact: true })).toBeVisible();

  // Income on the bank account: the chip takes its area, then follows the
  // category until it is chosen by hand.
  await input(page, 'form.account').selectOption({ label: accountLabel(BANK) });
  await expect(chip(page)).toHaveValue('IDEELL');
  await input(page, 'form.category').selectOption({ label: 'Theke, Speisen, Getränke' });
  await expect(chip(page)).toHaveValue('WGB');
  await vos.check('Einnahme, Bereich vorgeschlagen');
  await chip(page).selectOption('ZB');
  await input(page, 'form.category').selectOption({ label: 'Mitgliedsbeiträge, Aufnahmegebühren' });
  await expect(chip(page)).toHaveValue('ZB');
  await input(page, 'form.amount').fill(`1${n},50`);
  await input(page, 'form.text').fill(`Quittung E${n}`);
  await form(page).getByRole('button', { name: t('book.submit'), exact: true }).click();
  await expect(page.getByRole('heading', { level: 1, name: t('book.done') })).toBeVisible();
  const [income] = await page.locator('main .text-display-small').allTextContents();
  expect(income).toMatch(new RegExp(`^${BANK.code}-\\d{4}-\\d{4}$`));
  await vos.check('Gebucht, Belegnummer groß');

  // An expense split over two areas.
  await page.getByRole('button', { name: t('book.next'), exact: true }).click();
  await kind(page, 'OUT');
  await input(page, 'form.amount').fill('10');
  await input(page, 'form.category').selectOption({ label: 'Einkauf Theke und Feste' });
  await input(page, 'form.text').fill(`Rechnung A${n}`);
  await form(page).getByRole('button', { name: t('form.split'), exact: true }).click();
  await input(page, 'form.amount', 2).fill('5,25');
  await input(page, 'form.category', 2).selectOption({ label: 'Versicherungen' });
  await expect(chip(page, 1)).toHaveValue('WGB');
  await expect(chip(page, 2)).toHaveValue('IDEELL');
  await expect.poll(async () => plain((await form(page).textContent()) ?? '')).toContain(t('form.total', { amount: '15,25 €' }));
  await vos.check('Ausgabe aufgeteilt');
  await bookIt(page);

  // A transfer from the bank into the cash box: two numbers.
  await page.getByRole('button', { name: t('book.next'), exact: true }).click();
  await kind(page, 'TRANSFER');
  await expect(chip(page)).toHaveCount(0);
  await input(page, 'form.toAccount').selectOption({ label: accountLabel(CASH) });
  await input(page, 'form.amount').fill('20');
  await input(page, 'form.text').fill(`Wechselgeld U${n}`);
  await vos.check('Umbuchung');
  const pair = await bookIt(page);
  expect(pair).toHaveLength(2);
  expect(pair[1]).toMatch(new RegExp(`^${CASH.code}-`));

  // A cash expense above the balance: the cash box would be below zero.
  vos.expectAnswer('/api/entries', 409);
  await page.getByRole('button', { name: t('book.next'), exact: true }).click();
  await kind(page, 'OUT');
  await input(page, 'form.account').selectOption({ label: accountLabel(CASH) });
  await input(page, 'form.amount').fill('999999');
  await input(page, 'form.category').selectOption({ label: 'Versicherungen' });
  await input(page, 'form.text').fill(`Zu viel ${n}`);
  await form(page).getByRole('button', { name: t('book.submit'), exact: true }).click();
  const [head] = t('error.code.cash_negative', { day: '§' }).split('§');
  await expect(form(page).getByRole('alert')).toContainText(head!);
  await vos.check('Barkasse im Minus');

  // Save it as a draft with a smaller amount, then continue from the cash book.
  await input(page, 'form.amount').fill('1');
  await input(page, 'form.text').fill(`Entwurf ${n}`);
  await form(page).getByRole('button', { name: t('drafts.save'), exact: true }).click();
  await expect(form(page).getByRole('status').filter({ hasText: t('drafts.saved', { date: '§' }).split('§')[0]! })).toBeVisible();
  await expect(page).toHaveURL(/\/book\?draft=[^&]+$/);
  await openMenuEntry(page, 'nav.ledger');
  await page.getByRole('button', { name: accountLabel(CASH), exact: true }).click();
  const resume = page.getByRole('link', { name: t('drafts.resumeLabel', { text: `Entwurf ${n}` }), exact: true });
  await expect(resume).toBeVisible();
  await expectHelp(page.getByRole('region', { name: t('drafts.title') }), 'entwuerfe');
  await vos.check('Entwürfe im Kassenbuch');
  await resume.click();
  await expect(input(page, 'form.text')).toHaveValue(`Entwurf ${n}`);
  await expect(input(page, 'form.amount')).toHaveValue('1,00');
  await expect(input(page, 'form.account')).toHaveValue(/.+/);
  const [fromDraft] = await bookIt(page, t('book.submitDraft'));
  expect(fromDraft).toMatch(new RegExp(`^${CASH.code}-`));
  await page.getByRole('link', { name: t('book.toLedger'), exact: true }).click();
  await expect(page.getByText(fromDraft!, { exact: true })).toBeVisible();
  await expect(page.getByRole('link', { name: t('drafts.resumeLabel', { text: `Entwurf ${n}` }), exact: true })).toHaveCount(0);
  await expect(status(page, t('restore.done'))).toHaveCount(0);
});

/** The parts of the date fields of the page in the order the browser shows them, from its accessibility tree. */
async function dateParts(page: Page): Promise<number[]> {
  const cdp = await page.context().newCDPSession(page);
  try {
    const { nodes } = await cdp.send('Accessibility.getFullAXTree');
    return nodes.filter((n) => n.role?.value === 'spinbutton').map((n) => Number(n.value?.value));
  } finally {
    await cdp.detach();
  }
}
