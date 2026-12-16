import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import de from './locales/de.json';
import { carryCovered, carryReasonError, MAX_CARRY_CENTS } from './components/carry-correction';
import { createI18n } from './i18n';
import { COUNT_CATEGORIES, FakeServer } from './test/fake-server';
import { button, click, field, openDialog, plain, queryButton, renderApp, submit, type, until } from './test/helpers';
import { setWide } from './test/setup';
import { type ClosingCarry, RIGHT_AUDIT, RIGHT_BOOK, RIGHT_READ } from './types';

const t = createI18n('de').t;

let server: FakeServer;
beforeEach(() => {
  server = new FakeServer();
});
afterEach(() => {
  vi.restoreAllMocks();
});

/** B1 · Barkasse opened 2026 with 30.00 by hand, counted already; 2025 closes with 40.00. */
const correctable: ClosingCarry = {
  account_id: 'acc-cash',
  current_cents: 3000,
  current_source: 'MANUAL',
  carried_cents: 4000,
  conflict: true,
  difference_cents: -1000,
  correctable: true,
};

function conflict(carry: ClosingCarry = correctable, withCategory = true) {
  server.failing = { 2025: { carry_possible: [carry.account_id] } };
  server.closingOverride = { 2025: { carry: [carry] } };
  if (withCategory) server.categories.push(structuredClone(COUNT_CATEGORIES[1]!));
}

async function open() {
  const app = await renderApp({ path: '/closing?year=2025' });
  await until(() => app.text().includes(de.closing.checks.title));
  return app;
}

const section = (root: HTMLElement) => root.querySelector<HTMLElement>('#closing-carry')!.closest('section')!;
const statement = (root: HTMLElement) => field(root, `${t('closing.bank.statement', { year: 2025 })}${t('closing.bank.statementOf', { account: 'K1 · Girokonto' })}`);
const closes = () => server.callsTo('POST', '/api/years/2025/close');
const reasonLabel = de.closing.carry.reason;
const confirmLabel = (amount = '10,00 €') => t('closing.carry.confirm', { amount, next: 2026 });

/** The checkbox of the confirmation in the dialog. */
const confirmBox = (dialog: HTMLElement) => dialog.querySelector<HTMLInputElement>('input[type="checkbox"]')!;

/** Notes a correction for the only conflict with a reason. */
async function noteOne(app: Awaited<ReturnType<typeof open>>, reason = 'Geschätzt') {
  await click(button(section(app.container), de.closing.carry.note));
  const dialog = openDialog();
  await type(field(dialog, reasonLabel), reason);
  await click(confirmBox(dialog));
  await submit(dialog, de.closing.carry.save);
  await until(() => document.querySelector('dialog[open]') === null);
}

describe('pure rules', () => {
  it('checks the reason as the server counts it', () => {
    expect(carryReasonError('  ')).toBe('closing.carry.reasonMissing');
    expect(carryReasonError(` ${'ä'.repeat(140)} `)).toBeNull();
    expect(carryReasonError('x'.repeat(141))).toBe('closing.carry.reasonLong');
  });

  it('is covered only when every conflict is correctable and noted', () => {
    const noted = { 'acc-cash': { area: 'IDEELL' as const, reason: 'x' } };
    expect(carryCovered([correctable], noted)).toBe(true);
    expect(carryCovered([correctable], {})).toBe(false);
    expect(carryCovered([{ ...correctable, correctable: false }], noted)).toBe(false);
    expect(carryCovered([{ ...correctable, conflict: false }], noted)).toBe(false);
    expect(carryCovered([correctable, { ...correctable, account_id: 'acc-other' }], noted)).toBe(false);
  });
});

describe('the carry correction on /closing', () => {
  it('shows the conflict with now, carry and difference and locks closing until it is noted', async () => {
    conflict();
    const app = await open();
    const s = section(app.container);
    const text = plain(s.textContent!);
    for (const want of ['B1 · Barkasse', t('closing.carry.current', { next: 2026 }), '30,00 €', t('closing.carry.carried', { year: 2025 }), '40,00 €', '−10,00 €',
      t('closing.carry.directionOut', { amount: '10,00 €', carried: '40,00 €', next: 2026 }), t('closing.carry.keep', { year: 2025 }), de.closing.carry.open]) {
      expect(text, want).toContain(plain(want));
    }
    expect(text).toContain(plain('Der Abschluss setzt den Anfangsbestand 2026 auf 40,00 € und bucht dazu 10,00 € als Ausgabe „Kassendifferenz“ am 1.1.2026.'));
    expect(text).toContain('Lädst du die Seite neu oder verlässt sie, ist die Vormerkung weg.');
    expect(s.querySelector('a[href$="/hilfe/finanzen-uebertragskorrektur"]')).not.toBeNull();
    const hint = app.container.querySelector('[data-check="carry_possible"]')!.textContent!;
    expect(hint).toContain(t('closing.check.carry_possible.hintCorrectable'));
    expect(hint).not.toContain('späteren Version');
    await type(statement(app.container), '1000');
    const b = button(app.container, 'Jahr 2025 abschließen');
    expect(b).toHaveProperty('disabled', true);
    expect(document.getElementById(b.getAttribute('aria-describedby')!)!.textContent).toBe(de.closing.close.whyCarry);
  });

  it('notes a correction in the dialog: area, reason without names, confirmation; "Abbrechen" notes nothing', async () => {
    conflict();
    const app = await open();
    await click(button(section(app.container), de.closing.carry.note));
    let dialog = openDialog();
    const text = plain(dialog.textContent!);
    for (const want of [t('closing.carry.dialogTitle', { account: 'B1 · Barkasse' }), '30,00 €', '40,00 €', '−10,00 €', t('closing.carry.directionOut', { amount: '10,00 €', carried: '40,00 €', next: 2026 }),
      de.closing.carry.reasonHint, t('closing.carry.later', { year: 2025 })]) {
      expect(text, want).toContain(plain(want));
    }
    expect(reasonLabel).toContain('(ohne Namen)');
    expect(de.closing.carry.reasonHint).toContain('„Ursache nicht mehr feststellbar“');
    expect(confirmLabel()).toContain('endgültig');
    // The name stands in the title only; no row of the dialog carries it.
    expect([...dialog.querySelectorAll('dd')].map((d) => d.textContent)).not.toContain('B1 · Barkasse');
    expect(plain(text)).toContain(plain(confirmLabel()));
    expect(dialog.textContent).toContain(t('area.name.IDEELL'));
    await click(button(dialog, 'Abbrechen'));
    expect(document.querySelector('dialog[open]')).toBeNull();
    expect(section(app.container).textContent).toContain(de.closing.carry.open);

    await click(button(section(app.container), de.closing.carry.note));
    dialog = openDialog();
    await submit(dialog, de.closing.carry.save);
    expect(dialog.textContent).toContain(de.closing.carry.reasonMissing);
    expect(dialog.textContent).toContain(de.closing.carry.confirmMissing);
    await until(() => document.activeElement === field(dialog, reasonLabel));
    await type(field(dialog, reasonLabel), 'x'.repeat(141));
    await click(confirmBox(dialog));
    await submit(dialog, de.closing.carry.save);
    expect(dialog.textContent).toContain('Höchstens 140 Zeichen.');
    await type(field(dialog, reasonLabel), '  Anfangsbestand vor der Zählung geschätzt ');
    await type(dialog.querySelector<HTMLSelectElement>('select')!, 'WGB');
    await submit(dialog, de.closing.carry.save);
    await until(() => document.querySelector('dialog[open]') === null);
    const s = plain(section(app.container).textContent!);
    expect(s).toContain(t('closing.carry.noted', { area: t('area.name.WGB') }));
    expect(s).toContain('Grund: Anfangsbestand vor der Zählung geschätzt');
    expect(closes()).toHaveLength(0);
  });

  it('closes with the noted correction: the confirmation names account, amount and 1.1., then "Kasse bald zählen"', async () => {
    conflict();
    const app = await open();
    await click(button(section(app.container), de.closing.carry.note));
    const dialog = openDialog();
    await type(field(dialog, reasonLabel), 'Geschätzt');
    await click(confirmBox(dialog));
    await submit(dialog, de.closing.carry.save);
    await type(statement(app.container), '1000');
    const b = button(app.container, 'Jahr 2025 abschließen');
    expect(b).toHaveProperty('disabled', false);
    await click(b);
    const confirm = openDialog();
    expect(plain(confirm.textContent!)).toContain(plain(t('closing.close.carryOut', { account: 'B1 · Barkasse', amount: '10,00 €', next: 2026 })));
    await click(button(confirm, 'Jahr 2025 abschließen'));
    await until(() => app.text().includes(t('closing.proof.title', { year: 2025 })));
    expect(closes()).toHaveLength(1);
    expect(closes()[0]!.body).toEqual({
      confirm: true,
      checklist_sha256: 'sha-2025-0',
      bank: [{ account_id: 'acc-bank', statement_cents: 100000 }],
      corrections: [{ account_id: 'acc-cash', area: 'IDEELL', reason: 'Geschätzt' }],
    });
    expect(app.text()).toContain(t('closing.close.doneCarry', { year: 2025, next: 2026 }));
    expect(app.text()).toContain(de.closing.carry.countTitle);
    const link = app.container.querySelector<HTMLAnchorElement>('a[href="/count?account=acc-cash"]')!;
    expect(link.textContent).toBe(t('closing.carry.countLink', { account: 'B1 · Barkasse' }));
  });

  it('removes a note again, which locks closing: the card says so and its button takes the focus', async () => {
    conflict();
    const app = await open();
    await noteOne(app);
    await click(button(section(app.container), de.closing.carry.remove));
    expect(section(app.container).textContent).toContain(de.closing.carry.open);
    const status = section(app.container).querySelector('[role="status"]')!;
    expect(status.textContent).toBe(de.closing.carry.removed);
    await until(() => document.activeElement === button(section(app.container), de.closing.carry.note));
    await type(statement(app.container), '1000');
    expect(button(app.container, 'Jahr 2025 abschließen')).toHaveProperty('disabled', true);
  });

  it('names the account of each button for screen readers', async () => {
    const other: ClosingCarry = { ...correctable, account_id: 'acc-till' };
    server.failing = { 2025: { carry_possible: ['acc-cash', 'acc-till'] } };
    server.closingOverride = { 2025: { carry: [correctable, other] } };
    server.categories.push(structuredClone(COUNT_CATEGORIES[1]!));
    const app = await open();
    await noteOne(app);
    const cards = [...section(app.container).querySelectorAll<HTMLElement>('li[data-carry]')];
    expect(cards).toHaveLength(2);
    const described = new Set<string>();
    for (const card of cards) {
      const title = card.querySelector('h3')!;
      for (const b of card.querySelectorAll('button')) {
        expect(b.getAttribute('aria-describedby')).toBe(title.id);
        described.add(title.id);
      }
    }
    expect(described.size).toBe(2);
  });

  it('notes offline too: only the closing needs the server', async () => {
    conflict();
    const app = await open();
    await click(button(section(app.container), de.closing.carry.note));
    const dialog = openDialog();
    Object.defineProperty(navigator, 'onLine', { configurable: true, get: () => false });
    try {
      window.dispatchEvent(new Event('offline'));
      await type(field(dialog, reasonLabel), 'Ursache nicht mehr feststellbar');
      await click(confirmBox(dialog));
      expect(button(dialog, de.closing.carry.save)).toHaveProperty('disabled', false);
      await submit(dialog, de.closing.carry.save);
      await until(() => document.querySelector('dialog[open]') === null);
      expect(plain(section(app.container).textContent!)).toContain('Grund: Ursache nicht mehr feststellbar');
    } finally {
      Object.defineProperty(navigator, 'onLine', { configurable: true, get: () => true });
      window.dispatchEvent(new Event('online'));
    }
  });

  it('a conflict that cannot be corrected has no button and says which case it is and what to do', async () => {
    conflict({ ...correctable, carried_cents: -500, difference_cents: 3500, correctable: false });
    const app = await open();
    const s = section(app.container);
    expect(plain(s.textContent!)).toContain(plain(t('closing.carry.notCorrectableNegative', { year: 2025, amount: '−5,00 €' })));
    expect(s.textContent).toContain('wende dich an die Person, die VereinOS bei euch betreut');
    expect(s.textContent).not.toContain(t('closing.carry.keep', { year: 2025 }));
    expect(queryButton(s, de.closing.carry.note)).toBeUndefined();
    const hint = app.container.querySelector('[data-check="carry_possible"]')!.textContent!;
    expect(hint).toContain(t('closing.check.carry_possible.hint', { year: 2025 }));
    expect(hint).not.toContain('späteren Version');
    await type(statement(app.container), '1000');
    const b = button(app.container, 'Jahr 2025 abschließen');
    expect(document.getElementById(b.getAttribute('aria-describedby')!)!.textContent).toBe(de.closing.close.whyChecks);
  });

  it('a difference above the limit names the limit', async () => {
    conflict({ ...correctable, current_cents: MAX_CARRY_CENTS + 5000, difference_cents: MAX_CARRY_CENTS + 1000, correctable: false });
    const app = await open();
    expect(plain(section(app.container).textContent!)).toContain(plain(t('closing.carry.notCorrectableLarge', { year: 2025, next: 2026, max: '1.000.000.000,00 €' })));
  });

  it('without the category "Kassendifferenz" says so, without its key, and offers no dialog', async () => {
    conflict(correctable, false);
    const app = await open();
    expect(section(app.container).textContent).toContain(de.closing.carry.categoryMissing);
    expect(de.closing.carry.categoryMissing).not.toContain('cash_difference');
    expect(de.closing.carry.categoryMissing).toContain('Recht Einrichten');
    expect(button(section(app.container), de.closing.carry.note)).toHaveProperty('disabled', true);
  });

  it('a category "Kassendifferenz" of the wrong direction is named as such', async () => {
    conflict(correctable, false);
    server.categories.push({ ...structuredClone(COUNT_CATEGORIES[1]!), direction: 'IN' });
    const app = await open();
    expect(section(app.container).textContent).toContain(de.closing.carry.categoryDirection);
    expect(button(section(app.container), de.closing.carry.note)).toHaveProperty('disabled', true);
  });

  it('without the categories (loading failed) the button stays off and the page says why', async () => {
    conflict();
    server.failNext('GET', /\/api\/categories\?/, 500);
    const app = await open();
    await until(() => section(app.container).textContent!.includes(de.closing.carry.categoriesFailed));
    expect(button(section(app.container), de.closing.carry.note)).toHaveProperty('disabled', true);
  });

  it('reading only shows the conflict, nothing to note, and says who may', async () => {
    server.rights = [RIGHT_READ, RIGHT_BOOK];
    conflict();
    const app = await open();
    expect(section(app.container).textContent).toContain('B1 · Barkasse');
    expect(section(app.container).textContent).toContain(de.closing.carry.onlyClose);
    expect(queryButton(section(app.container), de.closing.carry.note)).toBeUndefined();
  });

  it('works at 360 px: the card stacks and the amounts stay whole', async () => {
    setWide(false);
    conflict();
    const app = await open();
    const dds = [...section(app.container).querySelectorAll('dd')];
    expect(dds.length).toBe(3);
    for (const dd of dds) expect(dd.className).toContain('whitespace-nowrap');
  });
});

describe('the marks of a carry correction', () => {
  for (const wide of [false, true]) {
    it(`the cash book shows the chip and the reason and no "Stornieren" (${wide ? 'table' : 'cards'})`, async () => {
      setWide(wide);
      const carry = server.addEntry({ account_id: 'acc-bank', text: 'Übertragskorrektur 2025', kind: 'OUT', carry_correction: { closed_year: 2025, reason: 'Geschätzt', from_cents: 3000, to_cents: 4000 } });
      const other = server.addEntry({ account_id: 'acc-bank', text: 'Spende' });
      const app = await renderApp();
      await until(() => app.text().includes('Spende'));
      expect(app.text()).toContain(de.ledger.mark.carry);
      expect(plain(app.text())).toContain(t('ledger.carryReason', { year: 2025, reason: 'Geschätzt' }));
      const reverseOf = (docNo: string) => app.container.querySelector(`button[aria-label="${t('ledger.reverseLabel', { number: docNo })}"]`);
      expect(reverseOf(carry.doc_no)).toBeNull();
      expect(reverseOf(other.doc_no)).not.toBeNull();
    });
  }

  it('the overview names it with the sentence of R4-y', async () => {
    server.overview = { carry_corrections: [{ account_id: 'acc-cash', entry_id: 'e1', doc_no: 'B1-2026-0001', amount_cents: -1000 }] };
    const app = await renderApp({ path: '/overview?year=2026' });
    await until(() => app.text().includes(de.overview.carry.note));
    expect(plain(app.text())).toContain('B1 · Barkasse: B1-2026-0001, −10,00 €');
  });

  it('the audit page has a section with the reason, the closing the numbers', async () => {
    server.rights = [RIGHT_READ, RIGHT_AUDIT];
    server.today = '2027-02-10';
    server.closeYear(2025);
    server.auditOverride = {
      2025: {
        carry_corrections: [{ doc_no: 'B1-2025-0001', account_id: 'acc-cash', closed_year: 2024, amount_cents: -1000, from_cents: 3000, to_cents: 4000, reason: 'Geschätzt' }],
      },
    };
    const app = await renderApp({ path: '/audit?year=2025' });
    await until(() => app.text().includes(t('audit.facts.title', { year: 2025 })));
    const s = app.container.querySelector<HTMLElement>('[data-section="carry"]')!;
    const text = plain(s.textContent!);
    for (const want of [de.audit.facts.carry, 'B1-2025-0001', 'B1 · Barkasse', '2024', '30,00 €', '40,00 €', '−10,00 €', 'Geschätzt']) expect(text, want).toContain(want);
  });

  it('the audit page marks a carry correction among the late entries', async () => {
    server.rights = [RIGHT_READ, RIGHT_AUDIT];
    server.today = '2027-02-10';
    server.closeYear(2025);
    const late = (doc_no: string) => ({ doc_no, account_id: 'acc-cash', booked_on: '2025-01-01', written_on: '2025-01-05', days: 4 });
    server.auditOverride = {
      2025: {
        carry_corrections: [{ doc_no: 'B1-2025-0001', account_id: 'acc-cash', closed_year: 2024, amount_cents: -1000, from_cents: 3000, to_cents: 4000, reason: 'Geschätzt' }],
        late: { items: [late('B1-2025-0001'), late('B1-2025-0002')], count: 2, truncated: false },
      },
    };
    const app = await renderApp({ path: '/audit?year=2025' });
    await until(() => app.text().includes(t('audit.facts.title', { year: 2025 })));
    const items = [...app.container.querySelectorAll<HTMLElement>('[data-section="late"] li')];
    expect(items).toHaveLength(2);
    expect(items[0]!.textContent).toContain(de.audit.facts.lateCarry);
    expect(items[1]!.textContent).not.toContain(de.audit.facts.lateCarry);
  });
});
