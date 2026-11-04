// After Stockkarte (fork of Hive-Pal, MIT, see modules/imkerei/NOTICE):
// apps/frontend/src/pages/inventory/treatment-lot-field.tsx. The open lots
// of the item that counts the product, with what is left and the expiry,
// and "Andere Charge" as the way to free text; a native <select> instead
// of Radix. New: only with network, for the keeper from the own stock and
// for helpers with EDITOR from the keeper's lots.
import { useEffect, useRef, useState } from 'react';
import type { FieldError, UseFormReturn } from 'react-hook-form';
import { useTranslation } from 'react-i18next';
import { Input } from '@vereinos/ui/components/input';
import { useKeeperLots, useStockItems, useStockLots } from '@/api/hooks';
import { useOnline } from '@/lib/online';
import type { StockAccess } from '@/lib/permissions';
import { formatDay, useStockQuantity } from '@/lib/stock-units';
import { MAX_LOT_NUMBER, type StockLot, type StockUnit } from '@/types';
import type { Values } from './action-form';
import { Field, selectClass } from './field';

/** The choice "Andere Charge eingeben": free text instead. */
const OTHER_LOT = '__OTHER_LOT__';

/** Where the open lots come from: key tells sources apart for "Andere Charge"; quantity is the own stock only. */
interface LotSource {
  key: string;
  unit: StockUnit;
  open: StockLot[];
  quantity?: number;
}

/**
 * The lot of a treatment. With network and a product of the list
 * (productId; "Anderes Mittel" has none) the open lots are to choose:
 * stockAccess own (the apiary is the person's own) those of the own item
 * that counts the product, with the stock; keeper (a helper with EDITOR)
 * those of the keeper's item from GET /api/apiaries/{id}/treatment-lots,
 * without any stock. Under any other condition, without such an item or
 * when the keeper's lots fail, nothing is loaded or said and the field is
 * free text as before. A stored lot that is not open any more stays as
 * free text. The value is always the field lot.
 */
export function TreatmentLotField({
  form,
  productId,
  stockAccess,
  apiaryId,
  hint,
  error,
}: {
  form: UseFormReturn<Values>;
  /** The chosen product of the list; undefined for none or "Anderes Mittel". */
  productId: string | undefined;
  stockAccess: StockAccess;
  /** The apiary of the treatment; the keeper's lots need it. */
  apiaryId?: string;
  /** What the treatment says about the lot (it is missing). */
  hint?: string;
  error?: FieldError;
}) {
  const { t, i18n } = useTranslation();
  const online = useOnline();
  const quantity = useStockQuantity();
  const { register, watch, setValue } = form;
  const value = watch('lot');
  const ask = online && productId !== undefined;
  const items = useStockItems(false, ask && stockAccess === 'own');
  const item = ask && stockAccess === 'own' ? items.data?.find((i) => !i.archived && i.treatmentProductId === productId) : undefined;
  const lots = useStockLots(item?.id);
  const keeper = useKeeperLots(ask && stockAccess === 'keeper' ? apiaryId : undefined, productId);
  const source: LotSource | undefined =
    item && lots.isSuccess
      ? { key: item.id, unit: item.unit, open: lots.data, quantity: item.quantity }
      : online && productId !== undefined && stockAccess === 'keeper' && keeper.isSuccess && keeper.data.unit
        ? { key: productId, unit: keeper.data.unit, open: keeper.data.lots }
        : undefined;
  const open = source?.open;
  // The source "Andere Charge" was chosen for: free text until another one is.
  const [typingFor, setTypingFor] = useState<string | null>(null);
  const known = open?.some((l) => l.lotNumber === value) ?? false;
  const choose = !!open && open.length > 0 && typingFor !== source?.key && (!value || known);

  const inputRef = useRef<HTMLInputElement | null>(null);
  const focusInput = useRef(false);
  useEffect(() => {
    if (!choose && focusInput.current) {
      focusInput.current = false;
      inputRef.current?.focus();
    }
  }, [choose]);

  // Only the owner of the stock sees its total; a helper sees the lots alone.
  const stockHint =
    source?.quantity === undefined
      ? ''
      : source.open.length > 0
        ? t('actionForm.treatment.inStock', { quantity: quantity(source.quantity, source.unit) })
        : t('actionForm.treatment.noOpenLot');
  const fieldHint = [stockHint, hint].filter(Boolean).join(' ') || undefined;
  const label = t('actionForm.treatment.lot');

  if (choose && source) {
    const optionText = (l: StockLot) => {
      const rest = quantity(l.quantity, source.unit);
      return l.expiryDate
        ? t('actionForm.treatment.lotOptionUntil', { lot: l.lotNumber, quantity: rest, date: formatDay(l.expiryDate, i18n.language) })
        : t('actionForm.treatment.lotOption', { lot: l.lotNumber, quantity: rest });
    };
    return (
      <Field label={label} hint={fieldHint} error={error}>
        <select
          className={selectClass()}
          value={value}
          onChange={(e) => {
            if (e.target.value === OTHER_LOT) {
              focusInput.current = true;
              setTypingFor(source.key);
              setValue('lot', '', { shouldDirty: true });
            } else {
              setValue('lot', e.target.value, { shouldDirty: true });
            }
          }}
        >
          <option value="">{t('actionForm.treatment.lotNone')}</option>
          {open!.map((l) => (
            <option key={l.lotNumber} value={l.lotNumber}>
              {optionText(l)}
            </option>
          ))}
          <option value={OTHER_LOT}>{t('actionForm.treatment.lotOther')}</option>
        </select>
      </Field>
    );
  }

  const { ref, ...field } = register('lot');
  return (
    <Field label={label} hint={fieldHint} error={error}>
      <Input
        autoComplete="off"
        maxLength={MAX_LOT_NUMBER}
        {...field}
        ref={(el) => {
          ref(el);
          inputRef.current = el;
        }}
      />
    </Field>
  );
}
