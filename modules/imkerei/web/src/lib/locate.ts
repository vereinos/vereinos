import { useState } from 'react';
import { type LatLng, round6 } from './map';

export type LocateError = 'denied' | 'failed';

/**
 * "Meinen Standort übernehmen": asks the device for its position on a click
 * only (never on its own, no watch), and hands it on rounded; nothing is
 * kept. Works without map and without network (GPS).
 */
export function useLocate(onPlace: (place: LatLng) => void) {
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<LocateError | null>(null);
  const geo = typeof navigator !== 'undefined' ? navigator.geolocation : undefined;
  const start = () => {
    if (!geo || busy) return;
    setBusy(true);
    setError(null);
    geo.getCurrentPosition(
      (pos) => {
        setBusy(false);
        onPlace([round6(pos.coords.latitude), round6(pos.coords.longitude)]);
      },
      (err) => {
        setBusy(false);
        // 1 is PERMISSION_DENIED; position unavailable and timeout are the rest.
        setError(err.code === 1 ? 'denied' : 'failed');
      },
      { enableHighAccuracy: true, timeout: 20_000, maximumAge: 60_000 },
    );
  };
  return { supported: !!geo, busy, error, start };
}
