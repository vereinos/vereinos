// "Jahresbilanz" of the keeper: honey, feed, treatments, inspections,
// wintering and the hives on a cutoff day, by calendar or bee year, for
// the own apiaries only. The server counts; print view and CSV come from
// it as for the medicine record. The page takes no input to keep, so it
// has no "Später" or "Jetzt nicht".
import { Download, Printer } from 'lucide-react';
import { Fragment, type ReactNode, useId, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Button } from '@vereinos/ui/components/button';
import { Input } from '@vereinos/ui/components/input';
import { useMe, useYearReport } from '@/api/hooks';
import { Field, selectClass } from '@/components/field';
import { PageHeader } from '@/components/page';
import { ErrorView, ForbiddenPage, Loading } from '@/components/states';
import { yearReportParams } from '@/lib/api';
import { formatNumber } from '@/lib/format';
import { useOnline } from '@/lib/online';
import { RIGHT_READ, type ApiaryAmount, type YearBasis, type YearFigures, type YearReport, type YearReportQuery } from '@/types';

/** How many years back the report can be chosen. */
const YEARS_BACK = 10;
/** The server knows no year before. */
const FIRST_YEAR = 2000;

/** The years to choose, newest first: the current one on the device and ten before, never before 2000. */
export function reportYears(now: Date): number[] {
  const current = now.getFullYear();
  const years: number[] = [];
  for (let y = current; y >= Math.max(FIRST_YEAR, current - YEARS_BACK); y--) years.push(y);
  return years;
}

/** The name of a year: 2026, or 2026/27 for the bee year from 1 August. */
export function yearLabel(basis: YearBasis, year: number): string {
  return basis === 'beeyear' ? `${year}/${String((year + 1) % 100).padStart(2, '0')}` : String(year);
}

/** A YYYY-MM-DD day of the server in the words of the page, without shifting it by a time zone. */
function formatDay(day: string, lang: string): string {
  const [y, m, d] = day.split('-').map(Number);
  return new Intl.DateTimeFormat(lang, { dateStyle: 'medium', timeZone: 'UTC' }).format(new Date(Date.UTC(y!, m! - 1, d!)));
}

export function YearReportPage() {
  // The report covers one's own apiaries; with the help right alone there are none.
  const rights = useMe().data?.rights ?? [];
  if (!rights.includes(RIGHT_READ)) return <ForbiddenPage />;
  return <Report />;
}

/**
 * Print view or CSV of the server. Offline a button that stays focusable
 * (aria-disabled, not disabled), so the reason reaches keyboard and screen
 * reader users too.
 */
function ReportLink({ href, offlineReason, newTab = false, children }: { href: string; offlineReason?: string; newTab?: boolean; children: ReactNode }) {
  const variant = newTab ? 'default' : 'outline';
  const className = 'aria-disabled:opacity-38 w-full medium:w-auto';
  if (offlineReason) {
    return (
      <Button type="button" variant={variant} className={className} aria-disabled="true" aria-describedby={offlineReason}>
        {children}
      </Button>
    );
  }
  return (
    <Button asChild variant={variant} className={className}>
      <a {...(newTab ? { href, target: '_blank', rel: 'noopener' } : { href, download: '' })}>{children}</a>
    </Button>
  );
}

function Report() {
  const { t, i18n } = useTranslation();
  const online = useOnline();
  const id = useId();
  const reasonId = `${id}-offline`;
  const years = reportYears(new Date());
  const [basis, setBasis] = useState<YearBasis>('calendar');
  const [year, setYear] = useState(years[0]!);
  // Empty is 1 January of the year, as the server takes it.
  const [cutoff, setCutoff] = useState('');
  const q: YearReportQuery = { basis, year, cutoff };
  const report = useYearReport(q, online);
  const params = yearReportParams(q);

  return (
    <>
      <PageHeader title={t('yearReport.title')} />
      <p className="text-body-large text-on-surface-variant">{t('yearReport.intro')}</p>
      <section className="flex flex-col gap-4" aria-labelledby={`${id}-choice`}>
        <h2 id={`${id}-choice`} className="sr-only">
          {t('yearReport.choice')}
        </h2>
        <div className="medium:grid-cols-3 grid gap-4">
          <Field label={t('yearReport.basis')}>
            <select className={selectClass()} value={basis} onChange={(e) => setBasis(e.target.value as YearBasis)}>
              <option value="calendar">{t('yearReport.calendar')}</option>
              <option value="beeyear">{t('yearReport.beeYear')}</option>
            </select>
          </Field>
          <Field label={t('yearReport.year')}>
            <select
              className={selectClass()}
              value={year}
              onChange={(e) => {
                // A cutoff of the year before would no longer fit; back to 1 January.
                setYear(Number(e.target.value));
                setCutoff('');
              }}
            >
              {years.map((y) => (
                <option key={y} value={y}>
                  {yearLabel(basis, y)}
                </option>
              ))}
            </select>
          </Field>
          <Field label={t('yearReport.cutoff')} hint={t('yearReport.cutoffHint')}>
            <Input type="date" value={cutoff || `${year}-01-01`} onChange={(e) => setCutoff(e.target.value)} />
          </Field>
        </div>
        <p className="text-body-medium text-on-surface-variant">{t('yearReport.winterInfo')}</p>
        <div className="medium:flex-row medium:flex-wrap flex flex-col gap-2">
          <ReportLink href={`/api/reports/year/print?${params}`} newTab offlineReason={online ? undefined : reasonId}>
            <Printer aria-hidden="true" />
            {t('yearReport.print')}
          </ReportLink>
          <ReportLink href={`/api/reports/year/csv?${params}`} offlineReason={online ? undefined : reasonId}>
            <Download aria-hidden="true" />
            {t('yearReport.csv')}
          </ReportLink>
        </div>
        <p className="text-body-medium text-on-surface-variant">{t('yearReport.csvHint')}</p>
        {!online && (
          <p id={reasonId} className="text-body-medium text-on-surface-variant">
            {t('yearReport.offline')}
          </p>
        )}
      </section>
      {online &&
        (report.isPending ? (
          <Loading />
        ) : report.isError ? (
          <ErrorView error={report.error} retry={() => void report.refetch()} />
        ) : (
          <ReportView report={report.data} lang={i18n.language} />
        ))}
    </>
  );
}

const FIGURES = ['honeyKg', 'feedKg', 'feedUnweighed', 'treatments', 'inspections', 'wintered', 'overwintered', 'losses', 'active'] as const;

function figure(f: YearFigures, key: (typeof FIGURES)[number], lang: string): string {
  const v = f[key];
  return key === 'honeyKg' || key === 'feedKg' ? formatNumber(v, lang, 2) : String(v);
}

function ReportView({ report, lang }: { report: YearReport; lang: string }) {
  const { t } = useTranslation();
  const id = useId();
  return (
    <>
      <p className="text-body-medium">
        {t('yearReport.period', { from: formatDay(report.from, lang), to: formatDay(report.to, lang) })}{' '}
        {t('yearReport.winterDays', { start: formatDay(report.winterStart, lang), end: formatDay(report.winterEnd, lang) })}
      </p>
      <section className="flex flex-col gap-2" aria-labelledby={`${id}-total`}>
        <h2 id={`${id}-total`} className="text-title-large">
          {t('yearReport.total')}
        </h2>
        <table className="text-body-medium w-full" aria-labelledby={`${id}-total`}>
          <tbody className="divide-outline-variant divide-y">
            {FIGURES.map((key) => (
              <tr key={key}>
                <th scope="row" className="py-2 pe-2 text-start font-normal break-words">
                  {key === 'active' ? t('yearReport.figure.active', { date: formatDay(report.cutoff, lang) }) : t(`yearReport.figure.${key}`)}
                </th>
                <td className="py-2 text-end tabular-nums">{figure(report.total, key, lang)}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </section>
      <AmountTable
        title={t('yearReport.honeyByApiary')}
        head={t('yearReport.figure.honeyKg')}
        rows={report.honeyByApiary}
        value={(a) => formatNumber(a.kg ?? 0, lang, 2)}
      />
      <AmountTable
        title={t('yearReport.activeByApiary', { date: formatDay(report.cutoff, lang) })}
        head={t('yearReport.hiveCount')}
        rows={report.activeByApiary}
        value={(a) => String(a.count ?? 0)}
      />
      <section className="flex flex-col gap-2" aria-labelledby={`${id}-hives`}>
        <h2 id={`${id}-hives`} className="text-title-large">
          {t('yearReport.byHive')}
        </h2>
        {report.hives.length === 0 ? (
          <p className="text-body-medium text-on-surface-variant">{t('yearReport.none')}</p>
        ) : (
          <>
            {/* Compact widths: a card per hive instead of the wide table (CSS only, both are in the DOM). */}
            <ul className="flex flex-col gap-2 md:hidden" aria-labelledby={`${id}-hives`}>
              {report.hives.map((h) => (
                <li key={h.hiveId} className="bg-surface-container-low flex flex-col gap-2 rounded-medium px-4 py-3" data-testid="year-hive-card">
                  <h3 className="text-title-medium break-words">{h.name}</h3>
                  <dl className="text-body-medium grid grid-cols-[1fr_auto] gap-x-4 gap-y-1">
                    <dt className="text-on-surface-variant">{t('yearReport.apiary')}</dt>
                    <dd className="text-end break-words">{h.apiaryName}</dd>
                    {FIGURES.map((key) => (
                      <Fragment key={key}>
                        <dt className="text-on-surface-variant">{t(`yearReport.short.${key}`)}</dt>
                        <dd className="text-end tabular-nums">{figure(h, key, lang)}</dd>
                      </Fragment>
                    ))}
                  </dl>
                </li>
              ))}
            </ul>
            <div
              role="region"
              tabIndex={0}
              aria-labelledby={`${id}-hives`}
              className="focus-visible:outline-ring hidden overflow-x-auto rounded-small focus-visible:outline-3 focus-visible:outline-solid md:block"
            >
              <table className="text-body-medium w-full min-w-[56rem]" aria-labelledby={`${id}-hives`}>
                <thead>
                  <tr className="text-on-surface-variant">
                    <th scope="col" className="py-1 pe-2 text-start font-normal">
                      {t('yearReport.hive')}
                    </th>
                    <th scope="col" className="py-1 pe-2 text-start font-normal">
                      {t('yearReport.apiary')}
                    </th>
                    {FIGURES.map((key) => (
                      <th key={key} scope="col" className="py-1 ps-2 text-end font-normal">
                        {t(`yearReport.short.${key}`)}
                      </th>
                    ))}
                  </tr>
                </thead>
                <tbody className="divide-outline-variant divide-y">
                  {report.hives.map((h) => (
                    <tr key={h.hiveId}>
                      <th scope="row" className="py-2 pe-2 text-start font-normal break-words">
                        {h.name}
                      </th>
                      <td className="py-2 pe-2 break-words">{h.apiaryName}</td>
                      {FIGURES.map((key) => (
                        <td key={key} className="py-2 ps-2 text-end tabular-nums">
                          {figure(h, key, lang)}
                        </td>
                      ))}
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          </>
        )}
      </section>
    </>
  );
}

function AmountTable({ title, head, rows, value }: { title: string; head: string; rows: ApiaryAmount[]; value: (a: ApiaryAmount) => string }) {
  const { t } = useTranslation();
  const id = useId();
  return (
    <section className="flex flex-col gap-2" aria-labelledby={id}>
      <h2 id={id} className="text-title-large">
        {title}
      </h2>
      {rows.length === 0 ? (
        <p className="text-body-medium text-on-surface-variant">{t('yearReport.none')}</p>
      ) : (
        <table className="text-body-medium w-full" aria-labelledby={id}>
          <thead>
            <tr className="text-on-surface-variant">
              <th scope="col" className="py-1 text-start font-normal">
                {t('yearReport.apiary')}
              </th>
              <th scope="col" className="py-1 text-end font-normal">
                {head}
              </th>
            </tr>
          </thead>
          <tbody className="divide-outline-variant divide-y">
            {rows.map((a) => (
              <tr key={a.apiaryId ?? `name:${a.name}`}>
                <th scope="row" className="py-2 pe-2 text-start font-normal break-words">
                  {a.name}
                </th>
                <td className="py-2 text-end tabular-nums">{value(a)}</td>
              </tr>
            ))}
          </tbody>
        </table>
      )}
    </section>
  );
}
