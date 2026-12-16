// Choosing the place in the form of an apiary, with a Leaflet double: the
// real Leaflet cannot be clicked or dragged in jsdom (map.test.tsx covers
// what it draws; the browser check web/e2e/flows/imkerei/karte.spec.ts
// clicks the real map).
import { act } from 'react';
import { afterEach, describe, expect, it, onTestFinished, vi } from 'vitest';
import { GAP_MS, resetGeocoder } from './lib/geocoder';
import { apiary, FakeServer } from './test/fake-server';
import { button, click, field, flush, queryButton, renderApp, submit, type } from './test/helpers';
import { setOnline } from './test/setup';

type Handler = (e?: unknown) => void;
type Pair = readonly [number, number];

const fake = vi.hoisted(() => {
  const latLng = (p: Pair) => ({
    lat: p[0],
    lng: p[1],
    wrap: () => ({ lat: p[0], lng: ((((p[1] + 180) % 360) + 360) % 360) - 180 }),
  });
  class Evented {
    handlers: Record<string, Handler[]> = {};
    on(type: string, fn: Handler) {
      (this.handlers[type] ??= []).push(fn);
      return this;
    }
    fire(type: string, e?: unknown) {
      for (const fn of this.handlers[type] ?? []) fn(e);
    }
  }
  class FakeMarker extends Evented {
    constructor(
      public at: Pair,
      public options: Record<string, unknown>,
    ) {
      super();
    }
    addTo() {
      state.marker = this;
      return this;
    }
    setLatLng(p: Pair) {
      this.at = p;
      return this;
    }
    getLatLng() {
      return latLng(this.at);
    }
    remove() {
      state.marker = null;
    }
  }
  class FakeMap extends Evented {
    center: Pair;
    zoom: number;
    constructor(
      private el: HTMLElement,
      options: { center: Pair; zoom: number; maxZoom: number },
    ) {
      super();
      // As Leaflet's keyboard handler: the container takes the focus.
      el.tabIndex = 0;
      this.center = options.center;
      this.zoom = options.zoom;
      state.map = this;
      state.options = options;
    }
    getContainer() {
      return this.el;
    }
    setView(p: Pair, zoom: number) {
      this.center = p;
      this.zoom = zoom;
      return this;
    }
    attributionControl = { setPrefix: () => {} };
    getBounds() {
      return { contains: () => false };
    }
    panTo(p: Pair) {
      this.center = p;
    }
    remove() {}
  }
  const state = {
    imports: 0,
    map: null as FakeMap | null,
    marker: null as FakeMarker | null,
    options: null as unknown,
  };
  const L = {
    map: (el: HTMLElement, o: { center: Pair; zoom: number; maxZoom: number }) => new FakeMap(el, o),
    GridLayer: { prototype: { _removeTile: () => {} } },
    TileLayer: {
      extend: () =>
        class {
          addTo() {
            return this;
          }
        },
    },
    Util: { falseFn: () => false },
    control: { zoom: () => ({ addTo: () => {} }) },
    divIcon: (o: unknown) => o,
    marker: (p: Pair, o: Record<string, unknown>) => new FakeMarker(p, o),
  };
  return { state, L, latLng };
});

vi.mock('leaflet', () => {
  fake.state.imports++;
  return { default: fake.L };
});

const TILES = 'https://tiles.example/{z}/{x}/{y}.png';

function server() {
  const s = new FakeServer().install();
  s.me = { ...s.me, map: { tiles: TILES, attribution: null } };
  return s;
}

async function until(check: () => boolean) {
  for (let i = 0; i < 50 && !check(); i++) await flush();
  expect(check()).toBe(true);
}

async function openMap(root: HTMLElement) {
  await click(button(root, 'Ort auf der Karte wählen'));
  await until(() => fake.state.map !== null);
  await flush();
}

const value = (root: HTMLElement, label: string) => field(root, label).value;

async function fire(target: { fire: (t: string, e?: unknown) => void } | null, type: string, e?: unknown) {
  await act(async () => target!.fire(type, e));
  await flush();
}

afterEach(() => {
  fake.state.map = null;
  fake.state.marker = null;
  fake.state.options = null;
  Reflect.deleteProperty(navigator, 'geolocation');
  resetGeocoder();
});

describe('choosing the place in the form', () => {
  it('a click on the map and dragging the marker fill the fields, rounded; the fields move the marker', async () => {
    const s = server();
    const app = await renderApp({ path: '/apiaries/create' });
    expect(fake.state.imports).toBe(0);
    expect(app.text()).toContain('Lädt Kartenbilder von tiles.example.');
    await openMap(app.container);
    expect(fake.state.imports).toBe(1);
    // Nothing known: Germany.
    expect(fake.state.options).toMatchObject({ center: [51.1634, 10.4477], zoom: 5, maxZoom: 19 });
    expect(fake.state.marker).toBeNull();

    await fire(fake.state.map, 'click', { latlng: fake.latLng([50.12345678, 372.98765432]) });
    expect(value(app.container, 'Breitengrad')).toBe('50.123457');
    expect(value(app.container, 'Längengrad')).toBe('12.987654');
    expect(fake.state.marker?.at).toEqual([50.123457, 12.987654]);
    expect(fake.state.marker?.options).toMatchObject({ draggable: true, title: 'Ort des Stands' });

    fake.state.marker!.setLatLng([51.00000049, 13.1]);
    await fire(fake.state.marker, 'dragend');
    expect(value(app.container, 'Breitengrad')).toBe('51');
    expect(value(app.container, 'Längengrad')).toBe('13.1');

    await type(field(app.container, 'Breitengrad'), '52,5');
    await type(field(app.container, 'Längengrad'), '13.4');
    await flush();
    expect(fake.state.marker?.at).toEqual([52.5, 13.4]);
    expect(fake.state.map?.center).toEqual([52.5, 13.4]);
    // Half typed: the marker stays.
    await type(field(app.container, 'Längengrad'), '-');
    await flush();
    expect(fake.state.marker?.at).toEqual([52.5, 13.4]);
    await type(field(app.container, 'Längengrad'), '13.4');

    await type(field(app.container, 'Name'), 'Obstwiese');
    await submit(app.container, 'Anlegen');
    expect(s.lastBody('POST', '/api/apiaries')).toMatchObject({ name: 'Obstwiese', latitude: 52.5, longitude: 13.4 });
  });

  it('"Ort entfernen" empties both fields and removes the marker', async () => {
    const s = server();
    s.apiaries = [apiary()];
    const app = await renderApp({ path: '/apiaries/a1/edit' });
    expect(value(app.container, 'Breitengrad')).toBe('50.8333');
    await openMap(app.container);
    // At the marker of the apiary.
    expect(fake.state.options).toMatchObject({ center: [50.8333, 12.9167], zoom: 15 });
    expect(fake.state.marker?.at).toEqual([50.8333, 12.9167]);

    await click(button(app.container, 'Ort entfernen'));
    expect(value(app.container, 'Breitengrad')).toBe('');
    expect(value(app.container, 'Längengrad')).toBe('');
    expect(fake.state.marker).toBeNull();
    expect(queryButton(app.container, 'Ort entfernen')).toBeUndefined();
    await submit(app.container, 'Speichern');
    expect(s.lastBody('PATCH', '/api/apiaries/a1')).toMatchObject({ latitude: null, longitude: null });
  });

  it('starts at an own apiary with coordinates when the new one has none', async () => {
    const s = server();
    s.apiaries = [
      apiary({ id: 'a2', role: 'VIEWER', latitude: 48, longitude: 11 }),
      apiary({ id: 'a3', latitude: null, longitude: null }),
      apiary({ id: 'a4', latitude: 50.5, longitude: 12.5 }),
    ];
    // The list loaded before; the form itself fetches nothing for the map.
    const app = await renderApp({ path: '/apiaries' });
    await app.go('/apiaries/create');
    await openMap(app.container);
    expect(fake.state.options).toMatchObject({ center: [50.5, 12.5], zoom: 12 });
  });

  it('has no map without network, but the location of the device still works', async () => {
    server();
    const getCurrentPosition = vi.fn();
    Object.defineProperty(navigator, 'geolocation', { configurable: true, value: { getCurrentPosition } });
    const app = await renderApp({ path: '/apiaries/create' });
    setOnline(false);
    await flush();
    expect(queryButton(app.container, 'Ort auf der Karte wählen')).toBeUndefined();
    expect(getCurrentPosition).not.toHaveBeenCalled();
    await click(button(app.container, 'Meinen Standort übernehmen'));
    expect(getCurrentPosition).toHaveBeenCalledTimes(1);
    const [ok] = getCurrentPosition.mock.calls[0]! as [(p: unknown) => void];
    await act(async () => ok({ coords: { latitude: 50.83331234567, longitude: 12.91671234567 } }));
    expect(value(app.container, 'Breitengrad')).toBe('50.833312');
    expect(value(app.container, 'Längengrad')).toBe('12.916712');
  });
});

const CHEMNITZ = { name: 'Chemnitz', country: 'DE', region: 'Sachsen', district: 'Kreisfreie Stadt Chemnitz', lat: 50.8357, lng: 12.9292, zoom: 11 };
const CHEMNITZ_MV = { name: 'Chemnitz', country: 'DE', region: 'Mecklenburg-Vorpommern', district: '', lat: 53.582, lng: 13.154, zoom: 13 };

const placeCalls = (s: FakeServer) =>
  s.fetch.mock.calls.map(([input]) => String(input)).filter((u) => u.startsWith('/api/places'));
const hitList = (root: ParentNode) => root.querySelector<HTMLElement>('ul[aria-label="Gefundene Orte"]');

async function key(el: HTMLElement, k: string) {
  await act(async () => {
    el.dispatchEvent(new KeyboardEvent('keydown', { key: k, bubbles: true, cancelable: true }));
  });
  await flush();
}

describe('place search above the map', () => {
  it('appears only with the open map, with label, placeholder and the credit of GeoNames', async () => {
    server();
    const app = await renderApp({ path: '/apiaries/create' });
    expect(app.text()).not.toContain('Karte zu einem Ort verschieben');
    expect(app.container.querySelector('[role="search"]')).toBeNull();
    await openMap(app.container);
    const q = field(app.container, 'Karte zu einem Ort verschieben');
    expect(q.placeholder).toBe('Gemeinde oder Ortsteil suchen');
    expect(q.maxLength).toBe(64);
    expect(q.closest('[role="search"]')).not.toBeNull();
    expect(app.text()).toContain('Ortsdaten: GeoNames (CC BY 4.0)');
    const credit = button(app.container, 'GeoNames (CC BY 4.0)') as HTMLAnchorElement;
    expect(credit.href).toBe('https://www.geonames.org/');
    expect(credit.target).toBe('_blank');
    expect(credit.rel).toBe('noopener noreferrer');
  });

  it('searches on "Suchen" and on Enter only, once each, and never submits the apiary', async () => {
    const s = server();
    s.places = [CHEMNITZ, CHEMNITZ_MV];
    const app = await renderApp({ path: '/apiaries/create' });
    await openMap(app.container);
    const q = field(app.container, 'Karte zu einem Ort verschieben');
    await type(q, 'C');
    await type(q, 'Chem');
    await type(q, 'Chemnitz');
    await flush();
    expect(placeCalls(s)).toEqual([]);

    await click(button(app.container, 'Suchen'));
    expect(placeCalls(s)).toEqual(['/api/places?q=Chemnitz']);
    expect(app.container.querySelector('[role="search"] [aria-live="polite"]')?.textContent).toBe('2 Orte gefunden.');
    const hits = [...hitList(app.container)!.querySelectorAll('button')];
    expect(hits.map((b) => b.textContent)).toEqual([
      'Chemnitz – Sachsen, DEKreisfreie Stadt Chemnitz',
      'Chemnitz – Mecklenburg-Vorpommern, DE',
    ]);

    await type(q, ' Chemn ');
    await key(q, 'Enter');
    expect(placeCalls(s)).toEqual(['/api/places?q=Chemnitz', '/api/places?q=Chemn']);
    expect(s.sent).toEqual([]);
  });

  it('a hit pans the map, closes the list and gives the focus to the map; marker and fields stay', async () => {
    const s = server();
    s.places = [CHEMNITZ, CHEMNITZ_MV];
    const app = await renderApp({ path: '/apiaries/create' });
    await openMap(app.container);
    await type(field(app.container, 'Karte zu einem Ort verschieben'), 'Chemnitz');
    await click(button(app.container, 'Suchen'));

    await click(hitList(app.container)!.querySelector('button'));
    expect(fake.state.map?.center).toEqual([50.8357, 12.9292]);
    expect(fake.state.map?.zoom).toBe(11);
    expect(hitList(app.container)).toBeNull();
    expect(document.activeElement).toBe(fake.state.map?.getContainer());
    expect(fake.state.marker).toBeNull();
    expect(value(app.container, 'Breitengrad')).toBe('');
    expect(value(app.container, 'Längengrad')).toBe('');
    expect(app.container.querySelector('[role="search"] [aria-live="polite"]')?.textContent).toBe(
      'Karte zu Chemnitz verschoben. Tippe jetzt auf den genauen Standort.',
    );

    // The other one, at zoom 13; then the first again after the person moved the map.
    await click(button(app.container, 'Suchen'));
    await click(button(app.container, 'Chemnitz – Mecklenburg-Vorpommern, DE'));
    expect(fake.state.map?.center).toEqual([53.582, 13.154]);
    expect(fake.state.map?.zoom).toBe(13);
    fake.state.map!.setView([48, 11], 8);
    await click(button(app.container, 'Suchen'));
    await click(button(app.container, 'Chemnitz – Mecklenburg-Vorpommern, DE'));
    expect(fake.state.map?.center).toEqual([53.582, 13.154]);

    // The place itself is set by a click, as before.
    await fire(fake.state.map, 'click', { latlng: fake.latLng([53.58, 13.15]) });
    expect(value(app.container, 'Breitengrad')).toBe('53.58');
    expect(placeCalls(s)).toHaveLength(1);
  });

  it('says when nothing was found, when the search failed and when the query is too short', async () => {
    const s = server();
    const app = await renderApp({ path: '/apiaries/create' });
    await openMap(app.container);
    const q = field(app.container, 'Karte zu einem Ort verschieben');
    const status = () => app.container.querySelector('[role="search"] [aria-live="polite"]')?.textContent;

    await type(q, ' x ');
    await click(button(app.container, 'Suchen'));
    expect(status()).toBe('Gib mindestens 2 Zeichen ein.');
    expect(placeCalls(s)).toEqual([]);

    await type(q, 'Nirgendwo');
    await click(button(app.container, 'Suchen'));
    expect(status()).toBe('Keine Orte gefunden.');
    expect(hitList(app.container)).toBeNull();

    s.fail['GET /api/places'] = 500;
    await type(q, 'Irgendwo');
    await click(button(app.container, 'Suchen'));
    expect(status()).toBe('Die Ortssuche hat nicht geklappt. Versuche es noch einmal oder wähle den Ort direkt auf der Karte.');
    expect(app.text()).not.toContain('server text');
    // Again: a new request.
    delete s.fail['GET /api/places'];
    s.places = [CHEMNITZ];
    await click(button(app.container, 'Suchen'));
    expect(placeCalls(s)).toEqual(['/api/places?q=Nirgendwo', '/api/places?q=Irgendwo', '/api/places?q=Irgendwo']);
    expect(status()).toBe('Keine Orte gefunden.');
  });

  it('speaks English', async () => {
    const s = server();
    s.places = [CHEMNITZ];
    const app = await renderApp({ path: '/apiaries/create', language: 'en' });
    await click(button(app.container, 'Choose the place on the map'));
    await until(() => fake.state.map !== null);
    await flush();
    await type(field(app.container, 'Move the map to a place'), 'Chem');
    await click(button(app.container, 'Search'));
    expect(app.text()).toContain('1 place found.');
    expect(app.text()).toContain('Place data: GeoNames (CC BY 4.0)');
    await click(button(app.container, 'Chemnitz – Sachsen, DEKreisfreie Stadt Chemnitz'));
    expect(app.text()).toContain('Map moved to Chemnitz. Now tap the exact spot.');
  });

  it('is not there without a map: map off or no network', async () => {
    const s = server();
    s.me = { ...s.me, map: null };
    let app = await renderApp({ path: '/apiaries/create' });
    expect(queryButton(app.container, 'Ort auf der Karte wählen')).toBeUndefined();
    expect(app.container.querySelector('[role="search"]')).toBeNull();

    s.me = { ...s.me, map: { tiles: TILES, attribution: null } };
    document.body.innerHTML = '';
    app = await renderApp({ path: '/apiaries/create' });
    await openMap(app.container);
    expect(app.container.querySelector('[role="search"]')).not.toBeNull();
    setOnline(false);
    await flush();
    expect(app.container.querySelector('[role="search"]')).toBeNull();
  });
});

const GEOCODER = 'https://geo.example/nominatim';
const WALDWEG = { lat: '50.8336', lon: '12.9247', place_rank: 26, display_name: 'Waldweg, Kaßberg, Chemnitz, Sachsen, Deutschland' };
const CHEMNITZ_GEO = { lat: '50.8322608', lon: '12.9252977', place_rank: 16, display_name: 'Chemnitz, Sachsen, <b>Deutschland</b>' };

/**
 * The module of server() plus a geocoder at GEOCODER: its requests go to
 * geocoded, everything else to the module.
 */
function withGeocoder(s: FakeServer, answer: unknown = [WALDWEG, CHEMNITZ_GEO]) {
  s.me = { ...s.me, geocoder: { url: GEOCODER } };
  const geocoded = vi.fn(async (_url: string, _init?: RequestInit) => new Response(JSON.stringify(answer), { status: 200 }));
  vi.stubGlobal('fetch', (input: RequestInfo | URL, init?: RequestInit) =>
    String(input).startsWith(`${GEOCODER}/`) ? geocoded(String(input), init) : s.fetch(input, init),
  );
  return geocoded;
}

const onlineHits = (root: ParentNode) => root.querySelector<HTMLElement>('ul[aria-label="Gefundene Adressen"]');
const onlineStatus = (root: ParentNode) => button(root, 'Adresse online suchen').parentElement!.querySelector('[aria-live="polite"]')?.textContent;

describe('address search online', () => {
  it('is not there without a geocoder', async () => {
    const s = server();
    s.places = [CHEMNITZ];
    const app = await renderApp({ path: '/apiaries/create' });
    await openMap(app.container);
    expect(queryButton(app.container, 'Adresse online suchen')).toBeUndefined();
    expect(app.text()).not.toContain('Der Dienst sieht deine IP-Adresse und den Suchbegriff');
    expect(field(app.container, 'Karte zu einem Ort verschieben').maxLength).toBe(64);
    await type(field(app.container, 'Karte zu einem Ort verschieben'), 'Waldweg');
    await click(button(app.container, 'Suchen'));
    expect(app.text()).toContain('Keine Orte gefunden.');
    expect(app.text()).not.toContain('Adresse online suchen');
  });

  it('shows the host before any click and sends only on a click, once, never while typing or with the own search', async () => {
    const s = server();
    const geocoded = withGeocoder(s);
    const app = await renderApp({ path: '/apiaries/create' });
    await openMap(app.container);
    const online = button(app.container, 'Adresse online suchen');
    const hint = document.getElementById(online.getAttribute('aria-describedby')!);
    expect(hint?.textContent).toBe('Sucht bei geo.example. Der Dienst sieht deine IP-Adresse und den Suchbegriff.');
    const credit = button(app.container, '© OpenStreetMap-Mitwirkende (ODbL)') as HTMLAnchorElement;
    expect(credit.parentElement?.textContent).toBe('Suchdaten © OpenStreetMap-Mitwirkende (ODbL), Nominatim');
    expect(credit.href).toBe('https://www.openstreetmap.org/copyright');
    expect(credit.target).toBe('_blank');
    expect(credit.rel).toBe('noopener noreferrer');

    const q = field(app.container, 'Karte zu einem Ort verschieben');
    expect(q.maxLength).toBe(200);
    await type(q, 'Wald');
    await type(q, 'Waldweg Chemnitz');
    await click(button(app.container, 'Suchen'));
    await key(q, 'Enter');
    // The own index found nothing: it says where streets are, but sends nothing on its own.
    expect(app.container.querySelector('[role="search"] [aria-live="polite"]')?.textContent).toBe(
      'Keine Orte gefunden. Straßen und Adressen findet „Adresse online suchen“.',
    );
    expect(placeCalls(s)).toEqual(['/api/places?q=Waldweg%20Chemnitz']);
    expect(geocoded).not.toHaveBeenCalled();

    await click(online);
    expect(geocoded).toHaveBeenCalledTimes(1);
    const [url, init] = geocoded.mock.calls[0]!;
    expect(url).toBe(`${GEOCODER}/search?q=Waldweg+Chemnitz&format=jsonv2&limit=5&accept-language=de`);
    expect(init).toMatchObject({ credentials: 'omit', referrerPolicy: 'strict-origin' });
    expect(onlineStatus(app.container)).toBe('2 Adressen gefunden.');
    expect([...onlineHits(app.container)!.querySelectorAll('button')].map((b) => b.textContent)).toEqual([
      'Waldweg, Kaßberg, Chemnitz, Sachsen, Deutschland',
      'Chemnitz, Sachsen, <b>Deutschland</b>',
    ]);
    expect(onlineHits(app.container)!.querySelector('b')).toBeNull();
    // At once again: blocked, nothing goes out.
    expect(online.getAttribute('aria-disabled')).toBe('true');
    await click(online);
    expect(geocoded).toHaveBeenCalledTimes(1);
    expect(s.sent).toEqual([]);
  });

  it('a hit pans the map; marker and fields stay', async () => {
    const s = server();
    withGeocoder(s);
    const app = await renderApp({ path: '/apiaries/create' });
    await openMap(app.container);
    await type(field(app.container, 'Karte zu einem Ort verschieben'), 'Waldweg Chemnitz');
    await click(button(app.container, 'Adresse online suchen'));
    await click(button(app.container, 'Waldweg, Kaßberg, Chemnitz, Sachsen, Deutschland'));
    expect(fake.state.map?.center).toEqual([50.8336, 12.9247]);
    expect(fake.state.map?.zoom).toBe(17);
    expect(onlineHits(app.container)).toBeNull();
    expect(document.activeElement).toBe(fake.state.map?.getContainer());
    expect(onlineStatus(app.container)).toBe(
      'Karte zu Waldweg, Kaßberg, Chemnitz, Sachsen, Deutschland verschoben. Tippe jetzt auf den genauen Standort.',
    );
    expect(fake.state.marker).toBeNull();
    expect(value(app.container, 'Breitengrad')).toBe('');
    expect(value(app.container, 'Längengrad')).toBe('');
  });

  it('says when the text is too short or too long and when the search failed, and drops what is not sound', async () => {
    const s = server();
    const geocoded = withGeocoder(s, [WALDWEG, { ...CHEMNITZ_GEO, lat: '91' }, { ...CHEMNITZ_GEO, display_name: undefined }]);
    const app = await renderApp({ path: '/apiaries/create' });
    await openMap(app.container);
    const q = field(app.container, 'Karte zu einem Ort verschieben');
    await type(q, ' ab ');
    await click(button(app.container, 'Adresse online suchen'));
    expect(onlineStatus(app.container)).toBe('Gib für die Adresssuche 3 bis 200 Zeichen ein.');
    await type(q, 'x'.repeat(201));
    await click(button(app.container, 'Adresse online suchen'));
    expect(onlineStatus(app.container)).toBe('Gib für die Adresssuche 3 bis 200 Zeichen ein.');
    // The own index takes 64 at most and says so.
    await click(button(app.container, 'Suchen'));
    expect(app.text()).toContain('Die Ortssuche nimmt höchstens 64 Zeichen. Für eine Adresse nimm „Adresse online suchen“.');
    expect(placeCalls(s)).toEqual([]);
    expect(geocoded).not.toHaveBeenCalled();

    // The second between two searches (a timer and Date.now()) passes in fake time.
    vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout', 'Date'] });
    onTestFinished(() => {
      vi.useRealTimers();
    });
    await type(q, 'Waldweg');
    await click(button(app.container, 'Adresse online suchen'));
    expect(onlineStatus(app.container)).toBe('1 Adresse gefunden.');

    geocoded.mockResolvedValueOnce(new Response('{"error":"Too many requests"}', { status: 429 }));
    await act(() => vi.advanceTimersByTimeAsync(GAP_MS));
    await type(q, 'Feldweg');
    await click(button(app.container, 'Adresse online suchen'));
    expect(geocoded).toHaveBeenCalledTimes(2);
    expect(onlineStatus(app.container)).toBe(
      'Die Adresssuche hat nicht geklappt. Versuche es gleich noch einmal oder wähle den Ort direkt auf der Karte.',
    );
    expect(app.text()).not.toContain('Too many requests');
  });

  it('speaks English', async () => {
    const s = server();
    const geocoded = withGeocoder(s);
    const app = await renderApp({ path: '/apiaries/create', language: 'en' });
    await click(button(app.container, 'Choose the place on the map'));
    await until(() => fake.state.map !== null);
    await flush();
    expect(app.text()).toContain('Searches at geo.example. The service sees your IP address and the search text.');
    expect(app.text()).toContain('Search data © OpenStreetMap contributors (ODbL), Nominatim');
    await type(field(app.container, 'Move the map to a place'), 'Waldweg');
    await click(button(app.container, 'Search address online'));
    expect(geocoded.mock.calls[0]![0]).toContain('accept-language=en');
    expect(app.text()).toContain('2 addresses found.');
  });
});

describe('"Meinen Standort übernehmen"', () => {
  it('asks the device on a click only and says when it was refused', async () => {
    server();
    const getCurrentPosition = vi.fn();
    Object.defineProperty(navigator, 'geolocation', { configurable: true, value: { getCurrentPosition } });
    const app = await renderApp({ path: '/apiaries/create' });
    await flush();
    expect(getCurrentPosition).not.toHaveBeenCalled();
    await click(button(app.container, 'Meinen Standort übernehmen'));
    expect(getCurrentPosition).toHaveBeenCalledTimes(1);
    const [, fail] = getCurrentPosition.mock.calls[0]! as [unknown, (e: unknown) => void];
    await act(async () => fail({ code: 1, PERMISSION_DENIED: 1 }));
    expect(app.container.querySelector('[role="alert"]')?.textContent).toBe(
      'Der Zugriff auf den Standort wurde abgelehnt. Erlaube ihn in den Einstellungen des Browsers oder trage die Koordinaten von Hand ein.',
    );
    expect(value(app.container, 'Breitengrad')).toBe('');

    await click(button(app.container, 'Meinen Standort übernehmen'));
    expect(app.container.querySelector('[role="alert"]')).toBeNull();
    const [, fail2] = getCurrentPosition.mock.calls[1]! as [unknown, (e: unknown) => void];
    await act(async () => fail2({ code: 3 }));
    expect(app.text()).toContain('Der Standort ließ sich nicht ermitteln.');
  });

  it('is not there without geolocation in the browser', async () => {
    server();
    const app = await renderApp({ path: '/apiaries/create' });
    expect(queryButton(app.container, 'Meinen Standort übernehmen')).toBeUndefined();
  });
});
