// The base of every map of the module (ApiaryMap, ApiariesMap): Leaflet,
// the tile layer, attribution, zoom buttons, tokens and the error. After
// Stockkarte (fork of Hive-Pal, MIT, see modules/imkerei/NOTICE):
// apps/frontend/src/components/common/map-picker.tsx (isolate against
// z-index conflicts). Leaflet directly instead of react-leaflet, no
// map.locate(), no {s} subdomains, no PNG marker.
import type * as Leaflet from 'leaflet';
import { useEffect, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { cn } from '@vereinos/ui/lib/utils';
import { attributionHtml, isBounds, MAX_ZOOM, type MapConfig, type MapStart, type MapView } from '@/lib/map';

export type L = typeof Leaflet;

/** The loaded Leaflet and the map made with it. */
export interface MapHandle {
  L: L;
  map: Leaflet.Map;
}

/**
 * Leaflet and its CSS, in a chunk of their own: loaded when a map mounts,
 * never at the start of the app.
 */
export async function loadLeaflet(): Promise<L> {
  const [mod] = await Promise.all([import('leaflet'), import('leaflet/dist/leaflet.css')]);
  // The UMD build of Leaflet comes as default export of the module.
  return ((mod as { default?: L }).default ?? mod) as L;
}

/**
 * Lucide MapPin (ISC, as lucide-react) as markup for L.divIcon: no style
 * attribute (the CSP has no 'unsafe-inline' for styles), the colours come
 * from .apiary-map-marker in index.css.
 */
const PIN =
  '<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" width="48" height="48" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true" focusable="false">' +
  '<path d="M20 10c0 4.993-5.539 10.193-7.399 11.799a1 1 0 0 1-1.202 0C9.539 20.193 4 14.993 4 10a8 8 0 0 1 16 0"/>' +
  '<circle cx="12" cy="10" r="3"/></svg>';

/** The marker icon of every map: the pin, fixed markup without any name in it. */
export function pinIcon(L: L): Leaflet.DivIcon {
  return L.divIcon({ className: 'apiary-map-marker', html: PIN, iconSize: [48, 48], iconAnchor: [24, 45] });
}

interface TileEntry {
  el: HTMLImageElement;
  coords: { z: number };
}
interface TileInternals {
  _tiles: Record<string, TileEntry>;
  _tileZoom: number;
  fire(type: string, data: object): void;
}

/**
 * The tile layer of Leaflet 1.9.4 without its data: GIF: Leaflet blanks a
 * removed or aborted tile with one, which the CSP (img-src without data:)
 * blocks. Taking the src away cancels the load just the same. Private API
 * of the pinned version: leaflet-private.test.ts turns red when an update
 * changes the version or drops _removeTile or _abortLoading, the browser
 * check (no CSP finding) guards the behaviour.
 */
function cspTileLayer(L: L): typeof Leaflet.TileLayer {
  const grid = L.GridLayer.prototype as unknown as { _removeTile(this: TileInternals, key: string): void };
  return L.TileLayer.extend({
    _removeTile(this: TileInternals, key: string) {
      const tile = this._tiles[key];
      if (!tile) return;
      tile.el.removeAttribute('src');
      grid._removeTile.call(this, key);
    },
    _abortLoading(this: TileInternals) {
      for (const key of Object.keys(this._tiles)) {
        const entry = this._tiles[key]!;
        if (entry.coords.z === this._tileZoom) continue;
        const tile = entry.el;
        tile.onload = L.Util.falseFn;
        tile.onerror = L.Util.falseFn;
        if (!tile.complete) {
          tile.removeAttribute('src');
          tile.remove();
          delete this._tiles[key];
          this.fire('tileabort', { tile, coords: entry.coords });
        }
      }
    },
  }) as unknown as typeof Leaflet.TileLayer;
}

// The name of the library, not a text to translate; without the flag of
// Leaflet's default prefix (fixed colours).
const LEAFLET = '<a href="https://leafletjs.com" target="_blank" rel="noopener noreferrer">' + 'Leaflet' + '</a>';

const viewKey = (v: MapView | undefined) => (v ? `${v.center[0]},${v.center[1]},${v.zoom}` : '');

/**
 * A map that loads Leaflet and the tiles as soon as it mounts: mount it
 * only after a click. start is where it opens (read once); a later change
 * of focus pans it there. onMap gets the map once it stands and null when
 * it goes; markers and handlers hang on there.
 */
export function MapSurface({
  config,
  start,
  focus,
  label,
  failedText,
  className,
  onMap,
}: {
  config: MapConfig;
  start: MapStart;
  focus?: MapView;
  label: string;
  /** The text when Leaflet does not load; default apiary.map.failed. */
  failedText?: string;
  /** The height, e.g. h-72. */
  className?: string;
  onMap?: (handle: MapHandle | null) => void;
}) {
  const { t } = useTranslation();
  const [failed, setFailed] = useState(false);
  const container = useRef<HTMLDivElement>(null);
  const [handle, setHandle] = useState<MapHandle | null>(null);
  // The latest props for the code that runs once per map.
  const latest = useRef({ start, focus, onMap });
  latest.current = { start, focus, onMap };
  // The focus the map shows already: the one it opened with or panned to.
  const shown = useRef(viewKey(focus));
  const osm = t('apiary.map.osm');
  const zoomIn = t('apiary.map.zoomIn');
  const zoomOut = t('apiary.map.zoomOut');

  useEffect(() => {
    if (!container.current) return;
    const el = container.current;
    let cancelled = false;
    let made: MapHandle | null = null;
    loadLeaflet().then(
      (L) => {
        if (cancelled) return;
        const { start: s } = latest.current;
        const map = isBounds(s)
          ? L.map(el, { maxZoom: MAX_ZOOM, zoomControl: false }).fitBounds(
              [
                [...s.bounds[0]],
                [...s.bounds[1]],
              ],
              { padding: [s.padding, s.padding], maxZoom: s.maxZoom },
            )
          : L.map(el, { center: [...s.center], zoom: s.zoom, maxZoom: MAX_ZOOM, zoomControl: false });
        L.control.zoom({ zoomInTitle: zoomIn, zoomOutTitle: zoomOut }).addTo(map);
        map.attributionControl.setPrefix(LEAFLET);
        const TileLayer = cspTileLayer(L);
        new TileLayer(config.tiles, {
          maxZoom: MAX_ZOOM,
          attribution: attributionHtml(config, osm),
          // The ingress sends no-referrer; tile.openstreetmap.org wants a
          // Referer: only the origin of the module goes along.
          referrerPolicy: 'strict-origin',
        }).addTo(map);
        made = { L, map };
        setHandle(made);
        latest.current.onMap?.(made);
      },
      () => {
        if (!cancelled) setFailed(true);
      },
    );
    return () => {
      cancelled = true;
      if (made) {
        latest.current.onMap?.(null);
        made.map.remove();
      }
      setHandle(null);
    };
    // One map per mount; start is read once, focus follows below.
  }, []);

  const focusKey = viewKey(focus);
  useEffect(() => {
    const f = latest.current.focus;
    if (!handle || !f || focusKey === shown.current) return;
    shown.current = focusKey;
    handle.map.setView([...f.center], f.zoom);
  }, [handle, focusKey]);

  return (
    <>
      <div
        ref={container}
        role="region"
        aria-label={label}
        className={cn(
          'apiary-map border-outline-variant relative isolate z-0 w-full overflow-hidden rounded-large border',
          className ?? 'h-72',
        )}
      />
      {failed && (
        <p role="alert" className="text-body-medium text-error">
          {failedText ?? t('apiary.map.failed')}
        </p>
      )}
    </>
  );
}
