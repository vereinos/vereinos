import { expect, test } from '../../src/check.ts';
import { printWindow } from '../../src/printout.ts';
import { createRate, expectHelp, mainText, member, openItem, plain, runCharges, signIn, slot, t } from './steps.ts';

// The account by department: each project gives "Tennis" a monthly rate
// of 10,00 € from a month of 2028 of its own (January for the first
// project, February for the second …; the flow saetze sets only quarterly
// rates of "Jugend" in 2028, which a month does not take), runs that month
// (the fifth to eighth member play tennis) and records 10,00 € for its own
// member of them. The account of that month, chosen on the page, then
// shows Tennis with 4 members, 40,00 € charged, 10,00 € paid and 30,00 €
// open; CSV and printout hold the same.
const MONTHS = ['Januar', 'Februar', 'März', 'April'];

test('Abrechnung', async ({ page, vos }, info) => {
  const n = slot(info);
  const month = n + 1;
  const period = `2028-0${month}`;
  await signIn(page, vos);
  await createRate(page, 'Tennis', 'MONTH', period, '10', 10);
  await runCharges(page, period);
  await openItem(page, member(4 + n));
  await page.getByRole('button', { name: t('pay.open'), exact: true }).click();
  const pay = page.getByRole('dialog', { name: t('pay.title') });
  await expect(pay.getByLabel(t('pay.amount'), { exact: true })).toHaveValue('10,00');
  await pay.getByRole('button', { name: t('action.next'), exact: true }).click();
  await pay.getByRole('button', { name: t('pay.confirm'), exact: true }).click();
  await expect(pay).toBeHidden();
  await expect.poll(() => mainText(page)).toContain(`${t('charges.col.balance')}0,00 €`);

  // From the Sollliste to the account; the period is chosen on the page.
  await page.goto('/');
  await page.getByRole('link', { name: t('report.title'), exact: true }).click();
  await expect(page.getByRole('heading', { level: 1, name: t('report.title') })).toBeVisible();
  await expectHelp(page, 'abrechnung', 'beitraege-abrechnung');
  await page.getByLabel(t('period.kind'), { exact: true }).selectOption('MONTH');
  await page.getByLabel(t('period.year'), { exact: true }).selectOption('2028');
  await page.getByLabel(t('period.partLabel.MONTH'), { exact: true }).selectOption(String(month));
  await expect(page).toHaveURL(new RegExp(`/report\\?period=${period}$`));
  await expect(page.getByText(t('report.noBankFees'), { exact: true })).toBeVisible();
  await expect(page.getByText(t('report.byPeriod'), { exact: true })).toBeVisible();

  const tennis = page.getByRole('region', { name: 'Tennis', exact: true });
  await expect(tennis).toBeVisible();
  const sums = async () => plain((await tennis.textContent()) ?? '');
  for (const want of ['40,00 €', '10,00 €', '30,00 €']) await expect.poll(sums).toContain(want);
  await expect(page.getByRole('status').filter({ hasText: `${MONTHS[n]} 2028` })).toBeVisible();
  const total = page.getByRole('region', { name: t('report.total'), exact: true });
  await expect.poll(async () => plain((await total.textContent()) ?? '')).toContain(`${t('report.col.members')}4`);
  await expect.poll(async () => plain((await total.textContent()) ?? '')).toContain(`${t('report.col.open')}30,00 €`);
  // Four members: no hint before passing it on.
  await expect(page.getByText(t('report.small'), { exact: true })).toHaveCount(0);
  await page.evaluate(() => window.scrollTo(0, 0));
  await vos.check('Abrechnung je Abteilung');
  // At 360 px the screenshot shows the window only: once more with the department in view (card or table).
  await tennis.evaluate((el) => el.scrollIntoView({ block: 'center' }));
  await vos.check('Abrechnung, Abteilung Tennis');
  // A narrow desktop window: below 1200 px the department is a card, so "Offen" and "Guthaben" are not hidden in a scrolled table.
  if (!info.project.use.hasTouch) {
    const size = page.viewportSize()!;
    await page.setViewportSize({ width: 900, height: size.height });
    await expect(tennis.locator('table')).toHaveCount(0);
    await tennis.evaluate((el) => el.scrollIntoView({ block: 'center' }));
    for (const term of [t('report.col.open'), t('report.col.paid')]) await expect(tennis.getByText(term, { exact: true })).toBeInViewport();
    await vos.check('Abrechnung bei 900 px');
    await page.setViewportSize(size);
    await expect(tennis.locator('table')).toHaveCount(1);
  }

  // The CSV: the button saves it under the name of the server; its body read through fetch.
  const download = page.waitForEvent('download');
  await page.getByRole('button', { name: t('report.csv'), exact: true }).click();
  const saved = await download;
  expect(saved.suggestedFilename()).toBe(`abrechnung-abteilungen-${period}.csv`);
  await saved.delete();
  const csv = await page.evaluate(async (within) => {
    const r = await fetch(`/api/department-report/csv?within=${within}&lang=de`);
    return { status: r.status, type: r.headers.get('Content-Type'), body: await r.text() };
  }, period);
  expect(csv.status).toBe(200);
  expect(csv.type).toBe('text/csv; charset=utf-8');
  expect(csv.body).toContain('Abteilung;Beitragsart;Mitglieder;Soll;');
  expect(csv.body).toContain('Tennis;Tennis;4;40,00;10,00;0,00;0;0,00;0,00;10,00;30,00;0,00\r\n');
  expect(csv.body.endsWith('Gesamt;;4;40,00;10,00;0,00;0;0,00;0,00;10,00;30,00;0,00\r\n')).toBe(true);
  expect(csv.body).not.toContain(member(4 + n).family);
  expect(csv.body).not.toContain(member(4 + n).pseudonym);

  // The page to print: the same sums, no name.
  const text = await printWindow(page, vos, () => page.getByRole('button', { name: t('report.print'), exact: true }).click(), 'Abrechnung, Druck');
  for (const want of ['Abrechnung je Abteilung', `${MONTHS[n]} 2028`, 'Tennis', '40,00 €', '30,00 €']) expect(text).toContain(want);
  expect(text).not.toContain(member(4 + n).family);
});

// The hint before passing it on, with an account the module would give
// for a small club (page.route): "Schach" has two members in all, the
// bank fees of "Fußball" one. The page marks both and links to the help.
const sums = (members: number, charged: number, paid: number) => ({
  members,
  charged_cents: charged,
  received_cents: paid,
  returned_cents: 0,
  returned_count: 0,
  refunded_cents: 0,
  offset_cents: 0,
  paid_cents: paid,
  open_cents: charged - paid,
  credit_cents: 0,
});
const SMALL = {
  within: '2027',
  departments: [
    {
      department_id: 'dep-fussball',
      department_name: 'Fußball',
      rows: [
        { kind: 'fee', fee_type_id: 'ft-fussball', fee_type_name: 'Fußball', ...sums(14, 168000, 156000) },
        { kind: 'bank_fees', fee_type_id: null, fee_type_name: null, ...sums(1, 350, 0) },
      ],
      total: sums(14, 168350, 156000),
    },
    {
      department_id: 'dep-schach',
      department_name: 'Schach',
      rows: [{ kind: 'fee', fee_type_id: 'ft-schach', fee_type_name: 'Schach', ...sums(2, 9600, 4800) }],
      total: sums(2, 9600, 4800),
    },
  ],
  total: sums(16, 177950, 160800),
};

test('Abrechnung, wenige Mitglieder', async ({ page, vos }) => {
  await signIn(page, vos);
  await page.route(
    (url) => url.pathname === '/api/department-report' && url.searchParams.get('within') === '2027',
    (route) => route.fulfill({ json: SMALL }),
  );
  await page.goto('/report?period=2027');
  const fussball = page.getByRole('region', { name: 'Fußball', exact: true });
  const schach = page.getByRole('region', { name: 'Schach', exact: true });
  await expect(fussball.getByRole('note')).toContainText(t('report.smallRows'));
  await expect(fussball.getByText(t('report.smallRow'), { exact: true })).toHaveCount(1);
  await expect(schach.getByRole('note')).toContainText(t('report.small'));
  for (const note of [fussball, schach]) {
    await expect(note.getByRole('note').getByRole('link', { name: t('report.smallHelp'), exact: true })).toHaveAttribute(
      'href',
      /\/hilfe\/beitraege-abrechnung#weitergabe$/,
    );
  }
  await fussball.getByRole('note').evaluate((el) => el.scrollIntoView({ block: 'start' }));
  await vos.check('Abrechnung, Hinweis wenige Mitglieder');
});
