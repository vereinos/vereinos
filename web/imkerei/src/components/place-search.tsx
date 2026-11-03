// The place search above the map of the form (2h-iii-a): the place index of
// the module, never a service of others. A hit pans the map; the marker
// stays where the person sets it.
import { Search } from 'lucide-react';
import { type KeyboardEvent, useId, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Button } from '@vereinos/ui/components/button';
import { Input } from '@vereinos/ui/components/input';
import { Label } from '@vereinos/ui/components/label';
import { usePlaceSearch } from '@/api/hooks';
import type { Place } from '@/types';

export const GEONAMES = 'https://www.geonames.org/';
/** The name of the source and its licence, not a text to translate. */
const GEONAMES_CREDIT = 'GeoNames (CC BY 4.0)';
const MIN_QUERY = 2;
const MAX_QUERY = 64;

/**
 * Field, button "Suchen" (or Enter) and the hits as buttons. No search
 * while typing: one request per submit. It sits inside the form of the
 * apiary, so it is no form of its own: Enter here searches and never
 * submits the apiary.
 */
export function PlaceSearch({ onSelect }: { onSelect: (place: Place) => void }) {
  const { t } = useTranslation();
  const id = useId();
  const [text, setText] = useState('');
  const [query, setQuery] = useState<string | null>(null);
  const [tooShort, setTooShort] = useState(false);
  const [listOpen, setListOpen] = useState(false);
  const [moved, setMoved] = useState<string | null>(null);
  const result = usePlaceSearch(query);

  function search() {
    const q = text.trim();
    setMoved(null);
    if ([...q].length < MIN_QUERY) {
      setTooShort(true);
      setListOpen(false);
      return;
    }
    setTooShort(false);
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

  const hits = listOpen && result.isSuccess ? result.data.places : [];
  let status = '';
  if (tooShort) status = t('apiary.map.search.tooShort');
  else if (listOpen && result.isFetching) status = t('apiary.map.search.searching');
  else if (listOpen && result.isError) status = t('apiary.map.search.failed');
  else if (listOpen && result.isSuccess)
    status = hits.length === 0 ? t('apiary.map.search.none') : t('apiary.map.search.count', { count: hits.length });
  else if (moved !== null) status = t('apiary.map.search.moved', { name: moved });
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
          maxLength={MAX_QUERY}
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
        className={failed || tooShort ? 'text-body-medium text-error' : 'text-body-medium text-on-surface-variant'}
      >
        {status}
      </p>
      {hits.length > 0 && (
        <ul aria-label={t('apiary.map.search.hits')} className="flex flex-col gap-1">
          {hits.map((p, i) => (
            <li key={`${p.name}|${p.region}|${p.district}|${p.country}|${i}`}>
              <button
                type="button"
                onClick={() => choose(p)}
                className="hover:bg-surface-container text-on-surface flex min-h-12 w-full flex-col items-start justify-center rounded-medium px-3 py-1 text-left focus-visible:outline-3 focus-visible:outline-solid focus-visible:outline-ring"
              >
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
    </div>
  );
}
