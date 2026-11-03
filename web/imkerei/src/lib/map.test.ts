import { describe, expect, it } from 'vitest';
import {
  attributionHtml,
  coordinateText,
  escapeHtml,
  GERMANY,
  overviewView,
  parseCoordinate,
  placedApiaries,
  placeOf,
  round6,
  startView,
  tileHost,
} from './map';

describe('map helpers', () => {
  it.each([
    [50.123456789, 50.123457],
    [-0.0000001, 0],
    [12.9167, 12.9167],
    [-179.9999996, -180],
  ])('round6(%s) = %s', (n, want) => {
    expect(round6(n)).toBe(want);
    expect(Object.is(round6(n), -0)).toBe(false);
  });

  it('writes coordinates with a point and at most 6 decimals', () => {
    expect(coordinateText(50.833312345)).toBe('50.833312');
    expect(coordinateText(12)).toBe('12');
  });

  it.each([
    ['', 90, null],
    ['  ', 90, null],
    ['51,05', 90, 51.05],
    ['-12.5', 180, -12.5],
    ['91', 90, undefined],
    ['abc', 90, undefined],
    ['-', 90, undefined],
  ] as const)('parseCoordinate(%j, %s)', (v, limit, want) => {
    expect(parseCoordinate(v, limit)).toBe(want);
  });

  it('a place needs both fields valid; both empty is no place', () => {
    expect(placeOf('50,8', '12.9')).toEqual([50.8, 12.9]);
    expect(placeOf('', '')).toBeNull();
    expect(placeOf('50.8', '')).toBeUndefined();
    expect(placeOf('50.8', '200')).toBeUndefined();
  });

  it('starts at the marker, else an own apiary, else Germany', () => {
    expect(startView([50.8, 12.9], [[51, 13]])).toEqual({ center: [50.8, 12.9], zoom: 15 });
    expect(startView(null, [null, [51, 13], [52, 14]])).toEqual({ center: [51, 13], zoom: 12 });
    expect(startView(undefined, [null])).toEqual(GERMANY);
    expect(GERMANY.zoom).toBe(5);
  });

  it('names the host of the tiles', () => {
    expect(tileHost('https://tile.openstreetmap.org/{z}/{x}/{y}.png')).toBe('tile.openstreetmap.org');
    expect(tileHost('http://tiles-test2345.localhost:8399/{z}/{x}/{y}.png')).toBe('tiles-test2345.localhost:8399');
  });

  it('escapes the attribution of the environment, links OpenStreetMap by default', () => {
    expect(escapeHtml(`<img src=x onerror="a('b')"> & co`)).toBe('&lt;img src=x onerror=&quot;a(&#39;b&#39;)&quot;&gt; &amp; co');
    const tiles = 'https://tile.example/{z}/{x}/{y}.png';
    expect(attributionHtml({ tiles, attribution: '<b>Verein</b>' }, 'x')).toBe('&lt;b&gt;Verein&lt;/b&gt;');
    expect(attributionHtml({ tiles, attribution: null }, 'OpenStreetMap-Mitwirkende')).toBe(
      '© <a href="https://www.openstreetmap.org/copyright" target="_blank" rel="noopener noreferrer">OpenStreetMap-Mitwirkende</a>',
    );
  });

  it('puts only apiaries with both coordinates on the overview, in the order of the list', () => {
    const a = (id: string, latitude: number | null, longitude: number | null) => ({ id, name: `Stand ${id}`, latitude, longitude });
    expect(placedApiaries([a('1', 51, 13), a('2', null, 13), a('3', 51, null), a('4', null, null), a('5', 0, 0)])).toEqual([
      { id: '1', name: 'Stand 1', latLng: [51, 13] },
      { id: '5', name: 'Stand 5', latLng: [0, 0] },
    ]);
    expect(placedApiaries([])).toEqual([]);
  });

  it.each([
    ['no point', [], GERMANY],
    ['one point', [[50.8, 12.9]], { center: [50.8, 12.9], zoom: 15 }],
    [
      'the same point twice',
      [
        [50.8, 12.9],
        [50.8, 12.9],
      ],
      { center: [50.8, 12.9], zoom: 15 },
    ],
    [
      'several points',
      [
        [50.8, 12.9],
        [48.1, 13.5],
        [53.5, 9.9],
      ],
      {
        bounds: [
          [48.1, 9.9],
          [53.5, 13.5],
        ],
        padding: 32,
        maxZoom: 15,
      },
    ],
  ] as const)('overviewView: %s', (_, points, want) => {
    expect(overviewView(points)).toEqual(want);
  });
});
