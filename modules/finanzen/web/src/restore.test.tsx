import { describe, expect, it } from 'vitest';
import { fillSimple, openBook } from './test/book';
import { FakeServer } from './test/fake-server';
import { button, click, field, openDialog, queryButton, renderApp, submit, type, until } from './test/helpers';
import { setWide } from './test/setup';
import { RIGHT_BOOK, RIGHT_READ } from './types';

const acks = (s: FakeServer) => s.callsTo('POST', '/api/restore/ack');

describe('restore', () => {
  it('locks booking and reversing with a banner on both pages', async () => {
    const server = new FakeServer();
    server.lock();
    const e = server.addEntry({ account_id: 'acc-bank', text: 'Beitrag' });
    server.addDraft({ payload: { kind: 'IN', account_id: 'acc-bank', text: 'Offen' } });
    const app = await renderApp();
    await until(() => app.text().includes('Beitrag') && app.text().includes('Offen'));
    expect(app.text()).toContain('Daten aus einer Sicherung zurückgespielt');
    const reverse = button(app.container, `Buchung ${e.doc_no} stornieren`);
    expect(reverse.hasAttribute('disabled')).toBe(true);
    // The reason of the lock is heard at the locked button and at "Fortsetzen".
    const note = document.getElementById(reverse.getAttribute('aria-describedby')!)!;
    expect(note.textContent).toContain('deshalb ist das Buchen gesperrt');
    expect(button(app.container, 'Entwurf „Offen“ fortsetzen').getAttribute('aria-describedby')).toBe(note.id);
    const page = await openBook();
    await until(() => page.text().includes('Daten aus einer Sicherung zurückgespielt'));
    await fillSimple(page.container);
    expect(button(page.container, 'Buchen').hasAttribute('disabled')).toBe(true);
    expect(page.text()).toContain('Buchen ist gesperrt');
    // Saving a draft still works.
    expect(button(page.container, 'Als Entwurf speichern').hasAttribute('disabled')).toBe(false);
    expect(server.callsTo('POST', '/api/entries')).toEqual([]);
  });

  it('the dialog sends exactly the pairs of GET /api/restore, then the lock is gone', async () => {
    const server = new FakeServer();
    server.lock();
    const app = await renderApp();
    await until(() => app.text().includes('Daten aus einer Sicherung zurückgespielt'));
    await click(button(app.container, 'Nächste Belegnummern bestätigen'));
    const dialog = openDialog();
    expect(dialog.textContent).toContain('ändere nur, was du auf Papier höher gefunden hast');
    // At 360 px every pair is a card with a visible label, no table.
    expect(dialog.querySelector('table')).toBeNull();
    expect(dialog.querySelectorAll('li')).toHaveLength(2);
    const k1 = field(dialog, 'Nächste Nummer für K1 im Jahr 2026');
    const b1 = field(dialog, 'Nächste Nummer für B1 im Jahr 2026');
    expect([k1.value, b1.value]).toEqual(['4', '1']);
    // Below the suggestion, above 999999 and without the box: nothing goes out.
    await type(k1, '3');
    await submit(dialog, 'Bestätigen');
    expect(k1.getAttribute('aria-invalid')).toBe('true');
    await type(k1, '1000000');
    await submit(dialog, 'Bestätigen');
    expect(k1.getAttribute('aria-invalid')).toBe('true');
    await type(k1, '9');
    await submit(dialog, 'Bestätigen');
    expect(k1.getAttribute('aria-invalid')).toBeNull();
    expect(dialog.querySelector('input[type="checkbox"]')!.getAttribute('aria-invalid')).toBe('true');
    expect(acks(server)).toEqual([]);
    await click(dialog.querySelector('input[type="checkbox"]'));
    await submit(dialog, 'Bestätigen');
    await until(() => app.text().includes('Die Nummern sind bestätigt'));
    expect(acks(server)).toHaveLength(1);
    expect(acks(server)[0]!.body).toEqual({
      restored_at: '2026-11-20T10:00:00Z',
      confirm: true,
      next_numbers: [
        { account_id: 'acc-bank', year: 2026, next: 9 },
        { account_id: 'acc-cash', year: 2026, next: 1 },
      ],
    });
    expect(app.text()).not.toContain('Daten aus einer Sicherung zurückgespielt');
    const page = await openBook();
    await fillSimple(page.container);
    expect(button(page.container, 'Buchen').hasAttribute('disabled')).toBe(false);
  });

  it('a wide window shows the pairs as a table', async () => {
    new FakeServer().lock();
    setWide(true);
    const app = await renderApp();
    await until(() => app.text().includes('Daten aus einer Sicherung zurückgespielt'));
    await click(button(app.container, 'Nächste Belegnummern bestätigen'));
    const dialog = openDialog();
    expect(dialog.querySelectorAll('tbody tr')).toHaveLength(2);
    expect(field(dialog, 'Nächste Nummer für K1 im Jahr 2026').value).toBe('4');
  });

  it('without finanzen.abschliessen only the hint who may confirm', async () => {
    const server = new FakeServer();
    server.rights = [RIGHT_READ, RIGHT_BOOK];
    server.lock();
    const app = await renderApp();
    await until(() => app.text().includes('Daten aus einer Sicherung zurückgespielt'));
    expect(app.text()).toContain('Bestätigen darf, wer das Recht „Geschäftsjahr abschließen“ hat – meist die Funktion „Kassenwart“.');
    expect(queryButton(app.container, 'Nächste Belegnummern bestätigen')).toBeUndefined();
    expect(button(app.container, 'Was heißt das?').getAttribute('href')).toBe('https://verein.example/hilfe/finanzen#wiederherstellung');
  });

  it('a key that is not ok is a hint only', async () => {
    const server = new FakeServer();
    server.settings.key_state = 'key_changed';
    const app = await openBook();
    await until(() => app.text().includes('Die Schlüsseldatei dieser VereinOS-Installation'));
    await fillSimple(app.container);
    expect(button(app.container, 'Buchen').hasAttribute('disabled')).toBe(false);
  });
});
