import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import de from './locales/de.json';
import en from './locales/en.json';
import helpDe from '../../../../docs/hilfe/de/finanzen-ruecklagen.md?raw';
import helpEn from '../../../../docs/hilfe/en/finanzen-ruecklagen.md?raw';
import { createI18n } from './i18n';
import { ApiError } from './lib/api';
import { ERROR_CODES, errorKey } from './lib/errors';
import { byKind, checkMove, checkReserve, hintKey, type MoveForm, reasonError, type ReserveForm, reserveYear } from './lib/reserves';
import { signedCents } from './components/reserve-moves';
import { FakeServer } from './test/fake-server';
import { button, click, controls, field, openDialog, plain, queryButton, renderApp, submit, type, until } from './test/helpers';
import { setWide } from './test/setup';
import { HINT_CODES, RIGHT_READ, RIGHT_SUB_CASH, type ReserveInYear } from './types';

const t = createI18n('de').t;

let server: FakeServer;
beforeEach(() => {
  server = new FakeServer();
});
afterEach(() => {
  vi.restoreAllMocks();
});

async function open(path = '/reserves?year=2026') {
  const app = await renderApp({ path });
  await until(() => !!app.container.querySelector('[data-reserves-total]') || app.text().includes('Kein Zugriff'));
  return app;
}

const card = (root: ParentNode, name: string) => root.querySelector<HTMLElement>(`[data-reserve="${name}"]`);
const creates = () => server.callsTo('POST', '/api/reserves');
const moves = () => server.callsTo('POST', /^\/api\/reserves\/[^/]+\/moves$/);
const reversals = () => server.callsTo('POST', /^\/api\/reserve-moves\/[^/]+\/reverse$/);
/** The buttons "Gegeneintrag" in root. */
const reverseButtons = (root: ParentNode) => [...root.querySelectorAll<HTMLElement>('button[aria-label^="Gegeneintrag zur"]')];
const reserveLoads = () => server.callsTo('GET', '/api/years/2026/reserves').length;

/** Picks the radio whose label starts with text in root. */
async function pick(root: ParentNode, text: string) {
  const label = [...root.querySelectorAll('label')].find((l) => l.textContent?.startsWith(text));
  if (!label) throw new Error(`no option "${text}"`);
  await click(label.querySelector('input'));
}

/** A reserve with an allocation of 1.000,00 € and a release of 200,00 € in 2026 and 500,00 € from 2025. */
function sample() {
  const hall = server.addReserve({ name: 'Neues Vereinsheim', purpose: 'Bau des Vereinsheims', planned_year: 2028 });
  server.addReserveMove({ reserve_id: hall.id, year: 2025, amount_cents: 50000, decided_on: '2025-04-01' });
  const alloc = server.addReserveMove({ reserve_id: hall.id, amount_cents: 100000, decided_ref: 'Protokoll MV, TOP 5' });
  server.addReserveMove({ reserve_id: hall.id, kind: 'RELEASE', amount_cents: 20000, decided_on: '2026-06-01', decided_body: 'MEMBERS_MEETING' });
  const bus = server.addReserve({ kind: 'REPLACEMENT', name: 'Vereinsbus', planned_year: null });
  const free = server.addReserve({ kind: 'FREE', name: 'Freie Rücklage', planned_year: null });
  return { hall, alloc, bus, free };
}

describe('pure rules', () => {
  it('picks the asked year if it is a fiscal year, else this year, else the youngest', () => {
    const years = [{ year: 2024 }, { year: 2025 }];
    const cases: [number | null, number, number | null][] = [
      [2024, 2026, 2024],
      [2026, 2025, 2025],
      [null, 2024, 2024],
      [null, 2030, 2025],
    ];
    for (const [asked, now, want] of cases) expect(reserveYear(years, asked, now), `${asked} ${now}`).toBe(want);
    expect(reserveYear([], 2026, 2026)).toBeNull();
  });

  it('checks a reserve before it is sent (AK 4)', () => {
    const ok: ReserveForm = { kind: 'PURPOSE', name: ' Halle ', purpose: '', planned: '2028' };
    expect(checkReserve(ok)).toEqual({ input: { kind: 'PURPOSE', name: 'Halle', purpose: '', planned_year: 2028 } });
    expect(checkReserve({ ...ok, planned: '' })).toEqual({ input: { kind: 'PURPOSE', name: 'Halle', purpose: '' } });
    expect(checkReserve({ ...ok, name: 'ä'.repeat(80), purpose: 'x'.repeat(500), planned: '2100' })).toHaveProperty('input');
    const cases: [Partial<ReserveForm>, Record<string, string>][] = [
      [{ kind: '' }, { kind: 'reserves.create.kindMissing' }],
      [{ name: '  ' }, { name: 'reserves.create.nameMissing' }],
      [{ name: 'x'.repeat(81) }, { name: 'reserves.create.tooLong' }],
      [{ purpose: 'x'.repeat(501) }, { purpose: 'reserves.create.tooLong' }],
      [{ planned: '1999' }, { planned: 'reserves.create.plannedInvalid' }],
      [{ planned: '2101' }, { planned: 'reserves.create.plannedInvalid' }],
      [{ planned: '20x8' }, { planned: 'reserves.create.plannedInvalid' }],
    ];
    for (const [patch, errors] of cases) expect(checkReserve({ ...ok, ...patch }), JSON.stringify(patch)).toEqual({ errors });
  });

  it('checks a move before it is sent (AK 6)', () => {
    const f: MoveForm = { amount: '1.234,50', day: '2026-03-12', body: 'BOARD', ref: ' TOP 5 ', confirmed: true };
    expect(checkMove(f, 'ALLOCATE', 2026, '2026-11-25', 0, 'de')).toEqual({
      input: { confirm: true, year: 2026, kind: 'ALLOCATE', amount_cents: 123450, decided_on: '2026-03-12', decided_body: 'BOARD', decided_ref: 'TOP 5' },
    });
    expect(checkMove({ ...f, ref: '' }, 'ALLOCATE', 2026, '2026-11-25', 0, 'de')).not.toHaveProperty('input.decided_ref');
    expect(checkMove({ ...f, amount: '1000000000' }, 'ALLOCATE', 2026, '2026-11-25', 0, 'de')).toHaveProperty('input.amount_cents', 100_000_000_000);
    const cases: [Partial<MoveForm>, string, number, Record<string, string>][] = [
      [{ amount: '0' }, 'ALLOCATE', 0, { amount: 'form.amountZero' }],
      [{ amount: '' }, 'ALLOCATE', 0, { amount: 'form.amountMissing' }],
      [{ amount: '1000000000,01' }, 'ALLOCATE', 0, { amount: 'reserves.move.amountTooLarge' }],
      [{ amount: '12,34' }, 'RELEASE', 1233, { amount: 'reserves.move.releaseTooLarge' }],
      [{ day: '2025-12-31' }, 'ALLOCATE', 0, { day: 'reserves.move.dayEarly' }],
      [{ day: '2026-11-26' }, 'ALLOCATE', 0, { day: 'form.dayFuture' }],
      [{ day: '' }, 'ALLOCATE', 0, { day: 'form.dayInvalid' }],
      [{ body: '' }, 'ALLOCATE', 0, { body: 'budget.adopt.bodyMissing' }],
      [{ ref: 'x'.repeat(201) }, 'ALLOCATE', 0, { ref: 'reserves.create.tooLong' }],
    ];
    for (const [patch, kind, closing, errors] of cases) {
      expect(checkMove({ ...f, ...patch }, kind as 'ALLOCATE', 2026, '2026-11-25', closing, 'de'), JSON.stringify(patch)).toEqual({ errors });
    }
    expect(checkMove({ ...f, amount: '12,34' }, 'RELEASE', 2026, '2026-11-25', 1234, 'de')).toHaveProperty('input.amount_cents', 1234);
  });

  it('checks the reason of a reversal', () => {
    expect(reasonError(' ')).toBe('reserves.reverse.reasonMissing');
    expect(reasonError('x'.repeat(201))).toBe('reserves.create.tooLong');
    expect(reasonError('ä'.repeat(200))).toBeNull();
  });

  it('groups by kind in the order of the server and signs the moves', () => {
    const r = (kind: string, name: string) => ({ kind, name }) as ReserveInYear;
    expect(byKind([r('PURPOSE', 'a'), r('PURPOSE', 'b'), r('FREE', 'c')]).map((g) => [g.kind, g.reserves.map((x) => x.name)])).toEqual([
      ['PURPOSE', ['a', 'b']],
      ['FREE', ['c']],
    ]);
    expect(signedCents({ kind: 'ALLOCATE', amount_cents: 5, reverses_id: null })).toBe(5);
    expect(signedCents({ kind: 'RELEASE', amount_cents: 5, reverses_id: null })).toBe(-5);
    expect(signedCents({ kind: 'ALLOCATE', amount_cents: 5, reverses_id: 'm' })).toBe(-5);
    expect(signedCents({ kind: 'RELEASE', amount_cents: 5, reverses_id: 'm' })).toBe(5);
  });

  it('has a text for every hint and every new error code in de and en (AK 3)', () => {
    for (const lng of ['de', 'en'] as const) {
      const i18n = createI18n(lng, { fallbackLng: false });
      for (const code of HINT_CODES) expect(i18n.exists(hintKey(code)), `${lng} ${code}`).toBe(true);
      for (const code of ERROR_CODES) expect(i18n.exists(`error.code.${code}`), `${lng} ${code}`).toBe(true);
      for (const code of ['invalid', 'restore_unconfirmed', 'is_reversal']) expect(i18n.exists(`error.code.${code}_reserve`), `${lng} ${code}`).toBe(true);
      expect(i18n.t('reserves.hint.exceeds_funds', { reserves: '1,00 €', funds: '2,00 €' })).toMatch(/1,00 €.*2,00 €/);
      expect(i18n.t(hintKey('what_new'), { code: 'what_new' })).toContain('what_new');
    }
    expect(hintKey('what_new')).toBe('reserves.hint.unknown');
    expect(errorKey(new ApiError(409, 'is_reversal'), 'reserve')).toBe('error.code.is_reversal_reserve');
    expect(errorKey(new ApiError(409, 'reserve_negative'), 'reserve')).toBe('error.code.reserve_negative');
    // The sentence of the page is the sentence of the cash report, plus what the page adds.
    expect(de.reserves.fixed).toContain('Rücklagen sind Beschlüsse, keine Buchungen; sie ändern Bestände und Überschuss nicht');
    expect(en.reserves.fixed).toContain('Reserves are decisions, not entries');
  });
});

describe('the page', () => {
  it('is reached from the overview; the year select changes the address (AK 1)', async () => {
    server.rights = [RIGHT_READ];
    const app = await renderApp({ path: '/overview?year=2025' });
    await until(() => !!queryButton(app.container, 'Rücklagen 2025'));
    const link = button(app.container, 'Rücklagen 2025');
    expect(link.getAttribute('href')).toBe('/reserves?year=2025');
    // Right after "Haushaltsplan 2025".
    expect(link.previousElementSibling?.textContent).toBe('Haushaltsplan 2025');
    await click(link);
    await until(() => !!app.container.querySelector('[data-reserves-total]'));
    expect(app.path()).toBe('/reserves?year=2025');
    expect(app.container.querySelector('h1')!.textContent).toBe('Rücklagen 2025');
    expect(app.container.querySelector('vos-nav a[aria-current="page"]')?.textContent).toBe('Übersicht');
    await type(field<HTMLSelectElement>(app.container, 'Jahr'), '2026');
    await until(() => app.path() === '/reserves?year=2026' && app.container.querySelector('h1')!.textContent === 'Rücklagen 2026');
  });

  it('without a year in the address shows this year if it is a fiscal year, else the youngest (AK 1)', async () => {
    vi.useFakeTimers({ toFake: ['Date'] });
    try {
      vi.setSystemTime(new Date('2025-06-01T10:00:00Z'));
      let app = await open('/reserves');
      expect(app.container.querySelector('h1')!.textContent).toBe('Rücklagen 2025');
      vi.setSystemTime(new Date('2030-06-01T10:00:00Z'));
      app = await open('/reserves');
      expect(app.container.querySelector('h1')!.textContent).toBe('Rücklagen 2026');
    } finally {
      vi.useRealTimers();
    }
  });

  it.each([false, true])('lists the reserves by kind with figures and moves, sums and funds (AK 2, wide %s)', async (wide) => {
    setWide(wide);
    sample();
    const app = await open();
    const groups = [...app.container.querySelectorAll('[data-kind]')].map((g) => g.getAttribute('data-kind'));
    expect(groups).toEqual(['PURPOSE', 'REPLACEMENT', 'FREE']);
    const hall = plain(card(app.container, 'Neues Vereinsheim')!.textContent!);
    for (const s of ['Bau des Vereinsheims', 'Geplantes Jahr der Verwendung2028', 'Stand 1.1.500,00 €', 'Zuführungen1.000,00 €', 'Auflösungen200,00 €', 'Stand 31.12.1.300,00 €']) {
      expect(hall).toContain(s);
    }
    expect(hall).toContain('Protokoll MV, TOP 5');
    expect(hall).toContain('12.03.2026');
    expect(hall).toContain('Vorstand');
    expect(hall).toContain('Mitgliederversammlung');
    expect(hall).toContain('1.000,00 €');
    expect(hall).toContain('−200,00 €');
    // The move of 2025 counts into the state on January 1st, not into the moves of 2026.
    expect(hall).not.toContain('01.04.2025');
    expect(app.container.querySelectorAll('table').length).toBe(wide ? 1 : 0);
    expect(plain(card(app.container, 'Vereinsbus')!.textContent!)).toContain('Keine Bewegung in 2026.');
    const total = plain(app.container.querySelector('[data-reserves-total]')!.textContent!);
    expect(total).toContain('Stand 31.12.1.300,00 €');
    expect(total).toContain('Endbestände aller Konten10.000,00 €');
    expect(app.text()).toContain(de.reserves.fixed);
    expect(app.container.querySelector('a[href$="/hilfe/finanzen-ruecklagen"]')).not.toBeNull();
  });

  it('shows the hints of the year above the list, no_plan at the reserve and late_allocation at the move; unknown codes by name', async () => {
    sample();
    server.reserveFunds = 100;
    server.reserveTimelyExempt = true;
    server.reserves[0]!.planned_year = null;
    server.addReserveMove({ reserve_id: server.reserves[2]!.id, amount_cents: 100, decided_on: '2026-02-01' });
    server.addReserveMove({ reserve_id: server.reserves[1]!.id, amount_cents: 100, decided_on: '2026-02-01' });
    // An allocation of 2023 decided late cannot be recorded in a fake with 2025 and 2026 only: the hint as the server would give it.
    const original = server.reservesOf.bind(server);
    vi.spyOn(server, 'reservesOf').mockImplementation((y) => {
      const out = original(y);
      out.reserves.find((r) => r.name === 'Vereinsbus')!.moves[0]!.hints = ['late_allocation'];
      return out;
    });
    const app = await open();
    const hints = app.container.querySelector('[data-reserves-hints]')!;
    expect([...hints.querySelectorAll('[data-hint]')].map((h) => h.getAttribute('data-hint'))).toEqual(['timely_use_exempt', 'free_cap', 'replacement_cap', 'exceeds_funds']);
    expect(plain(hints.textContent!)).toContain(plain(t('reserves.hint.exceeds_funds', { reserves: '1.302,00 €', funds: '1,00 €' })));
    expect(hints.textContent).toContain(t('reserves.hint.free_cap', { year: 2026 }));
    expect(hints.querySelector('a[href$="/hilfe/finanzen-ruecklagen#hinweise"]')).not.toBeNull();
    // A hint, not an error.
    expect(hints.getAttribute('role')).toBe('note');
    expect(card(app.container, 'Neues Vereinsheim')!.querySelector('[data-hint="no_plan"]')!.textContent).toContain(de.reserves.hint.no_plan);
    expect(card(app.container, 'Vereinsbus')!.querySelector('[data-hint="late_allocation"]')!.textContent).toContain(t('reserves.hint.late_allocation', { last: 2028 }));
  });

  it('names an unknown hint code with the general text', async () => {
    const original = server.reservesOf.bind(server);
    vi.spyOn(server, 'reservesOf').mockImplementation((y) => ({ ...original(y), hints: ['new_code'] }));
    const app = await open();
    expect(app.container.querySelector('[data-reserves-hints]')!.textContent).toContain('Hinweis der Kasse (new_code)');
  });
});

describe('with finanzen.abschliessen', () => {
  it('shows the empty list with "Rücklage anlegen" and creates one; the list shows it (AK 4)', async () => {
    const app = await open();
    expect(app.text()).toContain(t('reserves.emptyTitle', { year: 2026 }));
    await click(button(app.container, 'Rücklage anlegen'));
    const d = openDialog();
    await pick(d, 'Zweckgebundene Rücklage (Nr. 1)');
    expect(d.textContent).toContain(de.reserves.kindHint.FREE);
    expect(d.textContent).toContain('keine Namen von Personen');
    await type(field(d, 'Name'), 'Neue Halle');
    await type(field<HTMLTextAreaElement>(d, 'Zweck (optional)'), 'Bau einer Halle');
    await type(field(d, 'Geplantes Jahr der Verwendung (optional)'), '2029');
    await submit(d, 'Anlegen');
    await until(() => creates().length === 1 && !!card(app.container, 'Neue Halle'));
    expect(creates()[0]!.body).toEqual({ kind: 'PURPOSE', name: 'Neue Halle', purpose: 'Bau einer Halle', planned_year: 2029 });
    expect(app.text()).toContain(t('reserves.create.done', { name: 'Neue Halle' }));
    expect(document.querySelector('dialog[open]')).toBeNull();
  });

  it('refuses an empty or long name, a long purpose and a year outside 2000–2100 without a request (AK 4)', async () => {
    const app = await open();
    await click(button(app.container, 'Rücklage anlegen'));
    const d = openDialog();
    await submit(d, 'Anlegen');
    expect(d.textContent).toContain(de.reserves.create.kindMissing);
    expect(d.textContent).toContain(de.reserves.create.nameMissing);
    await pick(d, 'Freie Rücklage');
    await type(field(d, 'Name'), 'x'.repeat(81));
    await type(field<HTMLTextAreaElement>(d, 'Zweck (optional)'), 'x'.repeat(501));
    await type(field(d, 'Geplantes Jahr der Verwendung (optional)'), '1999');
    await submit(d, 'Anlegen');
    expect(field(d, 'Name').getAttribute('aria-invalid')).toBe('true');
    expect(field(d, 'Zweck (optional)').getAttribute('aria-invalid')).toBe('true');
    expect(d.textContent).toContain(t('reserves.create.plannedInvalid', { min: 2000, last: 2100 }));
    await type(field(d, 'Geplantes Jahr der Verwendung (optional)'), '2101');
    await submit(d, 'Anlegen');
    expect(d.textContent).toContain(t('reserves.create.plannedInvalid', { min: 2000, last: 2100 }));
    expect(creates()).toEqual([]);
  });

  it('offers "Löschen" only without a move, asks and deletes (AK 5)', async () => {
    sample();
    const app = await open();
    expect(queryButton(app.container, 'Rücklage Neues Vereinsheim löschen')).toBeUndefined();
    await click(button(app.container, 'Rücklage Vereinsbus löschen'));
    const d = openDialog();
    expect(d.textContent).toContain(t('reserves.delete.text', { name: 'Vereinsbus' }));
    await click(button(d, 'Löschen'));
    await until(() => server.callsTo('DELETE', /^\/api\/reserves\//).length === 1 && !card(app.container, 'Vereinsbus'));
    expect(app.text()).toContain(t('reserves.delete.done', { name: 'Vereinsbus' }));
  });

  it('on 409 reserve_has_moves says so and loads anew (AK 5)', async () => {
    sample();
    const app = await open();
    const before = reserveLoads();
    await click(button(app.container, 'Rücklage Vereinsbus löschen'));
    server.addReserveMove({ reserve_id: server.reserves[1]!.id, amount_cents: 100 });
    await click(button(openDialog(), 'Löschen'));
    await until(() => app.text().includes(de.error.code.reserve_has_moves));
    expect(reserveLoads()).toBeGreaterThan(before);
    await until(() => queryButton(app.container, 'Rücklage Vereinsbus löschen') === undefined);
    expect(document.querySelector('dialog[open]')).toBeNull();
    expect(card(app.container, 'Vereinsbus')).not.toBeNull();
  });

  it('enters an allocation with the decision; "Eintragen" waits for the box; the day keeps to the year (AK 6)', async () => {
    sample();
    const app = await open();
    await click(button(app.container, 'Zuführung eintragen: Vereinsbus'));
    const d = openDialog();
    expect(d.textContent).toContain('Jahr2026');
    const day = field(d, 'Tag des Beschlusses');
    expect(day.value).toBe('2026-11-25');
    expect(day.min).toBe('2026-01-01');
    expect(day.max).toBe('2026-11-25');
    const send = [...d.querySelectorAll<HTMLButtonElement>('button[type="submit"]')].find((b) => b.textContent === 'Eintragen')!;
    expect(send.disabled).toBe(true);
    await type(field(d, 'Betrag in Euro'), '2.500');
    await pick(d, 'Vorstand');
    await click([...d.querySelectorAll('input[type="checkbox"]')][0]);
    expect(send.disabled).toBe(false);
    await type(day, '2025-12-31');
    await submit(d, 'Eintragen');
    expect(d.textContent).toContain(t('reserves.move.dayEarly', { min: '01.01.2026' }));
    await type(day, '2026-11-26');
    await submit(d, 'Eintragen');
    expect(d.textContent).toContain(de.form.dayFuture);
    expect(moves()).toEqual([]);
    await type(day, '2026-05-04');
    await submit(d, 'Eintragen');
    await until(() => moves().length === 1 && !document.querySelector('dialog[open]'));
    expect(moves()[0]!.body).toEqual({ confirm: true, year: 2026, kind: 'ALLOCATE', amount_cents: 250000, decided_on: '2026-05-04', decided_body: 'BOARD' });
    await until(() => plain(card(app.container, 'Vereinsbus')!.textContent!).includes('Stand 31.12.2.500,00 €'));
    expect(plain(app.text())).toContain(plain(t('reserves.move.allocateDone', { name: 'Vereinsbus', amount: '2.500,00 €' })));
  });

  it('sends the reference only when filled; a release is offered only above 0 (AK 6)', async () => {
    sample();
    const app = await open();
    expect(queryButton(app.container, 'Auflösung eintragen: Vereinsbus')).toBeUndefined();
    await click(button(app.container, 'Auflösung eintragen: Neues Vereinsheim'));
    const d = openDialog();
    expect(plain(d.textContent!)).toContain('Stand 31.12.1.300,00 €');
    await type(field(d, 'Betrag in Euro'), '1300,01');
    await pick(d, 'Mitgliederversammlung');
    await type(field(d, 'Fundstelle (optional)'), 'Protokoll MV 2026, TOP 3');
    await click(d.querySelector('input[type="checkbox"]'));
    await submit(d, 'Eintragen');
    expect(plain(d.textContent!)).toContain('Höchstens 1.300,00 €, der Stand am 31.12.2026.');
    await type(field(d, 'Betrag in Euro'), '300');
    await submit(d, 'Eintragen');
    await until(() => moves().length === 1);
    expect(moves()[0]!.body).toMatchObject({ kind: 'RELEASE', amount_cents: 30000, decided_body: 'MEMBERS_MEETING', decided_ref: 'Protokoll MV 2026, TOP 3' });
  });

  it('on 409 reserve_negative says the state would fall below 0 and nothing is saved (AK 7)', async () => {
    sample();
    const app = await open();
    server.failNext('POST', /\/moves$/, 409, 'reserve_negative');
    await click(button(app.container, 'Auflösung eintragen: Neues Vereinsheim'));
    const d = openDialog();
    await type(field(d, 'Betrag in Euro'), '100');
    await pick(d, 'Vorstand');
    await click(d.querySelector('input[type="checkbox"]'));
    await submit(d, 'Eintragen');
    await until(() => app.text().includes(de.error.code.reserve_negative));
    expect(de.error.code.reserve_negative).toMatch(/unter 0/);
    expect(de.error.code.reserve_negative).toMatch(/Nichts ist gespeichert/);
    expect(en.error.code.reserve_negative).toMatch(/Nothing has been saved: .*below €0/);
    expect(app.container.querySelector('[role="alert"]')!.textContent).toBe(de.error.code.reserve_negative);
  });

  it('reverses a move with a reason; the move is "berichtigt" and the state follows (AK 8)', async () => {
    const { alloc } = sample();
    const app = await open();
    const hall = () => card(app.container, 'Neues Vereinsheim')!;
    // One button per move without reversal: the allocation and the release.
    expect(reverseButtons(hall())).toHaveLength(2);
    await click(reverseButtons(hall()).find((b) => plain(b.getAttribute('aria-label')!) === 'Gegeneintrag zur Zuführung vom 12.03.2026 über 1.000,00 € (Neues Vereinsheim)'));
    const d = openDialog();
    expect(d.textContent).toContain(de.reserves.reverse.text);
    const send = [...d.querySelectorAll<HTMLButtonElement>('button[type="submit"]')][0]!;
    expect(send.disabled).toBe(true);
    await click(d.querySelector('input[type="checkbox"]'));
    await submit(d, 'Gegeneintrag eintragen');
    expect(d.textContent).toContain(de.reserves.reverse.reasonMissing);
    expect(reversals()).toEqual([]);
    await type(field(d, 'Grund'), 'Falscher Betrag');
    await submit(d, 'Gegeneintrag eintragen');
    await until(() => reversals().length === 1 && plain(hall().textContent!).includes('Stand 31.12.300,00 €'));
    expect(reversals()[0]!).toMatchObject({ path: `/api/reserve-moves/${alloc.id}/reverse`, body: { confirm: true, reason: 'Falscher Betrag' } });
    expect(hall().querySelector('[data-reversed]')!.textContent).toBe('berichtigt');
    expect(plain(hall().textContent!)).toContain('Grund: Falscher Betrag');
    expect(plain(hall().textContent!)).toContain('berichtigt die Zuführung vom 12.03.2026 über 1.000,00 €');
    expect(reverseButtons(hall())).toHaveLength(1);
  });

  it.each([
    ['move_reversed', de.error.code.move_reversed],
    ['is_reversal', de.error.code.is_reversal_reserve],
  ])('shows the text of 409 %s on a reversal (AK 8)', async (code, text) => {
    sample();
    const app = await open();
    server.failNext('POST', /\/reverse$/, 409, code);
    await click(reverseButtons(app.container)[0]);
    const d = openDialog();
    await type(field(d, 'Grund'), 'Doppelt');
    await click(d.querySelector('input[type="checkbox"]'));
    await submit(d, 'Gegeneintrag eintragen');
    await until(() => app.text().includes(text));
  });
});

describe('rights (AK 9)', () => {
  it('with finanzen.lesen alone: no button to create, delete, enter or reverse, but print', async () => {
    server.rights = [RIGHT_READ];
    sample();
    const app = await open();
    const names = controls(app.container);
    for (const c of names) expect(c).not.toMatch(/anlegen|löschen|eintragen|Gegeneintrag/);
    expect(names).toContain('Drucken');
    expect(app.text()).not.toContain(de.reserves.mayNot);
    server.reserves = [];
    server.reserveMoves = [];
    const empty = await open('/reserves?year=2025');
    expect(empty.text()).toContain(de.reserves.mayNot);
    expect(queryButton(empty.container, 'Rücklage anlegen')).toBeUndefined();
  });

  it('a sub cash box alone does not reach /reserves and sees no way there', async () => {
    server.rights = [RIGHT_SUB_CASH];
    server.subCash = ['acc-cash'];
    const app = await open();
    expect(app.text()).toContain('Kein Zugriff');
    expect(server.calls.filter((c) => /reserve/.test(c.path))).toEqual([]);
    expect(app.container.querySelector('a[href*="/reserves"]')).toBeNull();
  });
});

describe('print (AK 10)', () => {
  it('carries the club, the year, list, sums, hints and the sentence; the controls are print:hidden', async () => {
    sample();
    server.reserveFunds = 100;
    const app = await open();
    expect(app.container.querySelector('[data-print-club]')!.textContent).toBe('TSV Musterstadt e. V.');
    expect(app.container.querySelector('[data-printed-at]')).not.toBeNull();
    expect(app.container.querySelector('[data-reserves-hints]')!.closest('.print\\:hidden')).toBeNull();
    expect(app.container.querySelector('[data-reserves-fixed]')!.closest('.print\\:hidden')).toBeNull();
    expect(app.container.querySelector('[data-reserves-total]')!.closest('.print\\:hidden')).toBeNull();
    for (const b of app.container.querySelectorAll('main button, main select')) {
      expect(b.closest('.print\\:hidden'), b.textContent ?? '').not.toBeNull();
    }
    const print = vi.fn();
    vi.stubGlobal('print', print);
    await click(button(app.container, 'Drucken'));
    expect(print).toHaveBeenCalledOnce();
  });
});

describe('help (AK 11)', () => {
  const anchors = (md: string) => [...md.matchAll(/\{#([a-z0-9-]+)\}/g)].map((m) => m[1]);

  it('has the five sections in both languages, at most 60 lines', () => {
    for (const md of [helpDe, helpEn]) {
      expect(anchors(md)).toEqual(expect.arrayContaining(['anlegen', 'beschluss', 'gegeneintrag', 'hinweise', 'drucken']));
      expect(md.trimEnd().split('\n').length).toBeLessThanOrEqual(60);
    }
  });

  it('every help link of the page and its dialogs points at a section that exists', async () => {
    sample();
    server.reserveFunds = 100;
    const app = await open();
    const hrefs = new Set<string>();
    const collect = () => document.querySelectorAll<HTMLAnchorElement>('a[href*="/hilfe/"]').forEach((a) => hrefs.add(a.getAttribute('href')!));
    collect();
    for (const name of ['Rücklage anlegen', 'Zuführung eintragen: Vereinsbus']) {
      await click(button(app.container, name));
      collect();
      await click(button(openDialog(), 'Abbrechen'));
    }
    await click(reverseButtons(app.container)[0]);
    collect();
    const sections = [...hrefs].filter((h) => h.includes('finanzen-ruecklagen')).map((h) => h.split('#')[1] ?? '');
    expect(sections.sort()).toEqual(['', 'anlegen', 'beschluss', 'drucken', 'gegeneintrag', 'hinweise']);
    for (const s of sections.filter(Boolean)) {
      expect(anchors(helpDe)).toContain(s);
      expect(anchors(helpEn)).toContain(s);
    }
  });
});
