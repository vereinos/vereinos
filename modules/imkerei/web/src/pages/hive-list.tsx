import { useEffect } from 'react';
import { useTranslation } from 'react-i18next';
import { Link } from 'react-router';
import { Badge } from '@vereinos/ui/components/badge';
import { Button } from '@vereinos/ui/components/button';
import { useApiaries, useCurrentHives } from '@/api/hooks';
import { HiveStatusBadge } from '@/components/badges';
import { TreatmentBadge } from '@/components/varroa-count';
import { PageHeader } from '@/components/page';
import { ErrorView, Loading } from '@/components/states';
import { formatNumber } from '@/lib/format';
import type { Hive } from '@/types';

interface Group {
  /** The apiary, '' for the group of hives at apiaries not in the list. */
  apiaryId: string;
  name: string;
  hives: Hive[];
}

/**
 * Hives by apiary, groups and hives by name; hives at apiaries not in
 * apiaryNames go together into one group named other, at the end.
 */
export function groupHives(hives: Hive[], apiaryNames: Map<string, string>, other: string, language: string): Group[] {
  const byName = (a: string, b: string) => a.localeCompare(b, language);
  const groups = new Map<string, Group>();
  const rest: Group = { apiaryId: '', name: other, hives: [] };
  for (const h of hives) {
    const name = apiaryNames.get(h.apiaryId);
    if (name === undefined) {
      rest.hives.push(h);
      continue;
    }
    let g = groups.get(h.apiaryId);
    if (!g) {
      g = { apiaryId: h.apiaryId, name, hives: [] };
      groups.set(h.apiaryId, g);
    }
    g.hives.push(h);
  }
  const list = [...groups.values()].sort((a, b) => byName(a.name, b.name));
  if (rest.hives.length > 0) list.push(rest);
  for (const g of list) g.hives.sort((a, b) => byName(a.name, b.name));
  return list;
}

/**
 * All hives of every apiary the person may read, to look at only: creating
 * and changing stay at the apiary.
 */
export function HiveListPage() {
  const { t, i18n } = useTranslation();
  const apiaries = useApiaries();
  const hives = useCurrentHives();

  // The cached apiaries may be older than a hive at a new apiary: ask once more, not in a loop.
  const unknown =
    apiaries.isSuccess && hives.isSuccess && hives.data.some((h) => !apiaries.data.apiaries.some((a) => a.id === h.apiaryId));
  const older = apiaries.dataUpdatedAt < hives.dataUpdatedAt;
  const { refetch, isFetching } = apiaries;
  useEffect(() => {
    if (unknown && older && !isFetching) void refetch();
  }, [unknown, older, isFetching, refetch]);

  if (apiaries.isPending || hives.isPending) return <Loading />;
  if (apiaries.isError) return <ErrorView error={apiaries.error} retry={() => void apiaries.refetch()} />;
  if (hives.isError) return <ErrorView error={hives.error} retry={() => void hives.refetch()} />;
  const names = new Map(apiaries.data.apiaries.map((a) => [a.id, a.name]));
  const groups = groupHives(hives.data, names, t('hive.otherApiaries'), i18n.language);

  return (
    <>
      <PageHeader title={t('hive.allTitle')} />
      {groups.length === 0 ? (
        <section className="bg-surface-container-low flex flex-col items-start gap-4 rounded-large p-6">
          <p className="text-body-large text-on-surface-variant">{t('hive.allEmpty')}</p>
          <Button asChild variant="outline">
            <Link to="/apiaries">{t('nav.toApiaries')}</Link>
          </Button>
        </section>
      ) : (
        groups.map((g) => (
          <section key={g.apiaryId} className="flex flex-col gap-2" aria-labelledby={`apiary-${g.apiaryId || 'other'}`}>
            <h2 id={`apiary-${g.apiaryId || 'other'}`} className="text-title-large break-words">
              {g.name}
            </h2>
            <ul className="bg-surface-container-low flex flex-col rounded-large py-1">
              {g.hives.map((h) => {
                const score = h.hiveScore.overallScore;
                return (
                  <li key={h.id} className="flex flex-wrap items-center justify-between gap-2 px-4 py-1">
                    <Link
                      to={`/hives/${h.id}`}
                      className="text-body-large text-primary inline-flex min-h-12 min-w-0 items-center break-words underline-offset-4 hover:underline"
                    >
                      {h.name}
                    </Link>
                    <span className="flex flex-wrap items-center gap-2">
                      <HiveStatusBadge status={h.status} />
                      <TreatmentBadge hiveId={h.id} />
                      {score !== null && (
                        <Badge variant="outline">{t('score.overallValue', { value: formatNumber(score, i18n.language) })}</Badge>
                      )}
                    </span>
                  </li>
                );
              })}
            </ul>
          </section>
        ))
      )}
    </>
  );
}
