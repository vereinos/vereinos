import type { Page } from '@playwright/test';
import { expect, test } from '../../src/check.ts';
import { pageFetch } from '../../src/fetch.ts';
import { day } from '../../src/i18n.ts';
import { accountLabel, BANK, expectHelp, plain, signIn, slot, status, t } from './steps.ts';

/** An amount as the German page writes it: "80,00 €" (no-break spaces as plain ones). */
function euro(cents: number): string {
  return `${Math.trunc(cents / 100)},${String(cents % 100).padStart(2, '0')} €`;
}

async function mainText(page: Page): Promise<string> {
  return plain((await page.locator('main').textContent()) ?? '');
}

// An event cash box of its own per project (F<slot>), opened in one
// step with change money from K1, counted with takings and closed back
// to K1: the counted balance goes back and the box is deactivated. K1
// gets the change money and the takings; no other flow checks its
// balance, the number of accounts or F<n>. Then the return cannot be
// reversed (F3a-v): the cash book of K1 shows a note instead of the
// button, and the server refuses with 409 cash_box_closed. The refusal
// changes nothing, so the box stays as the flow left it.
test('Festkasse öffnen, zählen, schließen', async ({ page, vos }, info) => {
  test.setTimeout(180_000);
  const n = slot(info);
  const year = Number(day().slice(0, 4));
  const code = `F${n}`;
  const name = `Sommerfest ${n}`;
  const change = 5000 + 100 * n;
  const counted = change + 3000;
  // As formatDay writes the day of the count in German (2-digit day and month).
  const dayLabel = day().split('-').reverse().join('.');
  await signIn(page, vos);

  await page.goto('/accounts');
  await expect(page.getByRole('heading', { level: 1, name: t('accounts.title') })).toBeVisible();
  await page.getByRole('button', { name: t('festkasse.open'), exact: true }).click();
  const dialog = page.getByRole('dialog', { name: t('festkasse.title') });
  await expect(dialog).toBeVisible();
  await expect(dialog.getByLabel(t('accounts.form.code'), { exact: true })).toHaveValue(/^F\d+$/);
  await dialog.getByText(t('festkasse.more', { area: t('area.name.WGB') }), { exact: true }).click();
  await expect(dialog.getByRole('radio', { name: t('area.name.WGB'), exact: true })).toBeChecked();
  await expect(dialog.getByLabel(t('festkasse.day'), { exact: true })).toHaveValue(day());
  await expect(dialog.getByLabel(t('festkasse.amount'), { exact: true })).toHaveAttribute('inputmode', 'decimal');
  await expectHelp(dialog, 'schritte', t('festkasse.help'), 'finanzen-festkasse');
  await vos.check('Festkasse öffnen');
  await dialog.getByLabel(t('festkasse.name'), { exact: true }).fill(name);
  await dialog.getByLabel(t('accounts.form.code'), { exact: true }).fill(code);
  await dialog.getByLabel(t('festkasse.from'), { exact: true }).selectOption({ label: accountLabel(BANK) });
  await dialog.getByLabel(t('festkasse.amount'), { exact: true }).fill(euro(change).replace(' €', ''));
  await dialog.getByRole('button', { name: t('festkasse.submit'), exact: true }).click();
  await expect(dialog).toBeHidden();
  const opened = status(page, `${t('festkasse.opened', { code }).slice(0, -1)},`);
  await expect(opened).toBeVisible();
  await expect.poll(async () => plain((await opened.textContent()) ?? '')).toContain(`${euro(change)} Wechselgeld umgebucht (Beleg ${code}-${year}-0001)`);
  await expect(page.getByRole('button', { name: t('festkasse.assign'), exact: true })).toBeVisible();
  await vos.check('Festkasse geöffnet');

  await page.goto('/');
  const chip = t('ledger.accountChip', { code, name });
  await page.getByRole('button', { name: chip, exact: true }).click();
  await expect.poll(() => mainText(page)).toContain(`${code}-${year}-0001`);
  // Folded away in the cash book: the text shows once the question is opened.
  await expect(page.getByText(t('closeBox.needCount'), { exact: true })).toBeHidden();
  await page.getByText(t('closeBox.section'), { exact: true }).click();
  await expect(page.getByText(t('closeBox.needCount'), { exact: true })).toBeVisible();
  await page.getByRole('link', { name: t('ledger.count'), exact: true }).click();
  await expect(page.getByRole('heading', { level: 1, name: t('count.title') })).toBeVisible();
  await page.locator('#count-1000').fill(String(Math.trunc(counted / 1000)));
  await page.locator('#count-100').fill(String((counted % 1000) / 100));
  await expect(page.getByRole('heading', { level: 2, name: t('count.takingsTitle', { amount: euro(counted - change) }), exact: true })).toBeVisible();
  await page.getByRole('button', { name: t('count.save'), exact: true }).click();
  await expect(page.getByRole('heading', { level: 1, name: t('count.doneTitle') })).toBeVisible();

  await page.getByRole('button', { name: t('closeBox.button'), exact: true }).click();
  const confirm = page.getByRole('dialog', { name: t('closeBox.title', { code }) });
  await expect(confirm).toBeVisible();
  await expect(confirm.getByLabel(t('closeBox.target'), { exact: true }).locator('option:checked')).toHaveText(accountLabel(BANK));
  await expect.poll(async () => plain((await confirm.textContent()) ?? '')).toContain(t('closeBox.text', { day: dayLabel, amount: euro(counted), target: accountLabel(BANK) }));
  await expectHelp(confirm, 'schliessen', t('closeBox.help'), 'finanzen-festkasse');
  await vos.check('Kasse schließen');
  await confirm.getByRole('button', { name: t('closeBox.confirm'), exact: true }).click();
  await expect(confirm).toBeHidden();
  await expect.poll(async () => plain((await page.getByRole('status').allTextContents()).join(' '))).toContain(
    t('closeBox.closed', { code, amount: euro(counted), target: accountLabel(BANK) }),
  );
  await expect(page.getByRole('button', { name: t('closeBox.button'), exact: true })).toHaveCount(0);
  await expect(page.getByRole('status').filter({ hasText: t('closeBox.closedEmpty', { code }).split(' und ')[0]! })).toBeFocused();
  await expect(page.getByRole('link', { name: t('closeBox.toLedger'), exact: true })).toBeVisible();
  await expect(page.getByRole('heading', { level: 2, name: t('count.doneSummary', { code, name, day: dayLabel }), exact: true })).toBeVisible();
  await vos.check('Kasse geschlossen');

  await page.goto('/accounts');
  const row = page.locator('main li, main tr').filter({ hasText: name });
  await expect(row.getByText(t('accounts.inactive'), { exact: true })).toBeVisible();

  // The return on K1, page by page: the cash book lists by number.
  await page.goto('/');
  await page.getByRole('button', { name: accountLabel(BANK), exact: true }).click();
  const returned = page.locator('main li, main tr').filter({ hasText: `Kassenbestand bei Schließung ${name}` });
  const more = page.getByRole('button', { name: t('ledger.more'), exact: true });
  await expect.poll(async () => {
    if ((await returned.count()) === 0 && (await more.isVisible())) await more.click();
    return returned.count();
  }).toBe(1);
  const note = returned.locator('[data-closed-box]');
  await expect(note).toContainText(t('ledger.reverseClosed', { name }));
  await expect(returned.getByRole('button', { name: t('ledger.reverse'), exact: true })).toHaveCount(0);
  // One line; "Warum? Wie weiter?" opens the next step and the links.
  const why = note.getByRole('button', { name: new RegExp(`^${t('ledger.reverseClosedWhy').replace(/[?]/g, '\\?')}`) });
  await expect(why).toHaveAttribute('aria-expanded', 'false');
  await expect(note.getByText(t('ledger.reverseClosedNext'))).toBeHidden();
  await note.scrollIntoViewIfNeeded();
  await vos.check('Rückbuchung nach dem Schließen, Hinweis zugeklappt');
  await why.click();
  await expect(why).toHaveAttribute('aria-expanded', 'true');
  await expect(note).toContainText(t('ledger.reverseClosedNext'));
  await expect(note.getByRole('link', { name: new RegExp(`^${t('ledger.toAccounts')}`) })).toHaveAttribute('href', /\/accounts$/);
  await expect(note.getByRole('link', { name: new RegExp(`^${t('ledger.reverseClosedHelp')}`) })).toHaveAttribute('href', /\/hilfe\/finanzen-festkasse#storno$/);
  await note.scrollIntoViewIfNeeded();
  await vos.check('Rückbuchung nach dem Schließen, Hinweis aufgeklappt');

  // Asked anyway, the server refuses: nothing is booked on a closed box.
  const accounts = JSON.parse((await pageFetch(page, 'GET', '/api/accounts')).text) as { accounts: { id: string; code: string }[] };
  const box = accounts.accounts.find((a) => a.code === code)!;
  const list = JSON.parse((await pageFetch(page, 'GET', `/api/entries?account_id=${box.id}&year=${year}`)).text) as { entries: { id: string; kind: string }[] };
  const out = list.entries.filter((e) => e.kind === 'TRANSFER_OUT').at(-1)!;
  vos.expectAnswer(`/api/entries/${out.id}/reverse`, 409);
  const refused = await pageFetch(page, 'POST', `/api/entries/${out.id}/reverse`, { booked_on: day(), reason: `Storno-Probe ${code}` });
  expect(refused.status, refused.text).toBe(409);
  expect(JSON.parse(refused.text).error).toBe('cash_box_closed');
});
