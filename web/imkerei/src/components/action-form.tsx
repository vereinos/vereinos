// After Stockkarte (fork of Hive-Pal, MIT, see modules/imkerei/NOTICE):
// apps/frontend/src/pages/inspection/components/inspection-form/actions
// (feeding.tsx, frames.tsx, maintenance.tsx, note.tsx, status-change.tsx)
// and pages/hive/hive-detail-page/actions (add-action-dialog.tsx,
// edit-action-dialog.tsx), slimmed down: one form for an action of the six
// kinds this UI edits, in a native <dialog>, at an inspection and alone;
// the treatment in treatment-fields.tsx.
// Units after utils/feeding-calculations.ts, metric only. density and
// sugarContent are never sent: the module takes them from the feed type.
import { zodResolver } from '@hookform/resolvers/zod';
import { type ReactNode, useId, useMemo, useState } from 'react';
import { type UseFormReturn, useForm } from 'react-hook-form';
import { useTranslation } from 'react-i18next';
import { z } from 'zod';
import { Button } from '@vereinos/ui/components/button';
import { Input } from '@vereinos/ui/components/input';
import { Textarea } from '@vereinos/ui/components/textarea';
import { localDay, localTime, numberText, toInstant } from '@/lib/format';
import { useOnline } from '@/lib/online';
import type { StockAccess } from '@/lib/permissions';
import { isEditable } from '@/lib/actions';
import {
  type ActionDetails,
  type ActionInput,
  BUILTIN_FEED_TYPES,
  EDITABLE_ACTION_TYPES,
  type EditableActionType,
  FEED_ENTRY_UNITS,
  type FeedEntryUnit,
  getBuiltinFeedType,
  HIVE_STATUSES,
  isVolumeFeedUnit,
  MAINTENANCE_COMPONENTS,
  MAINTENANCE_STATUSES,
  MAX_FEED_AMOUNT,
  MAX_FRAME_DELTA,
  MAX_NOTES,
  TREATMENT_UNITS,
  keeperProducts,
  type TreatmentProduct,
  type UserFeedType,
} from '@/types';
import { Field, selectClass } from './field';
import { Modal } from './modal';
import { MutationError } from './states';
import { checkTreatment, type ProductsStatus, TreatmentFields, treatmentDefaults, treatmentDetails } from './treatment-fields';

/** The choice "Andere": a feed of free text. */
const OTHER = '__OTHER__';
/** Archiving goes by its own button, not by a status change. */
const TARGET_STATUSES = HIVE_STATUSES.filter((s) => s !== 'ARCHIVED');
const SYRUP_FORMS = ['SYRUP', 'INVERT_SYRUP'];

const decimal = (v: string) => Number(v.trim().replace(',', '.'));

const schema = z
  .object({
    type: z.enum(EDITABLE_ACTION_TYPES),
    day: z.string(),
    time: z.string(),
    withDate: z.boolean(),
    notes: z.string().max(MAX_NOTES, 'validation.tooLong'),
    feed: z.string(),
    feedName: z.string(),
    amount: z.string(),
    unit: z.enum(FEED_ENTRY_UNITS),
    concentration: z.string().max(20, 'validation.tooLong'),
    quantity: z.string(),
    frameDirection: z.enum(['ADDED', 'REMOVED']),
    component: z.enum(MAINTENANCE_COMPONENTS),
    status: z.enum(MAINTENANCE_STATUSES),
    content: z.string(),
    toStatus: z.enum(TARGET_STATUSES as [string, ...string[]]),
    product: z.string(),
    productName: z.string(),
    dose: z.string(),
    treatmentUnit: z.enum(TREATMENT_UNITS),
    lot: z.string(),
    duration: z.string(),
  })
  // The rules of the server (internal/api/actions.go and feeding.go).
  .superRefine((v, ctx) => {
    const issue = (path: string, message: string) => ctx.addIssue({ code: 'custom', path: [path], message });
    if (v.withDate) {
      if (!/^\d{4}-\d{2}-\d{2}$/.test(v.day)) issue('day', 'validation.date');
      if (v.time !== '' && !/^\d{2}:\d{2}$/.test(v.time)) issue('time', 'validation.time');
    }
    switch (v.type) {
      case 'FEEDING': {
        if (v.feed === '') issue('feed', 'validation.required');
        if (v.feed === OTHER && v.feedName.trim() === '') issue('feedName', 'validation.required');
        if (v.feedName.trim().length > 100) issue('feedName', 'validation.tooLong');
        const n = decimal(v.amount);
        if (v.amount.trim() === '' || !Number.isFinite(n) || n <= 0 || n > MAX_FEED_AMOUNT) issue('amount', 'validation.amount');
        break;
      }
      case 'TREATMENT':
        checkTreatment(v, issue);
        break;
      case 'FRAME': {
        // A positive number and its direction: the number pad of a phone may have no minus.
        const n = Number(v.quantity.trim());
        if (!/^\d+$/.test(v.quantity.trim()) || n < 1 || n > MAX_FRAME_DELTA) issue('quantity', 'validation.frameDelta');
        break;
      }
      case 'NOTE':
        if (v.content.trim() === '') issue('content', 'validation.required');
        if (v.content.length > MAX_NOTES) issue('content', 'validation.tooLong');
        break;
    }
  });

export type Values = z.infer<typeof schema>;

const str = (v: unknown) => (typeof v === 'string' ? v : '');

/** The feed types a feeding may name here: built-in, the keeper's not archived, and what it named before. */
function feedOptions(own: UserFeedType[], initial: ActionDetails | undefined) {
  const usable = own.filter((f) => !f.archived);
  const id = str(initial?.feedTypeId);
  const kept =
    id && !getBuiltinFeedType(id) && !usable.some((f) => f.id === id)
      ? [{ id, label: str(initial?.feedType), density: own.find((f) => f.id === id)?.density ?? null, form: '' }]
      : [];
  return [...usable, ...kept];
}

function densityOf(feed: string, own: { id: string; density: number | null }[]): number | null | undefined {
  if (feed === OTHER || feed === '') return null;
  const builtin = getBuiltinFeedType(feed);
  if (builtin) return builtin.density;
  return own.find((f) => f.id === feed)?.density;
}

/** Volumes need a density; a feed of free text is weighed. */
function unitsFor(feed: string, own: { id: string; density: number | null }[]): FeedEntryUnit[] {
  const density = densityOf(feed, own);
  return FEED_ENTRY_UNITS.filter((u) => !isVolumeFeedUnit(u) || (density !== null && density !== undefined));
}

function defaults(
  initial: ActionInput | undefined,
  date: string | undefined,
  withDate: boolean,
  lang: string,
  newType: EditableActionType = 'FEEDING',
): Values {
  const d = initial?.details ?? { type: '' };
  const type = initial ? (isEditable(initial.type) ? initial.type : 'FEEDING') : newType;
  const feedTypeId = str(d.feedTypeId);
  const entered = d.enteredAmount ?? d.amount;
  const unit = str(d.enteredUnit ?? d.unit).toLowerCase();
  const iso = date ?? new Date().toISOString();
  return {
    type,
    withDate,
    day: localDay(iso),
    time: localTime(iso),
    notes: type === 'NOTE' ? '' : (initial?.notes ?? ''),
    feed: type !== 'FEEDING' || !initial ? '' : feedTypeId || OTHER,
    feedName: type === 'FEEDING' && !feedTypeId ? str(d.feedType) : '',
    amount: typeof entered === 'number' ? numberText(entered, lang) : '',
    unit: (FEED_ENTRY_UNITS as readonly string[]).includes(unit) ? (unit as FeedEntryUnit) : 'kg',
    concentration: str(d.concentration),
    quantity: typeof d.quantity === 'number' ? numberText(Math.abs(d.quantity), lang) : '',
    frameDirection: typeof d.quantity === 'number' && d.quantity < 0 ? 'REMOVED' : 'ADDED',
    component: (MAINTENANCE_COMPONENTS as readonly string[]).includes(str(d.component))
      ? (d.component as Values['component'])
      : 'BOX',
    status: (MAINTENANCE_STATUSES as readonly string[]).includes(str(d.status)) ? (d.status as Values['status']) : 'CLEANED',
    content: str(d.content),
    toStatus: (TARGET_STATUSES as readonly string[]).includes(str(d.toStatus)) ? str(d.toStatus) : 'INACTIVE',
    ...treatmentDefaults(type === 'TREATMENT' && initial ? d : undefined, lang),
  };
}

/** The body of the action: input fields only, never what the module derives. */
function toInput(
  v: Values,
  own: { id: string; label: string; form: string }[],
  initial: ActionInput | undefined,
  treatment: { start: Values; products: TreatmentProduct[] },
): ActionInput {
  const notes = v.notes.trim();
  const withNotes = (input: ActionInput): ActionInput => (notes ? { ...input, notes } : input);
  switch (v.type) {
    case 'FEEDING': {
      const builtin = getBuiltinFeedType(v.feed);
      const mine = own.find((f) => f.id === v.feed);
      const amount = decimal(v.amount);
      const details: ActionDetails = {
        type: 'FEEDING',
        feedType: builtin ? builtin.label : mine ? mine.label : v.feedName.trim(),
        amount,
        unit: v.unit,
        enteredAmount: amount,
        enteredUnit: v.unit,
      };
      if (v.feed !== OTHER) details.feedTypeId = v.feed;
      const concentration = builtin ? builtin.concentration : mine && SYRUP_FORMS.includes(mine.form) ? v.concentration.trim() : '';
      if (concentration) details.concentration = concentration;
      const water = initial?.type === 'FEEDING' ? initial.details.waterAddedMl : undefined;
      if (typeof water === 'number') details.waterAddedMl = water;
      return withNotes({ type: 'FEEDING', details });
    }
    case 'TREATMENT':
      return withNotes({
        type: 'TREATMENT',
        details: treatmentDetails(v, treatment.start, treatment.products, initial?.type === 'TREATMENT' ? initial.details : undefined),
      });
    case 'FRAME': {
      const n = Number(v.quantity.trim());
      return withNotes({ type: 'FRAME', details: { type: 'FRAME', quantity: v.frameDirection === 'REMOVED' ? -n : n } });
    }
    case 'MAINTENANCE':
      return withNotes({ type: 'MAINTENANCE', details: { type: 'MAINTENANCE', component: v.component, status: v.status } });
    case 'NOTE':
      return { type: 'NOTE', details: { type: 'NOTE', content: v.content } };
    case 'STATUS_CHANGE':
      return withNotes({ type: 'STATUS_CHANGE', details: { type: 'STATUS_CHANGE', toStatus: v.toStatus } });
  }
}

type Form = UseFormReturn<Values>;

/** The state of the query for the feed types of the apiary. */
export type FeedTypesStatus = 'pending' | 'error' | 'success';

function FeedingFields({
  form,
  own,
  ownStatus,
}: {
  form: Form;
  own: ReturnType<typeof feedOptions>;
  ownStatus: FeedTypesStatus;
}) {
  const { t } = useTranslation();
  const {
    register,
    watch,
    setValue,
    getValues,
    formState: { errors },
  } = form;
  const feed = watch('feed');
  const units = unitsFor(feed, own);
  const current = getValues('unit');
  const shown = units.includes(current) ? units : [...units, current];
  const mine = own.find((f) => f.id === feed);
  // Without the feed types of the apiary the choice says why they are missing.
  const ownHint =
    ownStatus === 'pending' ? t('actionForm.feeding.ownLoading') : ownStatus === 'error' ? t('actionForm.feeding.ownFailed') : undefined;
  const feedField = register('feed', {
    onChange: (e: { target: { value: string } }) => {
      const next = unitsFor(e.target.value, own);
      if (!next.includes(getValues('unit'))) setValue('unit', next.includes('l') ? 'l' : 'kg');
    },
  });
  return (
    <>
      <Field label={t('actionForm.feeding.feedType')} hint={ownHint} error={errors.feed}>
        <select className={selectClass()} {...feedField}>
          <option value="">{t('actionForm.feeding.choose')}</option>
          <optgroup label={t('actionForm.feeding.builtin')}>
            {BUILTIN_FEED_TYPES.map((f) => (
              <option key={f.id} value={f.id}>
                {t(`feedType.${f.id}`)}
              </option>
            ))}
          </optgroup>
          {own.length > 0 && (
            <optgroup label={t('actionForm.feeding.own')}>
              {own.map((f) => (
                <option key={f.id} value={f.id}>
                  {f.label}
                </option>
              ))}
            </optgroup>
          )}
          <option value={OTHER}>{t('actionForm.feeding.other')}</option>
        </select>
      </Field>
      {feed === OTHER && (
        <Field label={t('actionForm.feeding.feedName')} error={errors.feedName}>
          <Input maxLength={100} {...register('feedName')} />
        </Field>
      )}
      <div className="grid grid-cols-[1fr_auto] gap-3">
        <Field label={t('actionForm.feeding.amount')} error={errors.amount}>
          <Input inputMode="decimal" {...register('amount')} />
        </Field>
        <Field label={t('actionForm.feeding.unit')}>
          <select className={selectClass('min-w-24')} {...register('unit')}>
            {shown.map((u) => (
              <option key={u} value={u}>
                {t(`unit.${u}`)}
              </option>
            ))}
          </select>
        </Field>
      </div>
      {mine && SYRUP_FORMS.includes(mine.form) && (
        <Field label={t('actionForm.feeding.concentration')} hint={t('actionForm.feeding.concentrationHint')} error={errors.concentration}>
          <Input maxLength={20} {...register('concentration')} />
        </Field>
      )}
    </>
  );
}

function FrameFields({ form, atInspection }: { form: Form; atInspection: boolean }) {
  const { t } = useTranslation();
  return (
    <div className="medium:grid-cols-2 grid items-start gap-3">
      <Field label={t('actionForm.frames.direction')}>
        <select className={selectClass()} {...form.register('frameDirection')}>
          <option value="ADDED">{t('actionForm.frames.added')}</option>
          <option value="REMOVED">{t('actionForm.frames.removed')}</option>
        </select>
      </Field>
      <Field
        label={t('actionForm.frames.count')}
        hint={t(atInspection ? 'actionForm.frames.hintInspection' : 'actionForm.frames.hintAlone')}
        error={form.formState.errors.quantity}
      >
        <Input inputMode="numeric" pattern="[0-9]*" maxLength={4} {...form.register('quantity')} />
      </Field>
    </div>
  );
}

function MaintenanceFields({ form }: { form: Form }) {
  const { t } = useTranslation();
  return (
    <div className="medium:grid-cols-2 grid gap-3">
      <Field label={t('actionForm.maintenance.component')}>
        <select className={selectClass()} {...form.register('component')}>
          {MAINTENANCE_COMPONENTS.map((c) => (
            <option key={c} value={c}>
              {t(`maintenance.component.${c}`)}
            </option>
          ))}
        </select>
      </Field>
      <Field label={t('actionForm.maintenance.status')}>
        <select className={selectClass()} {...form.register('status')}>
          {MAINTENANCE_STATUSES.map((s) => (
            <option key={s} value={s}>
              {t(`maintenance.status.${s}`)}
            </option>
          ))}
        </select>
      </Field>
    </div>
  );
}

function NoteFields({ form }: { form: Form }) {
  const { t } = useTranslation();
  return (
    <Field label={t('actionForm.note.content')} error={form.formState.errors.content}>
      <Textarea rows={4} maxLength={MAX_NOTES} {...form.register('content')} />
    </Field>
  );
}

function StatusChangeFields({ form }: { form: Form }) {
  const { t } = useTranslation();
  return (
    <Field label={t('actionForm.statusChange.toStatus')} hint={t('actionForm.statusChange.hint')}>
      <select className={selectClass()} {...form.register('toStatus')}>
        {TARGET_STATUSES.map((s) => (
          <option key={s} value={s}>
            {t(`hiveStatus.${s}`)}
          </option>
        ))}
      </select>
    </Field>
  );
}

export interface ActionDialogProps {
  open: boolean;
  /** The action to change; without one a new action. */
  initial?: ActionInput;
  /** The kind a new action starts with; feeding by default. */
  newType?: EditableActionType;
  /** The date of the action alone; at an inspection there is none (it has the inspection's). */
  date?: string;
  withDate: boolean;
  /** Whether frames change the brood boxes: at an inspection yes, alone no. */
  atInspection: boolean;
  /**
   * Whether a treatment needs the network (the default): at an inspection
   * and when changing one. A new action of its own waits in the offline
   * queue instead; its lot is free text then.
   */
  treatmentOnline?: boolean;
  feedTypes: UserFeedType[];
  /** Whether the feed types of the apiary are still loading or failed; the feeding says so. */
  feedTypesStatus?: FeedTypesStatus;
  /** The treatment products of the apiary (GET /api/treatment-products?apiaryId=). */
  treatmentProducts?: TreatmentProduct[];
  treatmentProductsStatus?: ProductsStatus;
  /** Whether the apiary is someone else's: then the keeper's products are those without userId. */
  foreign?: boolean;
  /** Which stock the lot of a treatment offers (lib/permissions stockAccessOf); none by default. */
  stockAccess?: StockAccess;
  /** The apiary of the action, for the lots of its keeper. */
  apiaryId?: string;
  busy?: boolean;
  error?: unknown;
  /** Off without network; the text says why. */
  saveDisabled?: boolean;
  saveDescribedBy?: string;
  saveReason?: ReactNode;
  submitLabel: string;
  onSave: (input: ActionInput, date: string | undefined) => void;
  onClose: () => void;
}

/** Adding or changing one action; the kind is chosen only for a new one. */
export function ActionDialog(props: ActionDialogProps) {
  const { t } = useTranslation();
  const id = useId();
  return (
    <Modal open={props.open} labelledBy={`${id}-title`} onClose={props.onClose}>
      <h2 id={`${id}-title`} className="text-headline-small mb-4">
        {t(props.initial ? 'actionForm.editTitle' : 'actionForm.createTitle')}
      </h2>
      <ActionForm {...props} />
    </Modal>
  );
}

function ActionForm({
  initial,
  newType,
  date,
  withDate,
  atInspection,
  treatmentOnline = true,
  feedTypes,
  feedTypesStatus = 'success',
  treatmentProducts = [],
  treatmentProductsStatus = 'success',
  foreign = false,
  stockAccess = 'none',
  apiaryId,
  busy = false,
  error,
  saveDisabled = false,
  saveDescribedBy,
  saveReason,
  submitLabel,
  onSave,
  onClose,
}: ActionDialogProps) {
  const { t, i18n } = useTranslation();
  const own = useMemo(() => feedOptions(feedTypes, initial?.details), [feedTypes, initial]);
  const groups = useMemo(() => keeperProducts(treatmentProducts, foreign), [treatmentProducts, foreign]);
  const [start] = useState(() => defaults(initial, date, withDate, i18n.language, newType));
  const form = useForm<Values>({ resolver: zodResolver(schema), defaultValues: start });
  const network = useOnline();
  const offlineId = useId();
  const {
    register,
    watch,
    handleSubmit,
    formState: { errors },
  } = form;
  const type = watch('type');
  // Treatments at an inspection never wait in the offline queue.
  const treatmentOffline = treatmentOnline && type === 'TREATMENT' && !network;

  return (
    <form
      noValidate
      className="flex flex-col gap-4"
      onSubmit={(e) => {
        // The dialog may sit next to the form of an inspection: its submit stays here.
        e.stopPropagation();
        void handleSubmit((v) =>
          onSave(
            toInput(v, own, initial, { start, products: [...groups.builtin, ...groups.keeper] }),
            v.withDate ? toInstant(v.day, v.time) : undefined,
          ),
        )(e);
      }}
    >
      {!initial && (
        <Field label={t('actionForm.type')}>
          <select className={selectClass()} {...register('type')}>
            {EDITABLE_ACTION_TYPES.map((a) => (
              <option key={a} value={a}>
                {t(`actionType.${a}`)}
              </option>
            ))}
          </select>
        </Field>
      )}
      {withDate && (
        <div className="grid grid-cols-2 gap-3">
          <Field label={t('actionForm.date')} error={errors.day}>
            <Input type="date" required {...register('day')} />
          </Field>
          <Field label={t('actionForm.time')} error={errors.time}>
            <Input type="time" {...register('time')} />
          </Field>
        </div>
      )}
      {type === 'FEEDING' && <FeedingFields form={form} own={own} ownStatus={feedTypesStatus} />}
      {type === 'TREATMENT' && (
        <TreatmentFields
          form={form}
          builtin={groups.builtin}
          keeper={groups.keeper}
          foreign={foreign}
          stockAccess={stockAccess}
          apiaryId={apiaryId}
          status={treatmentProductsStatus}
          initial={initial?.details}
          withDate={withDate}
        />
      )}
      {type === 'FRAME' && <FrameFields form={form} atInspection={atInspection} />}
      {type === 'MAINTENANCE' && <MaintenanceFields form={form} />}
      {type === 'NOTE' && <NoteFields form={form} />}
      {type === 'STATUS_CHANGE' && <StatusChangeFields form={form} />}
      {type !== 'NOTE' && (
        <Field
          label={t(type === 'STATUS_CHANGE' ? 'actionForm.reason' : 'actionForm.notes')}
          error={errors.notes}
        >
          <Textarea rows={2} maxLength={MAX_NOTES} {...register('notes')} />
        </Field>
      )}
      <MutationError error={error} />
      {treatmentOffline ? (
        <p id={offlineId} className="text-body-small text-on-surface-variant">
          {t('actionForm.treatment.offline')}
        </p>
      ) : (
        saveReason
      )}
      <div className="flex flex-wrap justify-end gap-2">
        <Button type="button" variant="ghost" onClick={onClose}>
          {t('action.cancel')}
        </Button>
        {/* The label without network is long: it wraps on a phone. */}
        <Button
          type="submit"
          className="max-w-full whitespace-normal"
          disabled={busy || saveDisabled || treatmentOffline}
          aria-describedby={treatmentOffline ? offlineId : saveDescribedBy}
        >
          {submitLabel}
        </Button>
      </div>
    </form>
  );
}
