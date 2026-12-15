// After Stockkarte (fork of Hive-Pal, MIT, see modules/imkerei/NOTICE):
// apps/frontend/src/pages/inspection/components/inspection-form (index.tsx,
// schema.ts, observations.tsx, frame-counts.tsx, notes.tsx), create-inspection.tsx
// and edit-inspection.tsx. The fields and their modes are those of
// observations.tsx and frame-counts.tsx, as plain fields instead of sliders
// and counters; actions after actions.tsx with the dialog of
// components/action-form.tsx. Weather, weights, photos, audio and AI come
// later. The PATCH carries actions only when that section changed: then the
// whole list, the existing ones through toActionInput, so the module keeps
// them with their id and author.
import { zodResolver } from '@hookform/resolvers/zod';
import { Plus } from 'lucide-react';
import { type ReactNode, useEffect, useId, useMemo, useRef, useState } from 'react';
import { type FieldErrors, type UseFormRegister, useForm } from 'react-hook-form';
import { useTranslation } from 'react-i18next';
import { Link, Navigate, useLocation, useNavigate, useParams } from 'react-router';
import { Alert, AlertDescription } from '@vereinos/ui/components/alert';
import { z } from 'zod';
import { Button } from '@vereinos/ui/components/button';
import { Input } from '@vereinos/ui/components/input';
import { Textarea } from '@vereinos/ui/components/textarea';
import {
  useApiary,
  useFeedTypes,
  useFormHive,
  useInspection,
  useInspections,
  useLocalInspections,
  useQueuedCreate,
  useReplaceCreate,
  useSubmit,
  useTreatmentProducts,
} from '@/api/hooks';
import { ActionDialog } from '@/components/action-form';
import { ActionButtons, ActionItem } from '@/components/action-list';
import { Field, selectClass } from '@/components/field';
import { useOfflineReason } from '@/components/offline-reason';
import { PageHeader } from '@/components/page';
import { QueenHint, useKnownActiveQueen } from '@/components/queen';
import { ErrorView, ForbiddenPage, Loading, MutationError, statusOf } from '@/components/states';
import { formatDate, formatDateTime, localDay, localTime, toInstant } from '@/lib/format';
import { actionSummary, hasNewTreatment, isEditable, toActionInput } from '@/lib/actions';
import { createdInspection, inspectionOf, isCreateOf, type LocalInspection } from '@/lib/insp-local';
import { hasExtra } from '@/lib/offline';
import { type CarriedField, carriedObservations, lastCompleted } from '@/lib/prefill';
import { useOnline } from '@/lib/online';
import { isPlanStep, planOf } from '@/lib/plan-local';
import { isDeleteOf, refreshQueue, useOwnEntries } from '@/lib/queue';
import { discard } from '@/lib/sync';
import { createInspectionCommand, isEdit, planRecordCommand, type Saved, updateInspectionCommand } from '@/lib/save';
import { stockAccessOf, type StockAccess, usePermissions } from '@/lib/permissions';
import type { HiveDetailState } from '@/pages/hive-detail';
import type { InspectionDetailState } from '@/pages/inspection-detail';
import {
  type ActionInput,
  ADDITIONAL_OBSERVATIONS,
  BROOD_PATTERNS,
  FLAGS,
  FRAME_COUNTS,
  type Hive,
  type Inspection,
  type InspectionInput,
  INSPECTION_STATUSES,
  type InspectionType,
  MAX_INSPECTION_ACTIONS,
  type Observations,
  RATINGS,
  REMINDER_OBSERVATIONS,
} from '@/types';

const NUMBERS = [...RATINGS, 'queenCells', 'totalFrames', ...FRAME_COUNTS] as const;
const OPEN = new Set(['SCHEDULED', 'OVERDUE']);
type NumberField = (typeof NUMBERS)[number];
type Flag = (typeof FLAGS)[number];

/** A whole number from 0 to max, or empty (not observed). */
const whole = (max: number) =>
  z.string().refine((v) => v === '' || (/^\d+$/.test(v) && Number(v) <= max), max === 10 ? 'validation.rating' : 'validation.count');

/** Yes, no, or empty (not observed). */
const flag = () => z.enum(['', 'yes', 'no']);

// Limits of the server (internal/api/inspections.go): the ratings are a
// scale to 10, the rest counts to 1000; strength is a rating only in the
// subjective mode.
function schemaFor(mode: InspectionType) {
  const numbers = Object.fromEntries(
    NUMBERS.map((n) => [n, whole(RATINGS.includes(n as never) && (n !== 'strength' || mode === 'subjective') ? 10 : 1000)]),
  ) as Record<NumberField, ReturnType<typeof whole>>;
  const flags = Object.fromEntries(FLAGS.map((f) => [f, flag()])) as Record<Flag, ReturnType<typeof flag>>;
  return z.object({
    day: z.string().regex(/^\d{4}-\d{2}-\d{2}$/, 'validation.date'),
    time: z.string().refine((v) => v === '' || /^\d{2}:\d{2}$/.test(v), 'validation.time'),
    status: z.enum(INSPECTION_STATUSES),
    notes: z.string().max(10000, 'validation.tooLong'),
    ...numbers,
    ...flags,
    broodPattern: z.enum(['', ...BROOD_PATTERNS]),
    additionalObservations: z.array(z.enum(ADDITIONAL_OBSERVATIONS)),
    reminderObservations: z.array(z.enum(REMINDER_OBSERVATIONS)),
  });
}

type Values = z.infer<ReturnType<typeof schemaFor>>;

const flagValue = (b: boolean | null | undefined): '' | 'yes' | 'no' => (b == null ? '' : b ? 'yes' : 'no');

/**
 * Recording a planned inspection: completed, today, now, the notes and
 * actions of the plan, and the carried fields of the last inspection
 * (lib/prefill.ts) from when that took place. A new inspection starts
 * with the same carried fields.
 */
export interface RecordPrefill {
  carried?: Partial<Observations>;
  from?: string;
}

/** The carried fields the mode shows: a value the form hides would be sent unseen. */
const SHOWN_CARRIED: Record<InspectionType, readonly CarriedField[]> = {
  subjective: ['strength', 'honeyStores', 'pollenStores'],
  data_driven: ['totalFrames', 'strength', 'honeyFrames', 'pollenFrames'],
};

/** The carried fields with a value that the mode shows. */
function shownCarried(mode: InspectionType, record: RecordPrefill | undefined): CarriedField[] {
  const c = record?.carried;
  return c && record.from ? SHOWN_CARRIED[mode].filter((k) => c[k] != null) : [];
}

function defaults(initial: Inspection | undefined, now = new Date(), carried: readonly CarriedField[] = [], record?: RecordPrefill): Values {
  const o = { ...initial?.observations, ...Object.fromEntries(carried.map((k) => [k, record?.carried?.[k]])) } as Partial<Observations>;
  const iso = record ? now.toISOString() : (initial?.date ?? now.toISOString());
  return {
    day: localDay(iso),
    time: initial?.isAllDay && !record ? '' : localTime(iso),
    status: record ? 'COMPLETED' : (initial?.status ?? 'COMPLETED'),
    notes: initial?.notes ?? '',
    ...(Object.fromEntries(NUMBERS.map((n) => [n, o?.[n] == null ? '' : String(o[n])])) as Record<NumberField, string>),
    ...(Object.fromEntries(FLAGS.map((f) => [f, flagValue(o?.[f])])) as Record<Flag, '' | 'yes' | 'no'>),
    broodPattern: o?.broodPattern ?? '',
    additionalObservations: o?.additionalObservations ?? [],
    reminderObservations: o?.reminderObservations ?? [],
  };
}

/** Every observation, also those the mode hides: a change keeps them. */
function toInput(v: Values): Omit<InspectionInput, 'hiveId'> {
  const observations = {
    ...Object.fromEntries(NUMBERS.map((n) => [n, v[n] === '' ? null : Number(v[n])])),
    ...Object.fromEntries(FLAGS.map((f) => [f, v[f] === '' ? null : v[f] === 'yes'])),
    broodPattern: v.broodPattern === '' ? null : v.broodPattern,
    additionalObservations: v.additionalObservations,
    reminderObservations: v.reminderObservations,
  } as Observations;
  return {
    date: toInstant(v.day, v.time),
    isAllDay: v.time === '',
    status: v.status,
    notes: v.notes,
    observations,
  };
}

function NumberInput({
  name,
  label,
  hint,
  carried,
  max,
  register,
  errors,
}: {
  name: NumberField;
  label: string;
  hint?: string;
  /** Marks a carried value; where it comes from says the note above the form. */
  carried?: string;
  max: number;
  register: UseFormRegister<Values>;
  errors: FieldErrors<Values>;
}) {
  return (
    <Field label={label} hint={[carried, hint].filter(Boolean).join(' ') || undefined} error={errors[name]}>
      <Input type="number" inputMode="numeric" min={0} max={max} step={1} {...register(name)} />
    </Field>
  );
}

function FlagSelect({ name, label, hint, register }: { name: Flag; label: string; hint?: string; register: UseFormRegister<Values> }) {
  const { t } = useTranslation();
  return (
    <Field label={label} hint={hint}>
      <select className={selectClass()} {...register(name)}>
        <option value="">{t('observation.notRecorded')}</option>
        <option value="yes">{t('observation.yes')}</option>
        <option value="no">{t('observation.no')}</option>
      </select>
    </Field>
  );
}

function Checkboxes({
  name,
  legend,
  options,
  register,
}: {
  name: 'additionalObservations' | 'reminderObservations';
  legend: string;
  options: readonly string[];
  register: UseFormRegister<Values>;
}) {
  const { t } = useTranslation();
  const prefix = name === 'additionalObservations' ? 'additional' : 'reminder';
  return (
    <fieldset className="flex flex-col gap-2">
      <legend className="text-title-small mb-2">{legend}</legend>
      <div className="medium:grid-cols-2 grid gap-1">
        {options.map((o) => (
          <label key={o} className="text-body-large flex min-h-12 items-center gap-3">
            <input type="checkbox" value={o} className="accent-primary size-5" {...register(name)} />
            {t(`observation.${prefix}.${o}`)}
          </label>
        ))}
      </div>
    </fieldset>
  );
}

interface Item {
  key: string;
  input: ActionInput;
}

/** The actions of the inspection, kept in the form until it is saved; changed says whether the PATCH sends them. */
function useActionItems(initial: Inspection | undefined) {
  const next = useRef(0);
  const [start] = useState<Item[]>(() => (initial?.actions ?? []).map((a) => ({ key: a.id, input: toActionInput(a) })));
  const [items, setItems] = useState<Item[]>(start);
  const [before] = useState(() => new Map(start.map((i) => [i.key, i.input])));
  const [changed, setChanged] = useState(false);
  const update = (f: (list: Item[]) => Item[]) => {
    setItems(f);
    setChanged(true);
  };
  return {
    items,
    changed,
    /** A new or changed treatment: it needs the network, the offline queue does not take it. */
    newTreatment: hasNewTreatment(items, before),
    add: (input: ActionInput) => update((l) => [...l, { key: `new-${next.current++}`, input }]),
    replace: (key: string, input: ActionInput) => update((l) => l.map((i) => (i.key === key ? { key, input } : i))),
    remove: (key: string) => update((l) => l.filter((i) => i.key !== key)),
  };
}

function ActionsSection({
  items,
  onAdd,
  onEdit,
  onRemove,
}: {
  items: Item[];
  onAdd: () => void;
  onEdit: (key: string) => void;
  onRemove: (key: string) => void;
}) {
  const { t, i18n } = useTranslation();
  const full = items.length >= MAX_INSPECTION_ACTIONS;
  return (
    <section className="bg-surface-container-low flex flex-col gap-4 rounded-large p-4" aria-labelledby="actions-title">
      <h2 id="actions-title" className="text-title-medium">
        {t('actionList.title')}
      </h2>
      {items.length === 0 ? (
        <p className="text-body-medium text-on-surface-variant">{t('actionList.formEmpty')}</p>
      ) : (
        <ul className="flex flex-col gap-2">
          {items.map(({ key, input }) => {
            const action = { id: key, date: '', ...input };
            const summary = actionSummary(action, t, i18n.language);
            const kind = t([`actionType.${input.type}`, 'actionType.OTHER']);
            return (
              <ActionItem
                key={key}
                action={action}
                actions={
                  isEditable(input.type) && (
                    <ActionButtons
                      label={summary ? `${kind} ${summary}` : kind}
                      onEdit={() => onEdit(key)}
                      onDelete={() => onRemove(key)}
                    />
                  )
                }
              />
            );
          })}
        </ul>
      )}
      <div className="flex flex-col gap-1">
        <Button
          type="button"
          variant="outline"
          className="self-start"
          onClick={onAdd}
          disabled={full}
          aria-describedby={full ? 'actions-full' : undefined}
        >
          <Plus aria-hidden="true" />
          {t('actionList.add')}
        </Button>
        {full && (
          <p id="actions-full" className="text-body-small text-on-surface-variant">
            {t('actionList.full', { max: MAX_INSPECTION_ACTIONS })}
          </p>
        )}
      </div>
    </section>
  );
}

/**
 * The full form of an inspection. Without onCancel there is no "Abbrechen";
 * more buttons go next to the submit button, with the reason of the form
 * when they need the network. onDirtyChange hears whether anything differs
 * from the start (fields or actions).
 */
export function InspectionForm({
  hive,
  initial,
  submitLabel,
  busy,
  onSubmit,
  onCancel,
  onDirtyChange,
  more,
  queue = false,
  prefill,
  foreign = false,
  stockAccess = 'none',
  record,
  startAction,
}: {
  hive: Hive;
  initial?: Inspection;
  /** Recording a plan (initial) or a new inspection: the form starts as RecordPrefill says. */
  record?: RecordPrefill;
  /** A new inspection that starts from this one ("Neu erfassen"): its actions go with the POST. */
  prefill?: Inspection;
  submitLabel: string;
  busy: boolean;
  onSubmit: (input: Omit<InspectionInput, 'hiveId'>) => void;
  onCancel?: () => void;
  onDirtyChange?: (dirty: boolean) => void;
  more?: (offline: { online: boolean; describedBy: string | undefined }) => ReactNode;
  /** Saving goes into the offline queue without network (the batch inspection). */
  queue?: boolean;
  /** The apiary is someone else's: the treatment products are its keeper's. */
  foreign?: boolean;
  /** Which stock the lot of a treatment offers (lib/permissions stockAccessOf). */
  stockAccess?: StockAccess;
  /** The form opens with the dialog of a new action of this kind ("Behandlung eintragen"). */
  startAction?: 'TREATMENT';
}) {
  const { t, i18n } = useTranslation();
  const offline = useOfflineReason({ queue });
  const feedTypes = useFeedTypes(hive.apiaryId);
  const start = initial ?? prefill;
  const actions = useActionItems(start);
  const [editing, setEditing] = useState<{ key?: string; type?: 'TREATMENT' } | null>(() => (startAction ? { type: startAction } : null));
  // Loaded when the dialog opens: most inspections record no treatment.
  const products = useTreatmentProducts(editing !== null ? hive.apiaryId : undefined);
  const network = useOnline();
  const treatmentOffline = !network && actions.newTreatment;
  const treatmentId = useId();
  const mode = hive.inspectionType;
  const activeQueen = useKnownActiveQueen(hive);
  const schema = useMemo(() => schemaFor(mode), [mode]);
  // Read once: the form keeps its start while the list of inspections loads anew.
  const [carried] = useState(() => shownCarried(mode, record));
  const [cleared, setCleared] = useState(false);
  const {
    register,
    handleSubmit,
    setValue,
    formState: { errors, isDirty },
  } = useForm<Values>({ resolver: zodResolver(schema), defaultValues: defaults(start, new Date(), carried, record) });
  const from = record?.from ? formatDate(record.from, i18n.language) : '';
  const carriedHint = (n: NumberField) => (!cleared && carried.includes(n as CarriedField) ? t('inspection.record.carriedField') : undefined);
  const clearCarried = () => {
    for (const k of carried) setValue(k, '', { shouldDirty: true });
    setCleared(true);
  };
  const dirty = isDirty || actions.changed;
  useEffect(() => onDirtyChange?.(dirty), [dirty, onDirtyChange]);
  const subjective = mode === 'subjective';
  const statuses = INSPECTION_STATUSES.filter((s) => s !== 'OVERDUE' || start?.status === 'OVERDUE');
  const section = 'bg-surface-container-low flex flex-col gap-4 rounded-large p-4';

  const editingItem = actions.items.find((i) => i.key === editing?.key);
  // New: the actions go with the POST. Changed: the PATCH sends them all; else no key, so all stay.
  const send = initial ? actions.changed : actions.items.length > 0;
  const submit = (v: Values) => {
    const input = toInput(v);
    onSubmit(send ? { ...input, actions: actions.items.map((i) => i.input) } : input);
  };

  return (
    <>
    <form noValidate onSubmit={handleSubmit(submit)} className="flex flex-col gap-4">
      {carried.length > 0 && (
        <>
          {!cleared && (
            <Alert>
              <AlertDescription className="flex flex-col items-start gap-2">
                <span>
                  {t('inspection.record.carried', {
                    date: from,
                    fields: carried.map((k) => t(`inspection.record.field.${k}`)).join(', '),
                  })}
                </span>
                <Button type="button" variant="outline" onClick={clearCarried}>
                  {t('inspection.record.clear')}
                </Button>
              </AlertDescription>
            </Alert>
          )}
          <p role="status" className="text-body-medium empty:hidden">
            {cleared ? t('inspection.record.cleared') : ''}
          </p>
        </>
      )}
      <section className={section} aria-labelledby="when-title">
        <h2 id="when-title" className="text-title-medium">
          {t('inspection.when')}
        </h2>
        <div className="medium:grid-cols-3 grid gap-4">
          <Field label={t('inspection.field.date')} error={errors.day}>
            <Input type="date" required {...register('day')} />
          </Field>
          <Field label={t('inspection.field.time')} hint={t('inspection.field.timeHint')} error={errors.time}>
            <Input type="time" {...register('time')} />
          </Field>
          <Field label={t('inspection.field.status')}>
            <select className={selectClass()} {...register('status')}>
              {statuses.map((s) => (
                <option key={s} value={s}>
                  {t(`inspectionStatus.${s}`)}
                </option>
              ))}
            </select>
          </Field>
        </div>
      </section>

      <section className={section} aria-labelledby="observations-title">
        <h2 id="observations-title" className="text-title-medium">
          {t('observation.title')}
        </h2>
        <p className="text-body-medium text-on-surface-variant">{t(`inspection.modeHint.${mode}`)}</p>
        <div className="medium:grid-cols-2 grid gap-4">
          <div className="flex flex-col gap-1">
            <FlagSelect name="queenSeen" label={t('observation.queenSeen')} register={register} />
            <QueenHint queen={activeQueen} />
          </div>
          <NumberInput
            name="strength"
            label={t('observation.strength')}
            hint={t(subjective ? 'observation.ratingHint' : 'observation.strengthCountHint')}
            carried={carriedHint('strength')}
            max={subjective ? 10 : 1000}
            register={register}
            errors={errors}
          />
          {subjective &&
            (['cappedBrood', 'uncappedBrood', 'honeyStores', 'pollenStores'] as const).map((n) => (
              <NumberInput
                key={n}
                name={n}
                label={t(`observation.${n}`)}
                hint={t('observation.ratingHint')}
                carried={carriedHint(n)}
                max={10}
                register={register}
                errors={errors}
              />
            ))}
          <Field label={t('observation.broodPattern')}>
            <select className={selectClass()} {...register('broodPattern')}>
              <option value="">{t('observation.notRecorded')}</option>
              {BROOD_PATTERNS.map((p) => (
                <option key={p} value={p}>
                  {t(`observation.broodPatterns.${p}`)}
                </option>
              ))}
            </select>
          </Field>
          <NumberInput name="queenCells" label={t('observation.queenCells')} max={1000} register={register} errors={errors} />
          <FlagSelect
            name="swarmCells"
            label={t('observation.swarmCells')}
            hint={t('observation.swarmCellsHint')}
            register={register}
          />
          <FlagSelect
            name="supersedureCells"
            label={t('observation.supersedureCells')}
            hint={t('observation.supersedureCellsHint')}
            register={register}
          />
        </div>
      </section>

      {!subjective && (
        <section className={section} aria-labelledby="frames-title">
          <h2 id="frames-title" className="text-title-medium">
            {t('observation.frameCounts')}
          </h2>
          <div className="medium:grid-cols-3 grid grid-cols-2 gap-4">
            <NumberInput
              name="totalFrames"
              label={t('observation.totalFrames')}
              carried={carriedHint('totalFrames')}
              max={1000}
              register={register}
              errors={errors}
            />
            {FRAME_COUNTS.map((n) => (
              <NumberInput key={n} name={n} label={t(`observation.${n}`)} carried={carriedHint(n)} max={1000} register={register} errors={errors} />
            ))}
          </div>
        </section>
      )}

      <section className={section} aria-label={t('observation.more')}>
        <Checkboxes
          name="additionalObservations"
          legend={t('observation.additionalTitle')}
          options={ADDITIONAL_OBSERVATIONS}
          register={register}
        />
        <Checkboxes
          name="reminderObservations"
          legend={t('observation.reminderTitle')}
          options={REMINDER_OBSERVATIONS}
          register={register}
        />
      </section>

      <ActionsSection
        items={actions.items}
        onAdd={() => setEditing({})}
        onEdit={(key) => setEditing({ key })}
        onRemove={actions.remove}
      />

      <Field label={t('inspection.field.notes')} error={errors.notes}>
        <Textarea rows={5} {...register('notes')} />
      </Field>

      {offline.reason}
      {treatmentOffline && (
        <p id={treatmentId} className="text-body-small text-on-surface-variant">
          {t('actionForm.treatment.offline')}
        </p>
      )}
      <div className="flex flex-wrap gap-2">
        <Button
          type="submit"
          disabled={busy || !offline.online || treatmentOffline}
          aria-describedby={treatmentOffline ? treatmentId : offline.describedBy}
        >
          {submitLabel}
        </Button>
        {onCancel && (
          <Button type="button" variant="outline" onClick={onCancel}>
            {t('action.cancel')}
          </Button>
        )}
        {more?.(offline)}
      </div>
    </form>
    <ActionDialog
      key={editingItem?.key ?? 'new'}
      open={editing !== null}
      initial={editingItem?.input}
      newType={editing?.type}
      withDate={false}
      atInspection
      feedTypes={feedTypes.data ?? []}
      feedTypesStatus={feedTypes.status}
      treatmentProducts={products.data ?? []}
      treatmentProductsStatus={products.status}
      foreign={foreign}
      stockAccess={stockAccess}
      apiaryId={hive.apiaryId}
      submitLabel={t('actionForm.apply')}
      onClose={() => setEditing(null)}
      onSave={(input) => {
        if (editingItem) actions.replace(editingItem.key, input);
        else actions.add(input);
        setEditing(null);
      }}
    />
    </>
  );
}

/**
 * The carried fields (lib/prefill.ts) of the last completed inspection of
 * the hive other than excludeId: from the module, without network (or
 * answer) from the device. undefined while loading or without hiveId.
 * Read once, as the form starts once: then the list is no longer
 * watched, so saving does not load it anew and the page of the hive
 * without network still asks the module (and falls back to the device).
 */
function useCarried(hiveId: string | undefined, excludeId: string): RecordPrefill | undefined {
  // Per hive: the same page may go on to another hive without unmounting.
  const kept = useRef<{ hiveId: string; prefill: RecordPrefill } | undefined>(undefined);
  if (kept.current && kept.current.hiveId !== hiveId) kept.current = undefined;
  const id = kept.current ? undefined : hiveId;
  const network = useOnline();
  const history = useInspections(network ? id : undefined);
  const fromDevice = !network || history.isError;
  const localHistory = useLocalInspections(id, fromDevice);
  const list = fromDevice ? localHistory : history;
  if (!kept.current && id && !list.isPending) {
    const last = lastCompleted((list.data ?? []).filter((i) => !i.deleting), excludeId);
    kept.current = { hiveId: id, prefill: last ? { carried: carriedObservations(last), from: last.date } : {} };
  }
  return kept.current?.prefill;
}

/**
 * Router state of the create form: from "Neu erfassen" in /queue the
 * refused inspection.create it starts from; from "Behandlung eintragen"
 * the kind of the action whose dialog opens first.
 */
export interface InspectionCreateState {
  from?: string;
  action?: 'TREATMENT';
}

/** What a body carries that the form has no field for, kept for the new inspection. */
const WEATHER = ['temperature', 'weatherConditions'] as const;

/**
 * "Neue Durchsicht": starts with the carried fields of the last completed
 * inspection of the hive (as recording a plan does), or from "Neu
 * erfassen" in /queue with the refused one instead.
 */
export function InspectionCreatePage() {
  const { t } = useTranslation();
  const { hiveId = '' } = useParams();
  const navigate = useNavigate();
  const location = useLocation();
  // Without network a minimal hive from the snapshot: enough for the form.
  const hive = useFormHive(hiveId);
  const apiary = useApiary(hive.data?.apiaryId);
  const save = useSubmit();
  const { editHives } = usePermissions();
  const from = (location.state as InspectionCreateState | null)?.from;
  // Read once: the dialog opens when the form first shows, not again later. Any other value is ignored.
  const [startAction] = useState<InspectionCreateState['action']>(() =>
    (location.state as InspectionCreateState | null)?.action === 'TREATMENT' ? 'TREATMENT' : undefined,
  );
  const source = useQueuedCreate(from);
  // From the queue the refused inspection is the start, else the last one of the hive.
  const record = useCarried(from === undefined ? hiveId : undefined, '');

  if (source.isLoading) return <Loading />;
  if (hive.isPending) return <Loading />;
  if (hive.isError) return <ErrorView error={hive.error} retry={() => void hive.refetch()} />;
  if (apiary.isPending) return <Loading />;
  if (apiary.isError) return <ErrorView error={apiary.error} retry={() => void apiary.refetch()} />;
  const h = hive.data;
  const a = apiary.data;
  if (!editHives(a.role)) return <ForbiddenPage />;
  const prefill = source.data && source.data.body.hiveId === h.id ? source.data : undefined;
  const carried = prefill ? Object.fromEntries(WEATHER.filter((k) => prefill.body[k] != null).map((k) => [k, prefill.body[k]])) : {};
  if (from === undefined && !record) return <Loading />;
  return (
    <>
      <PageHeader
        title={t('inspection.createTitle')}
        crumbs={[
          { label: a.name, to: `/apiaries/${a.id}` },
          { label: h.name, to: `/hives/${h.id}` },
          { label: t('inspection.createTitle') },
        ]}
      />
      {prefill && <p className="text-body-medium text-on-surface-variant">{t('inspection.prefilled')}</p>}
      <MutationError error={save.error} saving />
      <InspectionForm
        hive={h}
        prefill={prefill ? createdInspection(prefill) : undefined}
        record={record}
        foreign={a.role !== 'OWNER'}
        stockAccess={stockAccessOf(a.role)}
        startAction={startAction}
        submitLabel={t('action.save')}
        busy={save.isPending}
        onSubmit={(input) => {
          // The ID comes with the command: trying again after a lost answer stores it once.
          const body = { ...carried, ...input, hiveId: h.id };
          // Without network (or an answer) it waits in the offline queue; the hive is its group.
          save.send(
            'create',
            body,
            () => createInspectionCommand(body),
            {
              onSuccess: async (r) => {
                // The new one is saved: the refused one goes (discard leaves another account's as it is).
                if (prefill) await discard(prefill.id).catch(() => undefined);
                return r.queued
                  ? navigate(`/hives/${h.id}`, { state: { queuedInspection: true } satisfies HiveDetailState })
                  : navigate(`/inspections/${r.id}`);
              },
            },
            { hiveId: h.id, hiveName: h.name, apiaryName: a.name },
          );
        }}
        onCancel={() => navigate(`/hives/${h.id}`)}
        queue
      />
    </>
  );
}

/**
 * Without network the inspection, the hive and the apiary come from the
 * device; saving then puts the edit into the offline queue (a second one
 * replaces it). It always sends ifUpdatedAt, so a change made meanwhile
 * elsewhere is not overwritten (409). While the module refused a waiting
 * edit of it, the form is locked until that is settled in the queue. A new
 * inspection whose inspection.create waits is saved into that entry, never
 * as a PATCH (the module does not know it yet); refused, it locks the form
 * the same way. A planned inspection from the device (2g-ii-c-ii-b-ii) is
 * recorded as plan.record with ifOpen, in the group of its hive after its
 * plan.* entries; only while the form holds all of it (recordable), and
 * locked while the module refused an entry of the plan.
 *
 * mode record (/inspections/:id/record, "Durchsicht erfassen" of a plan):
 * the form starts completed, today, with the carried fields of the last
 * completed inspection of the hive (lib/prefill.ts) unless the plan has
 * observations of its own; saved, the page of the hive suggests the next
 * one (planNext). An inspection that is not open (any more) goes to /edit.
 */
export function InspectionEditPage({ mode = 'edit' }: { mode?: 'edit' | 'record' }) {
  const { t, i18n } = useTranslation();
  const { id = '' } = useParams();
  const navigate = useNavigate();
  const inspection = useInspection(id);
  const record = mode === 'record';
  const carried = useCarried(record ? inspection.data?.hiveId : undefined, id);
  // Decided once: after saving, the inspection is completed while the page still shows.
  const openAtStart = useRef<boolean | null>(null);
  const hive = useFormHive(inspection.data?.hiveId);
  const apiary = useApiary(hive.data?.apiaryId);
  const save = useSubmit();
  const replace = useReplaceCreate();
  const { editHives } = usePermissions();
  // Another person's entries lock nothing.
  const entries = useOwnEntries();
  // Sent meanwhile: the form starts again from the inspection as the module has it.
  const [gone, setGone] = useState(false);
  // The entries on the device turned out to be another account's: nothing was saved.
  const [foreign, setForeign] = useState(false);

  for (const q of [inspection, hive, apiary]) {
    if (q.isPending) return <Loading />;
    if (q.isError) return <ErrorView error={q.error} retry={() => void q.refetch()} />;
  }
  const ins = inspection.data!;
  const h = hive.data!;
  const a = apiary.data!;
  if (!editHives(a.role)) return <ForbiddenPage />;
  if (record && openAtStart.current === null) openAtStart.current = OPEN.has(ins.status);
  if (record && !openAtStart.current) return <Navigate to={`/inspections/${encodeURIComponent(ins.id)}/edit`} replace />;
  if (record && !carried) return <Loading />;
  const prefill: RecordPrefill | undefined = record ? (hasExtra({ observations: ins.observations }) ? {} : carried) : undefined;
  const title = t(record ? 'inspection.recordTitle' : 'inspection.editTitle');
  const when = formatDateTime(ins.date, i18n.language, ins.isAllDay);
  const local = ins as Partial<LocalInspection>;
  const unsent = local.unsent === true;
  const planned = local.planned === true;
  const lockedNew = entries.some((e) => isCreateOf(e, ins.id) && e.state === 'conflict');
  const lockedPlan = planned && entries.some((e) => isPlanStep(e) && e.state === 'conflict' && planOf(e) === ins.id);
  // A waiting delete (2g-ii-c-ii-b-iii): an edit after it would only fail; "Nicht löschen" is on the page of the inspection.
  const lockedDelete = entries.some((e) => isDeleteOf(e, ins.id));
  const locked = lockedNew || lockedPlan || lockedDelete || entries.some((e) => isEdit(e) && e.state === 'conflict' && inspectionOf(e.path) === ins.id);
  // Observations or actions of the plan are not on the device: the form would replace them.
  const notRecordable = planned && !locked && local.recordable !== true;
  const label = { hiveName: h.name, apiaryName: a.name };
  // Recorded: to the hive, which suggests the next one after the day recorded.
  const recorded = (r: Saved, input: Omit<InspectionInput, 'hiveId'>) =>
    navigate(`/hives/${h.id}`, {
      state: {
        ...(r.queued ? { queuedInspection: true } : {}),
        planNext: { day: localDay(input.date ?? ins.date), recorded: ins.id },
      } satisfies HiveDetailState,
    });
  const saveUnsent = (input: Omit<InspectionInput, 'hiveId'>) => {
    // The body replaces the waiting one whole: unchanged actions and the weather of the round stay.
    const body = {
      ...(ins.temperature == null ? {} : { temperature: ins.temperature }),
      ...(ins.weatherConditions == null ? {} : { weatherConditions: ins.weatherConditions }),
      ...input,
      actions: input.actions ?? ins.actions.map(toActionInput),
    };
    replace.mutate(
      { id: ins.id, body, label },
      {
        onSuccess: (outcome) => {
          if (outcome === 'replaced') {
            void navigate(`/inspections/${ins.id}`, { state: { queuedEdit: true } satisfies InspectionDetailState });
            return;
          }
          if (outcome === 'gone') setGone(true);
          if (outcome === 'foreign') setForeign(true);
          void refreshQueue();
        },
      },
    );
  };
  return (
    <>
      <PageHeader
        title={title}
        crumbs={[
          { label: a.name, to: `/apiaries/${a.id}` },
          { label: h.name, to: `/hives/${h.id}` },
          { label: when, to: `/inspections/${ins.id}` },
          { label: title },
        ]}
      />
      {locked || foreign ? (
        <Alert>
          <AlertDescription className="flex flex-col items-start gap-2">
            <span>
              {t(
                foreign
                  ? 'inspection.offline.foreign'
                  : lockedDelete
                    ? 'inspection.offline.lockedDelete'
                    : lockedNew
                    ? 'inspection.offline.lockedNew'
                    : lockedPlan
                      ? 'inspection.offline.lockedPlan'
                      : 'inspection.offline.locked',
              )}
            </span>
            <Link to="/queue" className="text-primary inline-flex min-h-12 items-center underline underline-offset-4">
              {t('inspection.offline.toQueue')}
            </Link>
            {/* A new one of another account's entries is not there for this account, a plan has no page without network: their hive is. */}
            <Link
              to={(foreign && unsent) || planned ? `/hives/${h.id}` : `/inspections/${ins.id}`}
              className="text-primary inline-flex min-h-12 items-center underline underline-offset-4"
            >
              {t((foreign && unsent) || planned ? 'inspection.offline.backToHive' : 'inspection.offline.backToInspection')}
            </Link>
          </AlertDescription>
        </Alert>
      ) : notRecordable ? (
        <Alert>
          <AlertDescription className="flex flex-col items-start gap-2">
            <span>{t('inspection.offline.notRecordable')}</span>
            <Link to={`/hives/${h.id}`} className="text-primary inline-flex min-h-12 items-center underline underline-offset-4">
              {t('inspection.offline.backToHive')}
            </Link>
          </AlertDescription>
        </Alert>
      ) : gone && unsent ? (
        // The answer of the module is on its way; the old input is not kept.
        <Loading />
      ) : (
        <>
          <p role="status" className="text-body-large">
            {gone ? t('inspection.offline.gone') : ''}
          </p>
          {/* 409 is the precondition here: someone changed the inspection meanwhile. */}
          <MutationError error={save.error} saving={statusOf(save.error) !== 409} />
          <MutationError error={replace.error} saving />
          <InspectionForm
            key={gone ? 'gone' : 'first'}
            hive={h}
            initial={ins}
            record={prefill}
            foreign={a.role !== 'OWNER'}
            stockAccess={stockAccessOf(a.role)}
            submitLabel={t('action.save')}
            busy={save.isPending || replace.isPending}
            onSubmit={(input) =>
              unsent
                ? saveUnsent(input)
                : planned
                  ? save.send(
                      ins.id,
                      input,
                      // updatedAt is left out while a move or create of the plan waits (lib/insp-local.ts).
                      () => planRecordCommand(ins.id, input, ins.updatedAt),
                      {
                        onSuccess: (r) =>
                          record
                            ? recorded(r, input)
                            : r.queued
                              ? navigate(`/hives/${h.id}`, { state: { queuedInspection: true } satisfies HiveDetailState })
                              : navigate(`/inspections/${ins.id}`),
                      },
                      // The hive is the group, as for the plan.* entries it follows.
                      { ...label, hiveId: h.id, apiaryId: h.apiaryId },
                    )
                  : save.send(
                    ins.id,
                    input,
                    // Recording: completed or cancelled elsewhere meanwhile is a 409, never overwritten.
                    () => updateInspectionCommand(ins.id, input, ins.updatedAt, record ? { ifOpen: true } : {}),
                    {
                      onSuccess: (r) =>
                        record
                          ? recorded(r, input)
                          : navigate(`/inspections/${ins.id}`, r.queued ? { state: { queuedEdit: true } satisfies InspectionDetailState } : undefined),
                    },
                    // The edits of one inspection are a group of their own: a new one waits behind them.
                    { ...label, hiveId: h.id, group: `edit:${ins.id}` },
                  )
            }
            onCancel={() => navigate(planned ? `/hives/${h.id}` : `/inspections/${ins.id}`)}
            queue
          />
        </>
      )}
    </>
  );
}
