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
    expect(text).toContain('Folgen: Je Posten entsteht eine Zahlung „Lastschrift“.');
    expect(text).toContain('Zurückweisen geht danach nicht mehr.');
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
    expect(text).toContain('Hat die Bank den Einzug zum 26.11.2026 (1 Lastschrift, 240,00 €) nicht ausgeführt?');
    expect(text).toContain('Folgen: Es entsteht keine Zahlung. Die Posten sind wieder offen');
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

describe('return of a booked item', () => {
  const OPEN = 'Rücklastschrift erfassen für TSV-1';
  const FEE_HINT =
    'Nur die Gebühr eintragen, die die Bank dem Verein für diese Rücklastschrift tatsächlich belastet hat (laut Kontoauszug). Eine Pauschale oder Bearbeitungsgebühr darf nur verlangt werden, wenn Satzung oder Beitragsordnung sie vorsehen.';
  const FEE_ACTUAL = 'Gebühr laut Kontoauszug, keine Pauschale';

  /** coll-1 booked on 26.11.2026, today 03.12.2026; TSV-2 came back already. */
  function booked(): FakeServer {
    const server = collector();
    const c = server.collections[0]!;
    c.state = 'BOOKED';
    c.booked_cents = 24000;
    c.items!.push({ id: 'item-2', mandate_reference: 'TSV-2', iban: '••••4000', amount_cents: 1000, members: ['m-clara'], returned: { returned_on: '2026-11-30', reason: 'MS02' } });
    server.today = '2026-12-03';
    return server;
  }

  async function openReturn(server: FakeServer, language: 'de' | 'en' = 'de') {
    const app = await renderApp({ path: '/collection?id=coll-1', language });
    const name = language === 'de' ? OPEN : 'Record return for TSV-1';
    await until(() => !!queryButton(app.container, name));
    await click(button(app.container, name));
    void server;
    return { app, d: dialog(app.container) };
  }

  const returns = (server: FakeServer) => server.callsTo('POST', /\/return$/);

  it('offers the step only at items not returned; a returned one names day, code and short text', async () => {
    booked();
    const app = await renderApp({ path: '/collection?id=coll-1' });
    await until(() => !!queryButton(app.container, OPEN));
    expect(queryButton(app.container, 'Rücklastschrift erfassen für TSV-2')).toBeUndefined();
    expect(plain(app.text())).toContain('Zurückgebucht am 30.11.2026 (MS02 – Widerspruch des Zahlers)');
    expect(app.text()).toContain('Kam eine Lastschrift zurück, erfasse das unten an ihrer Zeile');
  });

  for (const state of ['CREATED', 'SUBMITTED', 'REJECTED', 'DISCARDED'] as const) {
    it(`offers no return for a run in ${state}`, async () => {
      const server = booked();
      server.collections[0]!.state = state;
      const app = await renderApp({ path: '/collection?id=coll-1' });
      await until(() => app.text().includes('9f86d081884c'));
      expect(queryButton(app.container, OPEN)).toBeUndefined();
    });
  }

  it('sends day and code once, without a fee, then the line shows the return; "Abbrechen" sends nothing', async () => {
    const server = booked();
    const { app, d } = await openReturn(server);
    expect(document.activeElement).toBe(field(d, 'Tag der Rücklastschrift'));
    expect(field(d, 'Tag der Rücklastschrift').value).toBe('2026-12-03');
    await click(button(d, 'Abbrechen'));
    expect(app.container.querySelector('dialog[open]')).toBeNull();
    expect(returns(server)).toHaveLength(0);

    await click(button(app.container, OPEN));
    const d2 = dialog(app.container);
    await type(field<HTMLSelectElement>(d2, 'Grund laut Bank'), 'AM04');
    expect(d2.textContent).toContain('Beim nächsten Einzug kannst du die Posten anhaken');
    const yes = button(d2, 'Buchen');
    await act(async () => {
      yes.click();
      yes.click();
    });
    await until(() => statusText(app.container).includes('Die Rücklastschrift ist gebucht'));
    expect(returns(server).map((c) => [c.path, c.body])).toEqual([['/api/collection-items/item-1/return', { returned_on: '2026-12-03', reason: 'AM04' }]]);
    await until(() => plain(app.text()).includes('Zurückgebucht am 03.12.2026 (AM04 – Konto nicht gedeckt)'));
    expect(queryButton(app.container, OPEN)).toBeUndefined();
  });

  it('refuses a day before the collection day or after today at the field', async () => {
    const server = booked();
    const { d } = await openReturn(server);
    await type(field<HTMLSelectElement>(d, 'Grund laut Bank'), 'AC06');
    for (const day of ['2026-11-25', '2026-12-04']) {
      await type(field(d, 'Tag der Rücklastschrift'), day);
      await click(button(d, 'Buchen'));
      expect(field(d, 'Tag der Rücklastschrift').getAttribute('aria-invalid')).toBe('true');
      expect(plain(d.textContent ?? '')).toContain('Wähle einen Tag vom 26.11.2026 bis 03.12.2026.');
    }
    expect(returns(server)).toHaveLength(0);
  });

  it('needs a reason', async () => {
    const server = booked();
    const { d } = await openReturn(server);
    await click(button(d, 'Buchen'));
    expect(field<HTMLSelectElement>(d, 'Grund laut Bank').getAttribute('aria-invalid')).toBe('true');
    expect(returns(server)).toHaveLength(0);
  });

  for (const code of ['MD01', 'AC04'] as const) {
    it(`${code} warns that the mandate becomes invalid, with symbol and text`, async () => {
      const server = booked();
      const { d } = await openReturn(server);
      await type(field<HTMLSelectElement>(d, 'Grund laut Bank'), code);
      const note = d.querySelector('[role="note"]');
      expect(note?.textContent).toContain('Mandat wird ungültig');
      expect(note?.querySelector('svg')).not.toBeNull();
      expect(!!d.querySelector('fieldset')).toBe(code === 'AC04');
    });
  }

  it('MD01 hides the fee, says why and never sends fee_cents', async () => {
    const server = booked();
    const { app, d } = await openReturn(server);
    await type(field<HTMLSelectElement>(d, 'Grund laut Bank'), 'MD06');
    await type(field(d, 'Gebühr der Bank'), '3,50');
    await type(field<HTMLSelectElement>(d, 'Grund laut Bank'), 'MD01');
    expect(() => field(d, 'Gebühr der Bank')).toThrow();
    expect(d.textContent).toContain('Bei MD01 (kein gültiges Mandat) liegt der Fehler beim Verein');
    await click(button(d, 'Buchen'));
    await until(() => statusText(app.container).includes('Die Rücklastschrift ist gebucht'));
    expect(returns(server).map((c) => c.body)).toEqual([{ returned_on: '2026-12-03', reason: 'MD01' }]);
  });

  for (const [language, hint, actual] of [
    ['de', FEE_HINT, FEE_ACTUAL],
    [
      'en',
      'Only enter the fee the bank actually charged the club for this return (as shown on the bank statement). A flat or handling fee may only be charged if the statutes or fee regulations provide for it.',
      'Fee as on the bank statement, not a flat rate',
    ],
  ] as const) {
    it(`shows the fee hint and the box of R8 word for word (${language})`, async () => {
      const server = booked();
      const { d } = await openReturn(server, language);
      await type(field<HTMLSelectElement>(d, language === 'de' ? 'Grund laut Bank' : 'Reason given by the bank'), 'MD06');
      expect(d.textContent).toContain(hint);
      expect(d.querySelector('input[type="checkbox"]')?.closest('label')?.textContent).toBe(actual);
    });
  }

  it('with an amount the box is needed, one of two members of the item must be chosen; then fee_cents, fee_actual and fee_member go out', async () => {
    const server = booked();
    const { app, d } = await openReturn(server);
    await type(field<HTMLSelectElement>(d, 'Grund laut Bank'), 'MD06');
    await type(field(d, 'Gebühr der Bank'), '3,50');
    const send = () => button(d, 'Buchen');
    expect(send().hasAttribute('disabled')).toBe(true);
    const reason = document.getElementById(send().getAttribute('aria-describedby') ?? '');
    expect(reason?.textContent).toContain('Setze das Häkchen „Gebühr laut Kontoauszug, keine Pauschale“');
    await click(field(d, FEE_ACTUAL));
    expect(send().hasAttribute('disabled')).toBe(true);
    expect(document.getElementById(send().getAttribute('aria-describedby') ?? '')?.textContent).toBe('Wähle, wer die Gebühr trägt.');
    expect(d.querySelectorAll('input[type="radio"]')).toHaveLength(2);
    await click(field(d, 'Bernd Birke'));
    expect(send().hasAttribute('disabled')).toBe(false);

    await type(field(d, 'Gebühr der Bank'), '50,01');
    await click(send());
    expect(field(d, 'Gebühr der Bank').getAttribute('aria-invalid')).toBe('true');
    expect(plain(d.textContent ?? '')).toContain('Gib einen Betrag von 0,01 € bis 50,00 € ein');
    expect(returns(server)).toHaveLength(0);

    await type(field(d, 'Gebühr der Bank'), '3,50');
    await click(send());
    await until(() => statusText(app.container).includes('Die Bankgebühr steht als eigener Posten'));
    expect(returns(server).map((c) => c.body)).toEqual([{ returned_on: '2026-12-03', reason: 'MD06', fee_cents: 350, fee_actual: true, fee_member: 'm-bernd' }]);
  });

  it('with one member in the item asks nobody and charges that member, whoever pays through the mandate today', async () => {
    const server = booked();
    server.collections[0]!.items![0]!.members = ['m-anna'];
    server.mandates[0]!.payers = ['m-clara'];
    const { app, d } = await openReturn(server);
    await type(field<HTMLSelectElement>(d, 'Grund laut Bank'), 'AM04');
    await type(field(d, 'Gebühr der Bank'), '4');
    await click(field(d, FEE_ACTUAL));
    await until(() => (d.textContent ?? '').includes('Die Gebühr trägt Anna Ahorn.'));
    expect(d.querySelectorAll('input[type="radio"], select:not(:first-of-type)')).toHaveLength(0);
    await click(button(d, 'Buchen'));
    await until(() => returns(server).length === 1);
    expect(returns(server)[0]!.body).toEqual({ returned_on: '2026-12-03', reason: 'AM04', fee_cents: 400, fee_actual: true, fee_member: 'm-anna' });
    await until(() => statusText(app.container).includes('Die Rücklastschrift ist gebucht'));
  });

  for (const [label, payers] of [
    ['no payers', []],
    ['other payers', ['m-clara']],
  ] as const) {
    it(`offers the members of the item when the mandate has ${label} today`, async () => {
      const server = booked();
      server.mandates[0]!.payers = [...payers];
      const { d } = await openReturn(server);
      await type(field<HTMLSelectElement>(d, 'Grund laut Bank'), 'AM04');
      await type(field(d, 'Gebühr der Bank'), '4');
      await click(field(d, FEE_ACTUAL));
      const radios = [...d.querySelectorAll<HTMLInputElement>('input[type="radio"]')];
      expect(radios.map((r) => r.closest('label')?.textContent)).toEqual(['Anna Ahorn', 'Bernd Birke']);
      expect(d.querySelectorAll('select')).toHaveLength(1);
      expect(button(d, 'Buchen').hasAttribute('disabled')).toBe(true);
      await click(field(d, 'Anna Ahorn'));
      await click(button(d, 'Buchen'));
      await until(() => returns(server).length === 1);
      expect(returns(server)[0]!.body).toEqual({ returned_on: '2026-12-03', reason: 'AM04', fee_cents: 400, fee_actual: true, fee_member: 'm-anna' });
    });
  }

  it('books the fee without the mandates: the dialog never asks for them, even when they fail', async () => {
    const server = booked();
    for (let i = 0; i < 3; i++) server.failNext('GET', /\/api\/mandates/, 500);
    const { app, d } = await openReturn(server);
    await type(field<HTMLSelectElement>(d, 'Grund laut Bank'), 'MS02');
    await type(field(d, 'Gebühr der Bank'), '2,50');
    await click(field(d, FEE_ACTUAL));
    await click(field(d, 'Bernd Birke'));
    await click(button(d, 'Buchen'));
    await until(() => statusText(app.container).includes('Die Bankgebühr steht als eigener Posten'));
    expect(returns(server)[0]!.body).toEqual({ returned_on: '2026-12-03', reason: 'MS02', fee_cents: 250, fee_actual: true, fee_member: 'm-bernd' });
    expect(server.callsTo('GET', /\/api\/mandates/)).toHaveLength(0);
  });

  it('400 invalid with a fee names the member', async () => {
    const server = booked();
    server.itemMembers.set('item-1', ['m-anna']);
    const { d } = await openReturn(server);
    await type(field<HTMLSelectElement>(d, 'Grund laut Bank'), 'AM04');
    await type(field(d, 'Gebühr der Bank'), '4');
    await click(field(d, FEE_ACTUAL));
    await click(field(d, 'Bernd Birke'));
    await click(button(d, 'Buchen'));
    await until(() => (d.textContent ?? '').includes('Dieses Mitglied hatte keinen Posten in dieser Lastschrift.'));
  });

  for (const [code, want] of [
    ['already_returned', 'schon eine Rücklastschrift gebucht'],
    ['return_too_late', 'mehr als 13 Monate nach dem Ausführungstag'],
    ['collection_not_booked', 'nur bei einem gebuchten Einzug'],
  ] as const) {
    it(`409 ${code} has its own text, reloads the run and keeps the dialog open`, async () => {
      const server = booked();
      const { app, d } = await openReturn(server);
      server.failNext('POST', /\/return$/, 409, code);
      const loads = server.callsTo('GET', '/api/collections/coll-1').length;
      await type(field<HTMLSelectElement>(d, 'Grund laut Bank'), 'AC06');
      await click(button(d, 'Buchen'));
      await until(() => (d.textContent ?? '').includes(want));
      await until(() => server.callsTo('GET', '/api/collections/coll-1').length > loads);
      expect(app.container.querySelector('dialog[open]')).toBe(d);
    });
  }

  for (const [code, want] of [
    ['fee_not_confirmed', 'bevor du eine Bankgebühr buchst'],
    ['fee_not_allowed', 'ist keine Bankgebühr erlaubt'],
  ] as const) {
    it(`400 ${code} has its own text`, async () => {
      const server = booked();
      const { d } = await openReturn(server);
      server.failNext('POST', /\/return$/, 400, code);
      await type(field<HTMLSelectElement>(d, 'Grund laut Bank'), 'AC06');
      await click(button(d, 'Buchen'));
      await until(() => (d.textContent ?? '').includes(want));
    });
  }
});

describe('offline dialogs', () => {
  afterEach(() => {
    Object.defineProperty(navigator, 'onLine', { value: true, configurable: true });
  });

  async function offline() {
    await act(async () => {
      Object.defineProperty(navigator, 'onLine', { value: false, configurable: true });
      window.dispatchEvent(new Event('offline'));
    });
  }

  it('the rejection says "Du bist offline" at its locked button', async () => {
    const server = collector();
    server.collections[0]!.state = 'SUBMITTED';
    const app = await renderApp({ path: '/collection?id=coll-1' });
    await until(() => !!queryButton(app.container, 'Von der Bank zurückgewiesen'));
    await click(button(app.container, 'Von der Bank zurückgewiesen'));
    await click(dialog(app.container).querySelector('input[type="checkbox"]'));
    await offline();
    const yes = button(dialog(app.container), 'Zurückweisen');
    expect(yes.hasAttribute('disabled')).toBe(true);
    expect(document.getElementById(yes.getAttribute('aria-describedby') ?? '')?.textContent).toContain('Du bist offline');
  });

  it('the return says "Du bist offline" at its locked button', async () => {
    const server = collector();
    server.collections[0]!.state = 'BOOKED';
    server.today = '2026-12-03';
    const app = await renderApp({ path: '/collection?id=coll-1' });
    await until(() => !!queryButton(app.container, 'Rücklastschrift erfassen für TSV-1'));
    await click(button(app.container, 'Rücklastschrift erfassen für TSV-1'));
    await offline();
    const yes = button(dialog(app.container), 'Buchen');
    expect(yes.hasAttribute('disabled')).toBe(true);
    expect(document.getElementById(yes.getAttribute('aria-describedby') ?? '')?.textContent).toContain('Du bist offline');
  });
});

describe('details of B5-ii', () => {
  it('without the day of today there is no "Ab <Tag> möglich"', async () => {
    const server = collector();
    server.collections[0]!.state = 'SUBMITTED';
    server.today = '';
    const app = await renderApp({ path: '/collection?id=coll-1' });
    await until(() => !!queryButton(app.container, 'Als gebucht vermerken'));
    expect(app.text()).not.toContain('möglich');
  });

  it('while a restore is unconfirmed both buttons are described by the hint', async () => {
    const server = collector();
    server.collections[0]!.state = 'SUBMITTED';
    server.today = '2026-11-26';
    server.settings.restore = { restored_at: RESTORED, acknowledged_at: null, locked: true };
    const app = await renderApp({ path: '/collection?id=coll-1' });
    await until(() => app.text().includes('Buchen und Zurückweisen ruhen'));
    for (const name of ['Als gebucht vermerken', 'Von der Bank zurückgewiesen']) {
      const ids = (button(app.container, name).getAttribute('aria-describedby') ?? '').split(' ');
      expect(ids.map((id) => document.getElementById(id)?.textContent), name).toContain('Buchen und Zurückweisen ruhen, bis die Wiederherstellung im Banner oben bestätigt ist.');
    }
  });

  for (const [state, hint] of [
    ['REJECTED', 'Die Bank hat diesen Einzug zurückgewiesen.'],
    ['BOOKED', 'Der gebuchte Betrag weicht von der Summe ab.'],
  ] as const) {
    it(`the hint of ${state} stands right under the state`, async () => {
      const server = collector();
      server.collections[0]!.state = state;
      server.collections[0]!.booked_cents = 100;
      const app = await renderApp({ path: '/collection?id=coll-1' });
      await until(() => app.text().includes(hint));
      const stateList = app.container.querySelector('section dl')!;
      expect(stateList.textContent).toContain('Zustand');
      expect(stateList.nextElementSibling?.textContent).toContain(hint);
    });
  }
});

describe('new collection with returns and pre-notifications', () => {
  function withReturns(): FakeServer {
    const server = collector();
    server.collectionPreview!.recollect = [{ id: 'item-7', mandate_reference: 'TSV-7', amount_cents: 5000, reason: 'AM04', returned_on: '2026-11-20' }];
    server.collectionPreview!.prenotice_warnings = [];
    return server;
  }
  const box = (root: ParentNode) => {
    const label = [...root.querySelectorAll('label')].find((l) => plain(l.textContent ?? '') === 'TSV-7, 50,00 €, AM04 – Konto nicht gedeckt, zurück am 20.11.2026');
    if (!label) throw new Error('no box of TSV-7');
    return label.querySelector('input')!;
  };

  it('without a tick nothing is recollected: no recollect= and no recollect_item_ids', async () => {
    const server = withReturns();
    const app = await renderApp({ path: '/collections/new' });
    await until(() => app.text().includes('Zurückgebuchte Posten wieder einziehen'));
    expect(box(app.container).checked).toBe(false);
    await click(button(app.container, 'Einzug anlegen …'));
    await click(button(dialog(app.container), 'Anlegen'));
    await until(() => app.path().startsWith('/collection?id='));
    expect(server.calls.filter((c) => c.path.includes('recollect'))).toEqual([]);
    expect(server.callsTo('POST', '/api/collections').map((c) => c.body)).toEqual([{ collection_date: '2026-11-26' }]);
  });

  it('a tick loads the preview with recollect=<id>, count and sum follow, and creating sends exactly that id', async () => {
    const server = withReturns();
    const app = await renderApp({ path: '/collections/new' });
    await until(() => app.text().includes('Zurückgebuchte Posten wieder einziehen'));
    await click(box(app.container));
    await until(() => plain(app.text()).includes('Lastschriften2Summe290,00 €'));
    expect(server.callsTo('GET', '/api/collections/preview?recollect=item-7')).toHaveLength(1);
    expect(box(app.container).checked).toBe(true);
    await click(button(app.container, 'Einzug anlegen …'));
    expect(plain(dialog(app.container).textContent ?? '')).toContain('2 Lastschriften, 290,00 €');
    await click(button(dialog(app.container), 'Anlegen'));
    await until(() => app.path().startsWith('/collection?id='));
    expect(server.callsTo('POST', '/api/collections').map((c) => c.body)).toEqual([{ collection_date: '2026-11-26', recollect_item_ids: ['item-7'] }]);
  });

  it('409 recollect_invalid loads anew without ticks and says the selection changed', async () => {
    const server = withReturns();
    const app = await renderApp({ path: '/collections/new' });
    await until(() => app.text().includes('Zurückgebuchte Posten wieder einziehen'));
    await click(box(app.container));
    await until(() => plain(app.text()).includes('Summe290,00 €'));
    server.failNext('POST', /^\/api\/collections$/, 409, 'recollect_invalid');
    await click(button(app.container, 'Einzug anlegen …'));
    await click(button(dialog(app.container), 'Anlegen'));
    await until(() => statusText(app.container).includes('Auswahl hat sich geändert'));
    await until(() => plain(app.text()).includes('Summe240,00 €'));
    expect(box(app.container).checked).toBe(false);
  });

  it('a preview that refuses the ticks clears them and says so', async () => {
    const server = withReturns();
    const app = await renderApp({ path: '/collections/new' });
    await until(() => app.text().includes('Zurückgebuchte Posten wieder einziehen'));
    server.failNext('GET', /recollect=item-7/, 409, 'recollect_invalid');
    await click(box(app.container));
    await until(() => statusText(app.container).includes('Auswahl hat sich geändert'));
    await until(() => !!queryButton(app.container, 'Einzug anlegen …'));
    expect(box(app.container).checked).toBe(false);
  });

  it('names every reason of a missing pre-notification with a link to the mandate; creating stays possible', async () => {
    const server = withReturns();
    const reasons = ['missing', 'date', 'amount', 'iban_changed', 'too_late'] as const;
    server.collectionPreview!.prenotice_warnings = reasons.map((reason, i) => ({ mandate_id: `mandate-${i + 10}`, mandate_reference: `TSV-${i + 10}`, reason }));
    const app = await renderApp({ path: '/collections/new' });
    await until(() => app.text().includes('Vorabankündigung prüfen'));
    const text = plain(app.text());
    expect(text).toContain('Diese Hinweise sperren das Anlegen nicht.');
    for (const [i, want] of [
      'Keine Vorabankündigung.',
      'Keine Vorabankündigung für diesen Ausführungstag.',
      'Die Vorabankündigung nennt einen anderen Betrag.',
      'Die Vorabankündigung ist älter als die Änderung der IBAN.',
      'Die Vorabankündigung kam später als die Frist aus der Einrichtung erlaubt.',
    ].entries()) {
      const link = app.container.querySelector(`a[href="/mandate?id=mandate-${i + 10}"]`);
      expect(link?.textContent).toBe(`TSV-${i + 10}`);
      expect(link?.closest('li')?.textContent).toContain(want);
      expect(link?.closest('li')?.querySelector('svg')).not.toBeNull();
    }
    expect(button(app.container, 'Einzug anlegen …').hasAttribute('disabled')).toBe(false);
  });

  it('without warnings or returns both sections are missing', async () => {
    collector();
    const app = await renderApp({ path: '/collections/new' });
    await until(() => app.text().includes('Vorschau für den 26.11.2026'));
    expect(app.text()).not.toContain('Vorabankündigung prüfen');
    expect(app.text()).not.toContain('Zurückgebuchte Posten');
  });

  it('names the skip reasons of returns and the bank fee as such', async () => {
    const server = collector();
    server.collectionPreview!.skipped = [
      { charge_id: 'c-1', member: 'm-anna', fee_type_id: 'ft-erw', period: '2026', open_cents: 12000, reason: 'returned' },
      { charge_id: 'c-2', member: 'm-anna', fee_type_id: 'rf:item-1', period: '2026', open_cents: 350, reason: 'return_fee' },
    ];
    const app = await renderApp({ path: '/collections/new' });
    await until(() => app.text().includes('Übersprungen'));
    const text = plain(app.text());
    expect(text).toContain('Die letzte Lastschrift kam zurück.');
    expect(text).toContain('Anna Ahorn, Bankgebühr Rücklastschrift 2026: 3,50 € offen');
    expect(text).toContain('Bankgebühr einer Rücklastschrift: Sie wird nie per Lastschrift eingezogen.');
  });
});

describe('list of pre-notifications', () => {
  let opened: { opener: unknown; closed: boolean; location: { href: string }; document: { readyState: string }; close: () => void } | null;
  let urls: string[];
  let revoked: string[];
  let clicked: { href: string; download: string }[];
  beforeEach(() => {
    vi.useFakeTimers({ toFake: ['setInterval', 'clearInterval'] });
    urls = [];
    revoked = [];
    clicked = [];
    opened = { opener: window, closed: false, location: { href: 'about:blank' }, document: { readyState: 'complete' }, close: vi.fn() };
    vi.stubGlobal('open', vi.fn(() => opened));
    URL.createObjectURL = vi.fn(() => {
      const u = `blob:https://beitraege.example/${urls.length}`;
      urls.push(u);
      return u;
    });
    URL.revokeObjectURL = vi.fn((u: string) => void revoked.push(u));
    vi.spyOn(HTMLAnchorElement.prototype, 'click').mockImplementation(function (this: HTMLAnchorElement) {
      clicked.push({ href: this.href, download: this.download });
    });
  });
  afterEach(() => {
    vi.useRealTimers();
    vi.restoreAllMocks();
  });

  function withReturn(): FakeServer {
    const server = collector();
    server.collectionPreview!.recollect = [{ id: 'item-7', mandate_reference: 'TSV-7', amount_cents: 5000, reason: 'AM04', returned_on: '2026-11-20' }];
    server.collectionPreview!.prenotice_warnings = [{ mandate_id: 'mandate-1', mandate_reference: 'TSV-1', reason: 'missing' }];
    return server;
  }
  const lists = (server: FakeServer) => server.callsTo('POST', '/api/prenotices/list').map((c) => c.body);
  const box = (root: ParentNode) => {
    const label = [...root.querySelectorAll('label')].find((l) => (l.textContent ?? '').startsWith('TSV-7,'));
    if (!label) throw new Error('no box of TSV-7');
    return label.querySelector('input')!;
  };
  async function open(language: 'de' | 'en' = 'de') {
    const app = await renderApp({ path: '/collections/new', language });
    await until(() => !!queryButton(app.container, language === 'de' ? 'Liste drucken' : 'Print list'));
    return app;
  }

  it('prints: the window opens before the call, without opener; one call with day and language; the URL is freed; the preview reloads', async () => {
    const server = withReturn();
    const app = await open();
    expect(app.text()).toContain('Vorabankündigung prüfen');
    const previews = server.callsTo('GET', /\/api\/collections\/preview/).length;
    const print = button(app.container, 'Liste drucken');
    await act(async () => {
      print.click();
      print.click();
    });
    await until(() => urls.length === 1);
    expect(window.open).toHaveBeenCalledTimes(1);
    expect(window.open).toHaveBeenCalledWith('', '_blank');
    expect(opened!.opener).toBeNull();
    expect(lists(server)).toEqual([{ collection_date: '2026-11-26', format: 'html', lang: 'de' }]);
    expect(opened!.location.href).toBe(urls[0]);
    await vi.advanceTimersByTimeAsync(300);
    expect(revoked).toEqual([urls[0]]);
    await until(() => !app.text().includes('Vorabankündigung prüfen'));
    expect(server.callsTo('GET', /\/api\/collections\/preview/).length).toBeGreaterThan(previews);
    expect(statusText(app.container)).toContain('Die Liste ist erzeugt');
  });

  it('a blocked window sends nothing and says so', async () => {
    const server = withReturn();
    vi.stubGlobal('open', vi.fn(() => null));
    const app = await open();
    await click(button(app.container, 'Liste drucken'));
    await until(() => statusText(app.container).includes('Pop-ups'));
    expect(lists(server)).toEqual([]);
    expect(urls).toEqual([]);
  });

  it('CSV: one call for a double click, saved under the name of the server in the language chosen, URL freed', async () => {
    const server = withReturn();
    const app = await open();
    await type(field<HTMLSelectElement>(app.container, 'Sprache der Liste'), 'en');
    const csv = button(app.container, 'CSV herunterladen');
    await act(async () => {
      csv.click();
      csv.click();
    });
    await until(() => clicked.length === 1);
    expect(lists(server)).toEqual([{ collection_date: '2026-11-26', format: 'csv', lang: 'en' }]);
    expect(clicked[0]).toEqual({ href: urls[0], download: 'prenotice-2026-11-26.csv' });
    await until(() => revoked.length === 1);
    expect(document.querySelector('a[download]')).toBeNull();
  });

  it('the language defaults to the language of the UI', async () => {
    const server = withReturn();
    const app = await open('en');
    expect(field<HTMLSelectElement>(app.container, 'Language of the list').value).toBe('en');
    await click(button(app.container, 'Download CSV'));
    await until(() => clicked.length === 1);
    expect(clicked[0]!.download).toBe('prenotice-2026-11-26.csv');
    expect(lists(server)).toEqual([{ collection_date: '2026-11-26', format: 'csv', lang: 'en' }]);
  });

  it('sends exactly the ticked items; 409 recollect_invalid clears the ticks and says so', async () => {
    const server = withReturn();
    const app = await open();
    await click(box(app.container));
    await until(() => plain(app.text()).includes('Summe290,00 €'));
    await click(button(app.container, 'CSV herunterladen'));
    await until(() => clicked.length === 1);
    expect(lists(server)).toEqual([{ collection_date: '2026-11-26', format: 'csv', lang: 'de', recollect_item_ids: ['item-7'] }]);

    server.failNext('POST', /^\/api\/prenotices\/list$/, 409, 'recollect_invalid');
    await click(button(app.container, 'CSV herunterladen'));
    await until(() => statusText(app.container).includes('Auswahl hat sich geändert'));
    await until(() => plain(app.text()).includes('Summe240,00 €'));
    expect(box(app.container).checked).toBe(false);
    expect(clicked).toHaveLength(1);
  });

  it('409 creditor_missing names the creditor', async () => {
    const server = withReturn();
    server.failNext('POST', /^\/api\/prenotices\/list$/, 409, 'creditor_missing');
    const app = await open();
    await click(button(app.container, 'CSV herunterladen'));
    await until(() => statusText(app.container).includes('Es fehlen noch die Angaben zum Gläubiger'));
    expect(clicked).toEqual([]);
  });

  it('shows without warnings too, but not for an empty preview or a bad day', async () => {
    const server = collector();
    const app = await open();
    expect(app.text()).not.toContain('Vorabankündigung prüfen');

    server.collectionPreview = { ...server.collectionPreview!, nb_of_txs: 0, ctrl_sum_cents: 0, items: [] };
    const empty = await renderApp({ path: '/collections/new' });
    await until(() => empty.text().includes('Vorschau für den 26.11.2026'));
    expect(queryButton(empty.container, 'Liste drucken')).toBeUndefined();
    expect(empty.text()).not.toContain('Sprache der Liste');
  });

  it('a new day clears the ticks', async () => {
    const server = withReturn();
    const app = await open();
    await click(box(app.container));
    await until(() => plain(app.text()).includes('Summe290,00 €'));
    await type(field(app.container, 'Ausführungstag'), '2026-11-27');
    await until(() => server.callsTo('GET', '/api/collections/preview?date=2026-11-27').length === 1);
    await until(() => plain(app.text()).includes('Summe240,00 €'));
    expect(box(app.container).checked).toBe(false);
    expect(server.calls.filter((c) => c.path.includes('2026-11-27') && c.path.includes('recollect'))).toEqual([]);
  });
});

describe('details of B5-iii', () => {
  /** coll-1 booked on 26.11.2026, today 03.12.2026. */
  function booked(): FakeServer {
    const server = collector();
    const c = server.collections[0]!;
    c.state = 'BOOKED';
    c.booked_cents = 24000;
    server.today = '2026-12-03';
    return server;
  }
  async function openReturn(before = () => {}) {
    const app = await renderApp({ path: '/collection?id=coll-1' });
    await until(() => !!queryButton(app.container, 'Rücklastschrift erfassen für TSV-1'));
    before();
    await click(button(app.container, 'Rücklastschrift erfassen für TSV-1'));
    return { app, d: dialog(app.container) };
  }

  it('the return dialog says it cannot be undone; MD01 has the prefix "Warnung:"', async () => {
    booked();
    const { d } = await openReturn();
    expect(d.textContent).toContain('Eine gebuchte Rücklastschrift lässt sich nicht rückgängig machen.');
    await type(field<HTMLSelectElement>(d, 'Grund laut Bank'), 'MD01');
    expect(d.querySelector('[role="note"] .sr-only')?.textContent).toBe('Warnung: ');
  });

  it('the members of the item show at once, without waiting for the server', async () => {
    const server = booked();
    let release = () => {};
    const { d } = await openReturn(() => {
      server.hold = new Promise<void>((r) => (release = r));
    });
    await type(field<HTMLSelectElement>(d, 'Grund laut Bank'), 'AM04');
    await type(field(d, 'Gebühr der Bank'), '4');
    await click(field(d, 'Gebühr laut Kontoauszug, keine Pauschale'));
    expect(d.textContent).not.toContain('Wird geladen');
    const radios = d.querySelectorAll<HTMLInputElement>('input[type="radio"]');
    expect(radios).toHaveLength(2);
    await click(radios[1]!);
    expect(button(d, 'Buchen').hasAttribute('disabled')).toBe(false);
    server.hold = null;
    release();
  });
});
