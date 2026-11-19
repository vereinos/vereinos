// "Preise": per finished good the gross price in € and the tax rate (0, 7
// or 19 % or a free one from 0 to 27 %). Until a rate is saved the item
// has the default of its category (honey 7 %, other 19 %), marked "bitte
// prüfen". Only with network; the setup wizard of the quick sale uses the
// same rows.
import { useEffect, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Badge } from '@vereinos/ui/components/badge';
import { Button } from '@vereinos/ui/components/button';
import { Input } from '@vereinos/ui/components/input';
import { type SaleProducts, useSaleProducts, useSetSalePrice } from '@/api/sales-hooks';
import { Field, selectClass } from '@/components/field';
import { useOfflineReason } from '@/components/offline-reason';
import { PageHeader } from '@/components/page';
import { ErrorView, Loading } from '@/components/states';
import { formatRate, parsePrice, parseRate, priceText, rateText, VAT_CHOICES } from '@/lib/sales';
import type { SaleProduct } from '@/types';
import { fieldError } from '../honey/honey-parts';
import { SalesErrorText, SalesNav, SalesOnly } from './sales-parts';

type RateChoice = (typeof VAT_CHOICES)[number] | 'free';

const choiceOf = (bp: number): RateChoice => ((VAT_CHOICES as readonly number[]).includes(bp) ? (bp as RateChoice) : 'free');

/** A row whose input differs from what is saved, for the setup to save before it moves on. */
export interface PendingPrice {
  dirty(): boolean;
  /** Checks and saves the row; false when the input is wrong or saving failed (the row shows why). */
  save(): Promise<boolean>;
}

/** The rows of a PriceList by item. */
export type PriceRegistry = Map<string, PendingPrice>;

/** One item: price and rate, saved on their own. */
export function PriceRow({
  product,
  online,
  describedBy,
  level,
  registry,
}: {
  product: SaleProduct;
  online: boolean;
  describedBy?: string;
  level: 2 | 4;
  registry?: PriceRegistry;
}) {
  const Heading = level === 2 ? 'h2' : 'h4';
  const { t, i18n } = useTranslation();
  const save = useSetSalePrice();
  const [price, setPrice] = useState(priceText(product.salePriceCents, i18n.language));
  const [choice, setChoice] = useState<RateChoice>(choiceOf(product.vatRateBp));
  const [free, setFree] = useState(rateText(product.vatRateBp, i18n.language));
  const [tried, setTried] = useState(false);
  const [saved, setSaved] = useState(false);
  const cents = parsePrice(price);
  const rate = choice === 'free' ? parseRate(free) : choice;
  const errors = { price: cents === undefined && 'sales.prices.priceInvalid', rate: rate === undefined && 'sales.prices.rateInvalid' };
  const submit = async () => {
    setTried(true);
    setSaved(false);
    if (errors.price || errors.rate) return false;
    try {
      await save.mutateAsync({ itemId: product.itemId, input: { salePriceCents: cents ?? null, vatRateBp: rate! } });
    } catch {
      return false;
    }
    setSaved(true);
    return true;
  };
  const pending = useRef<PendingPrice>({ dirty: () => false, save: submit });
  pending.current = { dirty: () => cents !== product.salePriceCents || rate !== product.vatRateBp, save: submit };
  useEffect(() => {
    if (!registry) return;
    registry.set(product.itemId, { dirty: () => pending.current.dirty(), save: () => pending.current.save() });
    return () => {
      registry.delete(product.itemId);
    };
  }, [registry, product.itemId]);
  return (
    <li className="bg-surface-container-low flex flex-col gap-3 rounded-large p-4">
      <div className="flex flex-wrap items-center gap-2">
        <Heading className="text-title-medium break-words">{product.name}</Heading>
        {product.vatRateDefault && <Badge variant="tertiary">{t('sales.prices.check')}</Badge>}
      </div>
      {product.vatRateDefault && (
        <p className="text-body-medium text-on-surface-variant">
          {t(product.category === 'HONEY' ? 'sales.prices.defaultHoney' : 'sales.prices.defaultOther', { rate: formatRate(product.vatRateBp, i18n.language) })}
        </p>
      )}
      <form
        noValidate
        className="flex flex-wrap items-end gap-3"
        onSubmit={(e) => {
          e.preventDefault();
          void submit();
        }}
      >
        <Field className="w-36" label={t('sales.prices.price')} hint={t('sales.prices.priceHint')} error={fieldError(tried && errors.price)}>
          <Input inputMode="decimal" autoComplete="off" value={price} onChange={(e) => setPrice(e.target.value)} />
        </Field>
        <Field className="w-44" label={t('sales.prices.rate')}>
          <select className={selectClass()} value={String(choice)} onChange={(e) => setChoice(e.target.value === 'free' ? 'free' : (Number(e.target.value) as RateChoice))}>
            {VAT_CHOICES.map((bp) => (
              <option key={bp} value={bp}>
                {formatRate(bp, i18n.language)}
              </option>
            ))}
            <option value="free">{t('sales.prices.rateFree')}</option>
          </select>
        </Field>
        {choice === 'free' && (
          <Field className="w-32" label={t('sales.prices.rateFreeValue')} hint={t('sales.prices.rateFreeHint')} error={fieldError(tried && errors.rate)}>
            <Input inputMode="decimal" autoComplete="off" value={free} onChange={(e) => setFree(e.target.value)} />
          </Field>
        )}
        <Button type="submit" variant="outline" disabled={!online || save.isPending} aria-describedby={describedBy} aria-label={t('sales.prices.saveFor', { name: product.name })}>
          {t('action.save')}
        </Button>
      </form>
      <p role="status" className="text-body-medium text-on-surface-variant empty:hidden">
        {saved && !save.isPending ? t('sales.prices.saved') : ''}
      </p>
      <SalesErrorText error={save.error} />
    </li>
  );
}

/** The rows of all items, or why there are none. level is that of the names of the items: 2 on the page, 4 in the setup. */
export function PriceList({
  data,
  online,
  describedBy,
  level = 2,
  registry,
}: {
  data: SaleProducts;
  online: boolean;
  describedBy?: string;
  level?: 2 | 4;
  registry?: PriceRegistry;
}) {
  const { t } = useTranslation();
  if (data.products.length === 0) return <p className="text-body-large text-on-surface-variant">{t('sales.prices.empty')}</p>;
  return (
    <ul className="flex flex-col gap-3">
      {data.products.map((p) => (
        <PriceRow key={p.itemId} product={p} online={online} describedBy={describedBy} level={level} registry={registry} />
      ))}
    </ul>
  );
}

function Prices() {
  const { t } = useTranslation();
  const products = useSaleProducts();
  const offline = useOfflineReason({ text: t('sales.offlineOnly') });
  let body;
  if (products.isPending) body = <Loading />;
  else if (products.isError) body = <ErrorView error={products.error} retry={() => void products.refetch()} />;
  else body = <PriceList data={products.data} online={offline.online} describedBy={offline.describedBy} />;
  return (
    <>
      <PageHeader title={t('sales.prices.title')} subtitle={t('sales.prices.subtitle')} />
      <SalesNav />
      {offline.reason}
      {body}
    </>
  );
}

export function PricesPage() {
  return (
    <SalesOnly>
      <Prices />
    </SalesOnly>
  );
}
