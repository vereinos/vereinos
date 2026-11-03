// The overview map on the list of apiaries (2h-ii), with the real Leaflet
// in jsdom: when it loads, the markers, where they lead, the URL.
import { act } from 'react';
import { createRoot } from 'react-dom/client';
import { I18nextProvider } from 'react-i18next';
import { describe, expect, it, vi } from 'vitest';
import { MapSurface, type MapHandle } from '@/components/map-surface';
import { createI18n } from '@/i18n';
import { saveApiaries } from '@/lib/offline';
import { apiary, FakeServer, ME } from './test/fake-server';
import { bindTab, button, click, flush, queryButton, renderApp } from './test/helpers';
import { setOnline } from './test/setup';

const loaded = vi.hoisted(() => ({ count: 0 }));
vi.mock('leaflet', async (importOriginal) => {
  loaded.count++;
  return importOriginal();
});

const TILES = 'https://tiles.example/{z}/{x}/{y}.png';
const CONFIG = { tiles: TILES, attribution: null };
/** The history entry after the click on "Karte" in this session (back, reload). */
const CLICKED = { map: true };

function server() {
  const s = new FakeServer().install();
  s.me = { ...s.me, map: CONFIG };
  s.apiaries = [
    apiary({ id: 'a1', name: 'Garten am Bach' }),
    apiary({ id: 'a2', name: '<b>Wiese</b>', role: 'VIEWER', isShared: true, latitude: 51.05, longitude: 13.74 }),
    apiary({ id: 'a3', name: 'Ohne Ort', latitude: null, longitude: null }),
    apiary({ id: 'a4', name: 'Halb', latitude: 50.1, longitude: null }),
  ];
  return s;
}

async function until(check: () => boolean) {
  for (let i = 0; i < 50 && !check(); i++) await flush();
  expect(check()).toBe(true);
}

const tiles = () => [...document.querySelectorAll('img')].filter((img) => img.src.startsWith('https://tiles.example/'));
const overview = (root: ParentNode) => root.querySelector<HTMLElement>('[role="region"][aria-label="Karte aller Stände"]');
const markers = (root: ParentNode) => [...root.querySelectorAll<HTMLElement>('.apiary-map-marker')];

async function openOverview(app: { container: HTMLElement }) {
  await click(button(app.container, 'Karte'));
  await until(() => markers(app.container).length > 0);
}

describe('overview map on the list of apiaries', () => {
  it('starts with the list: no Leaflet, no tile, the hint at the switch', async () => {
    server();
    const app = await renderApp({ path: '/apiaries' });
    const list = button(app.container, 'Liste');
    const map = button(app.container, 'Karte');
    expect(list.getAttribute('aria-pressed')).toBe('true');
    expect(map.getAttribute('aria-pressed')).toBe('false');
    expect(list.closest('[role="group"]')?.getAttribute('aria-label')).toBe('Ansicht der Stände');
    expect(app.text()).toContain('Lädt Kartenbilder von tiles.example. Der Dienst sieht dabei deine IP-Adresse und den Kartenausschnitt.');
    expect(app.text()).toContain('Ohne Ort');
    await flush();
    expect(loaded.count).toBe(0);
    expect(tiles()).toHaveLength(0);
    expect(document.querySelector('.leaflet-container')).toBeNull();
    expect(app.path()).toBe('/apiaries');
  });

  it('?ansicht=karte without the state of the click (a link, a bookmark, a new tab) shows the list and loads no Leaflet', async () => {
    server();
    let app = await renderApp({ path: '/apiaries' });
    for (const state of [undefined, { map: 'true' }]) {
      document.body.innerHTML = '';
      app = await renderApp({ path: '/apiaries?ansicht=karte', state });
      await flush();
      expect(loaded.count).toBe(0);
      expect(tiles()).toHaveLength(0);
      expect(document.querySelector('.leaflet-container')).toBeNull();
      expect(app.container.querySelector('ul[aria-label="Stände"]')).not.toBeNull();
      expect(button(app.container, 'Liste').getAttribute('aria-pressed')).toBe('true');
      expect(button(app.container, 'Karte').getAttribute('aria-pressed')).toBe('false');
      expect(app.text()).toContain('Lädt Kartenbilder von tiles.example.');
    }

    // Only the click loads the map.
    await openOverview(app);
    expect(loaded.count).toBe(1);
    expect(app.path()).toBe('/apiaries?ansicht=karte');
    expect(app.state()).toEqual(CLICKED);
  });

  it('?ansicht=karte with the state of the click (back, reload) shows the map', async () => {
    server();
    const app = await renderApp({ path: '/apiaries?ansicht=karte', state: CLICKED });
    await until(() => markers(app.container).length === 2);
    expect(button(app.container, 'Karte').getAttribute('aria-pressed')).toBe('true');
  });

  it('"Karte" loads Leaflet, sets ?ansicht=karte and shows one marker per placed apiary', async () => {
    server();
    const app = await renderApp({ path: '/apiaries' });
    await openOverview(app);
    expect(loaded.count).toBe(1);
    expect(app.path()).toBe('/apiaries?ansicht=karte');
    expect(app.state()).toEqual(CLICKED);
    expect(button(app.container, 'Karte').getAttribute('aria-pressed')).toBe('true');
    expect(button(app.container, 'Liste').getAttribute('aria-pressed')).toBe('false');
    // The hint goes with the list; the cards are gone.
    expect(app.text()).not.toContain('Lädt Kartenbilder');
    expect(app.container.querySelector('ul[aria-label="Stände"]')).toBeNull();

    const map = overview(app.container)!;
    expect(map.classList.contains('leaflet-container')).toBe(true);
    await until(() => tiles().length > 0);
    for (const img of tiles()) expect(img.referrerPolicy).toBe('strict-origin');
    expect(map.querySelector('.leaflet-control-attribution')?.textContent).toContain('© OpenStreetMap-Mitwirkende');
    expect(map.querySelector('.leaflet-control-zoom-in')?.getAttribute('title')).toBe('Vergrößern');

    const shown = markers(map);
    expect(shown.map((m) => m.getAttribute('title'))).toEqual(['Garten am Bach', '<b>Wiese</b>']);
    for (const m of shown) {
      expect(m.getAttribute('role')).toBe('button');
      expect(m.getAttribute('tabindex')).toBe('0');
      expect(m.querySelector('svg')?.getAttribute('style')).toBeNull();
    }
    // The name is text: no <b> element, the label reads it as written.
    expect(map.querySelector('b')).toBeNull();
    expect(shown[1]!.getAttribute('aria-label')).toBe('Stand „<b>Wiese</b>“ öffnen');
    expect(app.text()).toContain('2 Stände ohne Ort sind nicht auf der Karte.');
  });

  it('says "1 Stand ohne Ort" in the singular and nothing when all have a place', async () => {
    const s = server();
    s.apiaries = s.apiaries.slice(0, 3);
    let app = await renderApp({ path: '/apiaries?ansicht=karte', state: CLICKED });
    await until(() => markers(app.container).length === 2);
    expect(app.text()).toContain('1 Stand ohne Ort ist nicht auf der Karte.');

    s.apiaries = s.apiaries.slice(0, 1);
    document.body.innerHTML = '';
    app = await renderApp({ path: '/apiaries?ansicht=karte', state: CLICKED, language: 'en' });
    await until(() => markers(app.container).length === 1);
    expect(overview(app.container)).toBeNull();
    expect(app.container.querySelector('[role="region"][aria-label="Map of all apiaries"]')).not.toBeNull();
    expect(app.text()).not.toContain('not on the map');
    expect(button(app.container, 'Map').getAttribute('aria-pressed')).toBe('true');
  });

  it('a click on a marker opens the apiary; "back" shows the map again', async () => {
    server();
    const app = await renderApp({ path: '/apiaries' });
    await openOverview(app);
    await until(() => markers(app.container).length === 2);
    await click(markers(app.container)[1]);
    expect(app.path()).toBe('/apiaries/a2');
    await until(() => app.container.querySelector('h1')?.textContent === '<b>Wiese</b>');

    await app.go(-1);
    expect(app.path()).toBe('/apiaries?ansicht=karte');
    expect(app.state()).toEqual(CLICKED);
    await until(() => markers(app.container).length === 2);
  });

  it.each(['Enter', ' '])('the key %j on a marker opens the apiary', async (key) => {
    server();
    const app = await renderApp({ path: '/apiaries?ansicht=karte', state: CLICKED });
    await until(() => markers(app.container).length === 2);
    const marker = markers(app.container)[0]!;
    await act(async () => {
      marker.dispatchEvent(new KeyboardEvent('keydown', { key, bubbles: true, cancelable: true }));
    });
    await flush();
    expect(app.path()).toBe('/apiaries/a1');
  });

  it('"Liste" takes the parameter away and removes the map', async () => {
    server();
    const app = await renderApp({ path: '/apiaries?ansicht=karte', state: CLICKED });
    await until(() => markers(app.container).length === 2);
    await click(button(app.container, 'Liste'));
    expect(app.path()).toBe('/apiaries');
    expect(app.state()).toBeNull();
    expect(document.querySelector('.leaflet-container')).toBeNull();
    expect(app.container.querySelector('ul[aria-label="Stände"]')).not.toBeNull();
    expect(app.text()).toContain('Lädt Kartenbilder von tiles.example.');
  });

  it('has no switch with the map off, without placed apiaries, offline or with the offline list', async () => {
    const s = server();
    s.me = { ...s.me, map: null };
    let app = await renderApp({ path: '/apiaries?ansicht=karte' });
    expect(app.text()).toContain('Garten am Bach');
    expect(queryButton(app.container, 'Karte')).toBeUndefined();
    expect(document.querySelector('.leaflet-container')).toBeNull();

    s.me = { ...s.me, map: CONFIG };
    s.apiaries = [apiary({ latitude: null, longitude: null }), apiary({ id: 'a2', latitude: 51, longitude: null })];
    document.body.innerHTML = '';
    app = await renderApp({ path: '/apiaries?ansicht=karte' });
    expect(app.text()).toContain('Garten am Bach');
    expect(queryButton(app.container, 'Karte')).toBeUndefined();
    expect(queryButton(app.container, 'Liste')).toBeUndefined();

    s.apiaries = [apiary()];
    document.body.innerHTML = '';
    app = await renderApp({ path: '/apiaries' });
    expect(queryButton(app.container, 'Karte')).toBeDefined();
    setOnline(false);
    await flush();
    expect(queryButton(app.container, 'Karte')).toBeUndefined();
    expect(app.text()).toContain('Garten am Bach');
  });

  it('has no switch on the list from the offline snapshot, even with navigator.onLine', async () => {
    const s = server();
    await bindTab(ME);
    await saveApiaries({ apiaries: s.apiaries, pendingMemberships: 0 }, new Date());
    s.fail['*'] = 0;
    const app = await renderApp({ path: '/apiaries?ansicht=karte' });
    await flush();
    expect(app.text()).toContain('Ohne Netz – Stand vom');
    expect(app.text()).toContain('Garten am Bach');
    expect(queryButton(app.container, 'Karte')).toBeUndefined();
    expect(document.querySelector('.leaflet-container')).toBeNull();
  });
});

describe('MapSurface', () => {
  it('opens at start and pans to a changed focus', async () => {
    const container = document.body.appendChild(document.createElement('div'));
    const root = createRoot(container);
    const i18n = createI18n('de');
    let handle: MapHandle | null = null;
    const render = (focus?: { center: readonly [number, number]; zoom: number }) =>
      act(async () =>
        root.render(
          <I18nextProvider i18n={i18n}>
            <MapSurface
              config={CONFIG}
              start={{ center: [50.8, 12.9], zoom: 12 }}
              focus={focus}
              label="Karte"
              onMap={(h) => (handle = h)}
            />
          </I18nextProvider>,
        ),
      );
    await render();
    await until(() => handle !== null);
    const map = () => (handle as MapHandle | null)!.map;
    expect(map().getCenter()).toMatchObject({ lat: 50.8, lng: 12.9 });
    expect(map().getZoom()).toBe(12);

    await render({ center: [48.1, 11.6], zoom: 14 });
    await flush();
    expect(map().getCenter()).toMatchObject({ lat: 48.1, lng: 11.6 });
    expect(map().getZoom()).toBe(14);

    // The same focus again does not pan back after the person moved the map.
    map().setView([52, 13], 10);
    await render({ center: [48.1, 11.6], zoom: 14 });
    await flush();
    expect(map().getZoom()).toBe(10);

    await act(async () => root.unmount());
    expect(handle).toBeNull();
    container.remove();
  });
});
