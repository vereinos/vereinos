import { act } from 'react';
import { describe, expect, it } from 'vitest';
import { apiary, FakeServer, hive, json } from './test/fake-server';
import { button, click, controls, flush, renderApp } from './test/helpers';
import { RIGHT_READ } from './types';

function score(overallScore: number) {
  return { overallScore, populationScore: null, storesScore: null, queenScore: null, warnings: [], confidence: 1 };
}

function headings(root: ParentNode, level: number) {
  return [...root.querySelectorAll(`h${level}`)].map((h) => h.textContent);
}

describe('all hives', () => {
  it('lists the hives that are not archived by apiary, both by name', async () => {
    const server = new FakeServer().install();
    server.apiaries = [apiary({ id: 'a1', name: 'Obstwiese' }), apiary({ id: 'a2', name: 'Bei Bernd', role: 'VIEWER', isShared: true })];
    server.hives = [
      hive({ id: 'h1', name: 'Zora', apiaryId: 'a1' }),
      hive({ id: 'h2', name: 'Anna', apiaryId: 'a1', status: 'DEAD' }),
      hive({ id: 'h3', name: 'Alt', apiaryId: 'a1', status: 'ARCHIVED' }),
      hive({ id: 'h4', name: 'Berta', apiaryId: 'a2', hiveScore: score(7.5) }),
      // An apiary the person does not reach: the server leaves it out.
      hive({ id: 'h5', name: 'Fremd', apiaryId: 'a9' }),
    ];
    const app = await renderApp({ path: '/hives' });
    // The server leaves out the archived hive: it is not even loaded.
    expect(server.calls()).toContain('GET /api/hives?includeInactive=true&includeArchived=false');
    expect(server.calls()).not.toContain('GET /api/hives?includeInactive=true');
    expect(document.title).toBe('Völker – Imkerei');
    expect(headings(app.container, 1)).toEqual(['Völker']);
    expect(headings(app.container, 2)).toEqual(['Bei Bernd', 'Obstwiese']);
    const rows = [...app.container.querySelectorAll('main li')].map((li) => li.textContent);
    expect(rows).toEqual(['BertaAktivBewertung 7,5 von 10', 'AnnaTot', 'ZoraAktiv']);
    expect(app.text()).not.toContain('Alt');
    expect(app.text()).not.toContain('Fremd');
    expect(button(app.container, 'Zora').getAttribute('href')).toBe('/hives/h1');
  });

  it('only looks: no buttons to create or change', async () => {
    const server = new FakeServer().install();
    server.apiaries = [apiary()];
    server.hives = [hive()];
    const app = await renderApp({ path: '/hives' });
    expect(controls(app.container)).toEqual(['Zum Inhalt springen', 'Volk 1']);
  });

  it('leads to the hive', async () => {
    const server = new FakeServer().install();
    server.apiaries = [apiary()];
    server.hives = [hive()];
    const app = await renderApp({ path: '/hives' });
    await click(button(app.container, 'Volk 1'));
    expect(app.path()).toBe('/hives/h1');
  });

  it.each([
    ['no hives', []],
    ['only archived ones', [hive({ status: 'ARCHIVED' })]],
  ])('without hives (%s) leads to the apiaries', async (_, hives) => {
    const server = new FakeServer().install();
    server.me = { ...server.me, rights: [RIGHT_READ] };
    server.apiaries = [apiary()];
    server.hives = hives;
    const app = await renderApp({ path: '/hives' });
    expect(app.text()).toContain('Noch keine Völker – lege sie an einem Stand an.');
    await click(button(app.container, 'Zu den Ständen'));
    expect(app.path()).toBe('/apiaries');
  });

  it('shows the error with a retry', async () => {
    const server = new FakeServer().install();
    server.fail['GET /api/hives'] = 500;
    const app = await renderApp({ path: '/hives' });
    expect(app.text()).toContain('Noch einmal versuchen');
    delete server.fail['GET /api/hives'];
    await click(button(app.container, 'Noch einmal versuchen'));
    expect(app.text()).toContain('Noch keine Völker');
  });

  it('speaks English', async () => {
    new FakeServer().install();
    const app = await renderApp({ path: '/hives', language: 'en' });
    expect(headings(app.container, 1)).toEqual(['Hives']);
    expect(app.text()).toContain('No hives yet – create them at an apiary.');
  });
});

describe('all hives with an older list of apiaries', () => {
  it('asks for the apiaries once more when a hive is at an unknown one', async () => {
    const server = new FakeServer().install();
    server.apiaries = [apiary({ id: 'a1', name: 'Obstwiese' })];
    const app = await renderApp({ path: '/apiaries' });
    // Meanwhile an apiary with a hive comes up elsewhere; the list in the cache is still fresh.
    server.apiaries.push(apiary({ id: 'a2', name: 'Neuer Stand' }));
    server.hives = [hive({ id: 'h1', name: 'Neu', apiaryId: 'a2' })];
    const event = new CustomEvent('vos-nav-navigate', { cancelable: true, detail: { href: new URL('/hives', window.location.href).href } });
    await act(async () => {
      app.container.querySelector('vos-nav')!.dispatchEvent(event);
    });
    await flush();
    expect(headings(app.container, 2)).toEqual(['Neuer Stand']);
    expect(server.calls().filter((c) => c === 'GET /api/apiaries')).toHaveLength(2);
  });

  it('does not ask again and again for a hive whose apiary stays unknown', async () => {
    const server = new FakeServer().install();
    server.apiaries = [apiary({ id: 'a1', name: 'Obstwiese', role: 'OWNER' })];
    server.hives = [hive({ id: 'h1', name: 'Neu', apiaryId: 'a1' })];
    // The apiary list misses a1 (it went away in between), the hives still name it.
    const original = server.fetch.getMockImplementation()!;
    server.fetch.mockImplementation(async (input, init) =>
      String(input) === '/api/apiaries' ? json({ apiaries: [], pendingMemberships: 0 }) : original(input, init),
    );
    const app = await renderApp({ path: '/hives' });
    await flush();
    expect(headings(app.container, 2)).toEqual(['Weitere Völker']);
    const asked = () => server.calls().filter((c) => c === 'GET /api/apiaries').length;
    const before = asked();
    expect(before).toBeLessThanOrEqual(2);
    await flush();
    expect(asked()).toBe(before);
  });
});

describe('all hives at unknown apiaries', () => {
  async function render(language?: 'de' | 'en') {
    const server = new FakeServer().install();
    server.apiaries = [
      apiary({ id: 'a1', name: 'Obstwiese', role: 'OWNER' }),
      apiary({ id: 'a2', name: 'Weg', role: 'OWNER' }),
      apiary({ id: 'a3', name: 'Zaun', role: 'OWNER' }),
    ];
    server.hives = [
      hive({ id: 'h1', name: 'Zora', apiaryId: 'a2' }),
      hive({ id: 'h2', name: 'Anna', apiaryId: 'a3' }),
      hive({ id: 'h3', name: 'Berta', apiaryId: 'a1' }),
    ];
    // The list of apiaries knows only a1; a2 and a3 went away in between.
    const original = server.fetch.getMockImplementation()!;
    server.fetch.mockImplementation(async (input, init) =>
      String(input) === '/api/apiaries'
        ? json({ apiaries: [apiary({ id: 'a1', name: 'Obstwiese', role: 'OWNER' })], pendingMemberships: 0 })
        : original(input, init),
    );
    const app = await renderApp({ path: '/hives', language });
    await flush();
    return app;
  }

  it('puts them together into one group at the end', async () => {
    const app = await render();
    expect(headings(app.container, 2)).toEqual(['Obstwiese', 'Weitere Völker']);
    const groups = [...app.container.querySelectorAll('main section')].map((s) =>
      [...s.querySelectorAll('li a')].map((a) => a.textContent),
    );
    expect(groups).toEqual([['Berta'], ['Anna', 'Zora']]);
    expect(app.container.querySelector('#apiary-other')?.textContent).toBe('Weitere Völker');
  });

  it('names the group in English', async () => {
    const app = await render('en');
    expect(headings(app.container, 2)).toEqual(['Obstwiese', 'Other hives']);
  });
});
