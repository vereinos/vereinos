// The place search above the map of the form (2h-iii-a): the place index of
// the module, never a service of others. A hit pans the map; the marker
// stays where the person sets it. With a geocoder (2h-iii-b) the same text
// can go to it on a click on "Adresse online suchen", never by itself.
import { Globe, Search } from 'lucide-react';
import { type KeyboardEvent, useEffect, useId, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Button } from '@vereinos/ui/components/button';
import { Input } from '@vereinos/ui/components/input';
import { Label } from '@vereinos/ui/components/label';
import { useGeocoderSearch, usePlaceSearch } from '@/api/hooks';
import { type GeocodeHit, type GeocoderConfig, geocoderHost, MAX_QUERY as MAX_ONLINE, MIN_QUERY as MIN_ONLINE, waitMs } from '@/lib/geocoder';
import { OSM_COPYRIGHT } from '@/lib/map';
import type { Place } from '@/types';

export const GEONAMES = 'https://www.geonames.org/';
/** The name of the source and its licence, not a text to translate. */
const GEONAMES_CREDIT = 'GeoNames (CC BY 4.0)';
/** The name of the service of the address search, not a text to translate. */
const NOMINATIM = 'Nominatim';
const MIN_QUERY = 2;
const MAX_QUERY = 64;

/** Where a hit takes the map. */
export type MapTarget = Pick<Place, 'lat' | 'lng' | 'zoom'>;

const hitClass =
  'hover:bg-surface-container text-on-surface flex min-h-12 w-full flex-col items-start justify-center rounded-medium px-3 py-1 text-left focus-visible:outline-3 focus-visible:outline-solid focus-visible:outline-ring';

/**
 * Field, button "Suchen" (or Enter) and the hits as buttons. No search
 * while typing: one request per submit. It sits inside the form of the
 * apiary, so it is no form of its own: Enter here searches and never
 * submits the apiary. With geocoder the button "Adresse online suchen"
 * below sends the text of the field to it, with the note who sees what.
 */
export function PlaceSearch({ onSelect, geocoder }: { onSelect: (to: MapTarget) => void; geocoder?: GeocoderConfig | null }) {
  const { t } = useTranslation();
  const id = useId();
  const [text, setText] = useState('');
  const [query, setQuery] = useState<string | null>(null);
  const [tooShort, setTooShort] = useState(false);
  const [tooLong, setTooLong] = useState(false);
  const [listOpen, setListOpen] = useState(false);
  const [moved, setMoved] = useState<string | null>(null);
  const result = usePlaceSearch(query);
  const online = useOnlineSearch(geocoder ?? null);

  function search() {
    const q = text.trim();
    const n = [...q].length;
    setMoved(null);
    online.close();
    setTooShort(n < MIN_QUERY);
    setTooLong(n > MAX_QUERY);
    if (n < MIN_QUERY || n > MAX_QUERY) {
      setListOpen(false);
      return;
    }
    setListOpen(true);
    if (q === query && result.isError) void result.refetch();
    setQuery(q);
  }

  function onKeyDown(e: KeyboardEvent<HTMLInputElement>) {
    if (e.key !== 'Enter') return;
    e.preventDefault();
    search();
  }

  function choose(place: Place) {
    setListOpen(false);
    setMoved(place.name);
    onSelect(place);
  }

  function searchOnline() {
    setMoved(null);
    setListOpen(false);
    setTooShort(false);
    setTooLong(false);
    online.search(text);
  }

  function chooseOnline(hit: GeocodeHit) {
    online.chose(hit);
    onSelect(hit);
  }

  const hits = listOpen && result.isSuccess ? result.data.places : [];
  let status = '';
  if (tooShort) status = t('apiary.map.search.tooShort');
  else if (tooLong) status = t('apiary.map.search.tooLong');
  else if (listOpen && result.isFetching) status = t('apiary.map.search.searching');
  else if (listOpen && result.isError) status = t('apiary.map.search.failed');
  else if (listOpen && result.isSuccess) {
    if (hits.length > 0) status = t('apiary.map.search.count', { count: hits.length });
    else status = geocoder ? t('apiary.map.search.noneOnline') : t('apiary.map.search.none');
  } else if (moved !== null) status = t('apiary.map.search.moved', { name: moved });
  const failed = !tooShort && listOpen && !result.isFetching && result.isError;

  return (
    <div role="search" aria-labelledby={`${id}-label`} className="flex flex-col gap-2">
      <Label id={`${id}-label`} htmlFor={`${id}-q`}>
        {t('apiary.map.search.label')}
      </Label>
      <div className="flex flex-wrap gap-2">
        <Input
          id={`${id}-q`}
          type="search"
          enterKeyHint="search"
          autoComplete="off"
          maxLength={geocoder ? MAX_ONLINE : MAX_QUERY}
          placeholder={t('apiary.map.search.placeholder')}
          value={text}
          onChange={(e) => setText(e.target.value)}
          onKeyDown={onKeyDown}
          aria-describedby={`${id}-status`}
          className="min-w-48 flex-1"
        />
        <Button type="button" variant="outline" onClick={search}>
          <Search aria-hidden="true" />
          {t('apiary.map.search.submit')}
        </Button>
      </div>
      <p
        id={`${id}-status`}
        aria-live="polite"
        className={failed || tooShort || tooLong ? 'text-body-medium text-error' : 'text-body-medium text-on-surface-variant'}
      >
        {status}
      </p>
      {hits.length > 0 && (
        <ul aria-label={t('apiary.map.search.hits')} className="flex flex-col gap-1">
          {hits.map((p, i) => (
            <li key={`${p.name}|${p.region}|${p.district}|${p.country}|${i}`}>
              <button type="button" onClick={() => choose(p)} className={hitClass}>
                <span className="text-body-large">
                  {p.region
                    ? t('apiary.map.search.hit', { name: p.name, region: p.region, country: p.country })
                    : t('apiary.map.search.hitNoRegion', { name: p.name, country: p.country })}
                </span>
                {p.district && <span className="text-body-small text-on-surface-variant">{p.district}</span>}
              </button>
            </li>
          ))}
        </ul>
      )}
      <p className="text-body-small text-on-surface-variant">
        {t('apiary.map.search.source')}{' '}
        <a href={GEONAMES} target="_blank" rel="noopener noreferrer" className="text-primary underline underline-offset-4">
          {GEONAMES_CREDIT}
        </a>
      </p>
      {geocoder && (
        <div className="flex flex-col items-start gap-2">
          <Button
            type="button"
            variant="outline"
            onClick={searchOnline}
            aria-disabled={online.blocked || undefined}
            aria-describedby={`${id}-online-hint`}
            className="aria-disabled:opacity-38"
          >
            <Globe aria-hidden="true" />
            {t('apiary.map.online.submit')}
          </Button>
          <p id={`${id}-online-hint`} className="text-body-small text-on-surface-variant">
            {t('apiary.map.online.hint', { host: geocoderHost(geocoder.url) })}
          </p>
          <p aria-live="polite" className={online.failed ? 'text-body-medium text-error' : 'text-body-medium text-on-surface-variant'}>
            {online.status}
          </p>
          {online.hits.length > 0 && (
            <ul aria-label={t('apiary.map.online.hits')} className="flex w-full flex-col gap-1">
              {online.hits.map((h, i) => (
                <li key={`${h.name}|${h.lat}|${h.lng}|${i}`}>
                  <button type="button" onClick={() => chooseOnline(h)} className={hitClass}>
                    <span className="text-body-large">{h.name}</span>
                  </button>
                </li>
              ))}
            </ul>
          )}
          <p className="text-body-small text-on-surface-variant">
            {t('apiary.map.online.source')}{' '}
            <a href={OSM_COPYRIGHT} target="_blank" rel="noopener noreferrer" className="text-primary underline underline-offset-4">
              © {t('apiary.map.osm')} (ODbL)
            </a>
            {`, ${NOMINATIM}`}
          </p>
        </div>
      )}
    </div>
  );
}

/**
 * The state of the address search online: the button is blocked while a
 * request runs and for a second after it (lib/geocoder sends nothing then
 * anyway); one live line for the number of hits, the error or the move.
 */
function useOnlineSearch(geocoder: GeocoderConfig | null) {
  const { t, i18n } = useTranslation();
  const language = i18n.language.startsWith('en') ? 'en' : 'de';
  const geo = useGeocoderSearch(geocoder?.url ?? '', language);
  const [open, setOpen] = useState(false);
  const [tooShort, setTooShort] = useState(false);
  const [moved, setMoved] = useState<string | null>(null);
  const [cooling, setCooling] = useState(false);
  const timer = useRef<ReturnType<typeof setTimeout> | undefined>(undefined);
  useEffect(() => () => clearTimeout(timer.current), []);

  const blocked = cooling || geo.isPending;

  function search(text: string) {
    if (!geocoder || blocked) return;
    const q = text.trim();
    const n = [...q].length;
    setMoved(null);
    if (n < MIN_ONLINE || n > MAX_ONLINE) {
      setTooShort(true);
      setOpen(false);
      return;
    }
    setTooShort(false);
    setOpen(true);
    setCooling(true);
    geo.mutate(q, {
      onSettled: () => {
        clearTimeout(timer.current);
        timer.current = setTimeout(() => setCooling(false), waitMs());
      },
    });
  }

  function close() {
    setOpen(false);
    setTooShort(false);
    setMoved(null);
  }

  function chose(hit: GeocodeHit) {
    setOpen(false);
    setMoved(hit.name);
  }

  const hits = open && geo.isSuccess ? geo.data : [];
  let status = '';
  if (tooShort) status = t('apiary.map.online.tooShort');
  else if (open && geo.isPending) status = t('apiary.map.online.searching');
  else if (open && geo.isError) status = t('apiary.map.online.failed');
  else if (open && geo.isSuccess)
    status = hits.length === 0 ? t('apiary.map.online.none') : t('apiary.map.online.count', { count: hits.length });
  else if (moved !== null) status = t('apiary.map.search.moved', { name: moved });
  const failed = tooShort || (open && geo.isError);

  return { blocked, hits, status, failed, search, close, chose };
}
