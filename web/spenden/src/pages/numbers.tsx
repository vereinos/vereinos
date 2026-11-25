import { Printer } from 'lucide-react';
import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { useSearchParams } from 'react-router';
import { Alert, AlertDescription } from '@vereinos/ui/components/alert';
import { Button } from '@vereinos/ui/components/button';
import { Select } from '@vereinos/ui/components/select';
import { openPrintout } from '@vereinos/ui/lib/printout';
import { useMe, useNumbers } from '@/api/hooks';
import { Field } from '@/components/field';
import { Message } from '@/components/message';
import { HelpLink, PageHeader } from '@/components/page';
import { PrintError } from '@/components/print-dialog';
import { Empty, ErrorView, Loading } from '@/components/states';
import { api } from '@/lib/api';
import { formatDay } from '@/lib/format';
import { formatCents } from '@/lib/money';
import { useOnline } from '@/lib/online';
import { useWide } from '@/lib/wide';
import type { NumberGap, NumberList, NumberReceipt } from '@/types';
import { donationYears } from './donations';

/** The day of a time (RFC 3339) in Europe/Berlin, as the printed list says it. */
function berlinDay(at: string, lang: string): string {
  const d = new Date(at);
  if (Number.isNaN(d.getTime())) return at;
  return new Intl.DateTimeFormat(lang, { dateStyle: 'medium', timeZone: 'Europe/Berlin' }).format(d);
}

/**
 * The list of numbers of a year for the audit of the books (spenden.lesen):
 * the state of the chain on top, then every number and gap; printed as
 * the page of the module. No names, no reasons of revocations.
 */
export function NumbersPage() {
  const { t } = useTranslation();
  const today = useMe().data?.today ?? '';
  const online = useOnline();
  const [params, setParams] = useSearchParams();
  const years = donationYears(today);
  const year = years.includes(Number(params.get('year'))) ? Number(params.get('year')) : years[0]!;
  const list = useNumbers(year);
  const [busy, setBusy] = useState(false);
  const [printError, setPrintError] = useState<unknown>(null);
  const [message, setMessage] = useState<string | null>(null);

  const print = async () => {
    if (busy) return;
    setBusy(true);
    setPrintError(null);
    setMessage(null);
    try {
      await openPrintout(() => api.printNumbers(year));
      setMessage(t('numbers.done'));
    } catch (e) {
      setPrintError(e);
    } finally {
      setBusy(false);
    }
  };

  return (
    <section className="flex flex-col gap-4">
      <PageHeader
        title={t('numbers.title')}
        crumbs={[{ label: t('receipts.title'), to: '/receipts' }, { label: t('numbers.title') }]}
        subtitle={t('numbers.intro')}
        help="/hilfe/spenden-bestaetigungen#nummernliste"
        actions={
          <Button variant="outline" onClick={() => void print()} disabled={busy || !online}>
            <Printer aria-hidden="true" />
            {t('numbers.print')}
          </Button>
        }
      />
      <Message text={message} />
      <PrintError error={printError} />
      <Field label={t('numbers.year')} className="max-w-48">
        <Select value={String(year)} onChange={(e) => setParams(new URLSearchParams({ year: e.target.value }), { replace: true })}>
          {years.map((y) => (
            <option key={y} value={y}>
              {y}
            </option>
          ))}
        </Select>
      </Field>
      {list.isPending ? (
        <Loading />
      ) : list.isError ? (
        <ErrorView error={list.error} retry={() => void list.refetch()} />
      ) : (
        <>
          <ChainState list={list.data} />
          {list.data.rows.length === 0 ? <Empty title={t('numbers.empty', { year })} /> : <Rows list={list.data} />}
        </>
      )}
    </section>
  );
}

function ChainState({ list }: { list: NumberList }) {
  const { t } = useTranslation();
  const { chain } = list;
  return (
    <div className="flex flex-col gap-2">
      {chain.state === 'broken' ? (
        <Alert role="alert" variant="destructive" className="flex-col items-start">
          <AlertDescription>{t('numbers.broken', { at: chain.broken_at })}</AlertDescription>
          <HelpLink href="/hilfe/spenden-bestaetigungen#nummernliste" label={t('numbers.brokenHelp')} className="-ms-3" />
        </Alert>
      ) : (
        <p role="status" className="text-body-medium text-on-surface-variant">
          {t('numbers.complete')}
        </p>
      )}
      {!chain.copies_checked && (
        <Alert role="status">
          <AlertDescription>{t('numbers.copiesUnchecked')}</AlertDescription>
        </Alert>
      )}
    </div>
  );
}

function Rows({ list }: { list: NumberList }) {
  const { t, i18n } = useTranslation();
  const lang = i18n.language;
  const wide = useWide();
  const state = (r: NumberReceipt) => t(r.state === 'REVOKED' && r.replaced_by ? 'receiptState.REPLACED' : `receiptState.${r.state}`);
  const gapText = (g: NumberGap) =>
    g.explained && g.next && g.set_at ? t('numbers.gapExplained', { next: g.next, at: berlinDay(g.set_at, lang) }) : t('numbers.gapUnexplained');
  const range = (g: NumberGap) => (g.from === g.to ? g.from : t('numbers.range', { from: g.from, to: g.to }));

  if (wide) {
    return (
      <div className="overflow-x-auto">
        <table className="text-body-medium w-full border-collapse">
          <thead>
            <tr className="text-label-large text-on-surface-variant border-outline-variant border-b text-start">
              <th scope="col" className="p-2 text-start">{t('numbers.col.number')}</th>
              <th scope="col" className="p-2 text-start">{t('numbers.col.day')}</th>
              <th scope="col" className="p-2 text-start">{t('numbers.col.kind')}</th>
              <th scope="col" className="p-2 text-start">{t('numbers.col.state')}</th>
              <th scope="col" className="p-2 text-end">{t('numbers.col.amount')}</th>
              <th scope="col" className="p-2 text-start">{t('numbers.col.replaces')}</th>
              <th scope="col" className="p-2 text-start">{t('numbers.col.replacedBy')}</th>
            </tr>
          </thead>
          <tbody>
            {list.rows.map((row, i) =>
              row.receipt ? (
                <tr key={row.receipt.number} className="border-outline-variant border-b">
                  <td className="p-2 whitespace-nowrap tabular-nums">{row.receipt.number}</td>
                  <td className="p-2 whitespace-nowrap">{formatDay(row.receipt.issued_on, lang)}</td>
                  <td className="p-2">{t(`receiptKind.${row.receipt.kind}`)}</td>
                  <td className="p-2">{state(row.receipt)}</td>
                  <td className="p-2 text-end whitespace-nowrap tabular-nums">{formatCents(row.receipt.total_cents, lang)}</td>
                  <td className="p-2 tabular-nums">{row.receipt.replaces ?? ''}</td>
                  <td className="p-2 tabular-nums">{row.receipt.replaced_by ?? ''}</td>
                </tr>
              ) : row.gap ? (
                <tr key={`gap-${i}`} className="border-outline-variant bg-surface-container-low border-b">
                  <td className="p-2 whitespace-nowrap tabular-nums">{range(row.gap)}</td>
                  <td colSpan={6} className={row.gap.explained ? 'p-2' : 'text-error p-2'}>
                    {gapText(row.gap)}
                  </td>
                </tr>
              ) : null,
            )}
          </tbody>
        </table>
      </div>
    );
  }
  return (
    <ul className="flex flex-col gap-3">
      {list.rows.map((row, i) =>
        row.receipt ? (
          <li key={row.receipt.number} className="bg-surface-container-low border-outline-variant flex flex-col gap-1 rounded-medium border p-4">
            <div className="flex flex-wrap items-center justify-between gap-2">
              <span className="text-title-medium tabular-nums">{row.receipt.number}</span>
              <span className="text-title-medium tabular-nums">{formatCents(row.receipt.total_cents, lang)}</span>
            </div>
            <div className="text-body-medium text-on-surface-variant flex flex-wrap gap-x-3">
              <span>{formatDay(row.receipt.issued_on, lang)}</span>
              <span>{t(`receiptKind.${row.receipt.kind}`)}</span>
              <span>{state(row.receipt)}</span>
            </div>
            {row.receipt.replaces && <div className="text-body-medium">{t('numbers.replaces', { number: row.receipt.replaces })}</div>}
            {row.receipt.replaced_by && <div className="text-body-medium">{t('numbers.replacedBy', { number: row.receipt.replaced_by })}</div>}
          </li>
        ) : row.gap ? (
          <li key={`gap-${i}`} className="border-outline-variant flex flex-col gap-1 rounded-medium border border-dashed p-4">
            <span className="text-title-medium tabular-nums">{range(row.gap)}</span>
            <span className={row.gap.explained ? 'text-body-medium' : 'text-body-medium text-error'}>{gapText(row.gap)}</span>
          </li>
        ) : null,
      )}
    </ul>
  );
}
