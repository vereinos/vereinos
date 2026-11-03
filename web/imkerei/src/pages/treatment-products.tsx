// After Stockkarte (fork of Hive-Pal, MIT, see modules/imkerei/NOTICE):
// apps/frontend/src/pages/treatment-products/treatment-products-page.tsx,
// slimmed down like pages/feed-types.tsx: the built-in products to read,
// one's own to create, change and delete, in a native <dialog>; without
// ingredients and without the stock (pages/inventory, linked in the crumbs).
import { zodResolver } from '@hookform/resolvers/zod';
import { Pencil, Plus, Trash2 } from 'lucide-react';
import { useId, useState } from 'react';
import { useForm } from 'react-hook-form';
import { useTranslation } from 'react-i18next';
import { z } from 'zod';
import { Button } from '@vereinos/ui/components/button';
import { Input } from '@vereinos/ui/components/input';
import {
  useCreateTreatmentProduct,
  useDeleteTreatmentProduct,
  useOwnTreatmentProducts,
  useUpdateTreatmentProduct,
} from '@/api/hooks';
import { ConfirmDialog } from '@/components/confirm-dialog';
import { Field, selectClass } from '@/components/field';
import { Modal } from '@/components/modal';
import { useOfflineReason } from '@/components/offline-reason';
import { PageHeader } from '@/components/page';
import { ErrorView, Loading, MutationError, statusOf } from '@/components/states';
import { usePermissions } from '@/lib/permissions';
import {
  APPLICATION_METHODS,
  MAX_PRODUCT_DENSITY,
  MAX_PRODUCT_NAME,
  MAX_WITHDRAWAL_DAYS,
  MIN_PRODUCT_NAME,
  PHYSICAL_FORMS,
  TREATMENT_UNITS,
  type TreatmentProduct,
  type TreatmentProductInput,
} from '@/types';

/** A decimal with a point or a comma, as people type it. */
const DECIMAL = /^\d+(?:[.,]\d+)?$/;
const decimal = (v: string) => Number(v.trim().replace(',', '.'));

// The rules of the server (productInput.apply in internal/api/treatments.go).
const schema = z
  .object({
    name: z.string(),
    physicalForm: z.enum(PHYSICAL_FORMS),
    applicationMethod: z.enum(['', ...APPLICATION_METHODS]),
    defaultUnit: z.string(),
    density: z.string(),
    withdrawal: z.string(),
  })
  .superRefine((v, ctx) => {
    const issue = (path: string, message: string) => ctx.addIssue({ code: 'custom', path: [path], message });
    const name = [...v.name.trim()].length;
    if (name === 0) issue('name', 'validation.required');
    else if (name < MIN_PRODUCT_NAME || name > MAX_PRODUCT_NAME) issue('name', 'validation.productName');
    const density = v.density.trim();
    if (density !== '') {
      const d = decimal(density);
      if (!DECIMAL.test(density) || !(d > 0) || d > MAX_PRODUCT_DENSITY) issue('density', 'validation.productDensity');
    }
    const days = v.withdrawal.trim();
    if (days !== '' && (!/^\d+$/.test(days) || Number(days) > MAX_WITHDRAWAL_DAYS)) issue('withdrawal', 'validation.withdrawal');
  });

type Values = z.infer<typeof schema>;

function defaults(initial: TreatmentProduct | undefined, lang: string): Values {
  const num = (n: number) => new Intl.NumberFormat(lang, { useGrouping: false, maximumFractionDigits: 3 }).format(n);
  return {
    name: initial?.name ?? '',
    physicalForm: initial?.physicalForm ?? 'LIQUID',
    applicationMethod: initial?.applicationMethod ?? '',
    defaultUnit: initial?.defaultUnit ?? 'ml',
    density: initial?.density != null ? num(initial.density) : '',
    withdrawal: initial?.withdrawalPeriodDays != null ? String(initial.withdrawalPeriodDays) : '',
  };
}

/** Every field, empty ones as null: PUT changes what it gets. */
function toInput(v: Values): TreatmentProductInput {
  const density = v.density.trim();
  const days = v.withdrawal.trim();
  return {
    name: v.name.trim(),
    physicalForm: v.physicalForm,
    applicationMethod: v.applicationMethod === '' ? null : v.applicationMethod,
    defaultUnit: v.defaultUnit === '' ? null : v.defaultUnit,
    density: density === '' ? null : decimal(density),
    withdrawalPeriodDays: days === '' ? null : Number(days),
  };
}

function ProductForm({
  initial,
  busy,
  error,
  onSave,
  onClose,
}: {
  initial?: TreatmentProduct;
  busy: boolean;
  error: unknown;
  onSave: (input: TreatmentProductInput, onConflict: () => void) => void;
  onClose: () => void;
}) {
  const { t, i18n } = useTranslation();
  const offline = useOfflineReason();
  const {
    register,
    handleSubmit,
    setError,
    formState: { errors },
  } = useForm<Values>({ resolver: zodResolver(schema), defaultValues: defaults(initial, i18n.language) });
  // A unit another client stored stays to choose.
  const units: string[] = [...TREATMENT_UNITS];
  if (initial?.defaultUnit && !units.includes(initial.defaultUnit)) units.push(initial.defaultUnit);

  return (
    <form
      noValidate
      className="flex flex-col gap-4"
      onSubmit={(e) => {
        void handleSubmit((v) =>
          onSave(toInput(v), () => setError('name', { type: 'server', message: 'treatmentProducts.duplicate' }, { shouldFocus: true })),
        )(e);
      }}
    >
      <Field label={t('treatmentProducts.field.name')} error={errors.name}>
        <Input autoComplete="off" maxLength={MAX_PRODUCT_NAME} {...register('name')} />
      </Field>
      <div className="medium:grid-cols-2 grid items-start gap-3">
        <Field label={t('treatmentProducts.field.physicalForm')}>
          <select className={selectClass()} {...register('physicalForm')}>
            {PHYSICAL_FORMS.map((f) => (
              <option key={f} value={f}>
                {t(`physicalForm.${f}`)}
              </option>
            ))}
          </select>
        </Field>
        <Field label={t('treatmentProducts.field.applicationMethod')}>
          <select className={selectClass()} {...register('applicationMethod')}>
            <option value="">{t('treatmentProducts.field.noMethod')}</option>
            {APPLICATION_METHODS.map((m) => (
              <option key={m} value={m}>
                {t(`applicationMethod.${m}`)}
              </option>
            ))}
          </select>
        </Field>
      </div>
      <Field label={t('treatmentProducts.field.defaultUnit')} hint={t('treatmentProducts.field.defaultUnitHint')}>
        <select className={selectClass()} {...register('defaultUnit')}>
          {units.map((u) => (
            <option key={u} value={u}>
              {t(`unit.${u}`, { defaultValue: u })}
            </option>
          ))}
        </select>
      </Field>
      <div className="medium:grid-cols-2 grid items-start gap-3">
        <Field label={t('treatmentProducts.field.density')} hint={t('treatmentProducts.field.densityHint')} error={errors.density}>
          <Input inputMode="decimal" autoComplete="off" {...register('density')} />
        </Field>
        <Field
          label={t('treatmentProducts.field.withdrawal')}
          hint={t('treatmentProducts.field.withdrawalHint')}
          error={errors.withdrawal}
        >
          <Input inputMode="numeric" pattern="[0-9]*" maxLength={3} autoComplete="off" {...register('withdrawal')} />
        </Field>
      </div>
      {/* A taken name shows at the field; everything else here. */}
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
    </form>
  );
}

/** One product: name, form, unit, withdrawal period and, for one's own, its buttons. */
function ProductItem({
  product: p,
  canEdit,
  offline,
  onEdit,
  onDelete,
}: {
  product: TreatmentProduct;
  canEdit: boolean;
  offline: { online: boolean; describedBy?: string };
  onEdit: () => void;
  onDelete: () => void;
}) {
  const { t } = useTranslation();
  const parts = [
    t(`physicalForm.${p.physicalForm}`, { defaultValue: p.physicalForm }),
    p.defaultUnit ? t(`unit.${p.defaultUnit}`, { defaultValue: p.defaultUnit }) : '',
    p.withdrawalPeriodDays === null
      ? t('treatmentProducts.noWithdrawal')
      : t('treatmentProducts.withdrawal', { count: p.withdrawalPeriodDays }),
  ].filter(Boolean);
  return (
    <li className="bg-surface-container-low flex flex-wrap items-center justify-between gap-2 rounded-large px-4 py-3">
      <div className="flex min-w-0 flex-col gap-1">
        <span className="text-body-large break-words">{p.name}</span>
        <span className="text-body-medium text-on-surface-variant break-words">{parts.join(' · ')}</span>
      </div>
      {canEdit && (
        <div className="flex flex-wrap gap-1">
          <Button
            type="button"
            variant="ghost"
            size="icon"
            aria-label={t('treatmentProducts.edit', { name: p.name })}
            title={t('treatmentProducts.edit', { name: p.name })}
            onClick={onEdit}
          >
            <Pencil aria-hidden="true" />
          </Button>
          <Button
            type="button"
            variant="ghost"
            size="icon"
            aria-label={t('treatmentProducts.delete', { name: p.name })}
            title={t('treatmentProducts.delete', { name: p.name })}
            onClick={onDelete}
            disabled={!offline.online}
            aria-describedby={offline.describedBy}
          >
            <Trash2 aria-hidden="true" />
          </Button>
        </div>
      )}
    </li>
  );
}

type Editing = { product?: TreatmentProduct } | null;

export function TreatmentProductsPage() {
  const { t } = useTranslation();
  const titleId = useId();
  const query = useOwnTreatmentProducts();
  const create = useCreateTreatmentProduct();
  const update = useUpdateTreatmentProduct();
  const remove = useDeleteTreatmentProduct();
  // Products are the person's own: the right to write is enough, there is no apiary role.
  const { write } = usePermissions();
  const offline = useOfflineReason();
  const [editing, setEditing] = useState<Editing>(null);
  const [deleting, setDeleting] = useState<TreatmentProduct | null>(null);

  const close = () => {
    setEditing(null);
    create.reset();
    update.reset();
  };
  const addButton = write && (
    <Button type="button" onClick={() => setEditing({})}>
      <Plus aria-hidden="true" />
      {t('treatmentProducts.create')}
    </Button>
  );

  if (query.isPending) return <Loading />;
  if (query.isError) return <ErrorView error={query.error} retry={() => void query.refetch()} />;
  const builtin = query.data.filter((p) => p.isBuiltIn);
  const own = query.data.filter((p) => !p.isBuiltIn);
  const current = editing?.product;
  const item = (p: TreatmentProduct, canEdit: boolean) => (
    <ProductItem
      key={p.id}
      product={p}
      canEdit={canEdit}
      offline={offline}
      onEdit={() => setEditing({ product: p })}
      onDelete={() => setDeleting(p)}
    />
  );

  return (
    <>
      <PageHeader
        title={t('treatmentProducts.title')}
        crumbs={[{ label: t('nav.inventory'), to: '/inventory' }, { label: t('treatmentProducts.title') }]}
        actions={addButton}
      />
      {write && offline.reason}
      <MutationError error={remove.error} />

      <section className="flex flex-col gap-3" aria-labelledby={`${titleId}-own`}>
        <h2 id={`${titleId}-own`} className="text-title-large">
          {t('treatmentProducts.ownTitle')}
        </h2>
        {own.length === 0 ? (
          <p className="text-body-large text-on-surface-variant">{t('treatmentProducts.ownEmpty')}</p>
        ) : (
          <ul className="flex flex-col gap-2">{own.map((p) => item(p, write))}</ul>
        )}
      </section>

      <section className="flex flex-col gap-3" aria-labelledby={`${titleId}-builtin`}>
        <h2 id={`${titleId}-builtin`} className="text-title-large">
          {t('treatmentProducts.builtinTitle')}
        </h2>
        <p className="text-body-medium text-on-surface-variant">{t('treatmentProducts.builtinHint')}</p>
        <ul className="flex flex-col gap-2">{builtin.map((p) => item(p, false))}</ul>
      </section>

      {write && (
        <>
          <Modal open={editing !== null} labelledBy={`${titleId}-dialog`} onClose={close}>
            <h2 id={`${titleId}-dialog`} className="text-headline-small mb-4">
              {t(current ? 'treatmentProducts.editTitle' : 'treatmentProducts.createTitle')}
            </h2>
            <ProductForm
              key={current?.id ?? 'new'}
              initial={current}
              busy={create.isPending || update.isPending}
              error={create.error ?? update.error}
              onClose={close}
              onSave={(input, onConflict) => {
                const handlers = {
                  onSuccess: close,
                  onError: (e: unknown) => {
                    if (statusOf(e) === 409) onConflict();
                  },
                };
                if (current) update.mutate({ id: current.id, input }, handlers);
                else create.mutate(input, handlers);
              }}
            />
          </Modal>
          <ConfirmDialog
            open={deleting !== null}
            title={t('treatmentProducts.deleteTitle', { name: deleting?.name ?? '' })}
            text={t('treatmentProducts.deleteText')}
            confirm={t('action.delete')}
            busy={remove.isPending}
            onCancel={() => setDeleting(null)}
            onConfirm={() => deleting && remove.mutate(deleting.id, { onSettled: () => setDeleting(null) })}
          />
        </>
      )}
    </>
  );
}
