// A receipt: its lines with lot, the tax per rate, the buyer or
// "anonym", and the link to its reversal or the sale it reverses. Sales
// never change; "Stornieren" asks first and writes a reversal with a
// number of its own that books the goods back. Only with network.
import { Undo2 } from 'lucide-react';
import { type ReactNode, useId, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Link, useParams } from 'react-router';
import { Button } from '@vereinos/ui/components/button';
import { useReverseSale, useSale } from '@/api/sales-hooks';
import { ConfirmDialog } from '@/components/confirm-dialog';
import { useOfflineReason } from '@/components/offline-reason';
import { PageHeader } from '@/components/page';
import { ErrorView, Loading } from '@/components/states';
import { formatDate, formatDateTime, formatNumber } from '@/lib/format';
import { formatMoney, formatRate } from '@/lib/sales';
import type { Sale } from '@/types';
import { buyerText, SalesErrorText, SalesOnly } from './sales-parts';

function Row({ term, children }: { term: string; children: ReactNode }) {
  return (
    <>
      <dt className="text-on-surface-variant">{term}</dt>
      <dd className="min-w-0 break-words">{children}</dd>
    </>
  );
}

/** "Stornieren" with its question; also on the receipt of the quick sale (label, and what shows once done). */
export function Reverse({ sale, label, done }: { sale: Pick<Sale, 'id' | 'receiptNumber'>; label?: string; done?: string }) {
  const { t } = useTranslation();
  const reverse = useReverseSale(sale.id);
  const offline = useOfflineReason({ text: t('sales.offlineOnly') });
  const [asking, setAsking] = useState(false);
  return (
    <section className="flex flex-col gap-2">
      <SalesErrorText error={reverse.error} conflict="sales.detail.reversedAlready" />
      {done && reverse.isSuccess ? (
        <p role="status" className="text-body-medium">
          {done}
        </p>
      ) : (
        <>
          {offline.reason}
          <div>
            <Button type="button" variant="outline" onClick={() => setAsking(true)} disabled={!offline.online} aria-describedby={offline.describedBy}>
              <Undo2 aria-hidden="true" />
              {label ?? t('sales.detail.reverse')}
            </Button>
          </div>
        </>
      )}
      <ConfirmDialog
        open={asking}
        title={t('sales.detail.reverseTitle', { number: sale.receiptNumber })}
        text={t('sales.detail.reverseText')}
        confirm={t('sales.detail.reverse')}
        offlineText={t('sales.offlineOnly')}
        busy={reverse.isPending}
        onCancel={() => setAsking(false)}
        onConfirm={() => reverse.mutate(undefined, { onSettled: () => setAsking(false) })}
      />
    </section>
  );
}

function SaleDetail() {
  const { t, i18n } = useTranslation();
  const ids = useId();
  const { id = '' } = useParams();
  const sale = useSale(id);
  if (sale.isPending) return <Loading />;
  if (sale.isError) return <ErrorView error={sale.error} retry={() => void sale.refetch()} />;
  const s = sale.data;
  const title = t(s.reversesSaleId ? 'sales.detail.reversalTitle' : 'sales.detail.title', { number: s.receiptNumber });
  const lang = i18n.language;
  return (
    <>
      <PageHeader title={title} crumbs={[{ label: t('sales.list.title'), to: '/sales/list' }, { label: s.receiptNumber }]} />
      <dl className="text-body-large grid grid-cols-[auto_1fr] gap-x-4 gap-y-2">
        <Row term={t('sales.detail.date')}>{formatDateTime(s.date, lang)}</Row>
        <Row term={t('sales.detail.channel')}>{t(`sales.channel.${s.channel}`)}</Row>
        <Row term={t('sales.detail.payment')}>{t(`sales.payment.${s.payment}`)}</Row>
        <Row term={t('sales.detail.buyer')}>{s.buyer ? buyerText(s.buyer) : t('sales.anonymous')}</Row>
        {s.note && <Row term={t('sales.detail.note')}>{s.note}</Row>}
        {s.reversesSaleId && (
          <Row term={t('sales.detail.reverses')}>
            {s.reversesReceiptNumber ? (
              <Link to={`/sales/${encodeURIComponent(s.reversesSaleId)}`} className="text-primary inline-flex min-h-12 items-center underline underline-offset-4">
                {s.reversesReceiptNumber}
              </Link>
            ) : (
              t('sales.detail.gone')
            )}
          </Row>
        )}
        {s.reversedBySaleId && (
          <Row term={t('sales.detail.reversedBy')}>
            <Link to={`/sales/${encodeURIComponent(s.reversedBySaleId)}`} className="text-primary inline-flex min-h-12 items-center underline underline-offset-4">
              {s.reversedByReceiptNumber}
            </Link>
          </Row>
        )}
        <Row term={t('sales.detail.retainUntil')}>{formatDate(`${s.retainUntil}T12:00:00`, lang)}</Row>
      </dl>
      <section className="flex flex-col gap-2" aria-labelledby={`${ids}-lines`}>
        <h2 id={`${ids}-lines`} className="text-title-large">
          {t('sales.detail.lines')}
        </h2>
        <ul className="bg-surface-container-low divide-outline-variant flex flex-col divide-y rounded-large">
          {s.lines.map((l) => (
            <li key={l.id} className="flex flex-col gap-1 px-4 py-3">
              <span className="text-body-large flex justify-between gap-3">
                <span className="min-w-0 break-words">{t('sales.receipt.line', { quantity: formatNumber(l.quantity, lang, 3), name: l.description })}</span>
                <span className="tabular-nums">{formatMoney(l.grossCents, lang)}</span>
              </span>
              <span className="text-body-medium text-on-surface-variant">
                {t('sales.detail.lineMeta', {
                  price: formatMoney(l.unitPriceCents, lang),
                  rate: formatRate(l.vatRateBp, lang),
                  lot: l.lotNumber ?? t('sales.detail.noLot'),
                })}
              </span>
            </li>
          ))}
        </ul>
        <table className="text-body-medium w-full">
          <caption className="sr-only">{t('sales.detail.vatTable')}</caption>
          <thead>
            <tr className="text-on-surface-variant text-start">
              <th scope="col" className="text-start font-normal">
                {t('sales.detail.rate')}
              </th>
              <th scope="col" className="text-end font-normal">
                {t('sales.detail.gross')}
              </th>
              <th scope="col" className="text-end font-normal">
                {t('sales.detail.vat')}
              </th>
            </tr>
          </thead>
          <tbody>
            {s.vat.map((v) => (
              <tr key={v.rateBp}>
                <th scope="row" className="text-start font-normal">
                  {formatRate(v.rateBp, lang)}
                </th>
                <td className="text-end tabular-nums">{formatMoney(v.grossCents, lang)}</td>
                <td className="text-end tabular-nums">{formatMoney(v.vatCents, lang)}</td>
              </tr>
            ))}
          </tbody>
        </table>
        <p className="text-title-large flex justify-between gap-3">
          <span>{t('sales.receipt.total')}</span>
          <span className="tabular-nums">{formatMoney(s.totalGrossCents, lang)}</span>
        </p>
      </section>
      {!s.reversesSaleId && !s.reversedBySaleId && <Reverse sale={s} />}
    </>
  );
}

export function SaleDetailPage() {
  return (
    <SalesOnly>
      <SaleDetail />
    </SalesOnly>
  );
}
