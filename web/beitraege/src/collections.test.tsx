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
  ] as const) {
    it(`shows no buttons for a run in ${state}`, async () => {
      const server = collector();
      server.collections[0]!.state = state;
      const app = await renderApp({ path: '/collection?id=coll-1' });
      await until(() => app.text().includes(label));
      for (const name of ['Datei herunterladen', 'Bei der Bank eingereicht', 'Verwerfen']) expect(queryButton(app.container, name)).toBeUndefined();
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
