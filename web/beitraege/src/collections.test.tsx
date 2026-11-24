import { act } from 'react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { fillCollect } from './test/data';
import { FakeServer } from './test/fake-server';
import { button, click, field, flush, queryButton, renderApp, type, until } from './test/helpers';
import { setWide } from './test/setup';
import { RIGHT_COLLECT, RIGHT_READ } from './types';

const plain = (s: string) => s.replace(/\s/g, ' ');
const RESTORED = '2026-11-20T03:00:00.123456789Z';

function dialog(root: ParentNode = document): HTMLElement {
  const d = root.querySelector<HTMLElement>('dialog[open]');
  if (!d) throw new Error('no open dialog');
  return d;
}

function collector(): FakeServer {
  const server = new FakeServer();
  server.rights = [RIGHT_READ, RIGHT_COLLECT];
  fillCollect(server);
  return server;
}

function statusText(root: ParentNode): string {
  return plain([...root.querySelectorAll('[role="status"]')].map((e) => e.textContent).join(' | '));
}

describe('collections list', () => {
  for (const wide of [false, true]) {
    it(`lists the runs with state, day, count, sum and the masked account (${wide ? 'table' : 'cards'})`, async () => {
      setWide(wide);
      collector();
      const app = await renderApp({ path: '/collections' });
      await until(() => app.text().includes('26.11.2026'));
      const text = plain(app.text());
      expect(text).toContain('angelegt');
      expect(text).toContain('240,00 €');
      expect(text).toContain('••••2051');
      expect(app.container.querySelector('a[href="/collection?id=coll-1"]')).not.toBeNull();
      expect(button(app.container, 'Neuer Einzug').getAttribute('href')).toBe('/collections/new');
    });
  }
});

describe('new collection', () => {
  it('previews the earliest day with count, sum, account, debits and skipped charges', async () => {
    const server = collector();
    const app = await renderApp({ path: '/collections/new' });
    await until(() => app.text().includes('Vorschau für den 26.11.2026'));
    expect(server.callsTo('GET', /preview/)[0]!.path).toBe('/api/collections/preview');
    expect(field(app.container, 'Ausführungstag').value).toBe('2026-11-26');
    const text = plain(app.text());
    expect(text).toContain('Lastschriften1Summe240,00 €VereinskontoDE02 •••• 2051');
    expect(text).toContain('TSV-1 (••••3000), 2 Posten');
    expect(text).toContain('Übersprungen: 2 Posten');
    expect(text).toContain('Clara Ceder, Erwachsene 2026: 120,00 € offen');
    expect(text).toContain('Zahlt per Lastschrift, aber ohne Mandat.');
    expect(text).toContain('Das Guthaben des Zahlers deckt den Betrag.');
  });

  it('loads the preview of another day; a day out of bounds or no bank day stays at the field', async () => {
    const server = collector();
    server.badDays = ['2026-12-25'];
    const app = await renderApp({ path: '/collections/new' });
    await until(() => app.text().includes('Vorschau für den 26.11.2026'));
    await type(field(app.container, 'Ausführungstag'), '2026-12-01');
    await until(() => app.text().includes('Vorschau für den 01.12.2026'));
    expect(server.callsTo('GET', '/api/collections/preview?date=2026-12-01')).toHaveLength(1);

    const calls = server.callsTo('GET', /preview/).length;
    await type(field(app.container, 'Ausführungstag'), '2026-11-25');
    await flush();
    expect(server.callsTo('GET', /preview/)).toHaveLength(calls);
    expect(field(app.container, 'Ausführungstag').getAttribute('aria-invalid')).toBe('true');
    expect(plain(app.text())).toContain('Wähle einen Tag vom 26.11.2026 bis 23.11.2027.');

    await type(field(app.container, 'Ausführungstag'), '2026-12-25');
    await until(() => app.text().includes('An diesem Tag geht kein Einzug'));
    expect(field(app.container, 'Ausführungstag').getAttribute('aria-invalid')).toBe('true');
    expect(app.text()).not.toContain('Einzug anlegen');
  });

  it('creates after a confirmation naming day, count and sum, once, and opens the run', async () => {
    const server = collector();
    const app = await renderApp({ path: '/collections/new' });
    await until(() => !!queryButton(app.container, 'Einzug anlegen …'));
    await click(button(app.container, 'Einzug anlegen …'));
    expect(plain(dialog(app.container).textContent ?? '')).toContain('Einzug zum 26.11.2026 anlegen: 1 Lastschrift, 240,00 €. Danach stecken die Posten im Einzug');
    expect(server.callsTo('POST', '/api/collections')).toHaveLength(0);
    const yes = button(dialog(app.container), 'Anlegen');
    await act(async () => {
      yes.click();
      yes.click();
    });
    await until(() => app.path().startsWith('/collection?id='));
    expect(server.callsTo('POST', '/api/collections').map((c) => c.body)).toEqual([{ collection_date: '2026-11-26' }]);
    await until(() => app.text().includes('Der Einzug ist angelegt.'));
  });

  it('with a creditor change waits for the box and sends exactly changed_at; creditor_unconfirmed loads anew with the box empty', async () => {
    const server = collector();
    server.collectionPreview!.creditor_change = { iban_masked: 'DE02 •••• 2051', changed_at: '2026-11-22T08:30:00.5Z', changed: true };
    const app = await renderApp({ path: '/collections/new' });
    await until(() => app.text().includes('Gläubiger geändert'));
    const create = button(app.container, 'Einzug anlegen …');
    expect(create.hasAttribute('disabled')).toBe(true);
    const box = () => app.container.querySelector<HTMLInputElement>('section input[type="checkbox"]')!;
    await click(box());
    expect(button(app.container, 'Einzug anlegen …').hasAttribute('disabled')).toBe(false);

    server.failNext('POST', /^\/api\/collections$/, 409, 'creditor_unconfirmed');
    const previews = server.callsTo('GET', /preview/).length;
    await click(button(app.container, 'Einzug anlegen …'));
    await click(button(dialog(app.container), 'Anlegen'));
    await until(() => app.text().includes('seit der Vorschau geändert'));
    await until(() => server.callsTo('GET', /preview/).length > previews);
    await flush();
    expect(box().checked).toBe(false);
    expect(button(app.container, 'Einzug anlegen …').hasAttribute('disabled')).toBe(true);

    await click(box());
    await click(button(app.container, 'Einzug anlegen …'));
    await click(button(dialog(app.container), 'Anlegen'));
    await until(() => app.path().startsWith('/collection?id='));
    expect(server.callsTo('POST', '/api/collections').map((c) => c.body)).toEqual([
      { collection_date: '2026-11-26', creditor_confirmed_at: '2026-11-22T08:30:00.5Z' },
      { collection_date: '2026-11-26', creditor_confirmed_at: '2026-11-22T08:30:00.5Z' },
    ]);
  });
});

describe('collection page', () => {
  let clicked: { href: string; download: string }[];
  let revoked: string[];
  beforeEach(() => {
    clicked = [];
    revoked = [];
    URL.createObjectURL = vi.fn(() => 'blob:https://beitraege.example/file');
    URL.revokeObjectURL = vi.fn((u: string) => void revoked.push(u));
    vi.spyOn(HTMLAnchorElement.prototype, 'click').mockImplementation(function (this: HTMLAnchorElement) {
      clicked.push({ href: this.href, download: this.download });
    });
  });
  afterEach(() => vi.restoreAllMocks());

  it('shows head, checksum with its text and the debits', async () => {
    collector();
    const app = await renderApp({ path: '/collection?id=coll-1' });
    await until(() => app.text().includes('9f86d081884c'));
    const text = plain(app.text());
    expect(app.container.querySelector('h1')?.textContent).toBe('Einzug zum 26.11.2026');
    expect(text).toContain('Vergleiche diese Prüfsumme mit der Upload-Bestätigung deiner Bank');
    expect(text).toContain('TSV-1 (••••3000)240,00 €');
  });

  it('downloads only after the yes, as lastschrift-<day>.xml, frees the URL and names the checksum', async () => {
    const server = collector();
    const app = await renderApp({ path: '/collection?id=coll-1' });
    await until(() => !!queryButton(app.container, 'Datei herunterladen'));
    await click(button(app.container, 'Datei herunterladen'));
    expect(dialog(app.container).textContent).toContain('protokolliert');
    expect(server.callsTo('POST', /file/)).toHaveLength(0);
    await click(button(dialog(app.container), 'Herunterladen'));
    await until(() => clicked.length === 1);
    expect(server.callsTo('POST', '/api/collections/coll-1/file').map((c) => c.body)).toEqual([{ confirm: true }]);
    expect(clicked[0]).toEqual({ href: 'blob:https://beitraege.example/file', download: 'lastschrift-2026-11-26.xml' });
    await until(() => revoked.length === 1);
    expect(document.querySelector('a[download]')).toBeNull();
    await until(() => statusText(app.container).includes('lastschrift-2026-11-26.xml'));
    expect(statusText(app.container)).toContain('Prüfsumme beginnt mit 9f86d081884c. Vergleiche diese Prüfsumme');
    expect(statusText(app.container)).toContain('Lösche die Datei nach dem Hochladen.');
  });

  it('explains file_changed', async () => {
    const server = collector();
    server.failNext('POST', /\/file$/, 409, 'file_changed');
    const app = await renderApp({ path: '/collection?id=coll-1' });
    await until(() => !!queryButton(app.container, 'Datei herunterladen'));
    await click(button(app.container, 'Datei herunterladen'));
    await click(button(dialog(app.container), 'Herunterladen'));
    await until(() => statusText(app.container).includes('Verwirf diesen Einzug und lege einen neuen an.'));
    expect(clicked).toEqual([]);
  });

  it('"Bei der Bank eingereicht" names what follows and sends {to} once; then the buttons are gone', async () => {
    const server = collector();
    const app = await renderApp({ path: '/collection?id=coll-1' });
    await until(() => !!queryButton(app.container, 'Bei der Bank eingereicht'));
    await click(button(app.container, 'Bei der Bank eingereicht'));
    expect(plain(dialog(app.container).textContent ?? '')).toContain('Danach lässt sich die Datei nicht mehr herunterladen und der Einzug nicht mehr verwerfen.');
    const yes = button(dialog(app.container), 'Eingereicht');
    await act(async () => {
      yes.click();
      yes.click();
    });
    await until(() => app.text().includes('als eingereicht vermerkt'));
    expect(server.callsTo('POST', '/api/collections/coll-1/state').map((c) => c.body)).toEqual([{ to: 'SUBMITTED' }]);
    await until(() => app.text().includes('eingereicht') && !queryButton(app.container, 'Verwerfen'));
    expect(queryButton(app.container, 'Datei herunterladen')).toBeUndefined();
  });

  it('"Verwerfen" says the charges are open again', async () => {
    const server = collector();
    const app = await renderApp({ path: '/collection?id=coll-1' });
    await until(() => !!queryButton(app.container, 'Verwerfen'));
    await click(button(app.container, 'Verwerfen'));
    expect(plain(dialog(app.container).textContent ?? '')).toContain('Die Posten sind danach wieder offen');
    await click(button(dialog(app.container), 'Abbrechen'));
    expect(server.callsTo('POST', /state/)).toHaveLength(0);
    await click(button(app.container, 'Verwerfen'));
    await click(button(dialog(app.container), 'Verwerfen'));
    await until(() => app.text().includes('verworfen; die Posten'));
    expect(server.callsTo('POST', /state/).map((c) => c.body)).toEqual([{ to: 'DISCARDED' }]);
  });

  it('after invalid_transition loads anew', async () => {
    const server = collector();
    const app = await renderApp({ path: '/collection?id=coll-1' });
    await until(() => !!queryButton(app.container, 'Verwerfen'));
    server.collections[0]!.state = 'SUBMITTED';
    await click(button(app.container, 'Verwerfen'));
    await click(button(dialog(app.container), 'Verwerfen'));
    await until(() => statusText(app.container).includes('in einem anderen Zustand'));
    await until(() => !queryButton(app.container, 'Verwerfen'));
  });

  for (const [state, label] of [
    ['SUBMITTED', 'eingereicht'],
    ['BOOKED', 'gebucht'],
    ['REJECTED', 'zurückgewiesen'],
    ['DISCARDED', 'verworfen'],
  ] as const) {
    it(`shows no buttons of a created run for a run in ${state}`, async () => {
      const server = collector();
      server.collections[0]!.state = state;
      const app = await renderApp({ path: '/collection?id=coll-1' });
      await until(() => app.text().includes(label));
      for (const name of ['Datei herunterladen', 'Bei der Bank eingereicht', 'Verwerfen']) expect(queryButton(app.container, name)).toBeUndefined();
    });
  }
});

describe('closing a submitted run', () => {
  const BOOK = 'Als gebucht vermerken';
  const REJECT = 'Von der Bank zurückgewiesen';

  /** A collector with coll-1 submitted; due: today is its collection day. */
  function submitted({ due = true } = {}): FakeServer {
    const server = collector();
    server.collections[0]!.state = 'SUBMITTED';
    if (due) server.today = '2026-11-26';
    return server;
  }

  const disabled = (el: HTMLElement) => el.hasAttribute('disabled');
  const terms = (root: ParentNode) => [...root.querySelectorAll('dt')].map((e) => e.textContent);

  for (const state of ['CREATED', 'BOOKED', 'REJECTED', 'DISCARDED'] as const) {
    it(`offers neither booking nor rejecting for a run in ${state}`, async () => {
      const server = submitted();
      server.collections[0]!.state = state;
      const app = await renderApp({ path: '/collection?id=coll-1' });
      await until(() => app.text().includes('9f86d081884c'));
      expect(queryButton(app.container, BOOK)).toBeUndefined();
      expect(queryButton(app.container, REJECT)).toBeUndefined();
    });
  }

  it('books only after the question naming day, count, sum and what follows, once; "Abbrechen" sends nothing', async () => {
    const server = submitted();
    const app = await renderApp({ path: '/collection?id=coll-1' });
    await until(() => !!queryButton(app.container, BOOK));
    expect(terms(app.container)).not.toContain('Gebucht');
    await click(button(app.container, BOOK));
    const text = plain(dialog(app.container).textContent ?? '');
    expect(text).toContain('Hat die Bank den Einzug zum 26.11.2026 (1 Lastschrift, 240,00 €) abgebucht?');
    expect(text).toContain('je Posten eine Zahlung „Lastschrift“');
    expect(text).toContain('Zurückweisen lässt sich der Einzug danach nicht mehr.');
    expect(dialog(app.container).querySelector('a[target="_blank"]')?.getAttribute('href')).toBe('https://verein.example/hilfe/beitraege-einzug#buchen');
    await click(button(dialog(app.container), 'Abbrechen'));
    expect(server.callsTo('POST', /state/)).toHaveLength(0);

    await click(button(app.container, BOOK));
    const yes = button(dialog(app.container), 'Gebucht');
    await act(async () => {
      yes.click();
      yes.click();
    });
    await until(() => statusText(app.container).includes('als gebucht vermerkt'));
    expect(server.callsTo('POST', '/api/collections/coll-1/state').map((c) => c.body)).toEqual([{ to: 'BOOKED' }]);
    await until(() => terms(app.container).includes('Gebucht'));
    expect(plain(app.text())).toContain('Gebucht240,00 €');
    expect(queryButton(app.container, BOOK)).toBeUndefined();
    expect(queryButton(app.container, REJECT)).toBeUndefined();
  });

  it('before the collection day booking is off and names the day; rejecting is not', async () => {
    const server = submitted({ due: false });
    const app = await renderApp({ path: '/collection?id=coll-1' });
    await until(() => !!queryButton(app.container, BOOK));
    const book = button(app.container, BOOK);
    expect(disabled(book)).toBe(true);
    const hint = document.getElementById(book.getAttribute('aria-describedby') ?? '');
    expect(hint?.textContent).toBe('Ab 26.11.2026 möglich');
    expect(disabled(button(app.container, REJECT))).toBe(false);
    await click(book);
    expect(app.container.querySelector('dialog[open]')).toBeNull();
    expect(server.callsTo('POST', /state/)).toHaveLength(0);
  });

  for (const [language, want] of [
    ['de', 'erst ab dem Ausführungstag'],
    ['en', 'only from its collection day on'],
  ] as const) {
    it(`not_due has a text of its own (${language})`, async () => {
      const server = submitted();
      server.failNext('POST', /\/state$/, 409, 'not_due');
      const app = await renderApp({ path: '/collection?id=coll-1', language });
      const [book, confirm] = language === 'de' ? [BOOK, 'Gebucht'] : ['Note as booked', 'Booked'];
      await until(() => !!queryButton(app.container, book));
      await click(button(app.container, book));
      await click(button(dialog(app.container), confirm));
      await until(() => statusText(app.container).includes(want));
    });
  }

  it('rejects only with the box, sends statement_checked once, then says the charges are open again', async () => {
    const server = submitted({ due: false });
    const app = await renderApp({ path: '/collection?id=coll-1' });
    await until(() => !!queryButton(app.container, REJECT));
    await click(button(app.container, REJECT));
    const d = dialog(app.container);
    const text = plain(d.textContent ?? '');
    expect(text).toContain('Die Bank hat den Einzug zum 26.11.2026 (1 Lastschrift, 240,00 €) nicht ausgeführt?');
    expect(text).toContain('Dann entsteht keine Zahlung, und die Posten sind wieder offen');
    expect(text).toContain('Das lässt sich nicht rückgängig machen.');
    expect(d.querySelector('a[target="_blank"]')?.getAttribute('href')).toBe('https://verein.example/hilfe/beitraege-einzug#zurueckweisen');
    const box = d.querySelector<HTMLInputElement>('input[type="checkbox"]')!;
    expect(document.activeElement).toBe(box);
    expect(box.closest('label')?.textContent).toBe('Kontoauszug geprüft: nichts abgebucht');
    expect(disabled(button(d, 'Zurückweisen'))).toBe(true);
    await click(button(d, 'Zurückweisen'));
    expect(server.callsTo('POST', /state/)).toHaveLength(0);

    await click(box);
    const yes = button(d, 'Zurückweisen');
    expect(disabled(yes)).toBe(false);
    await act(async () => {
      yes.click();
      yes.click();
    });
    await until(() => statusText(app.container).includes('als zurückgewiesen vermerkt'));
    expect(server.callsTo('POST', '/api/collections/coll-1/state').map((c) => c.body)).toEqual([{ to: 'REJECTED', statement_checked: true }]);
    await until(() => app.text().includes('Die Bank hat diesen Einzug zurückgewiesen. Die Posten sind wieder offen'));
    expect(queryButton(app.container, REJECT)).toBeUndefined();
  });

  it('"Abbrechen" in the rejection sends nothing', async () => {
    const server = submitted();
    const app = await renderApp({ path: '/collection?id=coll-1' });
    await until(() => !!queryButton(app.container, REJECT));
    await click(button(app.container, REJECT));
    await click(dialog(app.container).querySelector('input[type="checkbox"]'));
    await click(button(dialog(app.container), 'Abbrechen'));
    expect(app.container.querySelector('dialog[open]')).toBeNull();
    expect(server.callsTo('POST', /state/)).toHaveLength(0);
  });

  it('while a restore is unconfirmed both are off and point at the banner; after "Bestätigen" they are free', async () => {
    const server = submitted();
    server.settings.restore = { restored_at: RESTORED, acknowledged_at: null, locked: true };
    const app = await renderApp({ path: '/collection?id=coll-1' });
    await until(() => app.text().includes('Einzüge ruhen') && !!queryButton(app.container, BOOK));
    expect(disabled(button(app.container, BOOK))).toBe(true);
    expect(disabled(button(app.container, REJECT))).toBe(true);
    expect(app.text()).toContain('Buchen und Zurückweisen ruhen, bis die Wiederherstellung im Banner oben bestätigt ist.');
    expect(app.container.querySelector('a[href="https://verein.example/hilfe/beitraege-einzug#wiederherstellung"]')?.textContent).toBe('Hilfe zur Wiederherstellung');

    await click(button(app.container, 'Bestätigen'));
    await click(dialog(app.container).querySelector('input[type="checkbox"]'));
    await click(button(dialog(app.container), 'Bestätigen'));
    await until(() => !app.text().includes('Einzüge ruhen'));
    expect(disabled(button(app.container, BOOK))).toBe(false);
    expect(disabled(button(app.container, REJECT))).toBe(false);
    expect(app.text()).not.toContain('Buchen und Zurückweisen ruhen');
  });

  it('restore_unconfirmed names the banner and shows it', async () => {
    const server = submitted();
    const app = await renderApp({ path: '/collection?id=coll-1' });
    await until(() => !!queryButton(app.container, BOOK));
    server.settings.restore = { restored_at: RESTORED, acknowledged_at: null, locked: true };
    await click(button(app.container, BOOK));
    await click(button(dialog(app.container), 'Gebucht'));
    await until(() => statusText(app.container).includes('Sieh dir das Banner oben an.'));
    await until(() => app.text().includes('Einzüge ruhen'));
    expect(disabled(button(app.container, BOOK))).toBe(true);
  });

  it('after invalid_transition loads anew', async () => {
    const server = submitted();
    const app = await renderApp({ path: '/collection?id=coll-1' });
    await until(() => !!queryButton(app.container, REJECT));
    server.collections[0]!.state = 'BOOKED';
    server.collections[0]!.booked_cents = 24000;
    await click(button(app.container, REJECT));
    await click(dialog(app.container).querySelector('input[type="checkbox"]'));
    await click(button(dialog(app.container), 'Zurückweisen'));
    await until(() => statusText(app.container).includes('in einem anderen Zustand'));
    await until(() => !queryButton(app.container, REJECT));
    expect(terms(app.container)).toContain('Gebucht');
  });

  it('a booked amount other than the total gets a hint for the audit', async () => {
    const server = submitted();
    server.collections[0]!.state = 'BOOKED';
    server.collections[0]!.booked_cents = 20000;
    const app = await renderApp({ path: '/collection?id=coll-1' });
    await until(() => terms(app.container).includes('Gebucht'));
    expect(plain(app.text())).toContain('Gebucht200,00 €');
    expect(app.text()).toContain('Der gebuchte Betrag weicht von der Summe ab.');
  });

  it('the booked amount equal to the total has no hint', async () => {
    const server = submitted();
    server.collections[0]!.state = 'BOOKED';
    server.collections[0]!.booked_cents = 24000;
    const app = await renderApp({ path: '/collection?id=coll-1' });
    await until(() => terms(app.container).includes('Gebucht'));
    expect(app.text()).not.toContain('weicht von der Summe ab');
  });

  for (const state of ['CREATED', 'SUBMITTED', 'REJECTED', 'DISCARDED'] as const) {
    it(`shows no booked amount for a run in ${state}`, async () => {
      const server = submitted();
      server.collections[0]!.state = state;
      server.collections[0]!.booked_cents = 0;
      const app = await renderApp({ path: '/collection?id=coll-1' });
      await until(() => app.text().includes('9f86d081884c'));
      expect(terms(app.container)).not.toContain('Gebucht');
      expect(app.text().includes('Posten sind wieder offen und kommen in den nächsten Einzug')).toBe(state === 'REJECTED');
    });
  }
});

describe('restore lock', () => {
  function locked(): FakeServer {
    const server = collector();
    server.settings.restore = { restored_at: RESTORED, acknowledged_at: null, locked: true };
    return server;
  }

  it('shows the banner on both pages of the collection', async () => {
    locked();
    for (const path of ['/collections', '/collections/new', '/collection?id=coll-1']) {
      const app = await renderApp({ path });
      await until(() => app.text().includes('Einzüge ruhen nach einer Wiederherstellung'));
      expect(app.text()).toContain('20.11.2026');
    }
  });

  it('confirms only with the box, sends restored_at unchanged, then the banner is gone', async () => {
    const server = locked();
    const app = await renderApp({ path: '/collections' });
    await until(() => !!queryButton(app.container, 'Bestätigen'));
    await click(button(app.container, 'Bestätigen'));
    const d = dialog(app.container);
    const send = button(d, 'Bestätigen');
    expect(send.hasAttribute('disabled')).toBe(true);
    await click(d.querySelector('input[type="checkbox"]'));
    expect(d.textContent).toContain('Läufe seit 20.11.2026');
    await click(button(d, 'Bestätigen'));
    await until(() => !app.text().includes('Einzüge ruhen'));
    expect(server.callsTo('POST', '/api/collections/restore-ack').map((c) => c.body)).toEqual([{ restored_at: RESTORED }]);
  });

  it('restore_unconfirmed at a step names the banner', async () => {
    const server = locked();
    const app = await renderApp({ path: '/collection?id=coll-1' });
    await until(() => !!queryButton(app.container, 'Datei herunterladen'));
    await click(button(app.container, 'Datei herunterladen'));
    await click(button(dialog(app.container), 'Herunterladen'));
    await until(() => statusText(app.container).includes('Sieh dir das Banner oben an.'));
    expect(server.callsTo('POST', /file/)).toHaveLength(1);
  });
});
