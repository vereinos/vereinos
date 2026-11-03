// After Stockkarte (fork of Hive-Pal, MIT, see modules/imkerei/NOTICE):
// apps/frontend/src/components/common/map-picker.tsx (a click sets the
// marker, isolate against z-index conflicts). Leaflet directly instead of
// react-leaflet, no map.locate(), no {s} subdomains, no PNG marker.
import type * as Leaflet from 'leaflet';
import { MapPinned } from 'lucide-react';
import { useEffect, useId, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Button } from '@vereinos/ui/components/button';
import { attributionHtml, type LatLng, MAX_ZOOM, type MapConfig, type MapView, round6, tileHost } from '@/lib/map';

type L = typeof Leaflet;

/**
 * Leaflet and its CSS, in a chunk of their own: loaded on the first click
 * only, never at the start of the app.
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
 * of the pinned version; the browser check (no CSP finding) guards it.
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

/**
 * The map of an apiary: first a surface with a button and the note which
 * host sees what; Leaflet and the tiles load only after the click. With
 * onPick a click on the map sets the marker and the marker can be dragged;
 * both report the place rounded to 6 decimals.
 */
export function ApiaryMap({
  config,
  marker,
  view,
  openLabel,
  onPick,
}: {
  config: MapConfig;
  /** The place of the apiary; null: no marker. */
  marker: LatLng | null;
  /** Where the map starts when it opens. */
  view: MapView;
  openLabel: string;
  onPick?: (place: LatLng) => void;
}) {
  const { t } = useTranslation();
  const hintId = useId();
  const [open, setOpen] = useState(false);
  const [failed, setFailed] = useState(false);
  const container = useRef<HTMLDivElement>(null);
  const leaflet = useRef<{ L: L; map: Leaflet.Map; marker: Leaflet.Marker | null } | null>(null);
  const [ready, setReady] = useState(false);
  // The latest props for the handlers of Leaflet, which are bound once.
  const latest = useRef({ marker, view, onPick });
  latest.current = { marker, view, onPick };
  const editable = !!onPick;
  const osm = t('apiary.map.osm');
  const zoomIn = t('apiary.map.zoomIn');
  const zoomOut = t('apiary.map.zoomOut');

  useEffect(() => {
    if (!open || !container.current) return;
    const el = container.current;
    let cancelled = false;
    loadLeaflet().then(
      (L) => {
        if (cancelled) return;
        const { view: start } = latest.current;
        const map = L.map(el, { center: [...start.center], zoom: start.zoom, maxZoom: MAX_ZOOM, zoomControl: false });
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
        if (editable) {
          map.on('click', (e: Leaflet.LeafletMouseEvent) => pick(e.latlng));
        }
        leaflet.current = { L, map, marker: null };
        setReady(true);
      },
      () => {
        if (!cancelled) setFailed(true);
      },
    );
    return () => {
      cancelled = true;
      leaflet.current?.map.remove();
      leaflet.current = null;
      setReady(false);
    };
    // The map is made once per opening; marker and view follow below.
  }, [open]);

  function pick(at: Leaflet.LatLng) {
    const w = at.wrap();
    latest.current.onPick?.([round6(w.lat), round6(w.lng)]);
  }

  // The marker follows the fields: set, moved or removed.
  const lat = marker?.[0];
  const lng = marker?.[1];
  useEffect(() => {
    const l = leaflet.current;
    if (!ready || !l) return;
    if (lat === undefined || lng === undefined) {
      l.marker?.remove();
      l.marker = null;
      return;
    }
    if (l.marker) {
      l.marker.setLatLng([lat, lng]);
    } else {
      const icon = l.L.divIcon({ className: 'apiary-map-marker', html: PIN, iconSize: [48, 48], iconAnchor: [24, 45] });
      l.marker = l.L.marker([lat, lng], {
        icon,
        title: t('apiary.map.marker'),
        draggable: editable,
        interactive: editable,
        keyboard: editable,
      }).addTo(l.map);
      if (editable) l.marker.on('dragend', () => l.marker && pick(l.marker.getLatLng()));
    }
    if (!l.map.getBounds().contains([lat, lng])) l.map.panTo([lat, lng]);
  }, [ready, lat, lng]);

  if (!open) {
    return (
      <div className="bg-surface-container-low flex flex-col items-start gap-2 rounded-large p-4">
        <Button type="button" variant="outline" onClick={() => setOpen(true)} aria-describedby={hintId}>
          <MapPinned aria-hidden="true" />
          {openLabel}
        </Button>
        <p id={hintId} className="text-body-small text-on-surface-variant">
          {t('apiary.map.hint', { host: tileHost(config.tiles) })}
        </p>
      </div>
    );
  }
  return (
    <div className="flex flex-col gap-2">
      <div
        ref={container}
        role="region"
        aria-label={t(editable ? 'apiary.map.labelEdit' : 'apiary.map.label')}
        className="apiary-map border-outline-variant relative isolate z-0 h-72 w-full overflow-hidden rounded-large border"
      />
      {editable && <p className="text-body-small text-on-surface-variant">{t('apiary.map.editHint')}</p>}
      {failed && (
        <p role="alert" className="text-body-medium text-error">
          {t('apiary.map.failed')}
        </p>
      )}
    </div>
  );
}
