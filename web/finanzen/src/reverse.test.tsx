import { describe, expect, it } from 'vitest';
import { errorOf } from './test/book';
import { FakeServer } from './test/fake-server';
import { button, click, field, openDialog, plain, queryButton, renderApp, submit, type, until } from './test/helpers';

/** The cash book with one income of 10 € on 1 March 2026, its dialog open. */
async function openReverse(server: FakeServer) {
  const e = server.addEntry({ account_id: 'acc-bank', text: 'Beitrag' });
  const app = await renderApp();
  await until(() => app.text().includes('Beitrag'));
  await click(button(app.container, `Buchung ${e.doc_no} stornieren`));
  return { app, e, dialog: openDialog() };
}

const reversals = (s: FakeServer) => s.callsTo('POST', /\/reverse$/);

describe('reversal', () => {
  it('asks for reason and day and sends once; the list shows both', async () => {
    const server = new FakeServer();
    const { app, e, dialog } = await openReverse(server);
    const day = field(dialog, 'Tag des Stornos');
    expect(day.value).toBe('2026-11-25');
    expect(day.min).toBe('2026-03-01');
    expect(day.getAttribute('aria-describedby')).toBeNull();
    await submit(dialog, 'Stornieren');
    expect(reversals(server)).toEqual([]);
    expect(errorOf(field(dialog, 'Grund'))).toBe('Bitte einen Grund angeben.');
    await type(field(dialog, 'Grund'), 'Betrag falsch');
    for (const [value, text] of [
      ['2026-02-28', 'Der Tag darf nicht vor dem 01.03.2026 liegen.'],
      ['2026-11-26', 'Der Tag darf nicht in der Zukunft liegen.'],
      ['2025-12-31', 'Der Tag muss im Jahr 2026 liegen.'],
    ] as const) {
      await type(field(dialog, 'Tag des Stornos'), value);
      await submit(dialog, 'Stornieren');
      expect(errorOf(field(dialog, 'Tag des Stornos'))).toBe(text);
    }
    expect(reversals(server)).toEqual([]);
    await type(field(dialog, 'Tag des Stornos'), '2026-11-24');
    let release!: () => void;
    server.hold = new Promise((r) => (release = r));
    await submit(dialog, 'Stornieren');
    await submit(dialog, 'Stornieren');
    server.hold = null;
    release();
    await until(() => app.text().includes('Storniert: K1-2026-0002'));
    expect(reversals(server)).toHaveLength(1);
    expect(reversals(server)[0]!.body).toEqual({ booked_on: '2026-11-24', reason: 'Betrag falsch' });
    await until(() => app.text().includes(`Storno von ${e.doc_no}`));
    const text = plain(app.text());
    expect(text).toContain('storniert');
    expect(text).toContain('Betrag falsch');
    expect(queryButton(app.container, `Buchung ${e.doc_no} stornieren`)).toBeUndefined();
    expect(queryButton(app.container, 'Buchung K1-2026-0002 stornieren')).toBeUndefined();
    // The closing balance follows the reversal.
    await until(() => server.callsTo('GET', '/api/years/2026/overview').length === 2);
  });

  it('a transfer says the pair is reversed', async () => {
    const server = new FakeServer();
    const e = server.addEntry({ account_id: 'acc-bank', kind: 'TRANSFER_OUT', text: 'In die Kasse', transfer_pair_id: 'p1', lines: [] });
    server.addEntry({ account_id: 'acc-cash', kind: 'TRANSFER_IN', text: 'In die Kasse', transfer_pair_id: 'p1', lines: [] });
    const app = await renderApp();
    await until(() => app.text().includes('In die Kasse'));
    await click(button(app.container, `Buchung ${e.doc_no} stornieren`));
    expect(openDialog().textContent).toContain('Storniert wird das Paar, beide Konten bekommen ein Storno.');
  });

  it('a reversal of an old year starts on its last day', async () => {
    const server = new FakeServer();
    const e = server.addEntry({ account_id: 'acc-bank', booked_on: '2025-06-01', text: 'Alt' });
    const app = await renderApp({ path: '/?account=acc-bank&year=2025' });
    await until(() => app.text().includes('Alt'));
    await click(button(app.container, `Buchung ${e.doc_no} stornieren`));
    const day = field(openDialog(), 'Tag des Stornos');
    expect(day.value).toBe('2025-12-31');
    const hint = document.getElementById(day.getAttribute('aria-describedby')!.split(' ')[0]!)!;
    expect(hint.textContent).toBe('Das Jahr 2025 ist vorbei; das Storno wird auf den letzten Tag des Jahres gebucht.');
  });

  it.each([
    ['already_reversed', 'Diese Buchung ist schon storniert.'],
    ['is_reversal', 'Ein Storno lässt sich nicht stornieren.'],
    ['year_closed', 'Das Geschäftsjahr ist abgeschlossen.'],
    ['cash_negative', 'Die Barkasse wäre am 24.11.2026 im Minus.'],
  ])('%s shows its text', async (code, text) => {
    const server = new FakeServer();
    const { dialog } = await openReverse(server);
    server.failNext('POST', /\/reverse$/, 409, code, code === 'cash_negative' ? { day: '2026-11-24' } : {});
    await type(field(dialog, 'Grund'), 'Fehler');
    await submit(dialog, 'Stornieren');
    await until(() => !!dialog.querySelector('[role="alert"]'));
    expect(dialog.querySelector('[role="alert"]')!.textContent).toContain(text);
  });
});
