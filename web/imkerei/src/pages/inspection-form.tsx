// After Stockkarte (fork of Hive-Pal, MIT, see modules/imkerei/NOTICE):
// apps/frontend/src/pages/inspection/components/inspection-form (index.tsx,
// schema.ts, observations.tsx, frame-counts.tsx, notes.tsx), create-inspection.tsx
// and edit-inspection.tsx. The fields and their modes are those of
// observations.tsx and frame-counts.tsx, as plain fields instead of sliders
// and counters; actions, weather, weights, photos, audio and AI come later.
// The PATCH never carries actions, so the existing ones stay.
import { zodResolver } from '@hookform/resolvers/zod';
import { useMemo } from 'react';
import { type FieldErrors, type UseFormRegister, useForm } from 'react-hook-form';
import { useTranslation } from 'react-i18next';
import { useNavigate, useParams } from 'react-router';
import { z } from 'zod';
import { Button } from '@vereinos/ui/components/button';
import { Input } from '@vereinos/ui/components/input';
import { Textarea } from '@vereinos/ui/components/textarea';
import { useApiary, useCreateInspection, useHive, useInspection, useUpdateInspection } from '@/api/hooks';
import { Field, selectClass } from '@/components/field';
import { PageHeader } from '@/components/page';
import { ErrorView, ForbiddenPage, Loading, MutationError } from '@/components/states';
import { formatDateTime, localDay, localTime, toInstant } from '@/lib/format';
import { useOnline } from '@/lib/online';
import { usePermissions } from '@/lib/permissions';
import {
  ADDITIONAL_OBSERVATIONS,
  BROOD_PATTERNS,
  FLAGS,
  FRAME_COUNTS,
  type Hive,
  type Inspection,
  type InspectionInput,
  INSPECTION_STATUSES,
  type InspectionType,
  type Observations,
  RATINGS,
  REMINDER_OBSERVATIONS,
} from '@/types';

const NUMBERS = [...RATINGS, 'queenCells', 'totalFrames', ...FRAME_COUNTS] as const;
type NumberField = (typeof NUMBERS)[number];
type Flag = (typeof FLAGS)[number];

/** A whole number from 0 to max, or empty (not observed). */
const whole = (max: number) =>
  z.string().refine((v) => v === '' || (/^\d+$/.test(v) && Number(v) <= max), max === 10 ? 'validation.rating' : 'validation.count');

// Limits of the server (internal/api/inspections.go): the ratings are a
// scale to 10, the rest counts to 1000; strength is a rating only in the
// subjective mode.
function schemaFor(mode: InspectionType) {
  const numbers = Object.fromEntries(
    NUMBERS.map((n) => [n, whole(RATINGS.includes(n as never) && (n !== 'strength' || mode === 'subjective') ? 10 : 1000)]),
  ) as Record<NumberField, ReturnType<typeof whole>>;
  const flags = Object.fromEntries(FLAGS.map((f) => [f, z.enum(['', 'yes', 'no'])])) as Record<
    Flag,
    z.ZodEnum<['', 'yes', 'no']>
  >;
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

function defaults(initial: Inspection | undefined, now = new Date()): Values {
  const o = initial?.observations;
  const iso = initial?.date ?? now.toISOString();
  return {
    day: localDay(iso),
    time: initial?.isAllDay ? '' : localTime(iso),
    status: initial?.status ?? 'COMPLETED',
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
  max,
  register,
  errors,
}: {
  name: NumberField;
  label: string;
  hint?: string;
  max: number;
  register: UseFormRegister<Values>;
  errors: FieldErrors<Values>;
}) {
  return (
    <Field label={label} hint={hint} error={errors[name]}>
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

function InspectionForm({
  hive,
  initial,
  submitLabel,
  busy,
  onSubmit,
  onCancel,
}: {
  hive: Hive;
  initial?: Inspection;
  submitLabel: string;
  busy: boolean;
  onSubmit: (input: Omit<InspectionInput, 'hiveId'>) => void;
  onCancel: () => void;
}) {
  const { t } = useTranslation();
  const online = useOnline();
  const mode = hive.inspectionType;
  const schema = useMemo(() => schemaFor(mode), [mode]);
  const {
    register,
    handleSubmit,
    formState: { errors },
  } = useForm<Values>({ resolver: zodResolver(schema), defaultValues: defaults(initial) });
  const subjective = mode === 'subjective';
  const statuses = INSPECTION_STATUSES.filter((s) => s !== 'OVERDUE' || initial?.status === 'OVERDUE');
  const section = 'bg-surface-container-low flex flex-col gap-4 rounded-large p-4';

  return (
    <form noValidate onSubmit={handleSubmit((v) => onSubmit(toInput(v)))} className="flex flex-col gap-4">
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
          <FlagSelect name="queenSeen" label={t('observation.queenSeen')} register={register} />
          <NumberInput
            name="strength"
            label={t('observation.strength')}
            hint={t(subjective ? 'observation.ratingHint' : 'observation.strengthCountHint')}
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
            <NumberInput name="totalFrames" label={t('observation.totalFrames')} max={1000} register={register} errors={errors} />
            {FRAME_COUNTS.map((n) => (
              <NumberInput key={n} name={n} label={t(`observation.${n}`)} max={1000} register={register} errors={errors} />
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

      <Field label={t('inspection.field.notes')} error={errors.notes}>
        <Textarea rows={5} {...register('notes')} />
      </Field>

      <div className="flex flex-wrap gap-2">
        <Button type="submit" disabled={busy || !online}>
          {submitLabel}
        </Button>
        <Button type="button" variant="outline" onClick={onCancel}>
          {t('action.cancel')}
        </Button>
      </div>
    </form>
  );
}

export function InspectionCreatePage() {
  const { t } = useTranslation();
  const { hiveId = '' } = useParams();
  const navigate = useNavigate();
  const hive = useHive(hiveId);
  const apiary = useApiary(hive.data?.apiaryId);
  const create = useCreateInspection();
  const { editHives } = usePermissions();

  if (hive.isPending) return <Loading />;
  if (hive.isError) return <ErrorView error={hive.error} retry={() => void hive.refetch()} />;
  if (apiary.isPending) return <Loading />;
  if (apiary.isError) return <ErrorView error={apiary.error} retry={() => void apiary.refetch()} />;
  const h = hive.data;
  const a = apiary.data;
  if (!editHives(a.role)) return <ForbiddenPage />;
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
      <MutationError error={create.error} />
      <InspectionForm
        hive={h}
        submitLabel={t('action.save')}
        busy={create.isPending}
        onSubmit={(input) =>
          create.mutate({ ...input, hiveId: h.id }, { onSuccess: (r) => navigate(`/inspections/${r.id}`) })
        }
        onCancel={() => navigate(`/hives/${h.id}`)}
      />
    </>
  );
}

export function InspectionEditPage() {
  const { t, i18n } = useTranslation();
  const { id = '' } = useParams();
  const navigate = useNavigate();
  const inspection = useInspection(id);
  const hive = useHive(inspection.data?.hiveId);
  const apiary = useApiary(hive.data?.apiaryId);
  const update = useUpdateInspection(id);
  const { editHives } = usePermissions();

  for (const q of [inspection, hive, apiary]) {
    if (q.isPending) return <Loading />;
    if (q.isError) return <ErrorView error={q.error} retry={() => void q.refetch()} />;
  }
  const ins = inspection.data!;
  const h = hive.data!;
  const a = apiary.data!;
  if (!editHives(a.role)) return <ForbiddenPage />;
  const when = formatDateTime(ins.date, i18n.language, ins.isAllDay);
  return (
    <>
      <PageHeader
        title={t('inspection.editTitle')}
        crumbs={[
          { label: a.name, to: `/apiaries/${a.id}` },
          { label: h.name, to: `/hives/${h.id}` },
          { label: when, to: `/inspections/${ins.id}` },
          { label: t('inspection.editTitle') },
        ]}
      />
      <MutationError error={update.error} />
      <InspectionForm
        hive={h}
        initial={ins}
        submitLabel={t('action.save')}
        busy={update.isPending}
        onSubmit={(input) => update.mutate(input, { onSuccess: () => navigate(`/inspections/${ins.id}`) })}
        onCancel={() => navigate(`/inspections/${ins.id}`)}
      />
    </>
  );
}
