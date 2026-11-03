// After Stockkarte (fork of Hive-Pal, MIT, see modules/imkerei/NOTICE):
// the map of apiary-list-page.tsx, a marker per apiary that leads to it.
// No popups: they would take the name as an HTML string.
import type * as Leaflet from 'leaflet';
import { useEffect, useMemo, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { useNavigate } from 'react-router';
import { type MapConfig, overviewView, type PlacedApiary } from '@/lib/map';
import { type MapHandle, MapSurface, pinIcon } from './map-surface';

/**
 * All apiaries with a place on one map; loads Leaflet and the tiles when
 * it mounts. A click on a marker, or Enter and Space on it, opens the
 * apiary. The names go to Leaflet as attributes only, never as HTML.
 */
export function ApiariesMap({ config, apiaries }: { config: MapConfig; apiaries: readonly PlacedApiary[] }) {
  const { t } = useTranslation();
  const navigate = useNavigate();
  const [handle, setHandle] = useState<MapHandle | null>(null);
  // Read once by the map: a refetch of the list keeps the section.
  const [start] = useState(() => overviewView(apiaries.map((a) => a.latLng)));
  const key = useMemo(() => JSON.stringify(apiaries), [apiaries]);

  useEffect(() => {
    if (!handle) return;
    const { L, map } = handle;
    const markers: Leaflet.Marker[] = [];
    for (const a of apiaries) {
      const open = () => void navigate(`/apiaries/${a.id}`);
      const m = L.marker([...a.latLng], { icon: pinIcon(L), title: a.name, keyboard: true, draggable: false }).addTo(map);
      m.on('click', open);
      const el = m.getElement();
      // Leaflet gives the icon role="button"; Enter and Space work as on one.
      el?.setAttribute('aria-label', t('apiary.map.open', { name: a.name }));
      el?.addEventListener('keydown', (e) => {
        if (e.key !== 'Enter' && e.key !== ' ') return;
        e.preventDefault();
        open();
      });
      markers.push(m);
    }
    return () => {
      for (const m of markers) m.remove();
    };
    // key stands for apiaries.
  }, [handle, key]);

  return (
    <MapSurface
      config={config}
      start={start}
      label={t('apiary.map.overviewLabel')}
      failedText={t('apiary.map.overviewFailed')}
      className="h-[60vh] min-h-72"
      onMap={setHandle}
    />
  );
}
