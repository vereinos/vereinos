// After Stockkarte (fork of Hive-Pal, MIT, see modules/imkerei/NOTICE):
// apps/frontend/src/pages/inventory/treatment-lot-field.tsx. The open lots
// of the item that counts the product, with what is left and the expiry,
// and "Andere Charge" as the way to free text; a native <select> instead
// of Radix. New: only for the keeper and only with network.
import { useEffect, useRef, useState } from 'react';
import type { FieldError, UseFormReturn } from 'react-hook-form';
import { useTranslation } from 'react-i18next';
import { Input } from '@vereinos/ui/components/input';
import { useStockItems, useStockLots } from '@/api/hooks';
import { useOnline } from '@/lib/online';
import { formatDay, useStockQuantity } from '@/lib/stock-units';
import { MAX_LOT_NUMBER, type StockLot } from '@/types';
import type { Values } from './action-form';
import { Field, selectClass } from './field';

/** The choice "Andere Charge eingeben": free text instead. */
const OTHER_LOT = '__OTHER_LOT__';

/**
 * The lot of a treatment. With ownStock (the apiary is the person's own),
 * network and a product of the list (productId; "Anderes Mittel" has
 * none) that an item of the stock counts, the open lots of that item
 * are to choose; under any other condition nothing is loaded and the
 * field is free text as before. A stored lot that is not open any more
 * stays as free text. The value is always the field lot.
 */
export function TreatmentLotField({
  form,
  productId,
  ownStock,
  hint,
  error,
}: {
  form: UseFormReturn<Values>;
  /** The chosen product of the list; undefined for none or "Anderes Mittel". */
  productId: string | undefined;
  ownStock: boolean;
  /** What the treatment says about the lot (it is missing). */
  hint?: string;
  error?: FieldError;
}) {
  const { t, i18n } = useTranslation();
  const online = useOnline();
  const quantity = useStockQuantity();
  const { register, watch, setValue } = form;
  const value = watch('lot');
  const ask = ownStock && online && productId !== undefined;
  const items = useStockItems(false, ask);
  const item = ask ? items.data?.find((i) => !i.archived && i.treatmentProductId === productId) : undefined;
  const lots = useStockLots(item?.id);
  const open: StockLot[] | undefined = item && lots.isSuccess ? lots.data : undefined;
  // The item "Andere Charge" was chosen for: free text until another item is.
  const [typingFor, setTypingFor] = useState<string | null>(null);
  const known = open?.some((l) => l.lotNumber === value) ?? false;
  const choose = !!open && open.length > 0 && typingFor !== item?.id && (!value || known);

  const inputRef = useRef<HTMLInputElement | null>(null);
  const focusInput = useRef(false);
  useEffect(() => {
    if (!choose && focusInput.current) {
      focusInput.current = false;
      inputRef.current?.focus();
    }
  }, [choose]);

  const stockHint =
    !item || !open
      ? ''
      : open.length > 0
        ? t('actionForm.treatment.inStock', { quantity: quantity(item.quantity, item.unit) })
        : t('actionForm.treatment.noOpenLot');
  const fieldHint = [stockHint, hint].filter(Boolean).join(' ') || undefined;
  const label = t('actionForm.treatment.lot');

  if (choose && item) {
    const optionText = (l: StockLot) => {
      const rest = quantity(l.quantity, item.unit);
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
              setTypingFor(item.id);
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
