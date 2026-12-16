// The map of an apiary (2h-i) on the base of MapSurface.
import type * as Leaflet from 'leaflet';
import { MapPinned } from 'lucide-react';
import { useEffect, useId, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Button } from '@vereinos/ui/components/button';
import { type LatLng, type MapConfig, type MapView, round6, tileHost } from '@/lib/map';
import type { GeocoderConfig } from '@/types';
import { type MapHandle, MapSurface, pinIcon } from './map-surface';
import { type MapTarget, PlaceSearch } from './place-search';

/**
 * The map of an apiary: first a surface with a button and the note which
 * host sees what; Leaflet and the tiles load only after the click. With
 * onPick a click on the map sets the marker and the marker can be dragged;
 * both report the place rounded to 6 decimals; above the open map the
 * place search (with geocoder also the address search online) pans it to
 * a hit, the marker stays where it is.
 */
export function ApiaryMap({
  config,
  marker,
  view,
  openLabel,
  onPick,
  geocoder,
}: {
  config: MapConfig;
  /** The place of the apiary; null: no marker. */
  marker: LatLng | null;
  /** Where the map starts when it opens. */
  view: MapView;
  openLabel: string;
  onPick?: (place: LatLng) => void;
  /** The address search online above the map of the form; null or missing: off. */
  geocoder?: GeocoderConfig | null;
}) {
  const { t } = useTranslation();
  const hintId = useId();
  const [open, setOpen] = useState(false);
  const [handle, setHandle] = useState<MapHandle | null>(null);
  const [focus, setFocus] = useState<MapView | undefined>(undefined);
  const placed = useRef<Leaflet.Marker | null>(null);
  // The latest onPick for the handlers of Leaflet, which are bound once.
  const latest = useRef(onPick);
  latest.current = onPick;
  const editable = !!onPick;

  function pick(at: Leaflet.LatLng) {
    const w = at.wrap();
    latest.current?.([round6(w.lat), round6(w.lng)]);
  }

  function onMap(h: MapHandle | null) {
    placed.current = null;
    if (h && editable) h.map.on('click', (e: Leaflet.LeafletMouseEvent) => pick(e.latlng));
    setHandle(h);
  }

  // The marker follows the fields: set, moved or removed.
  const lat = marker?.[0];
  const lng = marker?.[1];
  useEffect(() => {
    if (!handle) return;
    const { L, map } = handle;
    if (lat === undefined || lng === undefined) {
      placed.current?.remove();
      placed.current = null;
      return;
    }
    if (placed.current) {
      placed.current.setLatLng([lat, lng]);
    } else {
      const m = L.marker([lat, lng], {
        icon: pinIcon(L),
        title: t('apiary.map.marker'),
        draggable: editable,
        interactive: editable,
        keyboard: editable,
      }).addTo(map);
      if (editable) m.on('dragend', () => pick(m.getLatLng()));
      placed.current = m;
    }
    if (!map.getBounds().contains([lat, lng])) map.panTo([lat, lng]);
  }, [handle, lat, lng]);

  function onPlace(place: MapTarget) {
    const next: MapView = { center: [place.lat, place.lng], zoom: place.zoom };
    // MapSurface pans on a change of focus only; the same hit again pans too.
    if (focus && focus.center[0] === place.lat && focus.center[1] === place.lng && focus.zoom === place.zoom) {
      handle?.map.setView([place.lat, place.lng], place.zoom);
    }
    setFocus(next);
    // Leaflet makes its container focusable for the keyboard.
    handle?.map.getContainer().focus();
  }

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
      {editable && handle && <PlaceSearch onSelect={onPlace} geocoder={geocoder} />}
      <MapSurface
        config={config}
        start={view}
        focus={focus}
        label={t(editable ? 'apiary.map.labelEdit' : 'apiary.map.label')}
        onMap={onMap}
      />
      {editable && <p className="text-body-small text-on-surface-variant">{t('apiary.map.editHint')}</p>}
    </div>
  );
}
