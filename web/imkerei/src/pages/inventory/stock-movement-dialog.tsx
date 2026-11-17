// After Stockkarte (fork of Hive-Pal, MIT, see modules/imkerei/NOTICE):
// apps/frontend/src/pages/inventory/stock-movement-dialog.tsx: a purchase,
// for veterinary medicines with supplier and lot (Art. 108 Regulation (EU)
// 2019/6); a consumption of working material by hand (medicines are
// consumed by treatments only); or a correction, which here is an addition
// or a removal instead of a signed number. Medicines have a lot; jars of
// honey are only consumed or corrected, always of a lot in stock. The
// amount goes exactly as typed (lib/stock-units.ts).
import { zodResolver } from '@hookform/resolvers/zod';
import { useId, useMemo } from 'react';
import { useForm } from 'react-hook-form';
import { useTranslation } from 'react-i18next';
import { z } from 'zod';
import { Button } from '@vereinos/ui/components/button';
import { Input } from '@vereinos/ui/components/input';
import { Textarea } from '@vereinos/ui/components/textarea';
import { Field, selectClass } from '@/components/field';
import { useOfflineReason } from '@/components/offline-reason';
import { MutationError } from '@/components/states';
import { useStockLots } from '@/api/hooks';
import { dayToISO, formatDate, formatNumber, localDay, toInstant } from '@/lib/format';
import { movementTypes } from '@/lib/inventory';
import { toBaseQuantity, tooPrecise } from '@/lib/stock-units';
import {
  DISPLAY_UNITS,
  MAX_STOCK_LOT,
  MAX_STOCK_NOTES,
  MAX_STOCK_QUANTITY,
  MAX_SUPPLIER,
  type DisplayUnit,
  type StockItem,
  type StockMovementInput,
} from '@/types';

const DAY = /^\d{4}-\d{2}-\d{2}$/;
/** A decimal with a point or a comma, as people type it. */
const DECIMAL = /^\d+(?:[.,]\d+)?$/;
/**
 * The rules of the fields; a medicine is bought with supplier and lot,
 * every movement of honey names a lot in stock, other items have no lot.
 */
const schemaFor = (medicine: boolean, honey: boolean) =>
  z
    .object({
      type: z.enum(['PURCHASE', 'CONSUMPTION', 'ADJUSTMENT']),
      direction: z.enum(['', 'in', 'out']),
      quantity: z.string(),
      displayUnit: z.enum(['kg', 'g', 'l', 'ml', 'pcs']),
      date: z.string(),
      supplier: z.string(),
      lotNumber: z.string(),
      expiryDate: z.string(),
      totalPrice: z.string(),
      note: z.string(),
    })
    .superRefine((v, ctx) => {
      const issue = (path: string, message: string) => ctx.addIssue({ code: 'custom', path: [path], message });
      const purchase = v.type === 'PURCHASE';
      const q = toBaseQuantity(v.quantity, v.displayUnit);
      if (tooPrecise(v.quantity, v.displayUnit)) issue('quantity', 'validation.stockPrecision');
      else if (q === null || !(q > 0)) issue('quantity', 'validation.amount');
      else if (q > MAX_STOCK_QUANTITY) issue('quantity', 'validation.stockTooLarge');
      if (v.type === 'ADJUSTMENT' && v.direction === '') issue('direction', 'validation.direction');
      if (!DAY.test(v.date)) issue('date', 'validation.date');
      const supplier = [...v.supplier.trim()].length;
      const lot = [...v.lotNumber.trim()].length;
      if (purchase && medicine && supplier === 0) issue('supplier', 'validation.required');
      else if (purchase && supplier > MAX_SUPPLIER) issue('supplier', 'validation.tooLong');
      if ((purchase && medicine && lot === 0) || (honey && lot === 0)) issue('lotNumber', 'validation.required');
      else if (medicine && lot > MAX_STOCK_LOT) issue('lotNumber', 'validation.tooLong');
      if (purchase && v.expiryDate !== '' && !DAY.test(v.expiryDate)) issue('expiryDate', 'validation.date');
      const price = v.totalPrice.trim();
      if (purchase && price !== '') {
        const p = Number(price.replace(',', '.'));
        if (!DECIMAL.test(price) || p > MAX_STOCK_QUANTITY) issue('totalPrice', 'validation.price');
      }
      if ([...v.note.trim()].length > MAX_STOCK_NOTES) issue('note', 'validation.tooLong');
    });

type Values = z.infer<ReturnType<typeof schemaFor>>;

/**
 * Only the fields of the kind go, the lot only for a medicine or honey; an
 * adjustment carries the sign of its direction, a consumption goes
 * positive (the server stores it negative).
 */
export function toMovementInput(v: Values, lotted: boolean): StockMovementInput {
  const base = toBaseQuantity(v.quantity, v.displayUnit)!;
  const purchase = v.type === 'PURCHASE';
  const input: StockMovementInput = {
    type: v.type,
    quantity: v.type === 'ADJUSTMENT' && v.direction === 'out' ? -base : base,
    date: toInstant(v.date, ''),
  };
  const lot = v.lotNumber.trim();
  const note = v.note.trim();
  if (purchase) {
    const supplier = v.supplier.trim();
    if (supplier !== '') input.supplier = supplier;
    if (v.expiryDate !== '') input.expiryDate = dayToISO(v.expiryDate);
    const price = v.totalPrice.trim();
    if (price !== '') input.totalPrice = Number(price.replace(',', '.'));
  }
  if (lotted && lot !== '') input.lotNumber = lot;
  if (note !== '') input.note = note;
  return input;
}

export function StockMovementForm({
  item,
  busy,
  error,
  onSave,
  onClose,
}: {
  item: StockItem;
  busy: boolean;
  error: unknown;
  onSave: (input: StockMovementInput) => void;
  onClose: () => void;
}) {
  const { t, i18n } = useTranslation();
  const id = useId();
  const offline = useOfflineReason({ text: t('inventory.offline') });
  const medicine = item.category === 'TREATMENT';
  const honey = item.category === 'HONEY';
  const schema = useMemo(() => schemaFor(medicine, honey), [medicine, honey]);
  const lots = useStockLots(honey ? item.id : undefined);
  const {
    register,
    handleSubmit,
    watch,
    formState: { errors },
  } = useForm<Values>({
    resolver: zodResolver(schema),
    defaultValues: {
      type: movementTypes(item.category)[0],
      direction: '',
      quantity: '',
      displayUnit: item.unit as DisplayUnit,
      date: localDay(new Date().toISOString()),
      supplier: '',
      lotNumber: '',
      expiryDate: '',
      totalPrice: '',
      note: '',
    },
  });
  const type = watch('type');
  const purchase = type === 'PURCHASE';

  return (
    <form noValidate className="flex flex-col gap-4" onSubmit={(e) => void handleSubmit((v) => onSave(toMovementInput(v, medicine || honey)))(e)}>
      <fieldset className="flex flex-col gap-1">
        <legend className="text-title-small mb-2">{t('inventory.movement.type')}</legend>
        {movementTypes(item.category).map((kind) => (
          <label key={kind} className="text-body-large flex min-h-12 items-center gap-3">
            <input type="radio" value={kind} className="accent-primary size-5" {...register('type')} />
            {t(`inventory.movement.${kind}`)}
          </label>
        ))}
      </fieldset>
      {purchase ? (
        medicine && <p className="text-body-medium text-on-surface-variant">{t('inventory.movement.purchaseHint')}</p>
      ) : type === 'CONSUMPTION' ? (
        <p className="text-body-medium text-on-surface-variant">
          {t(honey ? 'inventory.movement.honeyConsumptionHint' : 'inventory.movement.consumptionHint')}
        </p>
      ) : (
        <fieldset
          className="flex flex-col gap-1"
          aria-invalid={errors.direction ? true : undefined}
          aria-describedby={errors.direction ? `${id}-direction` : undefined}
        >
          <legend className="text-title-small mb-2">{t('inventory.movement.direction')}</legend>
          {(['in', 'out'] as const).map((d) => (
            <label key={d} className="text-body-large flex min-h-12 items-center gap-3">
              <input type="radio" value={d} className="accent-primary size-5" {...register('direction')} />
              {t(`inventory.movement.${d}`)}
            </label>
          ))}
          {errors.direction?.message && (
            <p id={`${id}-direction`} className="text-body-small text-error">
              {t(errors.direction.message)}
            </p>
          )}
        </fieldset>
      )}
      <div className="grid grid-cols-[minmax(0,1fr)_auto] items-start gap-3">
        <Field label={t('inventory.movement.quantity')} error={errors.quantity}>
          <Input inputMode="decimal" autoComplete="off" {...register('quantity')} />
        </Field>
        <Field label={t('inventory.movement.unit')}>
          <select className={selectClass()} {...register('displayUnit')}>
            {DISPLAY_UNITS[item.unit].map((u) => (
              <option key={u} value={u}>
                {t(`inventory.unit.${u}`)}
              </option>
            ))}
          </select>
        </Field>
      </div>
      <Field label={t('inventory.movement.date')} error={errors.date}>
        <Input type="date" {...register('date')} />
      </Field>
      {purchase && (
        <Field
          label={t(medicine ? 'inventory.movement.supplier' : 'inventory.movement.supplierOptional')}
          hint={t(medicine ? 'inventory.movement.supplierHint' : 'inventory.movement.supplierHintMaterial')}
          error={errors.supplier}
        >
          <Input autoComplete="off" maxLength={MAX_SUPPLIER} {...register('supplier')} />
        </Field>
      )}
      {honey && (
        <Field label={t('inventory.movement.lot')} hint={t('inventory.movement.honeyLotHint')} error={errors.lotNumber}>
          <select className={selectClass()} {...register('lotNumber')}>
            <option value="">{t('inventory.field.choose')}</option>
            {(lots.data ?? []).map((l) => (
              <option key={l.lotNumber} value={l.lotNumber}>
                {t('inventory.movement.honeyLot', {
                  lot: l.lotNumber,
                  quantity: formatNumber(l.quantity, i18n.language, 0),
                  date: l.expiryDate ? formatDate(l.expiryDate, i18n.language) : '–',
                })}
              </option>
            ))}
          </select>
        </Field>
      )}
      {medicine && (
        <Field label={t(purchase ? 'inventory.movement.lot' : 'inventory.movement.lotOptional')} error={errors.lotNumber}>
          <Input autoComplete="off" maxLength={MAX_STOCK_LOT} {...register('lotNumber')} />
        </Field>
      )}
      {purchase && (
        <div className="medium:grid-cols-2 grid items-start gap-3">
          <Field label={t('inventory.movement.expiry')} error={errors.expiryDate}>
            <Input type="date" {...register('expiryDate')} />
          </Field>
          <Field label={t('inventory.movement.price')} error={errors.totalPrice}>
            <Input inputMode="decimal" autoComplete="off" {...register('totalPrice')} />
          </Field>
        </div>
      )}
      <Field label={t('inventory.movement.note')} error={errors.note}>
        <Textarea rows={3} maxLength={MAX_STOCK_NOTES} {...register('note')} />
      </Field>
      <MutationError error={error} />
      {offline.reason}
      <div className="flex flex-wrap justify-end gap-2">
        <Button type="button" variant="ghost" onClick={onClose}>
          {t('action.cancel')}
        </Button>
        <Button type="submit" disabled={busy || !offline.online} aria-describedby={offline.describedBy}>
          {t('inventory.movement.save')}
        </Button>
      </div>
    </form>
  );
}
