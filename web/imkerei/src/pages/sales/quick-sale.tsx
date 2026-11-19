// "Schnellverkauf" for the phone at the farm gate or the market, after
// Stockkarte (fork of Hive-Pal, MIT, see modules/imkerei/NOTICE):
// apps/frontend/src/pages/sales/quick-sale-page.tsx. A tile per finished
// good; a tap counts one more, "−" one less. Below: payment (cash or not),
// channel (the device remembers the last), a customer (online only; a
// reseller needs one), and at the bottom the sum and "Verkaufen". More than
// in stock is a warning, never a block. Without network an anonymous sale
// waits in the offline queue with its clientId; its receipt number follows
// with the sync. Every sale carries its day and the prices shown, so one
// sent later books what was charged.
import type { TFunction } from 'i18next';
import { Minus } from 'lucide-react';
import { useEffect, useId, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Link } from 'react-router';
import { Alert, AlertDescription } from '@vereinos/ui/components/alert';
import { Button } from '@vereinos/ui/components/button';
import { cn } from '@vereinos/ui/lib/utils';
import { type SaleOutcome, type SaleProducts, useCreateSale, useCustomers, useSaleProducts } from '@/api/sales-hooks';
import { Field, selectClass } from '@/components/field';
import { useOfflineReason } from '@/components/offline-reason';
import { PageHeader } from '@/components/page';
import { ErrorView, Loading } from '@/components/states';
import { formatDateTime, formatNumber } from '@/lib/format';
import { usePermissions } from '@/lib/permissions';
import { useQueue } from '@/lib/queue';
import {
  cartTotal,
  dismissSetup,
  formatMoney,
  formatRate,
  isFree,
  paymentFor,
  setupDismissed,
  shownPrice,
  storeChannel,
  storedChannel,
} from '@/lib/sales';
import { saleCreateCommand } from '@/lib/save';
import { SALE_CHANNELS, type SaleChannel, type SaleInput, type SaleProduct } from '@/types';
import { Reverse } from './sale-detail';
import { SalesErrorText, SalesNav, SalesOnly } from './sales-parts';
import { SetupWizard } from './setup-wizard';

type Payment = 'CASH' | 'CARD';

/** What the receipt shows: the sale of the module, or the input waiting in the queue. */
interface Receipt {
  outcome: SaleOutcome;
  lines: { name: string; quantity: number; grossCents: number }[];
  totalCents: number;
  channel: SaleChannel;
  payment: string;
}

const stockText = (p: SaleProduct, lang: string, t: TFunction) =>
  t('sales.quick.stock', { quantity: formatNumber(p.quantity, lang, 3), unit: t(`inventory.unit.${p.unit}`) });

function Tile({
  product,
  count,
  channel,
  onAdd,
  onRemove,
}: {
  product: SaleProduct;
  count: number;
  channel: SaleChannel;
  onAdd: () => void;
  onRemove: () => void;
}) {
  const { t, i18n } = useTranslation();
  const price = shownPrice(product, channel);
  const over = count > product.quantity;
  return (
    <li className={cn('bg-surface-container-low flex flex-col overflow-hidden rounded-large border-2', count > 0 ? 'border-primary' : 'border-transparent')}>
      <button
        type="button"
        onClick={onAdd}
        disabled={price === null}
        className="hover:bg-on-surface/8 focus-visible:outline-ring flex min-h-24 flex-1 flex-col items-start gap-1 p-3 text-start focus-visible:outline-3 focus-visible:-outline-offset-3 focus-visible:outline-solid disabled:opacity-60"
      >
        <span className="text-title-medium break-words">{product.name}</span>
        <span className="text-title-medium">{price === null ? t('sales.quick.noPrice') : formatMoney(price, i18n.language)}</span>
        <span className="text-body-small text-on-surface-variant">
          {t('sales.quick.vat', { rate: formatRate(product.vatRateBp, i18n.language) })}
          {product.vatRateDefault && ` · ${t('sales.prices.check')}`}
        </span>
        <span className="text-body-small text-on-surface-variant">{stockText(product, i18n.language, t)}</span>
        <span className="sr-only">{t('sales.quick.addOne')}</span>
      </button>
      <div className="flex min-h-12 items-center gap-3 px-1">
        <Button type="button" variant="ghost" size="icon" onClick={onRemove} disabled={count === 0} aria-label={t('sales.quick.removeOne', { name: product.name })}>
          <Minus aria-hidden="true" />
        </Button>
        <span className="text-title-large tabular-nums" aria-hidden="true">
          {count}
        </span>
        <span className="sr-only">{t('sales.quick.countOf', { name: product.name, count })}</span>
      </div>
      {over && <p className="text-body-small text-error px-3 pb-2">{t('sales.quick.overStock')}</p>}
    </li>
  );
}

function ReceiptView({ receipt, onNext }: { receipt: Receipt; onNext: () => void }) {
  const { t, i18n } = useTranslation();
  const id = useId();
  const heading = useRef<HTMLHeadingElement>(null);
  useEffect(() => heading.current?.focus(), []);
  const { outcome } = receipt;
  const sale = outcome.queued ? null : outcome.sale;
  const lines = sale ? sale.lines.map((l) => ({ name: l.description, quantity: l.quantity, grossCents: l.grossCents })) : receipt.lines;
  const total = sale ? sale.totalGrossCents : receipt.totalCents;
  return (
    <section aria-labelledby={id} className="bg-surface-container-low flex flex-col gap-3 rounded-large p-4">
      <h2 id={id} ref={heading} tabIndex={-1} className="text-headline-small">
        {t(outcome.queued ? 'sales.receipt.queuedTitle' : 'sales.receipt.title')}
      </h2>
      <p className="text-title-medium">{sale ? t('sales.receipt.number', { number: sale.receiptNumber }) : t('sales.receipt.numberLater')}</p>
      {sale && <p className="text-body-medium text-on-surface-variant">{formatDateTime(sale.date, i18n.language)}</p>}
      <ul className="divide-outline-variant flex flex-col divide-y">
        {lines.map((l, i) => (
          <li key={i} className="text-body-large flex justify-between gap-3 py-2">
            <span className="min-w-0 break-words">{t('sales.receipt.line', { quantity: formatNumber(l.quantity, i18n.language, 3), name: l.name })}</span>
            <span className="tabular-nums">{formatMoney(l.grossCents, i18n.language)}</span>
          </li>
        ))}
      </ul>
      <p className="text-title-large flex justify-between gap-3">
        <span>{t('sales.receipt.total')}</span>
        <span className="tabular-nums">{formatMoney(total, i18n.language)}</span>
      </p>
      <p className="text-body-medium text-on-surface-variant">
        {t(`sales.channel.${receipt.channel}`)} · {t(`sales.payment.${receipt.payment}`)}
      </p>
      {sale && sale.stockWarnings.length > 0 && (
        <Alert role="status">
          <AlertDescription>
            {t('sales.receipt.stockWarning', {
              items: sale.stockWarnings.map((w) => t('sales.receipt.stockItem', { name: w.itemName, available: formatNumber(w.available, i18n.language, 3) })).join(', '),
            })}
          </AlertDescription>
        </Alert>
      )}
      {outcome.queued && <p className="text-body-medium text-on-surface-variant">{t('sales.receipt.queuedText')}</p>}
      {outcome.queued && <p className="text-body-medium text-on-surface-variant">{t('sales.receipt.reverseLater')}</p>}
      <div className="flex flex-wrap gap-2">
        <Button type="button" onClick={onNext}>
          {t('sales.receipt.next')}
        </Button>
        {sale && (
          <Button asChild variant="outline">
            <Link to={`/sales/${encodeURIComponent(sale.id)}`}>{t('sales.receipt.open')}</Link>
          </Button>
        )}
      </div>
      {sale && <Reverse sale={sale} label={t('sales.receipt.reverse')} done={t('sales.receipt.reversed')} />}
    </section>
  );
}

function Cart({ data }: { data: SaleProducts }) {
  const { t, i18n } = useTranslation();
  const ids = useId();
  const write = usePermissions().write;
  const create = useCreateSale();
  const { available } = useQueue();
  const offline = useOfflineReason();
  const customers = useCustomers(offline.online);
  const [counts, setCounts] = useState<Record<string, number>>({});
  const [channel, setChannel] = useState<SaleChannel>(storedChannel);
  const [payment, setPayment] = useState<Payment>('CASH');
  const [customerId, setCustomerId] = useState('');
  const [receipt, setReceipt] = useState<Receipt | null>(null);

  const free = isFree(channel);
  const missing = data.products.some((p) => p.salePriceCents === null);
  const unchecked = data.products.some((p) => p.vatRateDefault);
  const chosen = data.products.filter((p) => (counts[p.itemId] ?? 0) > 0);
  const total = cartTotal(data.products, counts, channel);
  const over = chosen.filter((p) => counts[p.itemId]! > p.quantity);
  const needsCustomer = channel === 'RESELLER' && customerId === '';
  const customerWithoutNetwork = customerId !== '' && !offline.online;
  // Without network only while the offline queue works.
  const cannotWait = !offline.online && available !== true;
  const blocked = chosen.length === 0 || needsCustomer || customerWithoutNetwork || cannotWait || create.isPending;

  const add = (p: SaleProduct, delta: number) => setCounts((c) => ({ ...c, [p.itemId]: Math.max(0, (c[p.itemId] ?? 0) + delta) }));
  const chooseChannel = (c: SaleChannel) => {
    setChannel(c);
    storeChannel(c);
  };

  const sell = () => {
    if (blocked) return;
    const lines = chosen.map((p) => ({ itemId: p.itemId, quantity: counts[p.itemId]!, unitPriceCents: shownPrice(p, channel)! }));
    const pay = paymentFor(channel, payment);
    const input: Omit<SaleInput, 'clientId'> = {
      date: new Date().toISOString(),
      channel,
      payment: pay,
      ...(customerId === '' ? {} : { customerId }),
      lines,
    };
    const shown = chosen.map((p) => ({ name: p.name, quantity: counts[p.itemId]!, grossCents: Math.round(counts[p.itemId]! * shownPrice(p, channel)!) }));
    void create
      .sell(input, { hiveName: '', apiaryName: '', sale: { lines: lines.length, totalCents: total } }, counts, () => saleCreateCommand(input))
      .then((outcome) => {
        setReceipt({ outcome, lines: shown, totalCents: total, channel, payment: pay });
        setCounts({});
        setCustomerId('');
      })
      .catch(() => undefined);
  };

  if (receipt) {
    return (
      <ReceiptView
        receipt={receipt}
        onNext={() => {
          setReceipt(null);
          create.reset();
        }}
      />
    );
  }

  return (
    <>
      {data.offlineAt && (
        <p className="text-body-medium text-on-surface-variant">{t('offline.snapshot', { time: formatDateTime(data.offlineAt, i18n.language) })}</p>
      )}
      {data.products.length === 0 ? (
        <p className="text-body-large text-on-surface-variant">
          {t('sales.quick.empty')}{' '}
          {write && (
            <Link to="/honey" className="text-primary inline-flex min-h-12 min-w-12 items-center underline underline-offset-4">
              {t('sales.quick.toHoney')}
            </Link>
          )}
        </p>
      ) : (
        <ul className="grid grid-cols-2 gap-3 medium:grid-cols-3" aria-label={t('sales.quick.products')}>
          {data.products.map((p) => (
            <Tile key={p.itemId} product={p} count={counts[p.itemId] ?? 0} channel={channel} onAdd={() => add(p, 1)} onRemove={() => add(p, -1)} />
          ))}
        </ul>
      )}
      {(missing || unchecked) && (
        <p className="text-body-medium text-on-surface-variant">
          {[missing && t('sales.quick.missingPrices'), unchecked && t('sales.quick.checkRates')].filter(Boolean).join(' ')}{' '}
          <Link to="/sales/prices" className="text-primary inline-flex min-h-12 min-w-12 items-center justify-center px-1 underline underline-offset-4">
            {t('sales.quick.toPrices')}
          </Link>
        </p>
      )}
      <fieldset className="flex flex-col gap-2" disabled={free}>
        <legend className="text-title-small mb-1">{t('sales.quick.payment')}</legend>
        {free ? (
          <p className="text-body-medium text-on-surface-variant">{t('sales.quick.noPayment')}</p>
        ) : (
          <div className="grid grid-cols-2 gap-2">
            {(['CASH', 'CARD'] as const).map((p) => (
              <label
                key={p}
                className={cn(
                  'text-label-large flex min-h-12 cursor-pointer items-center justify-center gap-2 rounded-full border px-4 has-[:focus-visible]:outline-3 has-[:focus-visible]:outline-offset-2 has-[:focus-visible]:outline-ring has-[:focus-visible]:outline-solid',
                  payment === p ? 'bg-secondary-container text-on-secondary-container border-transparent' : 'border-outline',
                )}
              >
                <input type="radio" name={`${ids}-payment`} value={p} checked={payment === p} onChange={() => setPayment(p)} className="sr-only" />
                {t(`sales.quick.payment${p}`)}
              </label>
            ))}
          </div>
        )}
      </fieldset>
      <Field label={t('sales.quick.channel')}>
        <select className={selectClass()} value={channel} onChange={(e) => chooseChannel(e.target.value as SaleChannel)}>
          {SALE_CHANNELS.map((c) => (
            <option key={c} value={c}>
              {t(`sales.channel.${c}`)}
            </option>
          ))}
        </select>
      </Field>
      <Field
        label={t(channel === 'RESELLER' ? 'sales.quick.customerNeeded' : 'sales.quick.customer')}
        hint={offline.online ? undefined : t('sales.quick.customerOffline')}
      >
        <select
          className={selectClass()}
          value={customerId}
          disabled={!offline.online || customers.isPending}
          onChange={(e) => setCustomerId(e.target.value)}
        >
          <option value="">{t('sales.quick.anonymous')}</option>
          {customers.data?.map((c) => (
            <option key={c.id} value={c.id}>
              {c.name}
            </option>
          ))}
        </select>
      </Field>
      <SalesErrorText error={create.error} />
      <p className="text-body-small text-on-surface-variant">{t('sales.quick.totalHint')}</p>
      <div className="bg-surface-container sticky bottom-[calc(var(--vos-nav-inset-bottom,0px)+0.5rem)] z-10 flex flex-col gap-2 rounded-large p-3 shadow-md">
        {over.length > 0 && (
          <p role="status" className="text-body-medium text-error">
            {t('sales.quick.overStockSummary', { items: over.map((p) => p.name).join(', ') })}
          </p>
        )}
        {needsCustomer && <p className="text-body-medium text-on-surface-variant">{t('sales.quick.resellerHint')}</p>}
        <div className="flex items-center justify-between gap-3">
          <p className="text-title-large" aria-live="polite">
            {t('sales.quick.total', { total: formatMoney(total, i18n.language) })}
          </p>
          <Button type="button" onClick={sell} disabled={blocked}>
            {t('sales.quick.sell')}
          </Button>
        </div>
      </div>
    </>
  );
}

function QuickSale() {
  const { t } = useTranslation();
  const products = useSaleProducts();
  // Opened once while no item has a price; it stays for this visit until closed, even once the first price is saved.
  const [setup, setSetup] = useState<'unknown' | 'open' | 'closed'>('unknown');
  useEffect(() => {
    if (setup !== 'unknown' || !products.data) return;
    const priced = products.data.products.some((p) => p.salePriceCents !== null);
    setSetup(products.data.products.length > 0 && !priced && !setupDismissed() ? 'open' : 'closed');
  }, [products.data, setup]);

  let body;
  if (products.isPending) body = <Loading />;
  else if (products.isError) body = <ErrorView error={products.error} retry={() => void products.refetch()} />;
  else if (setup === 'open') {
    body = (
      <SetupWizard
        data={products.data}
        onLater={() => setSetup('closed')}
        onNotNow={() => {
          dismissSetup();
          setSetup('closed');
        }}
      />
    );
  } else body = <Cart data={products.data} />;
  return (
    <>
      <PageHeader title={t('sales.quick.title')} />
      <SalesNav />
      {body}
    </>
  );
}

export function QuickSalePage() {
  return (
    <SalesOnly>
      <QuickSale />
    </SalesOnly>
  );
}
