// After Stockkarte (fork of Hive-Pal, MIT, see modules/imkerei/NOTICE):
// apps/frontend/src/pages/hive/components/hive-form.tsx, create-hive-page.tsx
// and edit-hive-page.tsx; without boxes and settings (later stages). The
// PATCH never carries settings or boxes, so both stay as they are.
import { zodResolver } from '@hookform/resolvers/zod';
import { useId } from 'react';
import { useForm } from 'react-hook-form';
import { useTranslation } from 'react-i18next';
import { Link, useNavigate, useParams, useSearchParams } from 'react-router';
import { z } from 'zod';
import { Button } from '@vereinos/ui/components/button';
import { Input } from '@vereinos/ui/components/input';
import { Textarea } from '@vereinos/ui/components/textarea';
import { useApiaries, useApiary, useCreateHive, useHive, useUpdateHive } from '@/api/hooks';
import { Field, selectClass } from '@/components/field';
import { PageHeader } from '@/components/page';
import { ErrorView, ForbiddenPage, Loading, MutationError, NotFoundPage } from '@/components/states';
import { dayToISO, isoToDay } from '@/lib/format';
import { useOnline } from '@/lib/online';
import { usePermissions } from '@/lib/permissions';
import type { HiveDetailState } from '@/pages/hive-detail';
import { type Apiary, type Hive, HIVE_STATUSES, type HiveInput } from '@/types';

/** Rows and places count from 1 for people; the API keeps 0–1000. */
const MAX_PLACE = 1001;

const place = z
  .string()
  .trim()
  .refine((v) => v === '' || (/^\d{1,4}$/.test(v) && Number(v) >= 1 && Number(v) <= MAX_PLACE), 'validation.position');

const schema = z
  .object({
    name: z.string().trim().min(1, 'validation.required').max(200, 'validation.tooLong'),
    apiaryId: z.string().min(1, 'validation.required'),
    status: z.enum(HIVE_STATUSES),
    installationDate: z.string().refine((v) => v === '' || /^\d{4}-\d{2}-\d{2}$/.test(v), 'validation.date'),
    notes: z.string().max(10000, 'validation.tooLong'),
    positionRow: place,
    positionCol: place,
  })
  .superRefine((v, ctx) => {
    // Both or none: the error goes to the empty one.
    const [row, col] = [v.positionRow.trim(), v.positionCol.trim()];
    if (row === '' && col !== '') ctx.addIssue({ code: 'custom', path: ['positionRow'], message: 'validation.positionBoth' });
    if (col === '' && row !== '') ctx.addIssue({ code: 'custom', path: ['positionCol'], message: 'validation.positionBoth' });
  });

type Values = z.infer<typeof schema>;

function toInput(v: Values): HiveInput {
  return {
    name: v.name.trim(),
    apiaryId: v.apiaryId,
    status: v.status,
    installationDate: v.installationDate ? dayToISO(v.installationDate) : null,
    notes: v.notes,
    positionRow: fromPlace(v.positionRow),
    positionCol: fromPlace(v.positionCol),
  };
}

/** The stored value 0–1000 of a field counting from 1; empty is no place. */
function fromPlace(v: string): number | null {
  return v.trim() === '' ? null : Number(v.trim()) - 1;
}

/**
 * The field values of a stored place, each one more. A hive with only one of
 * the two values has no place, as in the layout, so both fields stay empty.
 */
function placeFields(h?: Hive): { positionRow: string; positionCol: string } {
  if (h?.positionRow === undefined || h.positionCol === undefined) return { positionRow: '', positionCol: '' };
  return { positionRow: String(h.positionRow + 1), positionCol: String(h.positionCol + 1) };
}

function HiveForm({
  initial,
  apiaryId,
  apiaries,
  submitLabel,
  busy,
  onSubmit,
  onCancel,
}: {
  initial?: Hive;
  apiaryId: string;
  /** The apiaries the hive may go to: those with write access. */
  apiaries: Apiary[];
  submitLabel: string;
  busy: boolean;
  onSubmit: (input: HiveInput) => void;
  onCancel: () => void;
}) {
  const { t } = useTranslation();
  const online = useOnline();
  const placeHint = useId();
  const {
    register,
    handleSubmit,
    formState: { errors },
  } = useForm<Values>({
    resolver: zodResolver(schema),
    defaultValues: {
      name: initial?.name ?? '',
      apiaryId,
      status: initial?.status ?? 'ACTIVE',
      installationDate: initial?.installationDate ? isoToDay(initial.installationDate) : '',
      notes: initial?.notes ?? '',
      ...placeFields(initial),
    },
  });
  // ARCHIVED comes with "archive", not as a choice, unless it is the status.
  const statuses = HIVE_STATUSES.filter((s) => s !== 'ARCHIVED' || initial?.status === 'ARCHIVED');
  return (
    <form noValidate onSubmit={handleSubmit((v) => onSubmit(toInput(v)))} className="flex flex-col gap-4">
      <Field label={t('hive.field.name')} error={errors.name}>
        <Input autoComplete="off" {...register('name')} />
      </Field>
      {/* A hive changes its apiary with "Umsetzen" on its page, which writes the history. */}
      {initial ? (
        <div className="flex flex-col items-start">
          <p className="text-body-medium text-on-surface-variant">{t('move.formHint')}</p>
          <Link
            to={`/hives/${encodeURIComponent(initial.id)}`}
            state={{ move: true } satisfies HiveDetailState}
            className="text-primary inline-flex min-h-12 items-center font-medium underline underline-offset-4"
          >
            {t('move.formLink')}
          </Link>
        </div>
      ) : (
        <Field label={t('hive.field.apiary')} error={errors.apiaryId}>
          <select className={selectClass()} {...register('apiaryId')}>
            {apiaries.map((a) => (
              <option key={a.id} value={a.id}>
                {a.name}
              </option>
            ))}
          </select>
        </Field>
      )}
      <div className="medium:grid-cols-2 grid gap-4">
        <Field label={t('hive.field.status')}>
          <select className={selectClass()} {...register('status')}>
            {statuses.map((s) => (
              <option key={s} value={s}>
                {t(`hiveStatus.${s}`)}
              </option>
            ))}
          </select>
        </Field>
        <Field label={t('hive.field.installationDate')} error={errors.installationDate}>
          <Input type="date" {...register('installationDate')} />
        </Field>
      </div>
      <fieldset className="flex flex-col gap-2" aria-describedby={placeHint}>
        <legend className="text-title-small mb-1">{t('hive.field.positionLegend')}</legend>
        <p id={placeHint} className="text-body-small text-on-surface-variant">
          {t('hive.field.positionHint')}
        </p>
        <div className="medium:grid-cols-2 grid gap-4">
          <Field label={t('hive.field.positionRow')} error={errors.positionRow}>
            <Input inputMode="numeric" autoComplete="off" {...register('positionRow')} />
          </Field>
          <Field label={t('hive.field.positionCol')} error={errors.positionCol}>
            <Input inputMode="numeric" autoComplete="off" {...register('positionCol')} />
          </Field>
        </div>
      </fieldset>
      <Field label={t('hive.field.notes')} error={errors.notes}>
        <Textarea rows={4} {...register('notes')} />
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

/** The apiaries a hive may be put in: write access, sorted by name. */
function writable(list: Apiary[] | undefined): Apiary[] {
  return (list ?? []).filter((a) => a.role !== 'VIEWER').sort((a, b) => a.name.localeCompare(b.name));
}

export function HiveCreatePage() {
  const { t } = useTranslation();
  const navigate = useNavigate();
  const [params] = useSearchParams();
  const apiaryId = params.get('apiaryId') ?? '';
  const apiary = useApiary(apiaryId || undefined);
  const apiaries = useApiaries();
  const create = useCreateHive();
  const { editHives } = usePermissions();

  if (!apiaryId) return <NotFoundPage />;
  if (apiary.isPending || apiaries.isPending) return <Loading />;
  if (apiary.isError) return <ErrorView error={apiary.error} retry={() => void apiary.refetch()} />;
  if (apiaries.isError) return <ErrorView error={apiaries.error} retry={() => void apiaries.refetch()} />;
  const a = apiary.data;
  if (!editHives(a.role)) return <ForbiddenPage />;
  return (
    <>
      <PageHeader
        title={t('hive.createTitle')}
        crumbs={[
          { label: t('nav.apiaries'), to: '/apiaries' },
          { label: a.name, to: `/apiaries/${a.id}` },
          { label: t('hive.createTitle') },
        ]}
      />
      <MutationError error={create.error} />
      <HiveForm
        apiaryId={a.id}
        apiaries={writable(apiaries.data.apiaries)}
        submitLabel={t('action.create')}
        busy={create.isPending}
        onSubmit={(input) => create.mutate(input, { onSuccess: (h) => navigate(`/hives/${h.id}`) })}
        onCancel={() => navigate(`/apiaries/${a.id}`)}
      />
    </>
  );
}

export function HiveEditPage() {
  const { t } = useTranslation();
  const { id = '' } = useParams();
  const navigate = useNavigate();
  const hive = useHive(id);
  const apiary = useApiary(hive.data?.apiaryId);
  const apiaries = useApiaries();
  const update = useUpdateHive(id);
  const { editHives } = usePermissions();

  if (hive.isPending) return <Loading />;
  if (hive.isError) return <ErrorView error={hive.error} retry={() => void hive.refetch()} />;
  if (apiary.isPending || apiaries.isPending) return <Loading />;
  if (apiary.isError) return <ErrorView error={apiary.error} retry={() => void apiary.refetch()} />;
  if (apiaries.isError) return <ErrorView error={apiaries.error} retry={() => void apiaries.refetch()} />;
  const h = hive.data;
  const a = apiary.data;
  if (!editHives(a.role)) return <ForbiddenPage />;
  return (
    <>
      <PageHeader
        title={t('hive.editTitle')}
        crumbs={[
          { label: t('nav.apiaries'), to: '/apiaries' },
          { label: a.name, to: `/apiaries/${a.id}` },
          { label: h.name, to: `/hives/${h.id}` },
          { label: t('hive.editTitle') },
        ]}
      />
      <MutationError error={update.error} />
      <HiveForm
        initial={h}
        apiaryId={a.id}
        apiaries={writable(apiaries.data.apiaries)}
        submitLabel={t('action.save')}
        busy={update.isPending}
        onSubmit={(input) => update.mutate(input, { onSuccess: () => navigate(`/hives/${h.id}`) })}
        onCancel={() => navigate(`/hives/${h.id}`)}
      />
    </>
  );
}
