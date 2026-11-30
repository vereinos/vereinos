import { Fragment, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Link, useSearchParams } from 'react-router';
import { Alert, AlertDescription } from '@vereinos/ui/components/alert';
import { Button } from '@vereinos/ui/components/button';
import { Select } from '@vereinos/ui/components/select';
import { openPrintout } from '@vereinos/ui/lib/printout';
import { useDepartmentReport } from '@/api/hooks';
import { PageMessage } from '@/components/collect';
import { Field } from '@/components/field';
import { PageHeader } from '@/components/page';
import { PeriodPicker } from '@/components/period-picker';
import { Empty, ErrorView, Loading } from '@/components/states';
import { api } from '@/lib/api';
import { saveFile } from '@/lib/files';
import { formatCents } from '@/lib/money';
import { parsePeriod, periodLabel, periodString } from '@/lib/period';
import { usePermissions } from '@/lib/rights';
import { useOnline } from '@/lib/online';
import { useWide } from '@/lib/wide';
import { PRINT_LANGS, type PrintLang, type ReportDepartment, type ReportRow, type ReportSums } from '@/types';

const HELP = '/hilfe/beitraege-abrechnung';

/** A step of the files section, run once at a time. */
type Work = { (): Promise<unknown> };

/** Up to this many members the sums of a department may point to a person (printout.SmallDepartment). */
const SMALL_DEPARTMENT = 2;

/** How many characters of its ID name a department or fee type the core does not know. */
const SHORT_ID = 8;

/** The columns of the amounts, in the order of the table and the CSV file. */
const AMOUNTS = ['charged', 'received', 'returned', 'refunded', 'offset', 'paid', 'open', 'credit'] as const;
type Amount = (typeof AMOUNTS)[number];

function cents(s: ReportSums, a: Amount): number {
  return s[`${a}_cents`];
}

/**
 * "Abrechnung je Abteilung": what each department should get in fees of a
 * period, what came in and what is open, per fee type, as table, cards,
 * CSV and page to print. Sums and counts only, no member.
 */
export function ReportPage() {
  const { t, i18n } = useTranslation();
  const lang = i18n.language;
  const may = usePermissions();
  const wide = useWide();
  const online = useOnline();
  const [params, setParams] = useSearchParams();
  const period = parsePeriod(params.get('period') ?? '') ?? { kind: 'YEAR' as const, year: new Date().getFullYear(), part: 1 };
  const within = periodString(period);
  const report = useDepartmentReport(within);
  const [fileLang, setFileLang] = useState<PrintLang>(lang === 'en' ? 'en' : 'de');
  const [busy, setBusy] = useState(false);
  const sending = useRef(false);
  const [error, setError] = useState<unknown>(null);

  const once = async (work: Work) => {
    if (sending.current || !online) return;
    sending.current = true;
    setBusy(true);
    setError(null);
    try {
      await work();
    } catch (e) {
      setError(e);
    } finally {
      sending.current = false;
      setBusy(false);
    }
  };
  const download = () =>
    once(async () => {
      const file = await api.departmentReportCSV(within, fileLang);
      saveFile(file.blob, file.name ?? `${fileLang === 'de' ? 'abrechnung-abteilungen' : 'department-report'}-${within}.csv`);
    });
  const print = () => once(async () => void (await openPrintout(() => api.departmentReportPrint(within, fileLang))));

  const periodText = periodLabel(within, t, lang);
  let body;
  if (report.isError) body = <ErrorView error={report.error} retry={() => void report.refetch()} />;
  else if (!report.data) body = <Loading />;
  else if (report.data.departments.length === 0) {
    body = (
      <Empty title={t('report.empty', { period: periodText })}>
        {may.manage && (
          <Button asChild variant="outline">
            <Link to={`/charge-run?period=${within}`}>{t('charges.run')}</Link>
          </Button>
        )}
      </Empty>
    );
  } else {
    const r = report.data;
    body = (
      <>
        <p role="status" className="text-title-medium">
          {t('report.status', { period: periodText, count: r.departments.length })}
        </p>
        {r.departments.map((d, i) => (
          <DepartmentSection key={d.department_id} department={d} id={`report-dep-${i}`} wide={wide} />
        ))}
        <section aria-labelledby="report-total" className="bg-surface-container-low border-outline-variant flex flex-col gap-2 rounded-medium border p-4">
          <h2 id="report-total" className="text-title-large">
            {t('report.total')}
          </h2>
          <SumsList sums={r.total} />
          <p className="text-body-small text-on-surface-variant">{t('report.membersOnce')}</p>
        </section>
      </>
    );
  }

  const offlineId = 'report-offline';
  return (
    <div className="flex flex-col gap-4">
      <PageHeader
        title={t('report.title')}
        crumbs={[{ label: t('charges.title'), to: `/?period=${within}` }, { label: t('report.title') }]}
        subtitle={t('report.intro')}
        help={`${HELP}#abrechnung`}
      />
      <section aria-label={t('report.periodLabel')} className="flex flex-col gap-3">
        <PeriodPicker value={period} onChange={(p) => setParams({ period: periodString(p) }, { replace: true })} />
        {period.kind !== 'YEAR' && <p className="text-body-medium text-on-surface-variant">{t('report.noBankFees')}</p>}
      </section>
      {body}
      <section aria-labelledby="report-files" className="flex flex-col gap-3">
        <h2 id="report-files" className="text-title-medium">
          {t('report.filesTitle')}
        </h2>
        <p className="text-body-medium text-on-surface-variant">{t('report.filesText')}</p>
        <div className="flex flex-col gap-3 sm:flex-row sm:flex-wrap sm:items-end">
          <Field label={t('report.lang')} className="sm:max-w-xs">
            <Select value={fileLang} onChange={(e) => setFileLang(e.target.value as PrintLang)}>
              {PRINT_LANGS.map((l) => (
                <option key={l} value={l}>
                  {t(`mandate.lang.${l}`)}
                </option>
              ))}
            </Select>
          </Field>
          <Button
            variant="outline"
            className="w-full sm:w-auto"
            disabled={busy || !online}
            aria-describedby={!online ? offlineId : undefined}
            onClick={() => void download()}
          >
            {t('report.csv')}
          </Button>
          <Button
            variant="outline"
            className="w-full sm:w-auto"
            disabled={busy || !online}
            aria-describedby={!online ? offlineId : undefined}
            onClick={() => void print()}
          >
            {t('report.print')}
          </Button>
        </div>
        {!online && (
          <p id={offlineId} className="text-body-small text-on-surface-variant">
            {t('collect.offline')}
          </p>
        )}
        <PageMessage error={error} />
      </section>
    </div>
  );
}

/** The name of a department, or "Unbekannte Abteilung (…)" with the start of its ID. */
function useDepartmentName() {
  const { t } = useTranslation();
  return (d: ReportDepartment) => d.department_name ?? t('report.unknownDepartment', { id: d.department_id.slice(0, SHORT_ID) });
}

function useRowName() {
  const { t } = useTranslation();
  return (r: ReportRow) =>
    r.kind === 'bank_fees' || r.fee_type_id === null
      ? t('report.bankFees')
      : (r.fee_type_name ?? t('report.unknownFeeType', { id: r.fee_type_id.slice(0, SHORT_ID) }));
}

/** An amount in a cell; returned debits with their number. */
function useAmount() {
  const { t, i18n } = useTranslation();
  return (s: ReportSums, a: Amount) => {
    const text = formatCents(cents(s, a), i18n.language);
    return a === 'returned' && s.returned_count > 0 ? t('report.returnedCell', { amount: text, count: s.returned_count }) : text;
  };
}

function amountClass(s: ReportSums, a: Amount): string {
  if (a === 'open' && s.open_cents > 0) return 'text-error';
  if (a === 'credit' && s.credit_cents > 0) return 'text-primary';
  return '';
}

function DepartmentSection({ department: d, id, wide }: { department: ReportDepartment; id: string; wide: boolean }) {
  const { t } = useTranslation();
  const name = useDepartmentName()(d);
  return (
    <section aria-labelledby={id} className="bg-surface-container-low border-outline-variant flex flex-col gap-3 rounded-medium border p-4">
      <h2 id={id} className="text-title-large break-words">
        {name}
      </h2>
      {d.total.members <= SMALL_DEPARTMENT && (
        <Alert role="note">
          <AlertDescription>{t('report.small')}</AlertDescription>
        </Alert>
      )}
      {wide ? <DepartmentTable department={d} name={name} /> : <DepartmentCards department={d} />}
    </section>
  );
}

function DepartmentTable({ department: d, name }: { department: ReportDepartment; name: string }) {
  const { t } = useTranslation();
  const rowName = useRowName();
  const amount = useAmount();
  const line = (label: string, s: ReportSums, sum: boolean) => (
    <tr className={`border-outline-variant border-b ${sum ? 'font-medium' : ''}`}>
      <th scope="row" className={`p-2 text-start ${sum ? '' : 'font-normal'}`}>
        {label}
      </th>
      <td className="p-2 text-end tabular-nums">{s.members}</td>
      {AMOUNTS.map((a) => (
        <td key={a} className={`p-2 text-end tabular-nums whitespace-nowrap ${amountClass(s, a)}`}>
          {amount(s, a)}
        </td>
      ))}
    </tr>
  );
  return (
    <div className="overflow-x-auto" role="region" aria-label={t('report.tableOf', { name })} tabIndex={0}>
      <table className="text-body-medium w-full border-collapse">
        <caption className="sr-only">{t('report.tableOf', { name })}</caption>
        <thead>
          <tr className="text-label-large text-on-surface-variant border-outline-variant border-b">
            <th scope="col" className="p-2 text-start">
              {t('report.col.feeType')}
            </th>
            <th scope="col" className="p-2 text-end">
              {t('report.col.members')}
            </th>
            {AMOUNTS.map((a) => (
              <th key={a} scope="col" className="p-2 text-end">
                {t(`report.col.${a}`)}
              </th>
            ))}
          </tr>
        </thead>
        <tbody>
          {d.rows.map((r) => (
            <Fragment key={r.fee_type_id ?? r.kind}>{line(rowName(r), r, false)}</Fragment>
          ))}
        </tbody>
        <tfoot>{line(t('report.sum'), d.total, true)}</tfoot>
      </table>
    </div>
  );
}

function DepartmentCards({ department: d }: { department: ReportDepartment }) {
  const { t } = useTranslation();
  const rowName = useRowName();
  return (
    <ul className="flex flex-col gap-3">
      {d.rows.map((r) => (
        <li key={r.fee_type_id ?? r.kind} className="border-outline-variant flex flex-col gap-2 border-b pb-3">
          <h3 className="text-title-medium break-words">{rowName(r)}</h3>
          <SumsList sums={r} />
        </li>
      ))}
      <li className="flex flex-col gap-2">
        <h3 className="text-title-medium">{t('report.sum')}</h3>
        <SumsList sums={d.total} />
      </li>
    </ul>
  );
}

/** Members and every amount as a list of terms; for cards and the grand total. */
function SumsList({ sums }: { sums: ReportSums }) {
  const { t } = useTranslation();
  const amount = useAmount();
  return (
    <dl className="text-body-medium grid grid-cols-2 gap-x-4 gap-y-1">
      <dt className="text-on-surface-variant">{t('report.col.members')}</dt>
      <dd className="text-end tabular-nums">{sums.members}</dd>
      {AMOUNTS.map((a) => (
        <div key={a} className="contents">
          <dt className="text-on-surface-variant">{t(`report.col.${a}`)}</dt>
          <dd className={`text-end tabular-nums ${amountClass(sums, a)}`}>{amount(sums, a)}</dd>
        </div>
      ))}
    </dl>
  );
}
