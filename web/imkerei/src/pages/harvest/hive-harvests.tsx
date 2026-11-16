// The section "Ernten" on the page of a hive: its HARVEST actions, which
// finishing a harvest made, from the actions the page loads anyway (no
// call of its own), with the sum of the current year.
import { useTranslation } from 'react-i18next';
import { Link } from 'react-router';
import { useActions } from '@/api/hooks';
import { formatDate, formatNumber } from '@/lib/format';
import { harvestAmountOf, hiveYearKg } from '@/lib/harvests';
import { formatWeight } from './harvest-parts';

export function HiveHarvests({ hiveId }: { hiveId: string }) {
  const { t, i18n } = useTranslation();
  const actions = useActions(hiveId);
  const harvests = (actions.data ?? []).filter((a) => harvestAmountOf(a) !== null);
  if (harvests.length === 0) return null;
  const year = new Date().getFullYear();
  return (
    <section className="flex flex-col gap-3" aria-labelledby="hive-harvests-title">
      <h2 id="hive-harvests-title" className="text-title-large">
        {t('harvest.hive.title')}
      </h2>
      <p className="text-body-large">{t('harvest.hive.yearTotal', { year, kg: formatNumber(hiveYearKg(harvests, year), i18n.language, 1) })}</p>
      <ul className="bg-surface-container-low divide-outline-variant flex flex-col divide-y rounded-large">
        {harvests.map((a) => {
          const h = harvestAmountOf(a)!;
          return (
            <li key={a.id} className="text-body-large flex min-h-12 flex-wrap items-center justify-between gap-2 px-4">
              <span>{formatDate(a.date, i18n.language)}</span>
              <span className="flex flex-wrap items-center gap-3">
                <span>{formatWeight(h.amount, h.unit, i18n.language)}</span>
                {a.harvestId && (
                  <Link
                    to={`/harvests/${a.harvestId}`}
                    className="text-primary inline-flex min-h-12 items-center underline-offset-4 hover:underline"
                    aria-label={t('harvest.hive.toHarvestNamed', { date: formatDate(a.date, i18n.language) })}
                  >
                    {t('harvest.hive.toHarvest')}
                  </Link>
                )}
              </span>
            </li>
          );
        })}
      </ul>
    </section>
  );
}
