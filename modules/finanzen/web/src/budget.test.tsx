import { focusManager } from '@tanstack/react-query';
import { act } from 'react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import de from './locales/de.json';
import en from './locales/en.json';
import { createI18n } from './i18n';
import { ApiError } from './lib/api';
import { errorKey } from './lib/errors';
import { adoptErrors, budgetYear, changedLines, checkLine, type LineForm, lineCategories, nextBudgetYear, shownVersion } from './pages/budget';
import { CATEGORIES, FakeServer } from './test/fake-server';
import { button, click, controls, eventually, field, openDialog, plain, queryButton, renderApp, submit, type, unmountAll, until } from './test/helpers';
import { setWide } from './test/setup';
import type { Budget, BudgetLine } from './types';
import { RIGHT_BOOK, RIGHT_CLOSE, RIGHT_READ } from './types';

const t = createI18n('de').t;

let server: FakeServer;
beforeEach(() => {
  server = new FakeServer();
});
afterEach(() => {
  vi.restoreAllMocks();
});

/** A line of a made-up category of CATEGORIES. */
function line(categoryId: string, area: BudgetLine['area'], direction: BudgetLine['direction'], cents: number): BudgetLine {
  const c = CATEGORIES.find((x) => x.id === categoryId)!;
  return { category_id: c.id, key: c.key, name_de: c.name_de, name_en: c.name_en, area, direction, amount_cents: cents };
}

const FEES = line('cat-fee', 'IDEELL', 'IN', 100000);
const RENT = line('cat-rent', 'ZB', 'OUT', 30000);

async function open(path = '/budget?year=2026', ready: () => boolean = () => true) {
  const app = await renderApp({ path });
  await until(() => (app.text().includes(de.budget.versions) || /Für \d{4} gibt es noch keinen Haushaltsplan/.test(app.text())) && ready());
  return app;
}

/** The window loses and gets back the focus: TanStack Query loads every stale query anew, as after a switch of tab. */
async function refocus() {
  await act(async () => {
    focusManager.setFocused(false);
    focusManager.setFocused(true);
  });
  focusManager.setFocused(undefined);
}

const puts = () => server.callsTo('PUT', /^\/api\/budgets\/[^/]+\/lines$/);
const adopts = () => server.callsTo('POST', /^\/api\/budgets\/[^/]+\/adopt$/);
const shown = (root: HTMLElement) => root.querySelector<HTMLElement>('[data-print-budget]')!;
const area = (root: HTMLElement, a: string) => root.querySelector<HTMLElement>(`[data-print-budget] [data-area="${a}"]`);
const versionCard = (root: HTMLElement, n: number) => root.querySelector<HTMLElement>(`[data-version="${n}"]`)!;
/** Waits until the focus is on the message (role=status) that says text. */
const messageFocused = (text: string) =>
  until(() => document.activeElement?.getAttribute('role') === 'status' && plain(document.activeElement.textContent ?? '') === plain(text));

/** Opens "Position hinzufügen" and fills the dialog. */
async function addLine(root: HTMLElement, f: { category?: string; area?: string; direction?: 'Einnahme' | 'Ausgabe'; amount?: string }) {
  await click(button(root, de.budget.line.add));
  const d = openDialog();
  if (f.category !== undefined) await type(field<HTMLSelectElement>(d, 'Kategorie'), f.category);
  if (f.area !== undefined) await type(field<HTMLSelectElement>(d, 'Bereich'), f.area);
  if (f.direction) await click([...d.querySelectorAll('label')].find((l) => l.textContent === f.direction)!.querySelector('input'));
  if (f.amount !== undefined) await type(field(d, 'Betrag in Euro'), f.amount);
  return d;
}

describe('pure rules', () => {
  it('picks the asked year, else this year, else the youngest', () => {
    const years = [{ year: 2024 }, { year: 2025 }];
    const cases: [readonly { year: number }[], number | null, number, number | null][] = [
      [years, 2024, 2026, 2024],
      [years, 1999, 2025, 2025],
      [years, null, 2024, 2024],
      [years, null, 2026, 2025],
      [[], null, 2026, null],
      // The year after the last fiscal year only when asked, never unasked.
      [years, 2026, 2026, 2026],
      [years, 2027, 2026, 2025],
      [years, null, 2026, 2025],
      [[], 2026, 2026, null],
    ];
    for (const [list, asked, now, want] of cases) expect(budgetYear(list, asked, now)).toBe(want);
    expect(nextBudgetYear(years)).toBe(2026);
    expect(nextBudgetYear([])).toBeNull();
  });

  it('shows the asked version, else the draft, else the valid one', () => {
    const b = (version: number, state: Budget['state']) => ({ id: `b${version}`, version, state }) as Budget;
    const list = [b(1, 'ADOPTED'), b(2, 'ADOPTED'), b(3, 'DRAFT')];
    expect(shownVersion(list, 'b2', 1)?.version).toBe(1);
    expect(shownVersion(list, 'b2', null)?.version).toBe(3);
    expect(shownVersion(list, 'b2', 9)?.version).toBe(3);
    expect(shownVersion(list.slice(0, 2), 'b2', null)?.version).toBe(2);
    expect(shownVersion([], null, null)).toBeNull();
  });

  it('checks a line before it is sent', () => {
    const others = [{ category_id: 'c1', area: 'IDEELL' as const, direction: 'IN' as const, amount_cents: 5 }];
    const ok: LineForm = { categoryId: 'c1', area: 'VV', direction: 'IN', amount: '1.234,50' };
    expect(checkLine(ok, others, 'de')).toEqual({ line: { category_id: 'c1', area: 'VV', direction: 'IN', amount_cents: 123450 } });
    expect(checkLine({ ...ok, amount: '1,234.50' }, others, 'en')).toEqual({ line: { category_id: 'c1', area: 'VV', direction: 'IN', amount_cents: 123450 } });
    const cases: [Partial<LineForm>, Record<string, string>][] = [
      [{ area: 'IDEELL' }, { categoryId: 'budget.form.duplicate' }],
      [{ amount: '0' }, { amount: 'form.amountZero' }],
      [{ amount: '-5' }, { amount: 'form.amountZero' }],
      [{ amount: '' }, { amount: 'form.amountMissing' }],
      [{ amount: '1,234' }, { amount: 'form.amountInvalid' }],
      [{ amount: '1000000000,01' }, { amount: 'budget.form.amountTooLarge' }],
      [{ categoryId: '' }, { categoryId: 'form.categoryMissing' }],
      [{ area: '' }, { area: 'form.areaMissing' }],
      [{ direction: '' }, { direction: 'budget.form.directionMissing' }],
    ];
    for (const [patch, errors] of cases) expect(checkLine({ ...ok, ...patch }, others, 'de'), JSON.stringify(patch)).toEqual({ errors });
  });

  it('changes a line by its key, not by its place', () => {
    const input = (l: BudgetLine, cents = l.amount_cents) => ({ category_id: l.category_id, area: l.area, direction: l.direction, amount_cents: cents });
    const BAR = line('cat-bar', 'WGB', 'IN', 5000);
    const lines = [RENT, FEES];
    const cases: [string, BudgetLine | null, ReturnType<typeof input> | null, unknown[]][] = [
      ['add', null, input(BAR), [input(RENT), input(FEES), input(BAR)]],
      ['change', FEES, input(FEES, 9), [input(RENT), input(FEES, 9)]],
      ['change into another area', FEES, { ...input(FEES), area: 'VV' }, [input(RENT), { ...input(FEES), area: 'VV' }]],
      ['remove', FEES, null, [input(RENT)]],
      ['change a line gone meanwhile', BAR, input(BAR, 7), [input(RENT), input(FEES), input(BAR, 7)]],
      ['remove a line gone meanwhile', BAR, null, [input(RENT), input(FEES)]],
    ];
    for (const [name, at, to, want] of cases) expect(changedLines(lines, at, to), name).toEqual(want);
  });

  it('checks a decision as the server does', () => {
    const f = { day: '2026-03-12', body: 'BOARD' as const, ref: '', confirmed: true };
    expect(adoptErrors(f, 2026, '2026-11-25')).toEqual({});
    expect(adoptErrors({ ...f, day: '2025-01-01' }, 2026, '2026-11-25')).toEqual({});
    expect(adoptErrors({ ...f, day: '2024-12-31' }, 2026, '2026-11-25')).toEqual({ day: 'budget.adopt.dayEarly' });
    expect(adoptErrors({ ...f, day: '2026-11-26' }, 2026, '2026-11-25')).toEqual({ day: 'form.dayFuture' });
    expect(adoptErrors({ ...f, day: '2026-02-30' }, 2026, '2026-11-25')).toEqual({ day: 'form.dayInvalid' });
    expect(adoptErrors({ ...f, body: '' }, 2026, '2026-11-25')).toEqual({ body: 'budget.adopt.bodyMissing' });
    expect(adoptErrors({ ...f, ref: 'ä'.repeat(200) }, 2026, '2026-11-25')).toEqual({});
    expect(adoptErrors({ ...f, ref: 'x'.repeat(201) }, 2026, '2026-11-25')).toEqual({ ref: 'budget.adopt.refLong' });
  });

  it('offers the active categories and the inactive ones already in the plan', () => {
    expect(lineCategories(CATEGORIES, []).map((c) => c.key)).toEqual(['bar', 'fees', 'misc', 'rent']);
    expect(lineCategories(CATEGORIES, [{ category_id: 'cat-old' }]).map((c) => c.key)).toEqual(['bar', 'fees', 'misc', 'old', 'rent']);
  });

  it('has a text of its own for every code of the budget, in de and en', () => {
    const codes: [string, number, string][] = [
      ['budget_changed', 409, 'error.code.budget_changed'],
      ['budget_draft_exists', 409, 'error.code.budget_draft_exists'],
      ['budget_exists', 409, 'error.code.budget_exists'],
      ['too_many_versions', 409, 'error.code.too_many_versions'],
      ['budget_adopted', 409, 'error.code.budget_adopted'],
      ['budget_empty', 409, 'error.code.budget_empty'],
      ['restore_unconfirmed', 409, 'error.code.restore_unconfirmed_budget'],
      ['unknown_category', 422, 'error.code.unknown_category_budget'],
      ['direction_mismatch', 422, 'error.code.direction_mismatch'],
      ['invalid', 400, 'error.code.invalid_budget'],
    ];
    const texts = new Set<string>();
    for (const [code, status, key] of codes) {
      expect(errorKey(new ApiError(status, code), 'budget')).toBe(key);
      for (const lng of ['de', 'en'] as const) {
        const i18n = createI18n(lng, { fallbackLng: false });
        expect(i18n.exists(key), `${lng} ${key}`).toBe(true);
        texts.add(i18n.t(key));
      }
    }
    expect(texts.size).toBe(codes.length * 2);
  });

  it('says on budget_changed of a copy that the year before changed, not the plan shown', () => {
    expect(errorKey(new ApiError(409, 'budget_changed'), 'budgetCopy')).toBe('error.code.budget_changed_budgetCopy');
    for (const lng of ['de', 'en'] as const) {
      const i18n = createI18n(lng, { fallbackLng: false });
      expect(i18n.exists('error.code.budget_changed_budgetCopy'), lng).toBe(true);
      expect(i18n.t('error.code.budget_changed_budgetCopy')).not.toBe(i18n.t('error.code.budget_changed'));
    }
  });

  it('says on budget_changed of a line that the own change is not saved', () => {
    expect(errorKey(new ApiError(409, 'budget_changed'), 'budgetLines')).toBe('error.code.budget_changed_budgetLines');
    expect(de.error.code.budget_changed_budgetLines).toContain('Deine Änderung ist nicht gespeichert');
    expect(en.error.code.budget_changed_budgetLines).toContain('Your change has not been saved');
    for (const lng of ['de', 'en'] as const) {
      const i18n = createI18n(lng, { fallbackLng: false });
      expect(i18n.exists('error.code.budget_changed_budgetLines'), lng).toBe(true);
      expect(i18n.t('error.code.budget_changed_budgetLines')).not.toBe(i18n.t('error.code.budget_changed'));
    }
  });
});

describe('a year without a budget', () => {
  it('shows the empty state and draws up version 1 (AK 1)', async () => {
    const app = await open();
    expect(app.text()).toContain(t('budget.emptyTitle', { year: 2026 }));
    expect(app.container.querySelector('h1')!.textContent).toBe('Haushaltsplan 2026');
    expect(app.container.querySelector('a[href$="/hilfe/finanzen-haushalt#aufstellen"]')).not.toBeNull();
    // The year before loads after the empty state shows; until then a placeholder stands in for the button.
    const create = await eventually(() => button(app.container, de.budget.create.button));
    expect(queryButton(app.container, de.budget.supplement.button)).toBeUndefined();
    await click(create);
    await until(() => app.text().includes(de.budget.noLines));
    expect(server.callsTo('POST', '/api/years/2026/budgets')).toEqual([{ method: 'POST', path: '/api/years/2026/budgets', body: {} }]);
    expect(app.text()).toContain(t('budget.create.done', { n: 1 }));
    // The button is gone: the message has the focus, not the body.
    await messageFocused(t('budget.create.done', { n: 1 }));
    expect(shown(app.container).textContent).toContain('Version 1');
    expect(shown(app.container).querySelector('[data-state="draft"]')!.textContent).toBe('Entwurf');
    expect(queryButton(app.container, de.budget.adopt.button)).toBeUndefined();
    expect(queryButton(app.container, de.budget.create.button)).toBeUndefined();
  });

  it('without a year in the address shows this year if it is a fiscal year, else the youngest', async () => {
    vi.useFakeTimers({ toFake: ['Date'] });
    try {
      vi.setSystemTime(new Date('2025-06-01T10:00:00Z'));
      let app = await open('/budget');
      expect(app.container.querySelector('h1')!.textContent).toBe('Haushaltsplan 2025');
      vi.setSystemTime(new Date('2030-06-01T10:00:00Z'));
      app = await open('/budget');
      expect(app.container.querySelector('h1')!.textContent).toBe('Haushaltsplan 2026');
    } finally {
      vi.useRealTimers();
    }
  });
});

describe('a draft', () => {
  beforeEach(() => {
    server.addBudget({ year: 2026, lines: [FEES] });
  });

  it('adds a line: the area from the category, the direction only for BOTH, the whole list sent (AK 2)', async () => {
    const app = await open('/budget?year=2026', () => queryButton(document.body, de.budget.line.add) !== undefined);
    const sha = server.budgetOf(server.budgets[0]!.id)!.lines_sha256;
    const d = await addLine(app.container, { category: 'cat-bar' });
    expect(field<HTMLSelectElement>(d, 'Bereich').value).toBe('WGB');
    expect(d.textContent).toContain(t('budget.form.directionFixed', { direction: 'Einnahme' }));
    expect(d.querySelectorAll('input[type="radio"]')).toHaveLength(0);
    await type(field<HTMLSelectElement>(d, 'Kategorie'), 'cat-misc');
    expect(field<HTMLSelectElement>(d, 'Bereich').value).toBe('VV');
    expect(d.querySelectorAll('input[type="radio"]')).toHaveLength(2);
    await click([...d.querySelectorAll('label')].find((l) => l.textContent === 'Ausgabe')!.querySelector('input'));
    await type(field(d, 'Betrag in Euro'), '1.234,50');
    await submit(d, 'Speichern');
    await until(() => puts().length === 1 && !document.querySelector('dialog[open]'));
    expect(puts()[0]!.body).toEqual({
      lines: [
        { category_id: 'cat-fee', area: 'IDEELL', direction: 'IN', amount_cents: 100000 },
        { category_id: 'cat-misc', area: 'VV', direction: 'OUT', amount_cents: 123450 },
      ],
      lines_sha256: sha,
    });
    await until(() => area(app.container, 'VV') !== null);
    expect(plain(area(app.container, 'VV')!.textContent!)).toContain('1.234,50 €');
    expect(app.text()).toContain(t('budget.line.added', { name: 'Sonstiges' }));
  });

  it('refuses a key twice, an amount of 0 and a missing category in the dialog, without a request (AK 2)', async () => {
    const app = await open('/budget?year=2026', () => queryButton(document.body, de.budget.line.add) !== undefined);
    let d = await addLine(app.container, { category: 'cat-fee', amount: '5' });
    await submit(d, 'Speichern');
    expect(d.textContent).toContain(de.budget.form.duplicate);
    await type(field(d, 'Betrag in Euro'), '0');
    await type(field<HTMLSelectElement>(d, 'Bereich'), 'VV');
    await submit(d, 'Speichern');
    expect(d.textContent).toContain(de.form.amountZero);
    expect(d.textContent).not.toContain(de.budget.form.duplicate);
    await click(button(d, 'Abbrechen'));
    d = await addLine(app.container, { amount: '5' });
    await submit(d, 'Speichern');
    expect(d.textContent).toContain(de.form.categoryMissing);
    expect(d.textContent).toContain(de.form.areaMissing);
    expect(puts()).toEqual([]);
    await type(field<HTMLSelectElement>(d, 'Kategorie'), 'cat-misc');
    await type(field(d, 'Betrag in Euro'), '5');
    await submit(d, 'Speichern');
    expect(d.textContent).toContain(de.budget.form.directionMissing);
    expect(puts()).toEqual([]);
  });

  it('refuses to change a line onto the key of another line, without a request', async () => {
    server.budgets[0]!.lines.push(RENT);
    const app = await open('/budget?year=2026', () => area(document.body, 'ZB') !== null);
    await click(button(app.container, 'Mitgliedsbeiträge, ideeller Bereich, Einnahme ändern'));
    const d = openDialog();
    await type(field<HTMLSelectElement>(d, 'Kategorie'), 'cat-rent');
    await type(field<HTMLSelectElement>(d, 'Bereich'), 'ZB');
    await submit(d, 'Speichern');
    const category = field<HTMLSelectElement>(d, 'Kategorie');
    expect(category.getAttribute('aria-invalid')).toBe('true');
    expect(document.getElementById(category.getAttribute('aria-describedby')!.split(' ').at(-1)!)?.textContent).toContain(de.budget.form.duplicate);
    expect(puts()).toEqual([]);
    expect(document.querySelector('dialog[open]')).not.toBeNull();
  });

  it('changes and removes a line, each with one PUT of the whole list; the sums follow the answer (AK 3)', async () => {
    server.budgets[0]!.lines.push(RENT);
    const app = await open('/budget?year=2026', () => area(document.body, 'ZB') !== null);
    await click(button(app.container, 'Mitgliedsbeiträge, ideeller Bereich, Einnahme ändern'));
    let d = openDialog();
    expect(field(d, 'Betrag in Euro').value).toBe('1000,00');
    expect(field<HTMLSelectElement>(d, 'Kategorie').value).toBe('cat-fee');
    await type(field(d, 'Betrag in Euro'), '1500');
    await submit(d, 'Speichern');
    await until(() => puts().length === 1 && plain(area(app.container, 'IDEELL')!.textContent!).includes('1.500,00 €'));
    expect(puts()[0]!.body.lines).toEqual([
      { category_id: 'cat-fee', area: 'IDEELL', direction: 'IN', amount_cents: 150000 },
      { category_id: 'cat-rent', area: 'ZB', direction: 'OUT', amount_cents: 30000 },
    ]);
    const total = () => plain(app.container.querySelector('#budget-total')!.closest('section')!.textContent!);
    expect(total()).toContain('Einnahmen1.500,00 €');
    expect(total()).toContain('Ausgaben300,00 €');
    expect(total()).toContain('Saldo1.200,00 €');
    expect(plain(area(app.container, 'IDEELL')!.textContent!)).toContain('Saldo im Bereich1.500,00 €');

    await click(button(app.container, 'Hallenmiete, Zweckbetrieb, Ausgabe entfernen'));
    d = openDialog();
    expect(plain(d.textContent!)).toContain('Hallenmiete');
    await click(button(d, 'Entfernen'));
    await until(() => puts().length === 2 && area(app.container, 'ZB') === null);
    expect(puts()[1]!.body.lines).toEqual([{ category_id: 'cat-fee', area: 'IDEELL', direction: 'IN', amount_cents: 150000 }]);
    expect(total()).toContain('Ausgaben0,00 €');
    expect(total()).toContain('Saldo1.500,00 €');
  });

  it('enters the decision with the hash of the version shown; the box unlocks the button (AK 4)', async () => {
    const app = await open('/budget?year=2026', () => queryButton(document.body, de.budget.adopt.button) !== undefined);
    const sha = server.budgetOf(server.budgets[0]!.id)!.lines_sha256;
    await click(button(app.container, de.budget.adopt.button));
    const d = openDialog();
    expect(field(d, 'Tag des Beschlusses').value).toBe('2026-11-25');
    expect(field(d, 'Tag des Beschlusses').min).toBe('2025-01-01');
    expect(field(d, 'Tag des Beschlusses').max).toBe('2026-11-25');
    expect(d.textContent).toContain('Bitte keine Namen');
    const send = [...d.querySelectorAll('button[type="submit"]')][0] as HTMLButtonElement;
    expect(send.disabled).toBe(true);
    await click([...d.querySelectorAll('label')].find((l) => l.textContent === 'Vorstand')!.querySelector('input'));
    await type(field(d, 'Tag des Beschlusses'), '2026-03-12');
    const box = d.querySelector<HTMLInputElement>('input[type="checkbox"]')!;
    expect(plain(box.closest('label')!.textContent!)).toBe('Ich bestätige: Diese Version mit 1.000,00 € Einnahmen und 0,00 € Ausgaben ist so beschlossen.');
    await click(box);
    expect(send.disabled).toBe(false);
    await submit(d, de.budget.adopt.submit);
    await until(() => adopts().length === 1 && !document.querySelector('dialog[open]'));
    expect(adopts()[0]!.body).toEqual({ confirm: true, adopted_on: '2026-03-12', adopted_body: 'BOARD', lines_sha256: sha });
    await until(() => versionCard(app.container, 1).querySelector('[data-state="current"]') !== null);
    expect(app.text()).toContain(t('budget.adopt.done', { n: 1 }));
  });

  it('keeps the lines it opened with: a reload meanwhile does not change the sums of the box nor the hash sent (budget_changed)', async () => {
    const app = await open('/budget?year=2026', () => queryButton(document.body, de.budget.adopt.button) !== undefined);
    const sha = server.budgetOf(server.budgets[0]!.id)!.lines_sha256;
    await click(button(app.container, de.budget.adopt.button));
    const d = openDialog();
    await click([...d.querySelectorAll('label')].find((l) => l.textContent === 'Vorstand')!.querySelector('input'));
    const box = d.querySelector<HTMLInputElement>('input[type="checkbox"]')!;
    await click(box);
    // Another window changes the draft; back in this one the page loads anew under the open dialog.
    server.budgets[0]!.lines.push(RENT);
    await refocus();
    await until(() => area(app.container, 'ZB') !== null);
    expect(server.budgetOf(server.budgets[0]!.id)!.lines_sha256).not.toBe(sha);
    expect(openDialog()).toBe(d);
    expect(box.checked).toBe(true);
    expect(plain(box.closest('label')!.textContent!)).toBe('Ich bestätige: Diese Version mit 1.000,00 € Einnahmen und 0,00 € Ausgaben ist so beschlossen.');
    await submit(d, de.budget.adopt.submit);
    await until(() => app.text().includes(de.error.code.budget_changed));
    expect(adopts()).toHaveLength(1);
    expect(adopts()[0]!.body.lines_sha256).toBe(sha);
    expect(server.budgets[0]!.state).toBe('DRAFT');
  });

  it('changes and removes the line it opened with, also after a reload moved the lines', async () => {
    server.budgets[0]!.lines.push(RENT);
    const app = await open('/budget?year=2026', () => area(document.body, 'ZB') !== null);
    const BAR = line('cat-bar', 'WGB', 'IN', 5000);

    await click(button(app.container, 'Hallenmiete, Zweckbetrieb, Ausgabe entfernen'));
    let d = openDialog();
    // Another window adds a line that sorts in front; the places of the lines shift.
    server.budgets[0]!.lines.unshift(BAR);
    await refocus();
    await until(() => area(app.container, 'WGB') !== null);
    await click(button(d, 'Entfernen'));
    await until(() => puts().length === 1 && area(app.container, 'ZB') === null);
    expect(puts()[0]!.body.lines).toEqual([
      { category_id: 'cat-bar', area: 'WGB', direction: 'IN', amount_cents: 5000 },
      { category_id: 'cat-fee', area: 'IDEELL', direction: 'IN', amount_cents: 100000 },
    ]);

    await click(button(app.container, 'Mitgliedsbeiträge, ideeller Bereich, Einnahme ändern'));
    d = openDialog();
    server.budgets[0]!.lines.push(line('cat-bar', 'IDEELL', 'IN', 2000));
    await refocus();
    await until(() => plain(area(app.container, 'IDEELL')!.textContent!).includes('Getränkeverkauf'));
    await type(field(d, 'Betrag in Euro'), '1500');
    await submit(d, 'Speichern');
    await until(() => puts().length === 2);
    expect(puts()[1]!.body.lines).toEqual([
      { category_id: 'cat-bar', area: 'IDEELL', direction: 'IN', amount_cents: 2000 },
      { category_id: 'cat-bar', area: 'WGB', direction: 'IN', amount_cents: 5000 },
      { category_id: 'cat-fee', area: 'IDEELL', direction: 'IN', amount_cents: 150000 },
    ]);
  });

  it('sends the reference trimmed and checks body and day first', async () => {
    const app = await open('/budget?year=2026', () => queryButton(document.body, de.budget.adopt.button) !== undefined);
    await click(button(app.container, de.budget.adopt.button));
    const d = openDialog();
    await type(field(d, 'Fundstelle (optional)'), '  Protokoll MV, TOP 5 ');
    await type(field(d, 'Tag des Beschlusses'), '2024-12-31');
    await click(d.querySelector('input[type="checkbox"]'));
    await submit(d, de.budget.adopt.submit);
    expect(d.textContent).toContain(de.budget.adopt.bodyMissing);
    expect(d.textContent).toContain(t('budget.adopt.dayEarly', { min: '01.01.2025' }));
    expect(adopts()).toEqual([]);
    await click([...d.querySelectorAll('label')].find((l) => l.textContent === 'Mitgliederversammlung')!.querySelector('input'));
    await type(field(d, 'Tag des Beschlusses'), '2025-12-01');
    await submit(d, de.budget.adopt.submit);
    await until(() => adopts().length === 1);
    expect(adopts()[0]!.body).toMatchObject({ adopted_on: '2025-12-01', adopted_body: 'MEMBERS_MEETING', adopted_ref: 'Protokoll MV, TOP 5' });
  });

  it('on budget_changed loads list and version anew, says so and sends nothing again (AK 5)', async () => {
    const app = await open('/budget?year=2026', () => queryButton(document.body, de.budget.adopt.button) !== undefined);
    await click(button(app.container, de.budget.adopt.button));
    const d = openDialog();
    await click([...d.querySelectorAll('label')].find((l) => l.textContent === 'Vorstand')!.querySelector('input'));
    await click(d.querySelector('input[type="checkbox"]'));
    // Meanwhile another window changed the lines.
    server.budgets[0]!.lines.push(RENT);
    const lists = server.callsTo('GET', '/api/years/2026/budgets').length;
    const loads = server.callsTo('GET', /^\/api\/budgets\//).length;
    await submit(d, de.budget.adopt.submit);
    await until(() => app.text().includes(de.error.code.budget_changed));
    expect(document.querySelector('dialog[open]')).toBeNull();
    await until(() => area(app.container, 'ZB') !== null);
    expect(server.callsTo('GET', '/api/years/2026/budgets').length).toBeGreaterThan(lists);
    expect(server.callsTo('GET', /^\/api\/budgets\//).length).toBeGreaterThan(loads);
    expect(adopts()).toHaveLength(1);
    expect(app.container.querySelector('[role="alert"]')!.textContent).toBe(de.error.code.budget_changed);
  });

  it('sends the lines_sha256 of the version the list came from on add, change and remove (AK 5)', async () => {
    const app = await open('/budget?year=2026', () => queryButton(document.body, de.budget.line.add) !== undefined);
    const sha = () => server.budgetOf(server.budgets[0]!.id)!.lines_sha256;
    const before: string[] = [sha()];
    const d = await addLine(app.container, { category: 'cat-rent', amount: '300' });
    await submit(d, 'Speichern');
    await until(() => puts().length === 1 && area(app.container, 'ZB') !== null);
    before.push(sha());
    await click(button(app.container, 'Hallenmiete, Zweckbetrieb, Ausgabe ändern'));
    const e = openDialog();
    await type(field(e, 'Betrag in Euro'), '400');
    await submit(e, 'Speichern');
    await until(() => puts().length === 2 && plain(area(app.container, 'ZB')!.textContent!).includes('400,00 €'));
    before.push(sha());
    await click(button(app.container, 'Hallenmiete, Zweckbetrieb, Ausgabe entfernen'));
    await click(button(openDialog(), 'Entfernen'));
    await until(() => puts().length === 3 && area(app.container, 'ZB') === null);
    expect(puts().map((c) => c.body.lines_sha256)).toEqual(before);
    expect(new Set(before).size).toBe(3);
  });

  it.each([
    ['add', async (root: HTMLElement) => submit(await addLine(root, { category: 'cat-rent', amount: '300' }), 'Speichern')],
    [
      'change',
      async (root: HTMLElement) => {
        await click(button(root, 'Mitgliedsbeiträge, ideeller Bereich, Einnahme ändern'));
        const d = openDialog();
        await type(field(d, 'Betrag in Euro'), '400');
        await submit(d, 'Speichern');
      },
    ],
    [
      'remove',
      async (root: HTMLElement) => {
        await click(button(root, 'Mitgliedsbeiträge, ideeller Bereich, Einnahme entfernen'));
        await click(button(openDialog(), 'Entfernen'));
      },
    ],
  ])('on budget_changed of %s closes the dialog, loads anew and says the change is not saved (AK 6)', async (_, go) => {
    const app = await open('/budget?year=2026', () => queryButton(document.body, de.budget.line.add) !== undefined);
    // Another window changes the lines after this one loaded them.
    const BAR = line('cat-bar', 'WGB', 'IN', 5000);
    server.budgets[0]!.lines.push(BAR);
    const loads = server.callsTo('GET', /^\/api\/budgets\//).length;
    await go(app.container);
    await until(() => app.text().includes(de.error.code.budget_changed_budgetLines));
    expect(document.querySelector('dialog[open]')).toBeNull();
    await until(() => area(app.container, 'WGB') !== null);
    expect(server.callsTo('GET', /^\/api\/budgets\//).length).toBeGreaterThan(loads);
    expect(puts()).toHaveLength(1);
    expect(server.budgets[0]!.lines).toEqual([FEES, BAR]);
    expect(app.container.querySelector('[role="alert"]')!.textContent).toBe(de.error.code.budget_changed_budgetLines);
  });

  it('keeps a refused line in its dialog with the text of the code', async () => {
    const app = await open('/budget?year=2026', () => queryButton(document.body, de.budget.line.add) !== undefined);
    server.failNext('PUT', /\/lines$/, 422, 'direction_mismatch');
    const d = await addLine(app.container, { category: 'cat-rent', amount: '10' });
    await submit(d, 'Speichern');
    await until(() => d.textContent!.includes(de.error.code.direction_mismatch));
    expect(document.querySelector('dialog[open]')).not.toBeNull();
  });

  it('discards the draft after asking, then shows the empty state (AK 7)', async () => {
    const app = await open('/budget?year=2026', () => queryButton(document.body, de.budget.discard.button) !== undefined);
    await click(button(app.container, de.budget.discard.button));
    const d = openDialog();
    expect(d.textContent).toContain(t('budget.discard.title', { n: 1 }));
    await click(button(d, de.budget.discard.confirm));
    await until(() => app.text().includes(t('budget.emptyTitle', { year: 2026 })));
    expect(server.callsTo('DELETE', /^\/api\/budgets\//)).toHaveLength(1);
    expect(app.text()).toContain(t('budget.discard.done', { n: 1 }));
    // The version discarded is not asked again (it would only answer 404 into the console).
    const gone = server.callsTo('DELETE', /^\/api\/budgets\//)[0]!.path;
    expect(server.calls.slice(server.calls.findIndex((c) => c.method === 'DELETE')).filter((c) => c.method === 'GET' && c.path === gone)).toEqual([]);
  });

  it('after a discard over a slow network the focus goes to the heading of the page, not to body', async () => {
    // The part with the dialog is gone before restore comes: the plan list loads anew late.
    server.delay('GET', /^\/api\/years\/2026\/budgets$/, 30);
    const app = await open('/budget?year=2026', () => queryButton(document.body, de.budget.discard.button) !== undefined);
    await click(button(app.container, de.budget.discard.button));
    const confirm = button(openDialog(), de.budget.discard.confirm);
    await act(async () => {
      confirm.focus();
      confirm.click();
    });
    await until(() => app.text().includes(t('budget.emptyTitle', { year: 2026 })));
    await until(() => document.activeElement?.tagName === 'H1');
    expect(document.activeElement!.textContent).toBe(t('budget.titleYear', { year: 2026 }));
  });

  it('a closed year can be drawn up and adopted like an open one, with a note (AK 9)', async () => {
    server.years = server.years.map((y) => (y.year === 2026 ? { ...y, state: 'CLOSED' } : y));
    const app = await open('/budget?year=2026', () => queryButton(document.body, de.budget.adopt.button) !== undefined);
    expect(app.text()).toContain(t('budget.closedNote', { year: 2026 }));
    expect(controls(app.container)).toEqual(expect.arrayContaining([de.budget.line.add, de.budget.adopt.button, de.budget.discard.button]));
  });

  it('shows the lines as a table from medium on, with the key and the name', async () => {
    setWide(true);
    const app = await open('/budget?year=2026', () => area(document.body, 'IDEELL') !== null);
    const table = area(app.container, 'IDEELL')!.querySelector('table')!;
    expect(table.querySelector('caption')!.textContent).toBe('Einnahmen');
    expect(plain(table.textContent!)).toContain('feesMitgliedsbeiträge1.000,00 €');
  });

  it('names the categories in English in an English UI', async () => {
    const app = await renderApp({ path: '/budget?year=2026', language: 'en' });
    await until(() => area(app.container, 'IDEELL') !== null);
    expect(area(app.container, 'IDEELL')!.textContent).toContain('Membership fees');
    expect(app.container.querySelector('h1')!.textContent).toBe(en.budget.titleYear.replace('{{year}}', '2026'));
  });
});

describe('adopted versions', () => {
  beforeEach(() => {
    server.addBudget({ year: 2026, lines: [FEES, RENT], state: 'ADOPTED', adopted_on: '2026-03-12', adopted_body: 'MEMBERS_MEETING', adopted_ref: 'Protokoll MV, TOP 5' });
  });

  it('shows version 1 as valid; a supplement copies its lines, and none while a draft is open (AK 6)', async () => {
    const app = await open('/budget?year=2026', () => queryButton(document.body, de.budget.supplement.button) !== undefined);
    const card = versionCard(app.container, 1);
    expect(card.querySelector('[data-state="current"]')!.textContent).toBe('gültig');
    expect(plain(card.textContent!)).toContain('Einnahmen1.000,00 €');
    expect(plain(card.textContent!)).toContain('Saldo700,00 €');
    expect(plain(card.textContent!)).toContain('Protokoll MV, TOP 5');
    expect(queryButton(app.container, de.budget.line.add)).toBeUndefined();
    expect(queryButton(app.container, de.budget.discard.button)).toBeUndefined();
    expect(queryButton(app.container, de.budget.adopt.button)).toBeUndefined();
    expect(app.container.querySelector('[aria-label^="Mitgliedsbeiträge"]')).toBeNull();
    expect(app.text()).toContain(de.budget.supplement.text);
    expect(app.container.querySelector('a[href$="/hilfe/finanzen-haushalt#nachtrag"]')).not.toBeNull();

    await click(button(app.container, de.budget.supplement.button));
    await until(() => versionCard(app.container, 2) !== null && queryButton(app.container, de.budget.line.add) !== undefined);
    expect(server.callsTo('POST', '/api/years/2026/budgets')).toHaveLength(1);
    await messageFocused(t('budget.supplement.done', { n: 2 }));
    expect(versionCard(app.container, 2).querySelector('[data-state="draft"]')).not.toBeNull();
    expect(versionCard(app.container, 1).querySelector('[data-state="current"]')).not.toBeNull();
    expect(server.budgets[1]!.lines).toEqual(server.budgets[0]!.lines);
    expect(plain(shown(app.container).textContent!)).toContain('Version 2');
    expect(area(app.container, 'ZB')).not.toBeNull();
    expect(queryButton(app.container, de.budget.supplement.button)).toBeUndefined();
    expect(app.container.querySelector('a[href$="/hilfe/finanzen-haushalt#beschluss"]')!.textContent).toContain(de.budget.adopt.help);
  });

  it('after discarding a supplement shows the valid version again (AK 7)', async () => {
    server.addBudget({ year: 2026, lines: [FEES] });
    const app = await open('/budget?year=2026', () => queryButton(document.body, de.budget.discard.button) !== undefined);
    await click(button(app.container, de.budget.discard.button));
    await click(button(openDialog(), de.budget.discard.confirm));
    await until(() => queryButton(app.container, de.budget.supplement.button) !== undefined);
    expect(plain(shown(app.container).textContent!)).toContain('Version 1');
    expect(shown(app.container).querySelector('[data-state="current"]')).not.toBeNull();
  });

  it('a click on a version shows it; an older adopted one stays readable', async () => {
    server.addBudget({ year: 2026, lines: [{ ...FEES, amount_cents: 120000 }], state: 'ADOPTED', adopted_on: '2026-06-01', adopted_body: 'BOARD' });
    const app = await open('/budget?year=2026', () => area(document.body, 'IDEELL') !== null);
    expect(plain(area(app.container, 'IDEELL')!.textContent!)).toContain('1.200,00 €');
    expect(versionCard(app.container, 1).querySelector('[data-state="adopted"]')!.textContent).toBe('beschlossen');
    expect(versionCard(app.container, 2).textContent).toContain(de.budget.shownMark);
    expect(versionCard(app.container, 1).textContent).not.toContain(de.budget.shownMark);
    await click(button(app.container, 'Version 1 anzeigen'));
    await until(() => app.path() === '/budget?year=2026&version=1' && plain(area(app.container, 'IDEELL')!.textContent!).includes('1.000,00 €'));
    expect(button(app.container, 'Version 1 anzeigen').getAttribute('aria-current')).toBe('true');
    expect(versionCard(app.container, 1).textContent).toContain(de.budget.shownMark);
    expect(versionCard(app.container, 2).textContent).not.toContain(de.budget.shownMark);
    expect(plain(shown(app.container).textContent!)).toContain(t('budget.stateLong.adopted'));
  });

  it('prints the version with the club, year, version, decision, lines and sums, but no button (AK 10)', async () => {
    const print = vi.fn();
    vi.stubGlobal('print', print);
    const app = await open('/budget?year=2026', () => area(document.body, 'ZB') !== null && document.querySelector('[data-print-club]') !== null);
    expect(app.container.querySelector('[data-print-club]')!.textContent).toBe('TSV Musterstadt e. V.');
    expect(app.container.querySelector('[data-print-club]')!.className).toContain('print:block');
    const sheet = shown(app.container);
    const text = plain(sheet.textContent!);
    for (const want of ['Haushaltsplan 2026 – Version 1', 'beschlossen und gültig', 'Beschlossen am12.03.2026', 'Mitgliederversammlung', 'Protokoll MV, TOP 5', 'Mitgliedsbeiträge', 'fees', 'Hallenmiete', 'rent', 'ideeller Bereich', 'Zweckbetrieb', '1.000,00 €', '300,00 €', 'Saldo700,00 €']) {
      expect(text, want).toContain(want);
    }
    expect(sheet.querySelector('[data-printed-at]')!.className).toContain('hidden print:block');
    for (const b of app.container.querySelectorAll('main button, main a')) {
      if (b.closest('dialog')) continue;
      expect(b.closest('.print\\:hidden'), b.textContent!).not.toBeNull();
    }
    await click(button(app.container, de.budget.print));
    expect(print).toHaveBeenCalledTimes(1);
  });
});

describe('a copy of the year before (F5-iv)', () => {
  const OLD = line('cat-old', 'IDEELL', 'IN', 700);
  const lists = (year: number) => server.callsTo('GET', `/api/years/${year}/budgets`).length;
  const copyButton = () => queryButton(document.body, t('budget.copy.button', { prev: 2025 }));
  /** Version 1 and 2 of 2025, both adopted; version 2 is the valid one. */
  function adopted2025() {
    server.addBudget({ year: 2025, lines: [FEES], state: 'ADOPTED', adopted_on: '2025-01-20', adopted_body: 'BOARD' });
    return server.addBudget({ year: 2025, lines: [FEES, RENT, OLD], state: 'ADOPTED', adopted_on: '2025-03-12', adopted_body: 'MEMBERS_MEETING' });
  }

  it('offers the valid version with what it holds and copies it on a click (AK 5)', async () => {
    const v2 = adopted2025();
    const app = await open('/budget?year=2026', () => copyButton() !== undefined);
    const summary = t('budget.copy.summary', { v: 2, date: '12.03.2025', count: 3, in: '1.007,00 €', out: '300,00 €' });
    expect(plain(app.text())).toContain(plain(summary));
    expect(plain(summary)).toBe('Version 2, beschlossen am 12.03.2025: 3 Positionen, Einnahmen 1.007,00 €, Ausgaben 300,00 €');
    expect(plain(document.getElementById(copyButton()!.getAttribute('aria-describedby')!)!.textContent!)).toBe(plain(summary));
    expect(controls(app.container).filter((c) => [de.budget.copy.empty, t('budget.copy.button', { prev: 2025 }), de.budget.create.button].includes(c))).toEqual([
      t('budget.copy.button', { prev: 2025 }),
      de.budget.copy.empty,
    ]);
    expect(queryButton(app.container, de.budget.create.button)).toBeUndefined();

    await click(copyButton());
    await until(() => area(app.container, 'ZB') !== null);
    expect(server.callsTo('POST', '/api/years/2026/budgets')).toEqual([{ method: 'POST', path: '/api/years/2026/budgets', body: { copy_from: v2.id } }]);
    expect(app.text()).toContain(t('budget.copy.done', { prev: 2025 }));
    expect(t('budget.copy.done', { prev: 2025 })).toBe('Version 1 aus dem Haushaltsplan 2025 übernommen – Beträge bitte prüfen.');
    await messageFocused(t('budget.copy.done', { prev: 2025 }));
    expect(shown(app.container).querySelector('[data-state="draft"]')).not.toBeNull();
    expect(plain(shown(app.container).textContent!)).toContain('Version 1');
    expect(server.budgets.at(-1)!.lines).toEqual(server.budgets[1]!.lines);
    expect(server.budgets[1]!.state).toBe('ADOPTED');
    expect(copyButton()).toBeUndefined();
  });

  it('starts empty on "Leer aufstellen" and gives the focus to the message', async () => {
    adopted2025();
    const app = await open('/budget?year=2026', () => copyButton() !== undefined);
    await click(button(app.container, de.budget.copy.empty));
    await until(() => app.text().includes(de.budget.noLines));
    expect(server.callsTo('POST', '/api/years/2026/budgets')).toEqual([{ method: 'POST', path: '/api/years/2026/budgets', body: {} }]);
    await messageFocused(t('budget.create.done', { n: 1 }));
    expect(document.activeElement!.getAttribute('tabindex')).toBe('-1');
  });

  it('marks a line of a deactivated category in a draft and in an adopted version (AK 7)', async () => {
    server.addBudget({ year: 2026, lines: [FEES, OLD], state: 'ADOPTED', adopted_on: '2026-03-12', adopted_body: 'BOARD' });
    const app = await open('/budget?year=2026', () => document.querySelector('[data-inactive]') !== null);
    const marks = [...app.container.querySelectorAll('[data-inactive]')];
    expect(marks.map((m) => m.closest('[data-line]')!.getAttribute('data-line'))).toEqual(['old']);
    expect(marks[0]!.textContent).toBe(de.categories.mark.inactive);
    await click(button(app.container, de.budget.supplement.button));
    await until(() => queryButton(app.container, de.budget.line.add) !== undefined && document.querySelector('[data-inactive]') !== null);
    expect(app.container.querySelector('[data-line="old"] [data-inactive]')!.textContent).toBe('deaktiviert');
    expect(app.container.querySelector('[data-line="fees"] [data-inactive]')).toBeNull();
    unmountAll();
    setWide(true);
    await open('/budget?year=2026', () => document.querySelector('table [data-line="old"] [data-inactive]') !== null);
  });

  it('without a valid version of the year before draws up as before, without an error (AK 6)', async () => {
    const cases: [string, () => void][] = [
      ['no plan', () => {}],
      ['only a draft', () => void server.addBudget({ year: 2025, lines: [FEES] })],
      ['404', () => server.failNext('GET', /^\/api\/years\/2025\/budgets$/, 404, 'year_not_found')],
      ['500', () => server.failNext('GET', /^\/api\/years\/2025\/budgets$/, 500)],
    ];
    for (const [name, arrange] of cases) {
      server = new FakeServer();
      arrange();
      const app = await open('/budget?year=2026', () => lists(2025) > 0 && queryButton(document.body, de.budget.create.button) !== undefined);
      expect(copyButton(), name).toBeUndefined();
      expect(queryButton(app.container, de.budget.copy.empty), name).toBeUndefined();
      expect(app.container.querySelector('[role="alert"]'), name).toBeNull();
      unmountAll();
    }
  });

  it('asks nothing of a year before that is no fiscal year', async () => {
    const app = await open('/budget?year=2025', () => queryButton(document.body, de.budget.create.button) !== undefined);
    expect(server.callsTo('GET', /^\/api\/years\/2024\//)).toEqual([]);
    expect(app.container.querySelector('[role="alert"]')).toBeNull();
  });

  it('with finanzen.lesen alone asks nothing of the year before and offers nothing (AK 6)', async () => {
    server.rights = [RIGHT_READ, RIGHT_BOOK];
    adopted2025();
    const app = await open('/budget?year=2026');
    expect(app.text()).toContain(de.budget.mayNot);
    expect(lists(2025)).toBe(0);
    expect(copyButton()).toBeUndefined();
  });

  it('on budget_exists and budget_changed says so with a text of its own and loads both years anew (AK 7)', async () => {
    adopted2025();
    for (const [code, key] of [
      ['budget_exists', 'error.code.budget_exists'],
      ['budget_changed', 'error.code.budget_changed_budgetCopy'],
    ] as const) {
      const app = await open('/budget?year=2026', () => copyButton() !== undefined);
      server.failNext('POST', /^\/api\/years\/2026\/budgets$/, 409, code);
      const before = [lists(2025), lists(2026)];
      await click(copyButton());
      await until(() => app.container.querySelector('[role="alert"]') !== null);
      expect(app.container.querySelector('[role="alert"]')!.textContent, code).toBe(t(key));
      await until(() => lists(2025) > before[0]! && lists(2026) > before[1]!);
      expect(server.budgets.filter((b) => b.year === 2026), code).toEqual([]);
      unmountAll();
    }
  });
});

describe('rights (AK 8)', () => {
  // Every control that writes something on the page.
  const CHANGING = /aufstellen|übernehmen|nachtrag|hinzufügen|ändern|entfernen|beschluss|verwerfen/i;

  it('with finanzen.lesen alone everything reads, nothing writes', async () => {
    server.rights = [RIGHT_READ, RIGHT_BOOK];
    server.addBudget({ year: 2026, lines: [FEES], state: 'ADOPTED', adopted_on: '2026-03-12', adopted_body: 'BOARD' });
    server.addBudget({ year: 2026, lines: [FEES, RENT] });
    const app = await open('/budget?year=2026', () => area(document.body, 'ZB') !== null);
    const names = [...app.container.querySelectorAll('main button, main a')].flatMap((e) => [e.textContent ?? '', e.getAttribute('aria-label') ?? '']);
    expect(names.filter((n) => CHANGING.test(n))).toEqual([]);
    expect(names).toContain(de.budget.print);
    expect(server.calls.filter((c) => c.method !== 'GET')).toEqual([]);
  });

  it('with finanzen.lesen alone a year without a budget says who may draw it up', async () => {
    server.rights = [RIGHT_READ];
    const app = await open('/budget?year=2025');
    expect(app.text()).toContain(de.budget.mayNot);
    expect(queryButton(app.container, de.budget.create.button)).toBeUndefined();
  });

  it('finanzen.abschliessen shows the buttons', async () => {
    server.rights = [RIGHT_READ, RIGHT_CLOSE];
    const app = await open();
    await until(() => controls(app.container).includes(de.budget.create.button));
  });
});

describe('the overview', () => {
  it('links the budget of the year beside the closing', async () => {
    const app = await renderApp({ path: '/overview?year=2026' });
    await until(() => app.container.querySelector('a[href="/budget?year=2026"]') !== null);
    expect(app.container.querySelector('a[href="/budget?year=2026"]')!.textContent).toBe('Haushaltsplan 2026');
    await click(app.container.querySelector('a[href="/budget?year=2026"]'));
    await until(() => app.text().includes(t('budget.emptyTitle', { year: 2026 })));
    expect([...app.container.querySelectorAll('vos-nav a')].find((a) => a.getAttribute('aria-current') === 'page')?.textContent).toBe('Übersicht');
  });
});

describe('the next year, not opened yet', () => {
  const yearSelect = (root: HTMLElement) => field<HTMLSelectElement>(root, de.budget.year);
  const options = (root: HTMLElement) => [...yearSelect(root).options].map((o) => o.textContent);
  const note = () => t('budget.notOpenedNote', { year: 2027 });
  /** Links into 2027 besides the plan itself: overview, planned and actual, cash report. */
  const yearLinks = (root: HTMLElement) =>
    [...root.querySelectorAll('a')].map((a) => a.getAttribute('href') ?? '').filter((h) => h.includes('2027') && !h.startsWith('/budget'));

  it('is offered after 2026 as "2027 (noch nicht eröffnet)", never chosen unasked', async () => {
    const app = await open('/budget');
    expect(options(app.container)).toEqual([t('budget.yearNotOpened', { year: 2027 }), '2026', '2025']);
    expect(t('budget.yearNotOpened', { year: 2027 })).toBe('2027 (noch nicht eröffnet)');
    expect(yearSelect(app.container).value).not.toBe('2027');
    expect(app.text()).not.toContain(note());
  });

  it('when chosen shows the note and draws up the plan, without a link to the overview or planned and actual of 2027', async () => {
    const app = await open('/budget?year=2026');
    await type(yearSelect(app.container), '2027');
    await until(() => app.text().includes(t('budget.emptyTitle', { year: 2027 })));
    expect(app.container.querySelector('h1')!.textContent).toBe('Haushaltsplan 2027');
    expect(app.text()).toContain(note());
    expect(note()).toBe(
      '2027 ist noch nicht eröffnet. Den Haushaltsplan kannst du schon aufstellen und beschließen. Buchungen, Übersicht und Soll und Ist gibt es erst nach der Eröffnung.',
    );
    expect(yearLinks(app.container)).toEqual([]);
    await click(await eventually(() => button(app.container, de.budget.create.button)));
    await until(() => app.text().includes(de.budget.noLines));
    expect(server.callsTo('POST', '/api/years/2027/budgets')).toEqual([{ method: 'POST', path: '/api/years/2027/budgets', body: {} }]);
    expect(app.text()).toContain(note());
    expect(yearLinks(app.container)).toEqual([]);
  });

  it('offers the valid plan of 2026 to copy', async () => {
    const v = server.addBudget({ year: 2026, lines: [FEES, RENT], state: 'ADOPTED', adopted_on: '2026-03-12', adopted_body: 'BOARD' });
    const copy = () => queryButton(document.body, t('budget.copy.button', { prev: 2026 }));
    const app = await open('/budget?year=2027', () => copy() !== undefined);
    expect(app.text()).toContain(note());
    await click(copy());
    await until(() => area(app.container, 'ZB') !== null);
    expect(server.callsTo('POST', '/api/years/2027/budgets')).toEqual([{ method: 'POST', path: '/api/years/2027/budgets', body: { copy_from: v.id } }]);
  });

  it('is not offered two years ahead nor without a fiscal year', async () => {
    let app = await open('/budget?year=2028');
    expect(app.container.querySelector('h1')!.textContent).toBe('Haushaltsplan 2026');
    expect(app.text()).not.toContain(t('budget.notOpenedNote', { year: 2028 }));
    unmountAll();
    server.years = [];
    app = await renderApp({ path: '/budget?year=2026' });
    await until(() => app.text().includes(de.ledger.emptyTitle));
    expect(app.container.querySelector('#budget-year')).toBeNull();
  });

  it('has its texts in de and en', () => {
    for (const lng of ['de', 'en'] as const) {
      const i18n = createI18n(lng, { fallbackLng: false });
      for (const key of ['budget.yearNotOpened', 'budget.notOpenedNote']) {
        expect(i18n.exists(key), `${lng} ${key}`).toBe(true);
        expect(i18n.t(key, { year: 2027 })).toContain('2027');
      }
    }
    expect(createI18n('en').t('budget.yearNotOpened', { year: 2027 })).toBe('2027 (not opened yet)');
  });
});
