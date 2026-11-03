// Choosing the place in the form of an apiary, with a Leaflet double: the
// real Leaflet cannot be clicked or dragged in jsdom (map.test.tsx covers
// what it draws; the browser check web/e2e/flows/imkerei/karte.spec.ts
// clicks the real map).
import { act } from 'react';
import { afterEach, describe, expect, it, vi } from 'vitest';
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
    constructor(_el: HTMLElement, options: { center: Pair; zoom: number; maxZoom: number }) {
      super();
      this.center = options.center;
      this.zoom = options.zoom;
      state.map = this;
      state.options = options;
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
