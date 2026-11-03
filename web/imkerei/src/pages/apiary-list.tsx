// After Stockkarte (fork of Hive-Pal, MIT, see modules/imkerei/NOTICE):
// apps/frontend/src/pages/apiaries/apiary-list-page.tsx, without search
// and photos; the map only after a click (components/apiaries-map.tsx).
import { Droplets, List, Map as MapIcon, MapPin, Plus } from 'lucide-react';
import { useId } from 'react';
import { useTranslation } from 'react-i18next';
import { Link, useLocation, useSearchParams } from 'react-router';
import { Button } from '@vereinos/ui/components/button';
import { Card, CardContent, CardHeader, CardTitle } from '@vereinos/ui/components/card';
import { cn } from '@vereinos/ui/lib/utils';
import { useApiaries, useMe } from '@/api/hooks';
import { ApiariesMap } from '@/components/apiaries-map';
import { RoleBadge } from '@/components/badges';
import { OfflineApiaryList } from '@/components/offline-apiaries';
import { PageHeader } from '@/components/page';
import { ErrorView, Loading } from '@/components/states';
import { type MapConfig, type PlacedApiary, placedApiaries, tileHost } from '@/lib/map';
import { useOnline } from '@/lib/online';
import { usePermissions } from '@/lib/permissions';

/** The URL parameter of the view and its value for the map; the list has none. */
export const VIEW_PARAM = 'ansicht';
export const VIEW_MAP = 'karte';

/**
 * "Liste" / "Karte" as segmented buttons. The choice lives in the URL and
 * the history entry only (replace, so "back" from an apiary and a reload
 * land on the map again), never in the browser store; the list is always
 * the default.
 */
function ViewSwitch({ map, config, onChange }: { map: boolean; config: MapConfig; onChange: (map: boolean) => void }) {
  const { t } = useTranslation();
  const hintId = useId();
  const segment = (on: boolean) =>
    cn(
      'border-outline text-label-large inline-flex min-h-12 items-center gap-2 border px-4 focus-visible:z-10 focus-visible:outline-3 focus-visible:outline-solid focus-visible:outline-ring',
      on ? 'bg-secondary-container text-on-secondary-container' : 'text-on-surface',
    );
  return (
    <div className="flex flex-col gap-2">
      <div role="group" aria-label={t('apiary.view.label')} className="flex">
        <button
          type="button"
          aria-pressed={!map}
          onClick={() => onChange(false)}
          className={cn(segment(!map), 'rounded-l-full')}
        >
          <List aria-hidden="true" className="size-5" />
          {t('apiary.view.list')}
        </button>
        <button
          type="button"
          aria-pressed={map}
          onClick={() => onChange(true)}
          aria-describedby={map ? undefined : hintId}
          className={cn(segment(map), '-ml-px rounded-r-full')}
        >
          <MapIcon aria-hidden="true" className="size-5" />
          {t('apiary.view.map')}
        </button>
      </div>
      {!map && (
        <p id={hintId} className="text-body-small text-on-surface-variant">
          {t('apiary.map.hint', { host: tileHost(config.tiles) })}
        </p>
      )}
    </div>
  );
}

function Overview({ config, placed, unplaced }: { config: MapConfig; placed: readonly PlacedApiary[]; unplaced: number }) {
  const { t } = useTranslation();
  return (
    <div className="flex flex-col gap-2">
      <ApiariesMap config={config} apiaries={placed} />
      {unplaced > 0 && <p className="text-body-medium text-on-surface-variant">{t('apiary.map.unplaced', { count: unplaced })}</p>}
    </div>
  );
}

export function ApiaryListPage() {
  const { t } = useTranslation();
  const query = useApiaries();
  const { write } = usePermissions();
  // Without network (offline me) or with the map off there is no map.
  const mapConfig = useMe().data?.map ?? null;
  const online = useOnline();
  const [params, setParams] = useSearchParams();
  const location = useLocation();

  const create = write && (
    <Button asChild>
      <Link to="/apiaries/create">
        <Plus aria-hidden="true" />
        {t('apiary.create')}
      </Link>
    </Button>
  );

  // Anyone may look at the own feed types; changing them needs the right to write.
  const feedTypes = (
    <Button asChild variant="outline">
      <Link to="/feed-types">
        <Droplets aria-hidden="true" />
        {t('nav.feedTypes')}
      </Link>
    </Button>
  );

  if (query.isPending) return <Loading />;
  if (query.isError) return <ErrorView error={query.error} retry={() => void query.refetch()} />;
  if (query.data.offline) {
    return (
      <>
        <PageHeader title={t('apiary.listTitle')} />
        <OfflineApiaryList at={query.data.offline.at} apiaries={query.data.offline.apiaries} />
      </>
    );
  }
  const apiaries = query.data.apiaries;
  const placed = placedApiaries(apiaries);
  const switchable = online && mapConfig !== null && placed.length > 0;
  // The parameter alone is not enough: a link from elsewhere, a bookmark
  // or a new tab would show the tile host where the apiaries are without
  // a click. Only the click of this session puts the state in the history
  // entry; "back" and a reload keep it.
  const clicked = (location.state as { map?: unknown } | null)?.map === true;
  const showMap = switchable && params.get(VIEW_PARAM) === VIEW_MAP && clicked;
  const choose = (map: boolean) =>
    setParams(
      (p) => {
        const next = new URLSearchParams(p);
        if (map) next.set(VIEW_PARAM, VIEW_MAP);
        else next.delete(VIEW_PARAM);
        return next;
      },
      { replace: true, state: map ? { map: true } : null },
    );

  return (
    <>
      <PageHeader
        title={t('apiary.listTitle')}
        actions={
          <>
            {feedTypes}
            {apiaries.length > 0 && create}
          </>
        }
      />
      {switchable && mapConfig && <ViewSwitch map={showMap} config={mapConfig} onChange={choose} />}
      {showMap && mapConfig ? (
        <Overview config={mapConfig} placed={placed} unplaced={apiaries.length - placed.length} />
      ) : apiaries.length === 0 ? (
        <section className="bg-surface-container-low flex flex-col items-start gap-4 rounded-large p-6">
          <h2 className="text-title-large">{t('apiary.emptyTitle')}</h2>
          <p className="text-body-large text-on-surface-variant">
            {t(write ? 'apiary.emptyText' : 'apiary.emptyTextReadOnly')}
          </p>
          {write && (
            <Button asChild>
              <Link to="/apiaries/create">
                <Plus aria-hidden="true" />
                {t('apiary.createFirst')}
              </Link>
            </Button>
          )}
        </section>
      ) : (
        <ul className="medium:grid-cols-2 grid gap-3" aria-label={t('apiary.listTitle')}>
          {apiaries.map((a) => (
            <li key={a.id}>
              <Card className="hover:bg-surface-container relative h-full transition-colors">
                <CardHeader>
                  <div className="flex flex-wrap items-center justify-between gap-2">
                    <CardTitle>
                      {/* The link covers the card; the badge stays readable on top. */}
                      <Link
                        to={`/apiaries/${a.id}`}
                        className="after:absolute after:inset-0 after:rounded-medium focus-visible:outline-0 focus-visible:after:outline-3 focus-visible:after:outline-solid focus-visible:after:outline-ring"
                      >
                        {a.name}
                      </Link>
                    </CardTitle>
                    <RoleBadge role={a.role} />
                  </div>
                </CardHeader>
                <CardContent className="text-body-medium text-on-surface-variant flex flex-col gap-1">
                  {a.location && (
                    <span className="inline-flex items-center gap-1">
                      <MapPin aria-hidden="true" className="size-4" />
                      {a.location}
                    </span>
                  )}
                  <span>{t('apiary.hiveCount', { count: a.hiveCount })}</span>
                </CardContent>
              </Card>
            </li>
          ))}
        </ul>
      )}
    </>
  );
}
