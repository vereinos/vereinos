import type { Locator, Request } from '@playwright/test';
import { env } from '../../src/env.ts';
import { expect, test } from '../../src/check.ts';
import { pageFetch } from '../../src/fetch.ts';
import { names, signIn, t } from './steps.ts';

/** The tile host of the test core (core/cmd/vos-testcore/tiles.go, IMKEREI_MAP_TILES in scripts/browsercheck). */
const TILE_HOST = 'tiles-test2345.localhost:8399';
/** The geocoder of the test core (core/cmd/vos-testcore/geocoder.go, IMKEREI_GEOCODER in scripts/browsercheck). */
const GEOCODER_HOST = 'geocoder-test2345.localhost:8399';
/** The first hit of the fixed answer of the test geocoder. */
const WALDWEG = 'Waldweg, Kaßberg, Chemnitz, Sachsen, 09112, Deutschland';

// 2h-i: the place of a new apiary chosen on the map (2h-iii-a: after a
// place search), then the map on its page. No tile request before the click; every tile request carries the
// origin of the module as Referer (strict-origin, against the no-referrer
// of the ingress); the CSP with the foreign tile host lets the tiles through.
// 2h-iii-b: the address search online asks the geocoder of the test core on
// a click only; no request leaves for any other host.
test('Karte', async ({ page, vos }, info) => {
  const n = names(info, 'Karte');
  const tiles: Request[] = [];
  const geocodes: Request[] = [];
  const foreign: string[] = [];
  const own = new Set([new URL(env.moduleURL).host, 'localhost:8399', TILE_HOST, GEOCODER_HOST]);
  page.on('request', (r) => {
    const u = new URL(r.url());
    if (u.host === TILE_HOST) tiles.push(r);
    if (u.host === GEOCODER_HOST) geocodes.push(r);
    if ((u.protocol === 'http:' || u.protocol === 'https:') && !own.has(u.host)) foreign.push(r.url());
  });
  await signIn(page, vos);

  const create = new RegExp(`^(${t('apiary.create')}|${t('apiary.createFirst')})$`);
  await page.getByRole('link', { name: create }).first().click();
  await expect(page.getByRole('heading', { level: 1, name: t('apiary.createTitle') })).toBeVisible();
  await page.getByLabel(t('apiary.field.name'), { exact: true }).fill(n.apiary);
  const choose = page.getByRole('button', { name: t('apiary.map.choose'), exact: true });
  await expect(choose).toBeVisible();
  await expect(page.getByText(t('apiary.map.hint', { host: TILE_HOST }))).toBeVisible();
  await vos.check('Stand anlegen, Karte noch zu');
  expect(tiles, 'tile requests before the click').toHaveLength(0);

  await choose.click();
  const picker = page.getByRole('region', { name: t('apiary.map.labelEdit') });
  await expect(picker).toBeVisible();
  await expect(picker.locator('img.leaflet-tile-loaded').first()).toBeVisible();

  // 2h-iii-a: the place search of the module pans the map to the hit (a
  // city: zoom 11); the marker is still set by a click, the fields stay empty.
  const latitude = page.getByLabel(t('apiary.field.latitude'), { exact: true });
  const longitude = page.getByLabel(t('apiary.field.longitude'), { exact: true });
  const search = page.getByRole('search', { name: t('apiary.map.search.label') });
  await expect(search.getByRole('link', { name: 'GeoNames (CC BY 4.0)', exact: true })).toHaveAttribute('href', 'https://www.geonames.org/');
  const places: string[] = [];
  page.on('request', (r) => {
    if (new URL(r.url()).pathname === '/api/places') places.push(r.url());
  });
  const query = search.getByRole('searchbox', { name: t('apiary.map.search.label'), exact: true });
  await expect(query).toHaveAttribute('placeholder', t('apiary.map.search.placeholder'));
  await query.fill('Chemnitz');
  expect(places, 'requests while typing').toHaveLength(0);
  await search.getByRole('button', { name: t('apiary.map.search.submit'), exact: true }).click();
  const hits = search.getByRole('list', { name: t('apiary.map.search.hits') });
  const hit = hits
    .getByRole('button')
    .filter({ hasText: t('apiary.map.search.hit', { name: 'Chemnitz', region: 'Sachsen', country: 'DE' }) });
  await expect(hit).toHaveCount(1);
  expect(places).toHaveLength(1);
  await vos.check('Ortssuche mit Treffern');
  const beforeHit = tiles.length;
  await hit.click();
  await expect(hits).toHaveCount(0);
  await expect(search.getByText(t('apiary.map.search.moved', { name: 'Chemnitz' }), { exact: true })).toBeVisible();
  await expect(picker).toBeFocused();
  await expect
    .poll(() => tiles.slice(beforeHit).some((r) => /^\/11\/\d+\/\d+\.png$/.test(new URL(r.url()).pathname)), {
      message: 'tiles of zoom 11 around the hit',
    })
    .toBe(true);
  await expect(picker.locator('.apiary-map-marker')).toHaveCount(0);
  await expect(latitude).toHaveValue('');
  await expect(longitude).toHaveValue('');

  // 2h-iii-b: the address search online, with the note before the click;
  // a street pans the map to zoom 17, the fields stay empty.
  const online = search.getByRole('button', { name: t('apiary.map.online.submit'), exact: true });
  await expect(search.getByText(t('apiary.map.online.hint', { host: GEOCODER_HOST }), { exact: true })).toBeVisible();
  await expect(search.getByRole('link', { name: `© ${t('apiary.map.osm')} (ODbL)`, exact: true })).toHaveAttribute(
    'href',
    'https://www.openstreetmap.org/copyright',
  );
  await query.fill('Waldweg Chemnitz');
  expect(geocodes, 'geocoder requests before the click').toHaveLength(0);
  await online.click();
  const addresses = search.getByRole('list', { name: t('apiary.map.online.hits') });
  const address = addresses.getByRole('button', { name: WALDWEG, exact: true });
  await expect(address).toBeVisible();
  expect(geocodes).toHaveLength(1);
  const asked = new URL(geocodes[0]!.url());
  expect(asked.pathname).toBe('/search');
  expect(Object.fromEntries(asked.searchParams)).toEqual({ q: 'Waldweg Chemnitz', format: 'jsonv2', limit: '5', 'accept-language': 'de' });
  expect((await geocodes[0]!.allHeaders())['referer']).toBe(new URL(env.moduleURL).origin + '/');
  await vos.check('Adresssuche online mit Treffern');
  const beforeAddress = tiles.length;
  await address.click();
  await expect(addresses).toHaveCount(0);
  await expect(search.getByText(t('apiary.map.search.moved', { name: WALDWEG }), { exact: true })).toBeVisible();
  await expect(picker).toBeFocused();
  await expect
    .poll(() => tiles.slice(beforeAddress).some((r) => /^\/17\/\d+\/\d+\.png$/.test(new URL(r.url()).pathname)), {
      message: 'tiles of zoom 17 around the address',
    })
    .toBe(true);
  await expect(picker.locator('.apiary-map-marker')).toHaveCount(0);
  await expect(latitude).toHaveValue('');
  await expect(longitude).toHaveValue('');
  expect(geocodes).toHaveLength(1);
  // A tap on the phone, a click on the desktop. The map goes to the middle
  // of the screen first: on the phone the menu bar covers the bottom, and
  // the locator checks that nothing covers the spot.
  await picker.evaluate((el) => el.scrollIntoView({ block: 'center' }));
  const box = (await picker.boundingBox())!;
  const spot = { position: { x: box.width / 2 + 24, y: box.height / 2 + 16 } };
  if (info.project.use.hasTouch) await picker.tap(spot);
  else await picker.click(spot);
  await expect(picker.locator('.apiary-map-marker')).toBeVisible();
  // Near the Waldweg (50.8336, 12.9247): the click is a few pixels off the middle at zoom 17.
  await expect(latitude).toHaveValue(/^50\.83\d{0,4}$/);
  await expect(longitude).toHaveValue(/^12\.92\d{0,4}$/);
  await expectTokens(picker);
  await vos.check('Ort auf der Karte gewählt');

  await page.getByRole('button', { name: t('action.create'), exact: true }).click();
  await expect(page.getByRole('heading', { level: 1, name: n.apiary })).toBeVisible();
  await expect(page.getByText(t('apiary.field.coordinates'), { exact: true })).toBeVisible();
  await expect(page.getByText(t('apiary.noCoordinates'))).toHaveCount(0);
  const before = tiles.length;
  const show = page.getByRole('button', { name: t('apiary.map.show'), exact: true });
  await expect(show).toBeVisible();
  await vos.check('Stand mit Kartenknopf');
  expect(tiles.length, 'tile requests before "Karte anzeigen"').toBe(before);

  await show.click();
  const map = page.getByRole('region', { name: t('apiary.map.label') });
  await expect(map).toBeVisible();
  await expect(map.locator('img.leaflet-tile-loaded').first()).toBeVisible();
  await expect(map.locator('.apiary-map-marker')).toBeVisible();
  const credit = map.locator('.leaflet-control-attribution');
  await expect(credit).toContainText(`© ${t('apiary.map.osm')}`);
  await expect(credit.getByRole('link', { name: t('apiary.map.osm') })).toHaveAttribute('href', 'https://www.openstreetmap.org/copyright');
  await expectTokens(map);
  await vos.check('Karte am Stand');

  // The shell of the module allows images from the tile host (the CSP of
  // the report is that of the first answer, the redirect of /login).
  const csp = (await pageFetch(page, 'GET', '/apiaries')).headers['content-security-policy'];
  expect(csp).toContain(`img-src 'self' http://${TILE_HOST};`);
  expect(csp).toContain(`connect-src 'self' http://localhost:8399 http://${GEOCODER_HOST};`);

  expect(tiles.length).toBeGreaterThan(before);
  const origin = new URL(env.moduleURL).origin + '/';
  for (const r of tiles) {
    expect((await r.allHeaders())['referer'], r.url()).toBe(origin);
  }
  expect(foreign, 'requests to other hosts').toEqual([]);
});

/**
 * The controls of the map carry the M3 tokens, not Leaflet's own colours.
 * leaflet.css is loaded with the map, after the CSS of the module, and
 * wins every tie of specificity (it made the attribution bar white in the
 * dark theme). Compared with the token as the browser resolves it.
 */
async function expectTokens(map: Locator) {
  const parts: [string, string, string, string][] = [
    ['.leaflet-control-attribution', 'background-color', 'var(--color-surface-container)', 'attribution'],
    ['.leaflet-control-attribution', 'color', 'var(--color-on-surface)', 'attribution text'],
    ['.leaflet-bar a', 'background-color', 'var(--color-surface-container)', 'zoom button'],
    ['.leaflet-bar', 'border-top-color', 'var(--color-outline)', 'zoom bar'],
  ];
  const seen = await map.evaluate((el, parts) => {
    const probe = el.appendChild(document.createElement('span'));
    const out = parts.map(([sel, prop, token, part]) => {
      probe.style.setProperty(prop, token);
      const want = getComputedStyle(probe).getPropertyValue(prop);
      return { part, want, got: getComputedStyle(el.querySelector(sel)!).getPropertyValue(prop) };
    });
    probe.remove();
    return out;
  }, parts);
  for (const { part, got, want } of seen) expect(got, part).toBe(want);
}
