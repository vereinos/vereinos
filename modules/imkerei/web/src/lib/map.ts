// Pure helpers of the maps (components/map-surface.tsx and the maps on it):
// no Leaflet here, so nothing of it loads before the click.
import type { MapConfig } from '@/types';

export type { MapConfig };

export type LatLng = readonly [lat: number, lng: number];

export interface MapView {
  center: LatLng;
  zoom: number;
}

export const OSM_COPYRIGHT = 'https://www.openstreetmap.org/copyright';
export const MAX_ZOOM = 19;
export const ZOOM_MARKER = 15;
export const ZOOM_OWN = 12;
/** Germany as a whole, when nothing else is known. */
export const GERMANY: MapView = { center: [51.1634, 10.4477], zoom: 5 };

/** Rounds to 6 decimals (about 10 cm), as the fields take it. */
export function round6(n: number): number {
  const r = Math.round(n * 1e6) / 1e6;
  return Object.is(r, -0) ? 0 : r;
}

/** A coordinate as the field shows it: rounded, with "." as decimal point. */
export function coordinateText(n: number): string {
  return String(round6(n));
}

/** A field value as a number within ±limit, null when empty, undefined when invalid. */
export function parseCoordinate(value: string, limit: number): number | null | undefined {
  const v = value.trim();
  if (v === '') return null;
  const n = Number(v.replace(',', '.'));
  return Number.isFinite(n) && n >= -limit && n <= limit ? n : undefined;
}

/**
 * The place the two fields name: a point when both are valid, null when
 * both are empty, undefined for anything else (typing, half filled).
 */
export function placeOf(latitude: string, longitude: string): LatLng | null | undefined {
  const lat = parseCoordinate(latitude, 90);
  const lng = parseCoordinate(longitude, 180);
  if (lat === null && lng === null) return null;
  if (typeof lat === 'number' && typeof lng === 'number') return [lat, lng];
  return undefined;
}

/**
 * Where the map starts: at the marker (zoom 15), else at the first own
 * apiary with coordinates (zoom 12), else Germany (zoom 5).
 */
export function startView(marker: LatLng | null | undefined, own: readonly (LatLng | null)[] = []): MapView {
  if (marker) return { center: marker, zoom: ZOOM_MARKER };
  const first = own.find((p): p is LatLng => p !== null);
  if (first) return { center: first, zoom: ZOOM_OWN };
  return GERMANY;
}

/** The host the browser loads the tiles from, for the hint at the button. */
export function tileHost(tiles: string): string {
  try {
    return new URL(tiles.replace(/\{[zxy]\}/g, '0')).host;
  } catch {
    return tiles;
  }
}

const ESCAPES: Record<string, string> = { '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' };

/** Text for HTML: Leaflet puts the attribution in with innerHTML. */
export function escapeHtml(text: string): string {
  return text.replace(/[&<>"']/g, (c) => ESCAPES[c]!);
}

/**
 * The attribution as HTML for Leaflet: the plain text of IMKEREI_MAP_ATTRIBUTION
 * escaped, else "© OpenStreetMap contributors" (osm, translated) with the link
 * to the copyright page. Leaving the app would lose the form: a new tab.
 */
export function attributionHtml(config: MapConfig, osm: string): string {
  if (config.attribution) return escapeHtml(config.attribution);
  return `© <a href="${OSM_COPYRIGHT}" target="_blank" rel="noopener noreferrer">${escapeHtml(osm)}</a>`;
}

/** Where an overview starts: the box around its points, with a margin in px and a zoom limit. */
export interface MapBounds {
  bounds: readonly [southWest: LatLng, northEast: LatLng];
  padding: number;
  maxZoom: number;
}

/** A start of the map: a point with a zoom or a box to fit. */
export type MapStart = MapView | MapBounds;

/** Margin around the markers of the overview, in px. */
export const OVERVIEW_PADDING = 32;

export interface PlacedApiary {
  id: string;
  name: string;
  latLng: LatLng;
}

/**
 * The apiaries with both coordinates, for the overview map, in the order
 * of the list (the order of GET /api/apiaries).
 */
export function placedApiaries(
  apiaries: readonly { id: string; name: string; latitude: number | null; longitude: number | null }[],
): PlacedApiary[] {
  const placed: PlacedApiary[] = [];
  for (const a of apiaries) {
    if (a.latitude === null || a.longitude === null) continue;
    placed.push({ id: a.id, name: a.name, latLng: [a.latitude, a.longitude] });
  }
  return placed;
}

/**
 * The start of the overview: one point at zoom 15, several the box around
 * them (at most zoom 15 too, so two apiaries side by side do not end in
 * the single trees), none Germany.
 */
export function overviewView(points: readonly LatLng[]): MapStart {
  const [first] = points;
  if (!first) return GERMANY;
  if (points.every((p) => p[0] === first[0] && p[1] === first[1])) return { center: first, zoom: ZOOM_MARKER };
  let [south, west] = first;
  let [north, east] = first;
  for (const [lat, lng] of points) {
    south = Math.min(south, lat);
    north = Math.max(north, lat);
    west = Math.min(west, lng);
    east = Math.max(east, lng);
  }
  return {
    bounds: [
      [south, west],
      [north, east],
    ],
    padding: OVERVIEW_PADDING,
    maxZoom: ZOOM_MARKER,
  };
}

/** Whether a start is a box to fit. */
export function isBounds(start: MapStart): start is MapBounds {
  return 'bounds' in start;
}
