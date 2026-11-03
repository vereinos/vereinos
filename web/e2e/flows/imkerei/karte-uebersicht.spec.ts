import type { Page, Request } from '@playwright/test';
import { env } from '../../src/env.ts';
import { expect, test } from '../../src/check.ts';
import { names, signIn, t } from './steps.ts';

/** The tile host of the test core (core/cmd/vos-testcore/tiles.go, IMKEREI_MAP_TILES in scripts/browsercheck). */
const TILE_HOST = 'tiles-test2345.localhost:8399';

const PROJECTS = ['mobile-hell', 'mobile-dunkel', 'desktop-hell', 'desktop-dunkel'];

/** "<n> Stand/Stände ohne Ort …" for any n: all flows share one database. */
const UNPLACED = new RegExp(
  `^(${['unplaced_one', 'unplaced_other']
    .map((k) => t(`apiary.map.${k}`, { count: '\u0000' }).replace(/[.*+?^${}()|[\]\\]/g, '\\$&').replace('\u0000', '\\d+'))
    .join('|')})$`,
);

/** Creates an apiary through the form, with coordinates when given, and goes back to the list. */
async function createApiary(page: Page, name: string, place?: readonly [number, number]) {
  await page.goto('/apiaries/create');
  await expect(page.getByRole('heading', { level: 1, name: t('apiary.createTitle') })).toBeVisible();
  await page.getByLabel(t('apiary.field.name'), { exact: true }).fill(name);
  if (place) {
    await page.getByLabel(t('apiary.field.latitude'), { exact: true }).fill(String(place[0]));
    await page.getByLabel(t('apiary.field.longitude'), { exact: true }).fill(String(place[1]));
  }
  await page.getByRole('button', { name: t('action.create'), exact: true }).click();
  await expect(page.getByRole('heading', { level: 1, name })).toBeVisible();
}

// 2h-ii: the list of apiaries switched to the overview map. No tile
// request before "Karte", not even with ?ansicht=karte in the address
// (2h-iii-a); a marker opens its apiary, "back" and a reload show the map
// again; every tile request carries the origin of the module as Referer.
test('Karte-Übersicht', async ({ page, vos }, info) => {
  const n = names(info, 'Übersicht');
  const near = `${n.apiary} Süd`;
  const far = `${n.apiary} Nord`;
  const none = `${n.apiary} ohne Ort`;
  // The projects run side by side on one database: their markers stand
  // apart, about 50 px at the zoom of the whole overview.
  const lng = 6.5 + 2.4 * Math.max(0, PROJECTS.indexOf(info.project.name));
  const tiles: Request[] = [];
  page.on('request', (r) => {
    if (new URL(r.url()).host === TILE_HOST) tiles.push(r);
  });
  await signIn(page, vos);
  await createApiary(page, near, [48.2, lng]);
  await createApiary(page, far, [54, lng]);
  await createApiary(page, none);

  // 2h-iii-a: a link from elsewhere, a bookmark or a new tab with the
  // parameter shows the list and loads no tile; only the click does.
  await page.goto('/apiaries?ansicht=karte');
  await expect(page.getByRole('heading', { level: 1, name: t('apiary.listTitle') })).toBeVisible();
  await expect(page.getByRole('link', { name: none, exact: true })).toBeVisible();
  await expect(page.getByRole('button', { name: t('apiary.view.list'), exact: true })).toHaveAttribute('aria-pressed', 'true');
  await expect(page.getByRole('region', { name: t('apiary.map.overviewLabel') })).toHaveCount(0);
  expect(tiles, 'tile requests from ?ansicht=karte without a click').toHaveLength(0);

  await page.goto('/apiaries');
  await expect(page.getByRole('heading', { level: 1, name: t('apiary.listTitle') })).toBeVisible();
  const list = page.getByRole('button', { name: t('apiary.view.list'), exact: true });
  const show = page.getByRole('button', { name: t('apiary.view.map'), exact: true });
  await expect(list).toHaveAttribute('aria-pressed', 'true');
  await expect(show).toHaveAttribute('aria-pressed', 'false');
  await expect(page.getByText(t('apiary.map.hint', { host: TILE_HOST }))).toBeVisible();
  await expect(page.getByRole('link', { name: none, exact: true })).toBeVisible();
  await vos.check('Stand-Liste mit Umschalter');
  expect(tiles, 'tile requests before "Karte"').toHaveLength(0);

  await show.click();
  await expect(page).toHaveURL(/[?&]ansicht=karte\b/);
  await expect(show).toHaveAttribute('aria-pressed', 'true');
  const map = page.getByRole('region', { name: t('apiary.map.overviewLabel') });
  await expect(map).toBeVisible();
  await expect(map.locator('img.leaflet-tile-loaded').first()).toBeVisible();
  const markerOf = (name: string) => map.getByRole('button', { name: t('apiary.map.open', { name }), exact: true });
  await expect(markerOf(near)).toBeVisible();
  await expect(markerOf(far)).toBeVisible();
  await expect(markerOf(near)).toHaveAttribute('title', near);
  await expect(markerOf(none)).toHaveCount(0);
  const credit = map.locator('.leaflet-control-attribution');
  await expect(credit).toContainText(`© ${t('apiary.map.osm')}`);
  await expect(page.getByText(UNPLACED)).toBeVisible();
  await vos.check('Übersichtskarte');

  // A tap on the phone, a click on the desktop; the map goes to the middle
  // of the screen first, the menu bar of the phone covers the bottom.
  await map.evaluate((el) => el.scrollIntoView({ block: 'center' }));
  if (info.project.use.hasTouch) await markerOf(far).tap();
  else await markerOf(far).click();
  await expect(page.getByRole('heading', { level: 1, name: far })).toBeVisible();
  await vos.check('Stand aus der Karte');

  await page.goBack();
  await expect(page).toHaveURL(/[?&]ansicht=karte\b/);
  await expect(map).toBeVisible();
  await expect(markerOf(far)).toBeVisible();
  await vos.check('Zurück auf der Karte');
  // A reload keeps the state of the click.
  await page.reload();
  await expect(map).toBeVisible();
  await expect(markerOf(far)).toBeVisible();

  await page.getByRole('button', { name: t('apiary.view.list'), exact: true }).click();
  await expect(page).not.toHaveURL(/ansicht=/);
  await expect(map).toHaveCount(0);

  expect(tiles.length).toBeGreaterThan(0);
  const origin = new URL(env.moduleURL).origin + '/';
  for (const r of tiles) {
    expect((await r.allHeaders())['referer'], r.url()).toBe(origin);
  }
});
