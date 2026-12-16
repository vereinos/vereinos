// After Stockkarte (fork of Hive-Pal, MIT, see modules/imkerei/NOTICE):
// apps/frontend/src/pages/inspection/components/inspection-form/actions/treatment.tsx,
// slimmed down: the groups of the product choice and the unit taken from
// the product. Mite counts and ingredients are left out; mite counts of
// other clients go back unchanged. The lots of the stock: treatment-lot-field.tsx.
import { useEffect } from 'react';
import type { UseFormReturn } from 'react-hook-form';
import { useTranslation } from 'react-i18next';
import { Input } from '@vereinos/ui/components/input';
import { formatDate, numberText } from '@/lib/format';
import type { StockAccess } from '@/lib/permissions';
import {
  type ActionDetails,
  MAX_DURATION,
  MAX_LOT_NUMBER,
  MAX_TREATMENT_AMOUNT,
  MAX_TREATMENT_PRODUCT,
  TREATMENT_UNITS,
  type TreatmentProduct,
  type TreatmentUnit,
  treatmentUnitOf,
} from '@/types';
import type { Values } from './action-form';
import { Field, selectClass } from './field';
import { TreatmentLotField } from './treatment-lot-field';

/** The choice "Anderes Mittel": a product of free text. */
export const OTHER_PRODUCT = '__OTHER__';

/** What the dialog does not show; a change keeps it as it was. */
const KEPT = ['miteCountMethod', 'miteCountBefore', 'miteCountAfter', 'miteSampleSize'] as const;

const DECIMAL = /^\d+(?:[.,]\d+)?$/;
const decimal = (v: string) => Number(v.trim().replace(',', '.'));
const str = (v: unknown) => (typeof v === 'string' ? v : '');

export type TreatmentValues = Pick<Values, 'product' | 'productName' | 'dose' | 'treatmentUnit' | 'lot' | 'duration'>;

/** The quantity and unit as stored: enteredQuantity and enteredUnit where the answer has them (quantity and unit are rounded). */
function storedQuantity(d: ActionDetails | undefined): { quantity: unknown; unit: string } {
  return typeof d?.enteredQuantity === 'number'
    ? { quantity: d.enteredQuantity, unit: str(d.enteredUnit) }
    : { quantity: d?.quantity, unit: str(d?.unit) };
}

/**
 * The fields of a treatment, the dose in the language of the page; a stored
 * product name stays in productName for when the product is gone.
 */
export function treatmentDefaults(d: ActionDetails | undefined, lang: string): TreatmentValues {
  const id = str(d?.productId);
  const { quantity, unit } = storedQuantity(d);
  return {
    product: d ? id || OTHER_PRODUCT : '',
    productName: str(d?.product),
    dose: typeof quantity === 'number' ? numberText(quantity, lang) : '',
    treatmentUnit: treatmentUnitOf(unit) ?? 'ml',
    lot: str(d?.lotNumber),
    duration: str(d?.duration),
  };
}

/** The rules of the server (internal/api/treatments.go). */
export function checkTreatment(v: TreatmentValues, issue: (path: keyof TreatmentValues, message: string) => void) {
  if (v.product === '') issue('product', 'validation.required');
  if (v.product === OTHER_PRODUCT) {
    const name = v.productName.trim();
    if (name === '') issue('productName', 'validation.required');
    else if ([...name].length > MAX_TREATMENT_PRODUCT) issue('productName', 'validation.tooLong');
  }
  const dose = v.dose.trim();
  if (dose !== '') {
    const n = decimal(dose);
    if (!DECIMAL.test(dose) || !(n > 0) || n > MAX_TREATMENT_AMOUNT) issue('dose', 'validation.amount');
  }
  if ([...v.lot.trim()].length > MAX_LOT_NUMBER) issue('lot', 'validation.tooLong');
  if ([...v.duration].length > MAX_DURATION) issue('duration', 'validation.tooLong');
}

/**
 * The details of the treatment. Unchanged against start, the details of
 * initial go back as they were (the module keeps its copy and the exact
 * quantity); a product that is no longer to choose counts as unchanged when
 * the form shows it as "Anderes Mittel" with its stored name. A quantity
 * the form started with exactly (initial has enteredQuantity) or one
 * changed goes as enteredQuantity and enteredUnit too: the module takes it
 * as it is, never as the rounded one it shows (2.5 ml stays 2.5 ml, and
 * 3 ml can replace it). One the form only knew as shown (a copy from
 * before enteredQuantity) goes without, so the module keeps the stored
 * quantity. An unchanged unit goes as stored (L, not l).
 */
export function treatmentDetails(
  v: TreatmentValues,
  start: TreatmentValues,
  products: TreatmentProduct[],
  initial: ActionDetails | undefined,
): ActionDetails {
  const known = (id: string) => products.some((p) => p.id === id);
  const sameProduct =
    v.product === start.product ||
    (v.product === OTHER_PRODUCT && start.product !== OTHER_PRODUCT && !known(start.product) && v.productName.trim() === start.productName.trim());
  const sameName = v.product !== OTHER_PRODUCT || v.productName.trim() === start.productName.trim();
  const sameDose = v.dose.trim() === start.dose.trim() || (v.dose.trim() !== '' && start.dose !== '' && decimal(v.dose) === decimal(start.dose));
  const unchanged =
    sameProduct && sameName && sameDose && v.treatmentUnit === start.treatmentUnit && v.lot.trim() === start.lot.trim() && v.duration === start.duration;
  if (initial?.type === 'TREATMENT' && unchanged) return { ...initial };

  const chosen = products.find((p) => p.id === v.product);
  const dose = v.dose.trim();
  const storedUnit = initial?.type === 'TREATMENT' ? storedQuantity(initial).unit : '';
  const unit = treatmentUnitOf(storedUnit) === v.treatmentUnit ? storedUnit : v.treatmentUnit;
  const quantity = dose === '' ? null : decimal(dose);
  const details: ActionDetails = {
    type: 'TREATMENT',
    product: chosen ? chosen.name : v.productName.trim(),
    productId: chosen ? chosen.id : null,
    quantity,
    unit,
  };
  const exact = initial?.type === 'TREATMENT' && typeof initial.enteredQuantity === 'number';
  if (quantity !== null && (exact || !sameDose || v.treatmentUnit !== start.treatmentUnit)) {
    details.enteredQuantity = quantity;
    details.enteredUnit = unit;
  }
  const lot = v.lot.trim();
  if (lot) details.lotNumber = lot;
  if (v.duration.trim()) details.duration = v.duration;
  if (initial?.type === 'TREATMENT') for (const k of KEPT) if (initial[k] !== undefined) details[k] = initial[k];
  return details;
}

/** The day plus n days in the language of the page; empty for no valid day. */
function until(day: string, n: number, lang: string): string {
  if (!/^\d{4}-\d{2}-\d{2}$/.test(day)) return '';
  const d = new Date(`${day}T12:00:00`);
  if (Number.isNaN(d.getTime())) return '';
  d.setDate(d.getDate() + n);
  return formatDate(d.toISOString(), lang);
}

/** The state of the query for the treatment products of the apiary. */
export type ProductsStatus = 'pending' | 'error' | 'success';

export function TreatmentFields({
  form,
  builtin,
  keeper,
  foreign,
  stockAccess,
  apiaryId,
  status,
  initial,
  withDate,
}: {
  form: UseFormReturn<Values>;
  builtin: TreatmentProduct[];
  keeper: TreatmentProduct[];
  /** At someone else's apiary the second group holds the products of its keeper. */
  foreign: boolean;
  /** Which stock the lot offers (lib/permissions stockAccessOf). */
  stockAccess: StockAccess;
  /** The apiary of the treatment, for the lots of its keeper. */
  apiaryId?: string;
  status: ProductsStatus;
  /** The treatment being changed; its product stays to choose while the list is not there. */
  initial?: ActionDetails;
  withDate: boolean;
}) {
  const { t, i18n } = useTranslation();
  const {
    register,
    watch,
    setValue,
    getValues,
    formState: { errors },
  } = form;
  const products = [...builtin, ...keeper];
  const product = watch('product');
  const day = watch('day');
  const lot = watch('lot');
  const initialId = initial?.type === 'TREATMENT' ? str(initial.productId) : '';
  const missing = initialId !== '' && !products.some((p) => p.id === initialId);

  // When the options change, the select shows the chosen product again; a stored one
  // that is not to choose any more shows as "Anderes Mittel" with its name.
  const optionKey = `${status}:${products.map((p) => p.id).join()}`;
  useEffect(() => {
    const current = getValues('product');
    setValue('product', status === 'success' && missing && current === initialId ? OTHER_PRODUCT : current);
  }, [optionKey, status, missing, initialId, getValues, setValue]);

  const chosen = products.find((p) => p.id === product);
  const days = chosen?.withdrawalPeriodDays;
  const date = withDate && typeof days === 'number' ? until(day, days, i18n.language) : '';
  const hints = [
    status === 'pending' ? t('actionForm.treatment.loading') : status === 'error' ? t('actionForm.treatment.failed') : '',
    typeof days === 'number'
      ? date
        ? t('actionForm.treatment.withdrawalUntil', { count: days, date })
        : t('actionForm.treatment.withdrawal', { count: days })
      : product === OTHER_PRODUCT
        ? t('actionForm.treatment.withdrawalUnknown')
        : '',
  ].filter(Boolean);
  // The medicine record (Art. 108 of Regulation (EU) 2019/6) wants the lot; saving without stays possible.
  const lotHint = product !== '' && lot.trim() === '' ? t('actionForm.treatment.lotMissing') : undefined;
  const productField = register('product', {
    onChange: (e: { target: { value: string } }) => {
      const unit = treatmentUnitOf(products.find((p) => p.id === e.target.value)?.defaultUnit);
      if (unit) setValue('treatmentUnit', unit);
    },
  });

  return (
    <>
      <Field label={t('actionForm.treatment.product')} hint={hints.join(' ') || undefined} error={errors.product}>
        <select className={selectClass()} {...productField}>
          <option value="">{t('actionForm.treatment.choose')}</option>
          {builtin.length > 0 && (
            <optgroup label={t('actionForm.treatment.builtin')}>
              {builtin.map((p) => (
                <option key={p.id} value={p.id}>
                  {p.name}
                </option>
              ))}
            </optgroup>
          )}
          {(keeper.length > 0 || (missing && status !== 'success')) && (
            <optgroup label={t(foreign ? 'actionForm.treatment.keeper' : 'actionForm.treatment.own')}>
              {keeper.map((p) => (
                <option key={p.id} value={p.id}>
                  {p.name}
                </option>
              ))}
              {missing && status !== 'success' && <option value={initialId}>{str(initial?.product)}</option>}
            </optgroup>
          )}
          <option value={OTHER_PRODUCT}>{t('actionForm.treatment.other')}</option>
        </select>
      </Field>
      {product === OTHER_PRODUCT && (
        <Field label={t('actionForm.treatment.productName')} error={errors.productName}>
          <Input autoComplete="off" maxLength={MAX_TREATMENT_PRODUCT} {...register('productName')} />
        </Field>
      )}
      <div className="grid grid-cols-[1fr_auto] gap-3">
        <Field label={t('actionForm.treatment.amount')} error={errors.dose}>
          <Input inputMode="decimal" autoComplete="off" {...register('dose')} />
        </Field>
        <Field label={t('actionForm.treatment.unit')}>
          <select className={selectClass('min-w-24')} {...register('treatmentUnit')}>
            {TREATMENT_UNITS.map((u: TreatmentUnit) => (
              <option key={u} value={u}>
                {t(`unit.${u}`)}
              </option>
            ))}
          </select>
        </Field>
      </div>
      <div className="medium:grid-cols-2 grid items-start gap-3">
        <TreatmentLotField
          form={form}
          productId={chosen?.id}
          stockAccess={stockAccess}
          apiaryId={apiaryId}
          hint={lotHint}
          error={errors.lot}
        />
        <Field label={t('actionForm.treatment.duration')} hint={t('actionForm.treatment.durationHint')} error={errors.duration}>
          <Input autoComplete="off" maxLength={MAX_DURATION} {...register('duration')} />
        </Field>
      </div>
    </>
  );
}
