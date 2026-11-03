// After Stockkarte (fork of Hive-Pal, MIT, see modules/imkerei/NOTICE):
// apps/frontend/src/pages/compliance/holding-page.tsx, the keeper data for
// the head of the medicine record. Online only: no draft, no queue, as
// name and address are personal.
import { zodResolver } from '@hookform/resolvers/zod';
import { useForm } from 'react-hook-form';
import { useTranslation } from 'react-i18next';
import { useNavigate } from 'react-router';
import { z } from 'zod';
import { Button } from '@vereinos/ui/components/button';
import { Input } from '@vereinos/ui/components/input';
import { Textarea } from '@vereinos/ui/components/textarea';
import { useKeeperProfile, useSaveKeeperProfile } from '@/api/hooks';
import { Field } from '@/components/field';
import { useOfflineReason } from '@/components/offline-reason';
import { PageHeader } from '@/components/page';
import { usePermissions } from '@/lib/permissions';
import { ErrorView, ForbiddenPage, Loading, MutationError } from '@/components/states';
import {
  type KeeperProfile,
  type KeeperProfileInput,
  MAX_KEEPER_ADDRESS,
  MAX_KEEPER_NAME,
  MAX_REGISTRATION_NUMBER,
} from '@/types';

// unicode.IsControl of Go: C0, DEL and C1.
const CONTROL = /[\u0000-\u001f\u007f-\u009f]/;
const CONTROL_BUT_NEWLINE = /[\u0000-\u0009\u000b-\u001f\u007f-\u009f]/;

/** As keeperValue of the server: line breaks of forms become "\n", then trimmed; blank is null. */
function clean(v: string, multiline: boolean): string | null {
  const s = (multiline ? v.replace(/\r\n?/g, '\n') : v).trim();
  return s === '' ? null : s;
}

// The rules of the server (keeperValue in internal/api/keeper.go): length
// in code points after trimming, no control characters but the newline of
// the address.
const FIELDS = [
  { path: 'name', max: MAX_KEEPER_NAME, multiline: false, tooLong: 'validation.keeperName' },
  { path: 'address', max: MAX_KEEPER_ADDRESS, multiline: true, tooLong: 'validation.keeperAddress' },
  { path: 'registrationNumber', max: MAX_REGISTRATION_NUMBER, multiline: false, tooLong: 'validation.registrationNumber' },
] as const;

const schema = z
  .object({ name: z.string(), address: z.string(), registrationNumber: z.string() })
  .superRefine((v, ctx) => {
    for (const f of FIELDS) {
      const s = clean(v[f.path], f.multiline);
      if (s === null) continue;
      const issue = (message: string) => ctx.addIssue({ code: 'custom', path: [f.path], message });
      if ([...s].length > f.max) issue(f.tooLong);
      else if ((f.multiline ? CONTROL_BUT_NEWLINE : CONTROL).test(s)) issue('validation.controlCharacters');
    }
  });

type Values = z.infer<typeof schema>;

/** All three fields, empty ones as null: PUT replaces the data, all null deletes it. */
function toInput(v: Values): KeeperProfileInput {
  return {
    name: clean(v.name, false),
    address: clean(v.address, true),
    registrationNumber: clean(v.registrationNumber, false),
  };
}

function KeeperForm({ initial, onDone }: { initial: KeeperProfile; onDone: () => void }) {
  const { t } = useTranslation();
  const offline = useOfflineReason();
  const save = useSaveKeeperProfile();
  const {
    register,
    handleSubmit,
    formState: { errors },
  } = useForm<Values>({
    resolver: zodResolver(schema),
    defaultValues: {
      name: initial.name ?? '',
      address: initial.address ?? '',
      registrationNumber: initial.registrationNumber ?? '',
    },
  });

  return (
    <form
      noValidate
      className="flex flex-col gap-4"
      onSubmit={(e) => {
        void handleSubmit((v) => save.mutate(toInput(v), { onSuccess: onDone }))(e);
      }}
    >
      <Field label={t('keeperProfile.field.name')} hint={t('keeperProfile.field.nameHint')} error={errors.name}>
        <Input autoComplete="off" {...register('name')} />
      </Field>
      <Field label={t('keeperProfile.field.address')} error={errors.address}>
        <Textarea rows={3} autoComplete="off" {...register('address')} />
      </Field>
      <Field
        label={t('keeperProfile.field.registrationNumber')}
        hint={t('keeperProfile.field.registrationNumberHint')}
        error={errors.registrationNumber}
      >
        <Input autoComplete="off" {...register('registrationNumber')} />
      </Field>
      <p className="text-body-medium text-on-surface-variant">{t('keeperProfile.emptyHint')}</p>
      <MutationError error={save.error} />
      {offline.reason}
      <div className="flex flex-wrap gap-2">
        <Button type="submit" disabled={save.isPending || !offline.online} aria-describedby={offline.describedBy}>
          {t('action.save')}
        </Button>
        <Button type="button" variant="outline" onClick={onDone}>
          {t('action.cancel')}
        </Button>
      </div>
    </form>
  );
}

export function KeeperProfilePage() {
  // Without the right nothing loads.
  if (!usePermissions().print) return <ForbiddenPage />;
  return <KeeperProfileEdit />;
}

function KeeperProfileEdit() {
  const { t } = useTranslation();
  const navigate = useNavigate();
  const offline = useOfflineReason();
  const query = useKeeperProfile({ enabled: offline.online });
  const back = () => void navigate('/medicine-records');
  // 403 and 404 bring their own page.
  if (query.isError) return <ErrorView error={query.error} retry={() => void query.refetch()} />;

  let body;
  if (query.data !== undefined) body = <KeeperForm initial={query.data} onDone={back} />;
  else if (!offline.online) {
    // Nothing to start from without network: no empty form that looks like missing data.
    body = (
      <div className="flex flex-col items-start gap-4">
        <p className="text-body-large text-on-surface-variant">{t('keeperProfile.offline')}</p>
        <Button type="button" variant="outline" onClick={back}>
          {t('keeperProfile.back')}
        </Button>
      </div>
    );
  } else body = <Loading />;

  return (
    <>
      <PageHeader
        title={t('keeperProfile.title')}
        crumbs={[{ label: t('nav.medicineRecords'), to: '/medicine-records' }, { label: t('keeperProfile.title') }]}
      />
      <p className="text-body-large text-on-surface-variant">{t('keeperProfile.intro')}</p>
      {body}
    </>
  );
}
