// The map with the real Leaflet in jsdom: what loads when, the tiles, the
// attribution. The picking is in map-pick.test.tsx with a Leaflet double.
import { describe, expect, it, vi } from 'vitest';
import { apiary, FakeServer, ME } from './test/fake-server';
import { bindTab, button, click, flush, queryButton, renderApp } from './test/helpers';
import { setOnline } from './test/setup';

const loaded = vi.hoisted(() => ({ count: 0 }));
vi.mock('leaflet', async (importOriginal) => {
  loaded.count++;
  return importOriginal();
});

const TILES = 'https://tiles.example/{z}/{x}/{y}.png';

function server(attribution: string | null = null) {
  const s = new FakeServer().install();
  s.me = { ...s.me, map: { tiles: TILES, attribution } };
  s.apiaries = [apiary()];
  return s;
}

async function until(check: () => boolean) {
  for (let i = 0; i < 50 && !check(); i++) await flush();
  expect(check()).toBe(true);
}

const tiles = () => [...document.querySelectorAll('img')].filter((img) => img.src.startsWith('https://tiles.example/'));

describe('map on the page of an apiary', () => {
  it('loads Leaflet and tiles only after "Karte anzeigen", with the origin as Referer', async () => {
    server();
    const app = await renderApp({ path: '/apiaries/a1' });
    expect(app.text()).toContain('50,8333, 12,9167');
    expect(app.text()).toContain('Lädt Kartenbilder von tiles.example. Der Dienst sieht dabei deine IP-Adresse und den Kartenausschnitt.');
    await flush();
    expect(loaded.count).toBe(0);
    expect(document.querySelectorAll('img')).toHaveLength(0);
    expect(document.querySelector('.leaflet-container')).toBeNull();

    await click(button(app.container, 'Karte anzeigen'));
    await until(() => tiles().length > 0);
    expect(loaded.count).toBe(1);
    for (const img of tiles()) expect(img.referrerPolicy).toBe('strict-origin');
    const map = app.container.querySelector('[role="region"][aria-label="Karte mit dem Ort des Stands"]');
    expect(map?.classList.contains('leaflet-container')).toBe(true);
    // The zoom buttons speak German too.
    expect(map!.querySelector('.leaflet-control-zoom-in')?.getAttribute('aria-label')).toBe('Vergrößern');
    expect(map!.querySelector('.leaflet-control-zoom-out')?.getAttribute('title')).toBe('Verkleinern');
    // Only showing: the marker is no control.
    const marker = map!.querySelector('.apiary-map-marker');
    expect(marker?.getAttribute('title')).toBe('Ort des Stands');
    expect(marker?.getAttribute('role')).toBeNull();
    expect(marker?.querySelector('svg')?.getAttribute('style')).toBeNull();
    // The default credit of OpenStreetMap with its link, in a new tab.
    const credit = map!.querySelector('.leaflet-control-attribution')!;
    expect(credit.textContent).toContain('© OpenStreetMap-Mitwirkende');
    const link = credit.querySelector('a[href="https://www.openstreetmap.org/copyright"]');
    expect(link?.getAttribute('rel')).toBe('noopener noreferrer');
    expect(queryButton(app.container, 'Karte anzeigen')).toBeUndefined();

    // Leaving the page removes the tiles without a data: image (CSP).
    const shown = tiles();
    await app.go('/apiaries');
    expect(document.querySelector('.leaflet-container')).toBeNull();
    for (const img of shown) expect(img.getAttribute('src') ?? '').not.toMatch(/^data:/);
  });

  it('shows IMKEREI_MAP_ATTRIBUTION as text, never as HTML', async () => {
    server('<img src=x onerror="alert(1)"> Kacheln & Co');
    const app = await renderApp({ path: '/apiaries/a1', language: 'en' });
    await click(button(app.container, 'Show map'));
    await until(() => tiles().length > 0);
    const credit = app.container.querySelector('.leaflet-control-attribution')!;
    expect(credit.textContent).toContain('<img src=x onerror="alert(1)"> Kacheln & Co');
    expect(credit.querySelector('img')).toBeNull();
    expect(credit.textContent).not.toContain('OpenStreetMap');
  });

  it('has no map button with the map off, without coordinates or without network', async () => {
    const s = server();
    s.me = { ...s.me, map: null };
    let app = await renderApp({ path: '/apiaries/a1' });
    expect(app.text()).toContain('50,8333, 12,9167');
    expect(queryButton(app.container, 'Karte anzeigen')).toBeUndefined();

    s.me = { ...s.me, map: { tiles: TILES, attribution: null } };
    s.apiaries = [apiary({ latitude: null, longitude: null })];
    app = await renderApp({ path: '/apiaries/a1' });
    expect(app.text()).toContain('Keine Koordinaten angegeben');
    expect(queryButton(app.container, 'Karte anzeigen')).toBeUndefined();

    s.apiaries = [apiary()];
    document.body.innerHTML = '';
    app = await renderApp({ path: '/apiaries/a1' });
    expect(queryButton(app.container, 'Karte anzeigen')).toBeDefined();
    setOnline(false);
    await flush();
    expect(queryButton(app.container, 'Karte anzeigen')).toBeUndefined();
    expect(app.text()).toContain('50,8333, 12,9167');
  });

  it('has no map with the /api/me of the offline store', async () => {
    const s = server();
    await bindTab(ME);
    s.fail['GET /api/me'] = 0;
    const app = await renderApp({ path: '/apiaries/a1' });
    expect(app.text()).toContain('50,8333, 12,9167');
    expect(queryButton(app.container, 'Karte anzeigen')).toBeUndefined();
  });
});
