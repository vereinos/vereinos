// "Verkäufe": the receipts of a period (this month at first), filtered by
// channel and payment in the browser, with the CSV of the server for the
// period and, for a commercial keeper, the DATEV booking batch of a period
// in one calendar year. The module sends at most 1000, the newest; the
// page says when it left some out. Only with network.
import { ChevronRight, Download } from 'lucide-react';
import { useId, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Link } from 'react-router';
import { Alert, AlertDescription } from '@vereinos/ui/components/alert';
import { Badge } from '@vereinos/ui/components/badge';
import { Input } from '@vereinos/ui/components/input';
import { salesCsvUrl, salesDatevUrl, useSales, useSalesSettings } from '@/api/sales-hooks';
import { Field, selectClass } from '@/components/field';
import { useOfflineReason } from '@/components/offline-reason';
import { PageHeader } from '@/components/page';
import { ErrorView, Loading } from '@/components/states';
import { formatDate } from '@/lib/format';
import { filterSales, formatMoney, periodQuery, thisMonth } from '@/lib/sales';
import { type Sale, SALE_CHANNELS, SALE_PAYMENTS, type SaleChannel, type SalePayment } from '@/types';
import { ServerLink } from '../honey/honey-parts';
import { SalesNav, SalesOnly } from './sales-parts';

const DAY = /^\d{4}-\d{2}-\d{2}$/;
/** The longest period of the CSV of the module. */
const MAX_CSV_DAYS = 366;

function SaleRow({ sale }: { sale: Sale }) {
  const { t, i18n } = useTranslation();
  return (
    <li>
      <Link
        to={`/sales/${encodeURIComponent(sale.id)}`}
        className="hover:bg-on-surface/8 focus-visible:outline-ring flex min-h-12 items-center justify-between gap-3 px-4 py-3 focus-visible:outline-3 focus-visible:-outline-offset-3 focus-visible:outline-solid"
      >
        <span className="flex min-w-0 flex-col gap-1">
          <span className="text-title-medium flex flex-wrap items-center gap-2">
            <span>{sale.receiptNumber}</span>
            <span className="tabular-nums">{formatMoney(sale.totalGrossCents, i18n.language)}</span>
            {sale.reversesReceiptNumber && <Badge variant="outline">{t('sales.list.reverses', { number: sale.reversesReceiptNumber })}</Badge>}
            {sale.reversedByReceiptNumber && <Badge variant="outline">{t('sales.list.reversedBy', { number: sale.reversedByReceiptNumber })}</Badge>}
          </span>
          <span className="text-body-medium text-on-surface-variant flex flex-wrap gap-x-3 break-words">
            <span>{formatDate(sale.date, i18n.language)}</span>
            <span>{t(`sales.channel.${sale.channel}`)}</span>
            <span>{t(`sales.payment.${sale.payment}`)}</span>
            <span>{sale.buyer ? sale.buyer.name : t('sales.anonymous')}</span>
          </span>
        </span>
        <ChevronRight aria-hidden="true" className="text-on-surface-variant size-5 shrink-0" />
      </Link>
    </li>
  );
}

const validPeriod = (p: { from: string; to: string }) => DAY.test(p.from) && DAY.test(p.to) && p.from <= p.to;

/** The days from from to to, both counted. */
const daysOf = (p: { from: string; to: string }) => Math.round((Date.parse(`${p.to}T12:00:00Z`) - Date.parse(`${p.from}T12:00:00Z`)) / 86_400_000) + 1;

function SaleList() {
  const { t, i18n } = useTranslation();
  const id = useId();
  const [period, setPeriodState] = useState(thisMonth);
  // The list keeps the last valid period while a field is being typed.
  const [shown, setShown] = useState(period);
  const setPeriod = (p: { from: string; to: string }) => {
    setPeriodState(p);
    if (validPeriod(p)) setShown(p);
  };
  const [channel, setChannel] = useState<SaleChannel | ''>('');
  const [payment, setPayment] = useState<SalePayment | ''>('');
  const valid = validPeriod(period);
  const query = periodQuery(shown.from, shown.to);
  const sales = useSales(query);
  const offline = useOfflineReason({ text: t('sales.offlineOnly') });
  const commercial = useSalesSettings().data?.commercial === true;
  // The DATEV file leaves out sales without payment; the list tells how many.
  const skipped = sales.data?.sales.filter((s) => s.payment === 'NONE').length ?? 0;

  let body;
  if (sales.isPending) body = <Loading />;
  else if (sales.isError) body = <ErrorView error={sales.error} retry={() => void sales.refetch()} />;
  else {
    const list = filterSales(sales.data.sales, channel, payment);
    body = (
      <>
        {sales.data.truncated && (
          <Alert role="status">
            <AlertDescription>{t('sales.list.truncated')}</AlertDescription>
          </Alert>
        )}
        {list.length === 0 ? (
          <p className="text-body-large text-on-surface-variant">{t('sales.list.empty')}</p>
        ) : (
          <ul className="bg-surface-container-low divide-outline-variant flex flex-col divide-y overflow-hidden rounded-large" aria-label={t('sales.list.title')}>
            {list.map((s) => (
              <SaleRow key={s.id} sale={s} />
            ))}
          </ul>
        )}
      </>
    );
  }

  return (
    <>
      <PageHeader title={t('sales.list.title')} />
      <SalesNav />
      <form className="grid grid-cols-2 gap-3 medium:grid-cols-4" aria-label={t('sales.list.filter')} onSubmit={(e) => e.preventDefault()}>
        <Field label={t('sales.list.from')}>
          <Input type="date" value={period.from} onChange={(e) => setPeriod({ ...period, from: e.target.value })} />
        </Field>
        <Field label={t('sales.list.to')}>
          <Input type="date" value={period.to} onChange={(e) => setPeriod({ ...period, to: e.target.value })} />
        </Field>
        <Field label={t('sales.list.channel')}>
          <select className={selectClass()} value={channel} onChange={(e) => setChannel(e.target.value as SaleChannel | '')}>
            <option value="">{t('sales.list.all')}</option>
            {SALE_CHANNELS.map((c) => (
              <option key={c} value={c}>
                {t(`sales.channel.${c}`)}
              </option>
            ))}
          </select>
        </Field>
        <Field label={t('sales.list.payment')}>
          <select className={selectClass()} value={payment} onChange={(e) => setPayment(e.target.value as SalePayment | '')}>
            <option value="">{t('sales.list.all')}</option>
            {SALE_PAYMENTS.map((p) => (
              <option key={p} value={p}>
                {t(`sales.payment.${p}`)}
              </option>
            ))}
          </select>
        </Field>
      </form>
      {!valid && <p className="text-body-medium text-error">{t('sales.list.periodInvalid')}</p>}
      <div className="flex flex-col gap-2">
        {daysOf(shown) > MAX_CSV_DAYS ? (
          <p className="text-body-medium text-on-surface-variant">{t('sales.list.csvTooLong', { days: MAX_CSV_DAYS })}</p>
        ) : (
          <ServerLink href={salesCsvUrl(query)} offlineReason={offline.online ? undefined : `${id}-csv`}>
            <Download aria-hidden="true" />
            {t('sales.list.csv')}
          </ServerLink>
        )}
        {commercial &&
          (shown.from.slice(0, 4) !== shown.to.slice(0, 4) ? (
            <p className="text-body-medium text-on-surface-variant">{t('sales.datev.oneYear')}</p>
          ) : (
            <>
              <ServerLink href={salesDatevUrl(query)} offlineReason={offline.online ? undefined : `${id}-csv`}>
                <Download aria-hidden="true" />
                {t('sales.datev.link')}
              </ServerLink>
              <p className="text-body-small text-on-surface-variant">{t('sales.datev.linkHint')}</p>
              {skipped > 0 && <p className="text-body-medium">{t('sales.datev.skipped', { count: skipped })}</p>}
            </>
          ))}
        {!offline.online && (
          <p id={`${id}-csv`} className="text-body-medium text-on-surface-variant">
            {t('sales.offlineOnly')}
          </p>
        )}
        <p className="text-body-small text-on-surface-variant">
          {t('sales.list.period', { from: formatDate(`${shown.from}T12:00:00`, i18n.language), to: formatDate(`${shown.to}T12:00:00`, i18n.language) })}
        </p>
      </div>
      {body}
    </>
  );
}

export function SaleListPage() {
  return (
    <SalesOnly>
      <SaleList />
    </SalesOnly>
  );
}
