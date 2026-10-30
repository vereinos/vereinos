// After Stockkarte (fork of Hive-Pal, MIT, see modules/imkerei/NOTICE):
// apps/frontend/src/pages/apiaries/components/apiary-form.tsx and schema.ts,
// create-apiary-page.tsx and edit-apiary-page.tsx; without photo and map.
import { zodResolver } from '@hookform/resolvers/zod';
import { useForm } from 'react-hook-form';
import { useTranslation } from 'react-i18next';
import { useNavigate, useParams } from 'react-router';
import { z } from 'zod';
import { Button } from '@vereinos/ui/components/button';
import { Input } from '@vereinos/ui/components/input';
import { useApiary, useCreateApiary, useUpdateApiary } from '@/api/hooks';
import { Field, selectClass } from '@/components/field';
import { PageHeader } from '@/components/page';
import { ErrorView, ForbiddenPage, Loading, MutationError } from '@/components/states';
import { useOnline } from '@/lib/online';
import { usePermissions } from '@/lib/permissions';
import { type Apiary, type ApiaryInput, INSPECTION_TYPES } from '@/types';

/** A decimal in range, or empty; "," counts as decimal point. */
function coordinate(limit: number) {
  return z
    .string()
    .trim()
    .refine((v) => {
      if (v === '') return true;
      const n = Number(v.replace(',', '.'));
      return Number.isFinite(n) && n >= -limit && n <= limit;
    }, 'validation.coordinate');
}

const schema = z.object({
  name: z.string().trim().min(1, 'validation.required').max(200, 'validation.tooLong'),
  location: z.string().trim().max(500, 'validation.tooLong'),
  latitude: coordinate(90),
  longitude: coordinate(180),
  inspectionType: z.enum(INSPECTION_TYPES),
});

type Values = z.infer<typeof schema>;

const number = (v: string) => (v.trim() === '' ? null : Number(v.trim().replace(',', '.')));

function toInput(v: Values): ApiaryInput {
  return {
    name: v.name.trim(),
    location: v.location.trim() || null,
    latitude: number(v.latitude),
    longitude: number(v.longitude),
    settings: { inspectionType: v.inspectionType },
  };
}

function ApiaryForm({
  initial,
  submitLabel,
  busy,
  onSubmit,
  onCancel,
}: {
  initial?: Apiary;
  submitLabel: string;
  busy: boolean;
  onSubmit: (input: ApiaryInput) => void;
  onCancel: () => void;
}) {
  const { t } = useTranslation();
  const online = useOnline();
  const {
    register,
    handleSubmit,
    formState: { errors },
  } = useForm<Values>({
    resolver: zodResolver(schema),
    defaultValues: {
      name: initial?.name ?? '',
      location: initial?.location ?? '',
      latitude: initial?.latitude?.toString() ?? '',
      longitude: initial?.longitude?.toString() ?? '',
      inspectionType: initial?.settings.inspectionType ?? 'data_driven',
    },
  });
  return (
    <form noValidate onSubmit={handleSubmit((v) => onSubmit(toInput(v)))} className="flex flex-col gap-4">
      <Field label={t('apiary.field.name')} error={errors.name}>
        <Input autoComplete="off" {...register('name')} />
      </Field>
      <Field label={t('apiary.field.location')} hint={t('apiary.field.locationHint')} error={errors.location}>
        <Input autoComplete="off" {...register('location')} />
      </Field>
      <div className="medium:grid-cols-2 grid gap-4">
        <Field label={t('apiary.field.latitude')} error={errors.latitude}>
          <Input inputMode="decimal" autoComplete="off" {...register('latitude')} />
        </Field>
        <Field label={t('apiary.field.longitude')} error={errors.longitude}>
          <Input inputMode="decimal" autoComplete="off" {...register('longitude')} />
        </Field>
      </div>
      <Field label={t('apiary.field.inspectionType')} hint={t('apiary.field.inspectionTypeHint')}>
        <select className={selectClass()} {...register('inspectionType')}>
          {INSPECTION_TYPES.map((type) => (
            <option key={type} value={type}>
              {t(`inspectionType.${type}`)}
            </option>
          ))}
        </select>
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

export function ApiaryCreatePage() {
  const { t } = useTranslation();
  const navigate = useNavigate();
  const { write } = usePermissions();
  const create = useCreateApiary();
  if (!write) return <ForbiddenPage />;
  return (
    <>
      <PageHeader
        title={t('apiary.createTitle')}
        crumbs={[{ label: t('nav.apiaries'), to: '/apiaries' }, { label: t('apiary.createTitle') }]}
      />
      <MutationError error={create.error} />
      <ApiaryForm
        submitLabel={t('action.create')}
        busy={create.isPending}
        onSubmit={(input) => create.mutate(input, { onSuccess: (a) => navigate(`/apiaries/${a.id}`) })}
        onCancel={() => navigate('/apiaries')}
      />
    </>
  );
}

export function ApiaryEditPage() {
  const { t } = useTranslation();
  const { id = '' } = useParams();
  const navigate = useNavigate();
  const query = useApiary(id);
  const { manageApiary } = usePermissions();
  const update = useUpdateApiary(id);
  if (query.isPending) return <Loading />;
  if (query.isError) return <ErrorView error={query.error} retry={() => void query.refetch()} />;
  const apiary = query.data;
  if (!manageApiary(apiary.role)) return <ForbiddenPage />;
  return (
    <>
      <PageHeader
        title={t('apiary.editTitle')}
        crumbs={[
          { label: t('nav.apiaries'), to: '/apiaries' },
          { label: apiary.name, to: `/apiaries/${apiary.id}` },
          { label: t('apiary.editTitle') },
        ]}
      />
      <MutationError error={update.error} />
      <ApiaryForm
        initial={apiary}
        submitLabel={t('action.save')}
        busy={update.isPending}
        onSubmit={(input) => update.mutate(input, { onSuccess: () => navigate(`/apiaries/${apiary.id}`) })}
        onCancel={() => navigate(`/apiaries/${apiary.id}`)}
      />
    </>
  );
}
