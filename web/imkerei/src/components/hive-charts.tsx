// After Stockkarte (fork of Hive-Pal, MIT, see modules/imkerei/NOTICE):
// apps/frontend/src/pages/hive/hive-detail-page/charts, without recharts,
// fixed colours and tooltips; each chart has a table as an equal alternative.
import { format } from 'date-fns';
import { useId, useMemo, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { buildCharts, type Chart, nameKey, type Period, PERIODS, withValues } from '@/lib/charts';
import { formatNumber } from '@/lib/format';
import type { Inspection } from '@/types';
import { dateLocale, LineChart } from './line-chart';

function ChartBlock({ chart, period }: { chart: Chart; period: Period }) {
  const { t, i18n } = useTranslation();
  const id = useId();
  const locale = dateLocale(i18n.language);
  const day = (d: Date) => format(d, 'P', { locale });
  const names = chart.series.map((s) => t(nameKey(chart.id, s.key)));
  const title = t(`charts.chart.${chart.id}`);
  const latest = chart.series
    .map((s, i) => {
      const p = s.points[s.points.length - 1]!;
      return t('charts.latestValue', { name: names[i], value: formatNumber(p.value, i18n.language), date: day(p.date) });
    })
    .join('; ');
  const description = t('charts.desc', {
    count: chart.rows.length,
    period: t(`charts.periodDesc.${period}`),
    latest,
  });
  return (
    <div className="flex min-w-0 flex-col gap-2">
      <h3 id={id} className="text-title-medium">
        {title}
      </h3>
      <LineChart series={chart.series} names={names} max={chart.max} ticks={chart.ticks} title={title} description={description} />
      <details>
        <summary className="text-body-large text-primary inline-flex min-h-12 cursor-pointer items-center">{t('charts.showTable')}</summary>
        <div className="overflow-x-auto">
          <table className="text-body-medium w-full border-collapse" aria-labelledby={id}>
            <thead>
              <tr className="border-outline-variant border-b">
                <th scope="col" className="px-2 py-2 text-start font-medium">
                  {t('charts.date')}
                </th>
                {names.map((n, i) => (
                  <th key={chart.series[i]!.key} scope="col" className="px-2 py-2 text-end font-medium">
                    {n}
                  </th>
                ))}
              </tr>
            </thead>
            <tbody>
              {chart.rows.map((r, i) => (
                <tr key={i} className="border-outline-variant border-b last:border-b-0">
                  <th scope="row" className="px-2 py-2 text-start font-normal whitespace-nowrap">
                    {day(r.date)}
                  </th>
                  {r.values.map((v, j) => (
                    <td key={j} className="px-2 py-2 text-end">
                      {v === null ? '–' : formatNumber(v, i18n.language)}
                    </td>
                  ))}
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      </details>
    </div>
  );
}

/** The section of the hive page with the course of score, strength, brood and stores from its inspections. */
export function HiveCharts({ inspections }: { inspections: Inspection[] }) {
  const { t } = useTranslation();
  const id = useId();
  const [period, setPeriod] = useState<Period>('12m');
  const { charts, enough } = useMemo(() => {
    const now = new Date();
    return { charts: buildCharts(inspections, period, now), enough: withValues(inspections, period, now) >= 2 };
  }, [inspections, period]);
  return (
    <section className="flex flex-col gap-3" aria-labelledby={`${id}-title`}>
      <h2 id={`${id}-title`} className="text-title-large">
        {t('charts.title')}
      </h2>
      <fieldset className="flex flex-col gap-1">
        <legend className="text-title-small mb-1">{t('charts.period')}</legend>
        <div className="flex flex-wrap gap-x-6">
          {PERIODS.map((p) => (
            <label key={p} className="text-body-large flex min-h-12 items-center gap-3">
              <input
                type="radio"
                name={`${id}-period`}
                value={p}
                checked={period === p}
                onChange={() => setPeriod(p)}
                className="accent-primary size-5 shrink-0"
              />
              {t(`charts.periods.${p}`)}
            </label>
          ))}
        </div>
      </fieldset>
      {enough ? (
        <div className="expanded:grid-cols-2 grid gap-6">
          {charts.map((c) => (
            <ChartBlock key={c.id} chart={c} period={period} />
          ))}
        </div>
      ) : (
        <p className="text-body-large text-on-surface-variant">{t('charts.notEnough')}</p>
      )}
    </section>
  );
}

/** Without the list from the server there is no course: the snapshot keeps too few inspections. */
export function HiveChartsOffline() {
  const { t } = useTranslation();
  const id = useId();
  return (
    <section className="flex flex-col gap-3" aria-labelledby={`${id}-title`}>
      <h2 id={`${id}-title`} className="text-title-large">
        {t('charts.title')}
      </h2>
      <p className="text-body-large text-on-surface-variant">{t('charts.onlyOnline')}</p>
    </section>
  );
}
