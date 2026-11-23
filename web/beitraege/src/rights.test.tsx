import { describe, expect, it } from 'vitest';
import { FakeServer } from './test/fake-server';
import { fill } from './test/data';
import { controls, queryButton, renderApp, until } from './test/helpers';
import { setWide } from './test/setup';
import { RIGHT_READ } from './types';

// Every control that changes something or starts the charge run.
const CHANGING = /anlegen|ändern|löschen|entfernen|bearbeiten|zuordnen|sollstellung|speichern/i;
const PAGES = ['/', '/rates', '/reductions', '/payers'];

describe('rights', () => {
  for (const wide of [false, true]) {
    it(`with beitraege.lesen alone no page offers a change (${wide ? 'tables' : 'cards'})`, async () => {
      setWide(wide);
      const server = new FakeServer();
      server.rights = [RIGHT_READ];
      fill(server);
      for (const path of PAGES) {
        const app = await renderApp({ path: `${path}?period=2027` });
        await until(() => app.text().includes(path === '/payers' ? 'Bernd Birke' : path === '/rates' ? 'Erwachsene' : path === '/' ? 'Anna Ahorn' : 'Schüler'));
        const names = [...app.container.querySelectorAll('button, a')]
          .filter((e) => !e.closest('vos-nav'))
          .flatMap((e) => [e.textContent ?? '', e.getAttribute('aria-label') ?? '']);
        const changing = [...controls(app.container), ...names].filter((c) => CHANGING.test(c));
        expect(changing, path).toEqual([]);
        expect(app.container.querySelectorAll('input[type="checkbox"], dialog[open]'), path).toHaveLength(0);
      }
    });
  }

  it('with beitraege.lesen alone the charge run is no access', async () => {
    const server = new FakeServer();
    server.rights = [RIGHT_READ];
    const app = await renderApp({ path: '/charge-run' });
    await until(() => app.text().includes('Kein Zugriff'));
    expect(server.callsTo('POST', /charge-runs/)).toHaveLength(0);
  });

  it('with beitraege.verwalten the same pages offer their changes', async () => {
    const server = new FakeServer();
    fill(server);
    const want: Record<string, string[]> = {
      '/': ['Sollstellung'],
      '/rates': ['Satz anlegen für Erwachsene', 'Satz Erwachsene ab Januar 2020 ändern', 'Satz Erwachsene ab Januar 2020 löschen'],
      '/reductions': ['Ermäßigung anlegen', 'Ermäßigung Schüler ändern', 'Ermäßigung zuordnen', 'Ermäßigung von Anna Ahorn entfernen'],
      '/payers': ['Zahler von Anna Ahorn ändern'],
    };
    for (const [path, names] of Object.entries(want)) {
      const app = await renderApp({ path });
      await until(() => names.every((n) => queryButton(app.container, n) !== undefined));
    }
  });

  it('without beitraege.lesen there is a page "Kein Zugriff" and nothing else is loaded', async () => {
    const server = new FakeServer();
    server.rights = [];
    for (const path of PAGES) {
      const app = await renderApp({ path });
      await until(() => app.text().includes('Kein Zugriff'));
      expect(app.container.querySelector('vos-nav')).toBeNull();
    }
    expect(server.calls.map((c) => c.path).filter((p) => p !== '/api/me')).toEqual([]);
  });
});
