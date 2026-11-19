// After Stockkarte (fork of Hive-Pal, MIT, see modules/imkerei/NOTICE):
// apps/frontend/src/pages/harvest/harvest-list-page.tsx: the harvests
// with their totals. Per apiary and year instead of statistics cards; the
// wizard starts at the apiary, begun harvests stand on top.
import { useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Link, useLocation, useNavigate, useSearchParams } from 'react-router';
import { Button } from '@vereinos/ui/components/button';
import { useApiaries, useHarvests } from '@/api/hooks';
import { Field, selectClass } from '@/components/field';
import { PageHeader } from '@/components/page';
import { ErrorView, Loading } from '@/components/states';
import { formatDate, formatNumber } from '@/lib/format';
import { totalsByApiary, yearRange } from '@/lib/harvests';
import { harvestGroup, type QueueEntry, useOwnEntries } from '@/lib/queue';
import type { HarvestCreate, HarvestListItem } from '@/types';
import { EditMark } from '@/components/badges';
import { ConflictMark, formatWeight, HarvestStatusBadge } from './harvest-parts';
import type { HarvestListState } from './harvest-wizard';

/** How many years back the list goes. */
const YEARS_BACK = 9;

const isOpen = (h: HarvestListItem) => h.status !== 'COMPLETED';

/** One harvest: date and status, weight, hives and frames, honey type, conflicts. */
export function HarvestRow({ harvest, apiaryName, resume = false }: { harvest: HarvestListItem; apiaryName?: string; resume?: boolean }) {
  const { t, i18n } = useTranslation();
  const date = formatDate(harvest.date, i18n.language);
  return (
    <li className="flex flex-wrap items-center justify-between gap-2 px-4 py-2">
      <div className="flex min-w-0 flex-col gap-1">
        <span className="flex flex-wrap items-center gap-2">
          {resume ? (
            <span className="text-title-medium">{date}</span>
          ) : (
            <Link
              to={`/harvests/${harvest.id}`}
              className="text-title-medium text-primary inline-flex min-h-12 items-center underline-offset-4 hover:underline"
            >
              {date}
            </Link>
          )}
          <HarvestStatusBadge status={harvest.status} />
          <ConflictMark count={harvest.withdrawalConflicts.length} />
        </span>
        <span className="text-body-medium text-on-surface-variant flex flex-wrap gap-x-3 break-words">
          {apiaryName && <span>{apiaryName}</span>}
          <span>
            {harvest.totalWeight !== undefined
              ? formatWeight(harvest.totalWeight, harvest.totalWeightUnit, i18n.language)
              : t('harvest.weight.notSet')}
          </span>
          <span>{t('harvest.list.hivesFrames', { count: harvest.hiveCount, frames: harvest.totalFrames })}</span>
          {harvest.honeyType && <span>{harvest.honeyType}</span>}
        </span>
      </div>
      {resume && (
        <Button asChild>
          <Link to={`/harvests/${harvest.id}`} aria-label={t('harvest.list.resumeNamed', { date })}>
            {t('harvest.list.resume')}
          </Link>
        </Button>
      )}
    </li>
  );
}

/** A draft that waits in the offline queue: date, hives and frames, its state. */
function WaitingRow({ entry, apiaryName }: { entry: QueueEntry; apiaryName?: string }) {
  const { t, i18n } = useTranslation();
  const b = entry.body as Partial<HarvestCreate>;
  const hives = b.harvestHives ?? [];
  return (
    <li className="flex flex-wrap items-center justify-between gap-2 px-4 py-2">
      <div className="flex min-w-0 flex-col gap-1">
        <span className="text-title-medium">{typeof b.date === 'string' ? formatDate(b.date, i18n.language) : ''}</span>
        <span className="text-body-medium text-on-surface-variant flex flex-wrap gap-x-3 break-words">
          {apiaryName && <span>{apiaryName}</span>}
          <span>{t('harvest.list.hivesFrames', { count: hives.length, frames: hives.reduce((n, h) => n + h.framesTaken, 0) })}</span>
          {b.honeyType && <span>{b.honeyType}</span>}
        </span>
      </div>
      <EditMark pending={entry.state !== 'conflict'} conflict={entry.state === 'conflict'} />
    </li>
  );
}

export function HarvestListPage() {
  const { t, i18n } = useTranslation();
  const [params, setParams] = useSearchParams();
  const current = new Date().getFullYear();
  const chosen = Number(params.get('year'));
  const year = Number.isInteger(chosen) && chosen >= current - YEARS_BACK && chosen <= current ? chosen : current;
  const apiaryId = params.get('apiaryId') ?? undefined;
  const harvests = useHarvests({ apiaryId, ...yearRange(year) });
  const apiaries = useApiaries();
  const years = Array.from({ length: YEARS_BACK + 1 }, (_, i) => current - i);
  const nameOf = (id: string) => apiaries.data?.apiaries.find((a) => a.id === id)?.name ?? t('harvest.list.unknownApiary');
  const filterName = apiaryId ? nameOf(apiaryId) : null;
  const waiting = useOwnEntries().filter(
    (e) => e.kind === 'harvest.create' && (apiaryId === undefined || e.group === harvestGroup(apiaryId)),
  );
  const navigate = useNavigate();
  const location = useLocation();
  const queued = (location.state as HarvestListState | null)?.queuedHarvest === true;
  const [announcement, setAnnouncement] = useState('');
  useEffect(() => {
    if (!queued) return;
    setAnnouncement(t('harvest.list.queued'));
    // Said once: going back or reloading later does not say it again.
    void navigate({ pathname: location.pathname, search: location.search }, { replace: true, state: null });
  }, [queued, t, navigate, location.pathname, location.search]);

  const setYear = (y: string) => {
    const next = new URLSearchParams(params);
    next.set('year', y);
    setParams(next, { replace: true });
  };

  let body;
  if (harvests.isPending) body = <Loading />;
  else if (harvests.isError) body = <ErrorView error={harvests.error} retry={() => void harvests.refetch()} />;
  else {
    const list = harvests.data;
    const open = list.filter(isOpen);
    const done = list.filter((h) => !isOpen(h));
    const totals = totalsByApiary(list, year).sort((a, b) => nameOf(a.apiaryId).localeCompare(nameOf(b.apiaryId)));
    body = (
      <>
        {open.length > 0 && (
          <section className="flex flex-col gap-3" aria-labelledby="harvests-open-title">
            <h2 id="harvests-open-title" className="text-title-large">
              {t('harvest.list.open')}
            </h2>
            <ul className="bg-surface-container-low divide-outline-variant flex flex-col divide-y rounded-large">
              {open.map((h) => (
                <HarvestRow key={h.id} harvest={h} apiaryName={nameOf(h.apiaryId)} resume />
              ))}
            </ul>
          </section>
        )}
        {totals.length === 0 ? (
          <p className="text-body-large text-on-surface-variant">{t('harvest.list.empty', { year })}</p>
        ) : (
          totals.map((total) => (
            <section key={total.apiaryId} className="flex flex-col gap-3" aria-labelledby={`harvests-${total.apiaryId}`}>
              <div className="flex flex-col gap-1">
                <h2 id={`harvests-${total.apiaryId}`} className="text-title-large break-words">
                  {nameOf(total.apiaryId)}
                </h2>
                <p className="text-body-large">
                  {t('harvest.list.total', { kg: formatNumber(total.kg, i18n.language, 1), count: total.count })}
                </p>
              </div>
              <ul className="bg-surface-container-low divide-outline-variant flex flex-col divide-y rounded-large">
                {done
                  .filter((h) => h.apiaryId === total.apiaryId)
                  .map((h) => (
                    <HarvestRow key={h.id} harvest={h} />
                  ))}
              </ul>
            </section>
          ))
        )}
      </>
    );
  }

  return (
    <>
      <PageHeader
        title={t('harvest.list.title')}
        subtitle={filterName ? t('harvest.list.filtered', { name: filterName }) : t('harvest.list.subtitle')}
      />
      <div className="flex flex-wrap items-end gap-3">
        <Field className="w-40" label={t('harvest.list.year')}>
          <select className={selectClass()} value={String(year)} onChange={(e) => setYear(e.target.value)}>
            {years.map((y) => (
              <option key={y} value={y}>
                {y}
              </option>
            ))}
          </select>
        </Field>
        {apiaryId && (
          <>
            <Button asChild variant="outline">
              <Link to={`/apiaries/${apiaryId}`}>{t('harvest.toApiary')}</Link>
            </Button>
            <Button asChild variant="ghost">
              <Link to={`/harvests?year=${year}`}>{t('harvest.list.allApiaries')}</Link>
            </Button>
          </>
        )}
      </div>
      <p role="status" className="text-body-large empty:hidden">
        {announcement}
      </p>
      {waiting.length > 0 && (
        <section className="flex flex-col gap-3" aria-labelledby="harvests-waiting-title">
          <h2 id="harvests-waiting-title" className="text-title-large">
            {t('harvest.list.waiting')}
          </h2>
          <ul className="bg-surface-container-low divide-outline-variant flex flex-col divide-y rounded-large">
            {waiting.map((e) => (
              <WaitingRow key={e.id} entry={e} apiaryName={apiaryId ? undefined : e.label.apiaryName} />
            ))}
          </ul>
        </section>
      )}
      {body}
    </>
  );
}
