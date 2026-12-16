// "Auswertung": a year in three plain tables (per month, channel and
// payment) with receipts, gross and tax as the module sums them; a
// reversal counts minus one with negative amounts. No chart library. Only
// with network.
import { useId, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { useSalesSummary } from '@/api/sales-hooks';
import { Field, selectClass } from '@/components/field';
import { PageHeader } from '@/components/page';
import { ErrorView, Loading } from '@/components/states';
import { formatMoney } from '@/lib/sales';
import type { SalesSum } from '@/types';
import { SalesNav, SalesOnly } from './sales-parts';

/** The years to choose: this one and the ten before (commercial sales are kept ten years). */
const YEARS = 11;

function SumTable({ title, rows }: { title: string; rows: { key: string; label: string; sum: SalesSum }[] }) {
  const { t, i18n } = useTranslation();
  const id = useId();
  const total = rows.reduce((a, r) => ({ count: a.count + r.sum.count, grossCents: a.grossCents + r.sum.grossCents, vatCents: a.vatCents + r.sum.vatCents }), {
    count: 0,
    grossCents: 0,
    vatCents: 0,
  });
  const lang = i18n.language;
  return (
    <section className="flex flex-col gap-2" aria-labelledby={id}>
      <h2 id={id} className="text-title-large">
        {title}
      </h2>
      {rows.length === 0 ? (
        <p className="text-body-medium text-on-surface-variant">{t('sales.report.none')}</p>
      ) : (
        <div role="region" tabIndex={0} aria-labelledby={id} className="focus-visible:outline-ring overflow-x-auto rounded-small focus-visible:outline-3 focus-visible:outline-solid">
          <table className="text-body-medium w-full" aria-labelledby={id}>
            <thead>
              <tr className="text-on-surface-variant">
                <th scope="col" className="py-1 text-start font-normal">
                  <span className="sr-only">{title}</span>
                </th>
                <th scope="col" className="py-1 text-end font-normal">
                  {t('sales.report.count')}
                </th>
                <th scope="col" className="py-1 text-end font-normal">
                  {t('sales.report.gross')}
                </th>
                <th scope="col" className="py-1 text-end font-normal">
                  {t('sales.report.vat')}
                </th>
              </tr>
            </thead>
            <tbody className="divide-outline-variant divide-y">
              {rows.map((r) => (
                <tr key={r.key}>
                  <th scope="row" className="py-2 pe-2 text-start font-normal break-words">
                    {r.label}
                  </th>
                  <td className="py-2 text-end tabular-nums">{r.sum.count}</td>
                  <td className="py-2 text-end tabular-nums">{formatMoney(r.sum.grossCents, lang)}</td>
                  <td className="py-2 text-end tabular-nums">{formatMoney(r.sum.vatCents, lang)}</td>
                </tr>
              ))}
            </tbody>
            <tfoot>
              <tr className="text-title-small">
                <th scope="row" className="py-2 text-start">
                  {t('sales.report.total')}
                </th>
                <td className="py-2 text-end tabular-nums">{total.count}</td>
                <td className="py-2 text-end tabular-nums">{formatMoney(total.grossCents, lang)}</td>
                <td className="py-2 text-end tabular-nums">{formatMoney(total.vatCents, lang)}</td>
              </tr>
            </tfoot>
          </table>
        </div>
      )}
    </section>
  );
}

function Report() {
  const { t, i18n } = useTranslation();
  const now = new Date().getFullYear();
  const [year, setYear] = useState(now);
  const summary = useSalesSummary(year);
  const month = new Intl.DateTimeFormat(i18n.language, { month: 'long', timeZone: 'UTC' });

  let body;
  if (summary.isPending) body = <Loading />;
  else if (summary.isError) body = <ErrorView error={summary.error} retry={() => void summary.refetch()} />;
  else {
    const s = summary.data;
    body = (
      <>
        <p className="text-body-medium text-on-surface-variant">{t('sales.report.hint', { count: s.reversals })}</p>
        <SumTable
          title={t('sales.report.byMonth')}
          rows={s.months.map((m) => ({ key: String(m.month), label: month.format(new Date(Date.UTC(s.year, m.month - 1, 15))), sum: m }))}
        />
        <SumTable title={t('sales.report.byChannel')} rows={s.channels.map((c) => ({ key: c.channel, label: t(`sales.channel.${c.channel}`), sum: c }))} />
        <SumTable title={t('sales.report.byPayment')} rows={s.payments.map((p) => ({ key: p.payment, label: t(`sales.payment.${p.payment}`), sum: p }))} />
      </>
    );
  }
  return (
    <>
      <PageHeader title={t('sales.report.title')} />
      <SalesNav />
      <Field label={t('sales.report.year')} className="w-40">
        <select className={selectClass()} value={year} onChange={(e) => setYear(Number(e.target.value))}>
          {Array.from({ length: YEARS }, (_, i) => now - i).map((y) => (
            <option key={y} value={y}>
              {y}
            </option>
          ))}
        </select>
      </Field>
      {body}
    </>
  );
}

export function SalesReportPage() {
  return (
    <SalesOnly>
      <Report />
    </SalesOnly>
  );
}
