// After Stockkarte (fork of Hive-Pal, MIT, see modules/imkerei/NOTICE):
// apps/frontend/src/pages/inventory/stock-item-dialog.tsx: a new item asks
// for its category first. A veterinary medicine comes from the catalog of
// approved products or from an existing product (built-in or one's own),
// feed may count a feed type, whose name it suggests as the name of the
// item until the name is changed by hand; other material has name and
// unit only.
// Changing an item changes name, minimum and note, for working material
// also the category among the material ones and the feed type of feed.
// The minimum is typed in kg/g, l/ml or pcs like an amount to book and
// sent exactly as typed (lib/stock-units.ts).
import { zodResolver } from '@hookform/resolvers/zod';
import { useEffect, useMemo, useRef } from 'react';
import { type FieldError, type UseFormRegisterReturn, useForm } from 'react-hook-form';
import { useTranslation } from 'react-i18next';
import { z } from 'zod';
import { Button } from '@vereinos/ui/components/button';
import { Input } from '@vereinos/ui/components/input';
import { Textarea } from '@vereinos/ui/components/textarea';
import { useOwnTreatmentProducts, useVeterinaryMedicines } from '@/api/hooks';
import { Field, selectClass } from '@/components/field';
import { useOfflineReason } from '@/components/offline-reason';
import { MutationError, statusOf } from '@/components/states';
import { formatDate } from '@/lib/format';
import { quantityTextIn, shownUnit, toBaseQuantity, tooPrecise } from '@/lib/stock-units';
import {
  DISPLAY_UNITS,
  MATERIAL_CATEGORIES,
  MAX_STOCK_NAME,
  MAX_STOCK_NOTES,
  MAX_STOCK_QUANTITY,
  MAX_WITHDRAWAL_DAYS,
  MIN_STOCK_NAME,
  CREATABLE_CATEGORIES,
  type CreatableCategory,
  STOCK_CATEGORIES,
  STOCK_UNITS,
  type DisplayUnit,
  type StockCategory,
  type StockItem,
  type StockItemChange,
  type StockItemInput,
  type StockUnit,
  type TreatmentProduct,
} from '@/types';
import { FeedTypeSelect } from './feed-type-select';

type Issue = (path: string, message: string) => void;

function checkName(name: string, issue: Issue) {
  const n = [...name.trim()].length;
  if (n === 0) issue('name', 'validation.required');
  else if (n < MIN_STOCK_NAME || n > MAX_STOCK_NAME) issue('name', 'validation.stockName');
}

const DISPLAY_UNIT = z.enum(['kg', 'g', 'l', 'ml', 'pcs']);

/** A minimum typed in unit: empty, or a number from 0 up to the bound of the server. */
function checkMinimum(text: string, unit: DisplayUnit, issue: Issue) {
  if (text.trim() === '') return;
  const q = toBaseQuantity(text, unit);
  if (tooPrecise(text, unit)) issue('minQuantity', 'validation.stockPrecision');
  else if (q === null) issue('minQuantity', 'validation.stockQuantity');
  else if (q > MAX_STOCK_QUANTITY) issue('minQuantity', 'validation.stockTooLarge');
}

/**
 * The minimum and the unit it is typed in: the display units of the item's
 * unit, none before that is known. The select is named "Unit of the minimum"
 * apart from the unit of a new item.
 */
function MinimumFields({
  unit,
  label,
  error,
  register,
}: {
  unit: StockUnit | '';
  label: string;
  error: FieldError | undefined;
  register: (name: 'minQuantity' | 'minUnit') => UseFormRegisterReturn;
}) {
  const { t } = useTranslation();
  return (
    <div className="medium:grid-cols-2 grid items-start gap-3">
      <Field label={label} hint={t('inventory.field.minQuantityHint')} error={error}>
        <Input inputMode="decimal" autoComplete="off" {...register('minQuantity')} />
      </Field>
      <Field label={t('inventory.field.minUnit')}>
        <select className={selectClass()} disabled={unit === ''} {...register('minUnit')}>
          {unit === '' ? (
            <option value="">…</option>
          ) : (
            DISPLAY_UNITS[unit].map((u) => (
              <option key={u} value={u}>
                {t(`inventory.unit.${u}`)}
              </option>
            ))
          )}
        </select>
      </Field>
    </div>
  );
}

function checkNotes(notes: string, issue: Issue) {
  if ([...notes.trim()].length > MAX_STOCK_NOTES) issue('notes', 'validation.tooLong');
}

/** The stock unit of a product's default unit (litres are kept in ml). */
function stockUnitOf(unit: string | null): StockUnit | '' {
  const u = unit === 'l' || unit === 'L' ? 'ml' : unit;
  return (STOCK_UNITS as readonly string[]).includes(u ?? '') ? (u as StockUnit) : '';
}

const createSchema = z
  .object({
    category: z.enum(['', ...CREATABLE_CATEGORIES]),
    feedTypeId: z.string(),
    origin: z.enum(['catalog', 'product']),
    catalogId: z.string(),
    productId: z.string(),
    name: z.string(),
    unit: z.enum(['', ...STOCK_UNITS]),
    withdrawal: z.string(),
    minQuantity: z.string(),
    minUnit: z.union([DISPLAY_UNIT, z.literal('')]),
    notes: z.string(),
  })
  .superRefine((v, ctx) => {
    const issue: Issue = (path, message) => ctx.addIssue({ code: 'custom', path: [path], message });
    if (v.category === '') {
      issue('category', 'validation.required');
      return;
    }
    if (v.category !== 'TREATMENT') {
      if (v.unit === '') issue('unit', 'validation.required');
    } else if (v.origin === 'catalog') {
      if (v.catalogId === '') issue('catalogId', 'validation.required');
      const days = v.withdrawal.trim();
      if (days !== '' && (!/^\d+$/.test(days) || Number(days) > MAX_WITHDRAWAL_DAYS)) issue('withdrawal', 'validation.withdrawal');
    } else {
      if (v.productId === '') issue('productId', 'validation.required');
      if (v.unit === '') issue('unit', 'validation.required');
    }
    checkName(v.name, issue);
    checkMinimum(v.minQuantity, v.minUnit === '' ? 'g' : v.minUnit, issue);
    checkNotes(v.notes, issue);
  });

type CreateValues = z.infer<typeof createSchema>;

type EditValues = {
  name: string;
  category: StockCategory;
  feedTypeId: string;
  minQuantity: string;
  minUnit: DisplayUnit;
  notes: string;
};

/** The minimum as it was filled in counts as unchanged: it is neither checked nor sent. */
function editSchema(initial: { minQuantity: string; minUnit: DisplayUnit }) {
  return z
    .object({
      name: z.string(),
      category: z.enum(STOCK_CATEGORIES),
      feedTypeId: z.string(),
      minQuantity: z.string(),
      minUnit: DISPLAY_UNIT,
      notes: z.string(),
    })
    .superRefine((v, ctx) => {
      const issue: Issue = (path, message) => ctx.addIssue({ code: 'custom', path: [path], message });
      checkName(v.name, issue);
      if (!minimumUnchanged(v, initial)) checkMinimum(v.minQuantity, v.minUnit, issue);
      checkNotes(v.notes, issue);
    });
}

function minimumUnchanged(v: { minQuantity: string; minUnit: DisplayUnit }, initial: { minQuantity: string; minUnit: DisplayUnit }) {
  return v.minQuantity.trim() === initial.minQuantity && v.minUnit === initial.minUnit;
}

/** Buttons and errors at the end of both forms; a taken name shows at its field. */
function FormEnd({ busy, error, onClose }: { busy: boolean; error: unknown; onClose: () => void }) {
  const { t } = useTranslation();
  const offline = useOfflineReason({ text: t('inventory.offline') });
  return (
    <>
      {statusOf(error) !== 409 && <MutationError error={error} />}
      {offline.reason}
      <div className="flex flex-wrap justify-end gap-2">
        <Button type="button" variant="ghost" onClick={onClose}>
          {t('action.cancel')}
        </Button>
        <Button type="submit" disabled={busy || !offline.online} aria-describedby={offline.describedBy}>
          {t('action.save')}
        </Button>
      </div>
    </>
  );
}

/** The unit of an item that is not from the catalog: g, ml or pcs to choose. */
function UnitField({ error, register }: { error: FieldError | undefined; register: UseFormRegisterReturn }) {
  const { t } = useTranslation();
  return (
    <Field label={t('inventory.field.unit')} error={error}>
      <select className={selectClass()} {...register}>
        <option value="">{t('inventory.field.choose')}</option>
        {STOCK_UNITS.map((u) => (
          <option key={u} value={u}>
            {t(`inventory.unit.${u}`)}
          </option>
        ))}
      </select>
    </Field>
  );
}

/**
 * A new item, its category first: a medicine from the catalog (unit fixed,
 * withdrawal period optional) or from an existing product; feed with an
 * optional feed type; other material with name and unit.
 */
export function StockItemCreateForm({
  initialCategory,
  busy,
  error,
  onSave,
  onClose,
}: {
  /** Preselected: the category of the filter or of the empty list the button stood in. */
  initialCategory?: CreatableCategory;
  busy: boolean;
  error: unknown;
  onSave: (input: StockItemInput, onConflict: () => void) => void;
  onClose: () => void;
}) {
  const { t, i18n } = useTranslation();
  const {
    register,
    handleSubmit,
    setError,
    setValue,
    watch,
    formState: { errors },
  } = useForm<CreateValues>({
    resolver: zodResolver(createSchema),
    defaultValues: {
      category: initialCategory ?? '',
      feedTypeId: '',
      origin: 'catalog',
      catalogId: '',
      productId: '',
      name: '',
      unit: '',
      withdrawal: '',
      minQuantity: '',
      minUnit: '',
      notes: '',
    },
  });
  const category = watch('category');
  const medicineItem = category === 'TREATMENT';
  const origin = watch('origin');
  const catalogId = watch('catalogId');
  const productUnit = watch('unit');
  const catalog = useVeterinaryMedicines(medicineItem && origin === 'catalog');
  const products = useOwnTreatmentProducts(medicineItem);
  const medicine = catalog.data?.medicines.find((m) => m.id === catalogId);
  const unit: StockUnit | '' = medicineItem && origin === 'catalog' ? (medicine?.unit ?? '') : productUnit;
  const unitName = (u: StockUnit | '') => (u === '' ? '…' : t(`inventory.unit.${u}`));
  // A new unit of the item starts the minimum in its base unit.
  useEffect(() => setValue('minUnit', unit), [unit, setValue]);
  // The name the last feed type suggested: another feed type replaces it,
  // but not a name typed by hand.
  const suggested = useRef('');
  const own = products.data?.filter((p) => !p.isBuiltIn) ?? [];
  const builtin = products.data?.filter((p) => p.isBuiltIn) ?? [];
  const option = (p: TreatmentProduct) => (
    <option key={p.id} value={p.id}>
      {p.name}
    </option>
  );

  const submit = (v: CreateValues) => {
    const min = v.minQuantity.trim();
    const notes = v.notes.trim();
    const days = v.withdrawal.trim();
    const name = v.name.trim();
    const cat = v.category as StockCategory;
    let input: StockItemInput;
    if (cat !== 'TREATMENT') {
      input = { name, category: cat, unit: v.unit as StockUnit };
      if (cat === 'FEED' && v.feedTypeId !== '') input.feedTypeId = v.feedTypeId;
    } else if (v.origin === 'catalog') {
      input = { name, category: cat, unit: medicine!.unit, catalogId: v.catalogId };
      if (days !== '') input.withdrawalPeriodDays = Number(days);
    } else {
      input = { name, category: cat, unit: v.unit as StockUnit, treatmentProductId: v.productId };
    }
    if (min !== '') input.minQuantity = toBaseQuantity(min, v.minUnit === '' ? 'g' : v.minUnit)!;
    if (notes !== '') input.notes = notes;
    onSave(input, () => setError('name', { type: 'server', message: 'inventory.duplicate' }, { shouldFocus: true }));
  };

  // A medicine: from the catalog or a product, with name, unit and withdrawal period.
  const medicineFields = (
    <>
      <fieldset className="flex flex-col gap-1">
        <legend className="text-title-small mb-2">{t('inventory.field.origin')}</legend>
        {(['catalog', 'product'] as const).map((o) => (
          <label key={o} className="text-body-large flex min-h-12 items-center gap-3">
            <input type="radio" value={o} className="accent-primary size-5" {...register('origin')} />
            {t(o === 'catalog' ? 'inventory.field.fromCatalog' : 'inventory.field.fromProduct')}
          </label>
        ))}
      </fieldset>

      {origin === 'catalog' ? (
        <div className="flex flex-col gap-1.5">
          <Field label={t('inventory.field.catalog')} error={errors.catalogId}>
            <select
              className={selectClass()}
              {...register('catalogId', {
                onChange: (e: { target: { value: string } }) => {
                  const m = catalog.data?.medicines.find((x) => x.id === e.target.value);
                  if (m) setValue('name', m.name);
                },
              })}
            >
              <option value="">{t('inventory.field.choose')}</option>
              {catalog.data?.medicines.map((m) => (
                <option key={m.id} value={m.id}>
                  {m.name}
                </option>
              ))}
            </select>
          </Field>
          {catalog.isError && (
            <p role="alert" className="text-body-small text-error">
              {t('inventory.field.catalogError')}
            </p>
          )}
          {catalog.data && (
            <p className="text-body-small text-on-surface-variant">
              {t('inventory.field.catalogSource', {
                title: catalog.data.source.title,
                publisher: catalog.data.source.publisher,
                date: formatDate(`${catalog.data.source.asOf}T12:00:00Z`, i18n.language),
              })}
            </p>
          )}
        </div>
      ) : (
        <div className="flex flex-col gap-1.5">
          <Field label={t('inventory.field.product')} error={errors.productId}>
            <select
              className={selectClass()}
              {...register('productId', {
                onChange: (e: { target: { value: string } }) => {
                  const p = products.data?.find((x) => x.id === e.target.value);
                  if (!p) return;
                  setValue('name', p.name);
                  setValue('unit', stockUnitOf(p.defaultUnit));
                },
              })}
            >
              <option value="">{t('inventory.field.choose')}</option>
              {own.length > 0 && <optgroup label={t('inventory.field.ownGroup')}>{own.map(option)}</optgroup>}
              {builtin.length > 0 && <optgroup label={t('inventory.field.builtinGroup')}>{builtin.map(option)}</optgroup>}
            </select>
          </Field>
          {products.isError && (
            <p role="alert" className="text-body-small text-error">
              {t('inventory.field.productsError')}
            </p>
          )}
        </div>
      )}

      <Field label={t('inventory.field.name')} error={errors.name}>
        <Input autoComplete="off" maxLength={MAX_STOCK_NAME} {...register('name')} />
      </Field>

      {origin === 'catalog' ? (
        <>
          {medicine && <p className="text-body-medium">{t('inventory.field.catalogUnit', { unit: unitName(medicine.unit) })}</p>}
          <Field label={t('inventory.field.withdrawal')} hint={t('inventory.field.withdrawalHint')} error={errors.withdrawal}>
            <Input inputMode="numeric" pattern="[0-9]*" maxLength={3} autoComplete="off" {...register('withdrawal')} />
          </Field>
        </>
      ) : (
        <UnitField error={errors.unit} register={register('unit')} />
      )}
    </>
  );

  return (
    <form noValidate className="flex flex-col gap-4" onSubmit={(e) => void handleSubmit(submit)(e)}>
      <Field label={t('inventory.field.category')} error={errors.category}>
        <select className={selectClass()} {...register('category')}>
          <option value="">{t('inventory.field.choose')}</option>
          {CREATABLE_CATEGORIES.map((c) => (
            <option key={c} value={c}>
              {t(`inventory.category.${c}`)}
            </option>
          ))}
        </select>
      </Field>

      {category === '' ? null : medicineItem ? (
        medicineFields
      ) : (
        <>
          {category === 'FEED' && (
            <FeedTypeSelect
              value={watch('feedTypeId')}
              onChange={(id, label) => {
                setValue('feedTypeId', id);
                if (label === '') return;
                const name = watch('name');
                if (name.trim() === '' || name === suggested.current) setValue('name', label);
                suggested.current = label;
              }}
            />
          )}
          <Field label={t('inventory.field.name')} error={errors.name}>
            <Input autoComplete="off" maxLength={MAX_STOCK_NAME} {...register('name')} />
          </Field>
          <UnitField error={errors.unit} register={register('unit')} />
        </>
      )}

      {category !== '' && (
        <>
          <MinimumFields unit={unit} label={t('inventory.field.minQuantity')} error={errors.minQuantity} register={(n) => register(n)} />
          <Field label={t('inventory.field.notes')} error={errors.notes}>
            <Textarea rows={3} maxLength={MAX_STOCK_NOTES} {...register('notes')} />
          </Field>
        </>
      )}
      <FormEnd busy={busy} error={error} onClose={onClose} />
    </form>
  );
}

/**
 * Name, minimum and note of an item; of working material also the category
 * (among the material ones) and of feed the feed type. The minimum starts
 * unrounded in the unit it is shown in on the card (2000 ml as 2 l);
 * unchanged it is not sent, so nothing shown goes back.
 */
export function StockItemEditForm({
  item,
  busy,
  error,
  onSave,
  onClose,
}: {
  item: StockItem;
  busy: boolean;
  error: unknown;
  onSave: (change: StockItemChange, onConflict: () => void) => void;
  onClose: () => void;
}) {
  const { t, i18n } = useTranslation();
  const initial = useMemo(() => {
    const minUnit = item.minQuantity === null ? (item.unit as DisplayUnit) : shownUnit(item.minQuantity, item.unit);
    const minQuantity = item.minQuantity === null ? '' : quantityTextIn(item.minQuantity, minUnit, i18n.language);
    return { minQuantity, minUnit };
  }, [item.minQuantity, item.unit, i18n.language]);
  const schema = useMemo(() => editSchema(initial), [initial]);
  const {
    register,
    handleSubmit,
    setError,
    setValue,
    watch,
    formState: { errors },
  } = useForm<EditValues>({
    resolver: zodResolver(schema),
    defaultValues: { name: item.name, category: item.category, feedTypeId: item.feedTypeId ?? '', ...initial, notes: item.notes ?? '' },
  });
  // Medicines and finished honey keep their category.
  const material = (MATERIAL_CATEGORIES as readonly string[]).includes(item.category);
  const category = watch('category');

  const submit = (v: EditValues) => {
    const notes = v.notes.trim();
    const change: StockItemChange = { name: v.name.trim(), notes: notes === '' ? null : notes };
    if (v.category !== item.category) change.category = v.category;
    const feedTypeId = v.category === 'FEED' && v.feedTypeId !== '' ? v.feedTypeId : null;
    if (v.category === 'FEED' && feedTypeId !== item.feedTypeId) change.feedTypeId = feedTypeId;
    const min = v.minQuantity.trim();
    if (!minimumUnchanged(v, initial)) change.minQuantity = min === '' ? null : toBaseQuantity(min, v.minUnit);
    onSave(change, () => setError('name', { type: 'server', message: 'inventory.duplicate' }, { shouldFocus: true }));
  };

  return (
    <form noValidate className="flex flex-col gap-4" onSubmit={(e) => void handleSubmit(submit)(e)}>
      {material && (
        <Field label={t('inventory.field.category')} hint={t('inventory.field.categoryHint')}>
          <select className={selectClass()} {...register('category')}>
            {MATERIAL_CATEGORIES.map((c) => (
              <option key={c} value={c}>
                {t(`inventory.category.${c}`)}
              </option>
            ))}
          </select>
        </Field>
      )}
      {category === 'FEED' && (
        <FeedTypeSelect value={watch('feedTypeId')} current={item.feedTypeId} onChange={(id) => setValue('feedTypeId', id)} />
      )}
      <Field label={t('inventory.field.name')} error={errors.name}>
        <Input autoComplete="off" maxLength={MAX_STOCK_NAME} {...register('name')} />
      </Field>
      <MinimumFields unit={item.unit} label={t('inventory.field.minQuantity')} error={errors.minQuantity} register={(n) => register(n)} />
      <Field label={t('inventory.field.notes')} error={errors.notes}>
        <Textarea rows={3} maxLength={MAX_STOCK_NOTES} {...register('notes')} />
      </Field>
      <FormEnd busy={busy} error={error} onClose={onClose} />
    </form>
  );
}
