import { useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Link } from 'react-router';
import { Button } from '@vereinos/ui/components/button';
import { Input } from '@vereinos/ui/components/input';
import { Select } from '@vereinos/ui/components/select';
import { useAuditReport, useMe } from '@/api/hooks';
import { PageMessage } from '@/components/collect';
import { Field } from '@/components/field';
import { PageHeader } from '@/components/page';
import { Empty, ErrorView, Loading } from '@/components/states';
import { api } from '@/lib/api';
import { saveFile } from '@/lib/files';
import { formatTime, localMidnight } from '@/lib/format';
import { useOnline } from '@/lib/online';
import { useWide } from '@/lib/wide';
import { AUDIT_DETAILS, type AuditReportEntry, PRINT_LANGS, type PrintLang } from '@/types';

const HELP = '/hilfe/beitraege-einzug#kassenpruefung';

/** How many characters of the pseudonymous ID of who changed something are shown. */
const SUB_SHOWN = 8;

/**
 * "Kassenprüfung": the mandates and creditor data created or changed since
 * the latest collection (or a day chosen), for the auditors of the books.
 * No IBAN, no names; who changed it is the pseudonymous ID, shortened.
 */
export function AuditPage() {
  const { t, i18n } = useTranslation();
  const lang = i18n.language;
  const wide = useWide();
  const online = useOnline();
  const me = useMe();
  const [day, setDay] = useState('');
  const since = day ? localMidnight(day) : '';
  const report = useAuditReport(since);
  const [csvLang, setCsvLang] = useState<PrintLang>(lang === 'en' ? 'en' : 'de');
  const [busy, setBusy] = useState(false);
  const sending = useRef(false);
  const [error, setError] = useState<unknown>(null);

  const download = async () => {
    if (sending.current || !online) return;
    sending.current = true;
    setBusy(true);
    setError(null);
    try {
      const file = await api.auditReportCSV(since || undefined, csvLang);
      saveFile(file.blob, file.name ?? `${csvLang === 'de' ? 'kassenpruefung' : 'audit-report'}-${me.data?.today ?? ''}.csv`);
    } catch (e) {
      setError(e);
    } finally {
      sending.current = false;
      setBusy(false);
    }
  };

  let body;
  if (report.isError) body = <ErrorView error={report.error} retry={() => void report.refetch()} />;
  else if (!report.data) body = <Loading />;
  else {
    const r = report.data;
    const from = r.since ? formatTime(r.since, lang) : null;
    body = (
      <>
        <div role="status" className="flex flex-col gap-1">
          <p className="text-title-medium">{from ? t('audit.since', { at: from }) : t('audit.all')}</p>
          <p className="text-body-medium text-on-surface-variant">{t('audit.count', { created: r.created, changed: r.changed })}</p>
        </div>
        {r.entries.length === 0 ? (
          <Empty title={from ? t('audit.empty', { at: from }) : t('audit.emptyAll')} />
        ) : wide ? (
          <AuditTable entries={r.entries} lang={lang} />
        ) : (
          <AuditCards entries={r.entries} lang={lang} />
        )}
      </>
    );
  }

  const offlineId = 'audit-offline';
  return (
    <div className="flex flex-col gap-4">
      <PageHeader
        title={t('audit.title')}
        crumbs={[{ label: t('collections.title'), to: '/collections' }, { label: t('audit.title') }]}
        subtitle={t('audit.intro')}
        help={HELP}
        actions={
          <Button asChild variant="outline">
            <Link to="/report">{t('report.title')}</Link>
          </Button>
        }
      />
      <div className="flex flex-col gap-3 sm:flex-row sm:flex-wrap sm:items-end">
        <Field label={t('audit.sinceLabel')} hint={t('audit.sinceHint')} className="sm:max-w-xs">
          <Input type="date" value={day} max={me.data?.today} onChange={(e) => setDay(e.target.value)} />
        </Field>
        <Button variant="ghost" className="w-full sm:w-auto" disabled={day === ''} onClick={() => setDay('')}>
          {t('audit.reset')}
        </Button>
      </div>
      {body}
      <section aria-labelledby="audit-csv" className="flex flex-col gap-3">
        <h2 id="audit-csv" className="text-title-medium">
          {t('audit.csvTitle')}
        </h2>
        <div className="flex flex-col gap-3 sm:flex-row sm:flex-wrap sm:items-end">
          <Field label={t('audit.csvLang')} className="sm:max-w-xs">
            <Select value={csvLang} onChange={(e) => setCsvLang(e.target.value as PrintLang)}>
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
            {t('audit.csv')}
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

/** The text of a detail of the audit log; one the UI does not know as it comes. */
function useDetail() {
  const { t } = useTranslation();
  return (detail: string | null) => (detail === null ? '–' : (AUDIT_DETAILS as readonly string[]).includes(detail) ? t(`audit.detail.${detail}`) : detail);
}

function Kind({ e }: { e: AuditReportEntry }) {
  const { t } = useTranslation();
  return <>{t(e.action === 'CREDITOR_CHANGED' ? 'audit.kind.creditor' : 'audit.kind.mandate')}</>;
}

function Reference({ e }: { e: AuditReportEntry }) {
  const { t } = useTranslation();
  if (e.action === 'CREDITOR_CHANGED') return <>–</>;
  if (e.mandate_reference === null || e.mandate_id === null) return <span className="text-on-surface-variant">{t('audit.deleted')}</span>;
  return (
    <Link to={`/mandate?id=${encodeURIComponent(e.mandate_id)}`} className="text-primary inline-flex min-h-12 min-w-12 items-center justify-end underline underline-offset-4">
      {e.mandate_reference}
    </Link>
  );
}

function Who({ sub }: { sub: string | null }) {
  const { t } = useTranslation();
  if (sub === null) return <>{t('audit.system')}</>;
  const short = sub.length > SUB_SHOWN ? `${sub.slice(0, SUB_SHOWN)}…` : sub;
  return <span className="font-mono">{short}</span>;
}

function AuditTable({ entries, lang }: { entries: AuditReportEntry[]; lang: string }) {
  const { t } = useTranslation();
  const detail = useDetail();
  return (
    <div className="overflow-x-auto">
      <table className="text-body-medium w-full border-collapse">
        <caption className="sr-only">{t('audit.title')}</caption>
        <thead>
          <tr className="text-label-large text-on-surface-variant border-outline-variant border-b">
            <th scope="col" className="p-2 text-start">
              {t('audit.col.at')}
            </th>
            <th scope="col" className="p-2 text-start">
              {t('audit.col.kind')}
            </th>
            <th scope="col" className="p-2 text-start">
              {t('audit.col.reference')}
            </th>
            <th scope="col" className="p-2 text-start">
              {t('audit.col.detail')}
            </th>
            <th scope="col" className="p-2 text-start">
              {t('audit.col.sub')}
            </th>
          </tr>
        </thead>
        <tbody>
          {entries.map((e, i) => (
            <tr key={i} className="border-outline-variant border-b">
              <th scope="row" className="p-2 text-start font-normal">
                {formatTime(e.at, lang)}
              </th>
              <td className="p-2">
                <Kind e={e} />
              </td>
              <td className="p-2">
                <Reference e={e} />
              </td>
              <td className="p-2">{detail(e.detail)}</td>
              <td className="p-2">
                <Who sub={e.sub} />
              </td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}

function AuditCards({ entries, lang }: { entries: AuditReportEntry[]; lang: string }) {
  const { t } = useTranslation();
  const detail = useDetail();
  return (
    <ul className="flex flex-col gap-2">
      {entries.map((e, i) => (
        <li key={i} className="bg-surface-container-low border-outline-variant flex flex-col gap-2 rounded-medium border p-4">
          <h2 className="text-title-medium">{formatTime(e.at, lang)}</h2>
          <dl className="text-body-medium grid grid-cols-2 gap-x-4 gap-y-1">
            <dt className="text-on-surface-variant">{t('audit.col.kind')}</dt>
            <dd className="text-end">
              <Kind e={e} />
            </dd>
            <dt className="text-on-surface-variant">{t('audit.col.reference')}</dt>
            <dd className="text-end">
              <Reference e={e} />
            </dd>
            <dt className="text-on-surface-variant">{t('audit.col.detail')}</dt>
            <dd className="text-end">{detail(e.detail)}</dd>
            <dt className="text-on-surface-variant">{t('audit.col.sub')}</dt>
            <dd className="text-end">
              <Who sub={e.sub} />
            </dd>
          </dl>
        </li>
      ))}
    </ul>
  );
}
