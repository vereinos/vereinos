// After Stockkarte (fork of Hive-Pal, MIT, see modules/imkerei/NOTICE):
// apps/frontend/src/pages/harvest/components/harvest-wizard.tsx (date,
// hives and their frames). A page of three steps instead of a dialog, as
// the split wizard: back with the browser, fit for the phone. New: honey
// type and note at the start, honey boxes picked in advance. "Später"
// keeps nothing. Without network the hives come from hives:<apiaryId> and
// the draft waits in the offline queue (harvest.create); weighing and
// finishing need the network.
import { zodResolver } from '@hookform/resolvers/zod';
import { ArrowLeft, ArrowRight, Undo2, Weight } from 'lucide-react';
import { useEffect, useId, useRef, useState } from 'react';
import { useForm, type UseFormReturn } from 'react-hook-form';
import { useTranslation } from 'react-i18next';
import { Link, useLocation, useNavigate, useParams } from 'react-router';
import { z } from 'zod';
import { Button } from '@vereinos/ui/components/button';
import { Input } from '@vereinos/ui/components/input';
import { Textarea } from '@vereinos/ui/components/textarea';
import { useApiary, useHivesWithBoxes, useOfflineHives, useSubmit } from '@/api/hooks';
import { Field } from '@/components/field';
import { useOfflineReason } from '@/components/offline-reason';
import { PageHeader } from '@/components/page';
import { ErrorView, ForbiddenPage, Loading, statusOf } from '@/components/states';
import { localDay, toInstant } from '@/lib/format';
import { framesOf, type HarvestPick, prefillHives } from '@/lib/harvests';
import { useOnline } from '@/lib/online';
import { usePermissions } from '@/lib/permissions';
import { harvestGroup, type QueueEntry, useOwnEntries } from '@/lib/queue';
import { harvestCreateCommand, isQueued } from '@/lib/save';
import { discard, syncNow } from '@/lib/sync';
import { type Harvest, type HarvestCreate, MAX_HARVEST_FRAMES, MAX_HARVEST_NOTES, MAX_HONEY_TYPE } from '@/types';
import { HarvestErrorText } from './harvest-error';
import { useLeaveGuard } from './harvest-parts';

type Step = 1 | 2 | 3;
const STEPS = [1, 2, 3] as const;

const schema = z.object({
  hives: z
    .array(z.object({ hiveId: z.string(), name: z.string(), picked: z.boolean(), frames: z.string() }))
    .superRefine((rows, ctx) =>
      rows.forEach((r, i) => {
        if (r.picked && framesOf(r.frames) === null) ctx.addIssue({ code: 'custom', path: [i, 'frames'], message: 'harvest.validation.frames' });
      }),
    ),
  day: z.string().regex(/^\d{4}-\d{2}-\d{2}$/, 'validation.date'),
  honeyType: z.string().trim().max(MAX_HONEY_TYPE, 'validation.tooLong'),
  notes: z.string().max(MAX_HARVEST_NOTES, 'validation.tooLong'),
});

type Values = z.infer<typeof schema>;

const STEP_FIELDS = {
  1: ['hives'],
  2: ['hives'],
  3: ['day', 'honeyType', 'notes'],
} as const;

/** The body of POST /api/harvests: the picked hives with their frames, honey type and note only when given. */
export function toCreate(apiaryId: string, v: Values): HarvestCreate {
  const honeyType = v.honeyType.trim();
  const notes = v.notes.trim();
  return {
    apiaryId,
    date: toInstant(v.day, ''),
    harvestHives: v.hives.filter((h) => h.picked).map((h) => ({ hiveId: h.hiveId, framesTaken: framesOf(h.frames) ?? 1 })),
    ...(honeyType ? { honeyType } : {}),
    ...(notes ? { notes: v.notes } : {}),
  };
}

/** Router state of the wizard from "Bearbeiten" of the queue page: the refused harvest.create to start from. */
export interface HarvestWizardState {
  from?: string;
}

/** Router state of the list of harvests after a draft went into the offline queue. */
export interface HarvestListState {
  queuedHarvest?: boolean;
}

/** The form as a waiting harvest.create had it: its hives picked with their frames, the others as offered. */
export function fromEntry(picks: HarvestPick[], e: QueueEntry): Values {
  const b = e.body as Partial<HarvestCreate>;
  const frames = new Map((b.harvestHives ?? []).map((h) => [h.hiveId, h.framesTaken]));
  return {
    hives: picks.map((p) => (frames.has(p.hiveId) ? { ...p, picked: true, frames: String(frames.get(p.hiveId)) } : { ...p, picked: false })),
    day: typeof b.date === 'string' ? localDay(b.date) : localDay(new Date().toISOString()),
    honeyType: b.honeyType ?? '',
    notes: b.notes ?? '',
  };
}

function StepIndicator({ step }: { step: Step }) {
  const { t } = useTranslation();
  return (
    <div className="flex flex-col gap-2">
      <p className="text-label-large text-on-surface-variant">{t('harvest.wizard.stepOf', { n: step, total: STEPS.length })}</p>
      <ol className="flex flex-wrap gap-2" aria-label={t('harvest.wizard.steps')}>
        {STEPS.map((n) => (
          <li
            key={n}
            aria-current={n === step ? 'step' : undefined}
            className={
              n === step
                ? 'bg-secondary-container text-on-secondary-container text-label-large rounded-full px-3 py-1'
                : 'text-on-surface-variant text-label-large rounded-full px-3 py-1'
            }
          >
            {t(`harvest.wizard.step${n}.title`)}
          </li>
        ))}
      </ol>
    </div>
  );
}

function HivesStep({ form, noneId }: { form: UseFormReturn<Values>; noneId: string }) {
  const { t } = useTranslation();
  const rows = form.watch('hives');
  const none = !rows.some((r) => r.picked);
  return (
    <fieldset className="flex flex-col gap-1">
      <legend className="text-body-medium text-on-surface-variant mb-2">{t('harvest.wizard.step1.hint')}</legend>
      {rows.map((r, i) => (
        <label key={r.hiveId} className="text-body-large flex min-h-12 min-w-0 items-center gap-3">
          <input type="checkbox" className="accent-primary size-5 shrink-0" {...form.register(`hives.${i}.picked`)} />
          <span className="min-w-0 break-words">{r.name}</span>
        </label>
      ))}
      {none && (
        <p id={noneId} className="text-body-medium text-on-surface-variant mt-2">
          {t('harvest.wizard.step1.none')}
        </p>
      )}
    </fieldset>
  );
}

function FramesStep({ form }: { form: UseFormReturn<Values> }) {
  const { t } = useTranslation();
  const rows = form.watch('hives');
  const errors = form.formState.errors.hives;
  return (
    <div className="flex flex-col gap-4">
      <p className="text-body-medium text-on-surface-variant">{t('harvest.wizard.step2.hint')}</p>
      <div className="medium:grid-cols-2 grid gap-3">
        {rows.map((r, i) =>
          r.picked ? (
            <Field key={r.hiveId} label={t('harvest.wizard.step2.frames', { name: r.name })} hint={t('harvest.wizard.step2.range', { max: MAX_HARVEST_FRAMES })} error={errors?.[i]?.frames}>
              <Input inputMode="numeric" autoComplete="off" {...form.register(`hives.${i}.frames`)} />
            </Field>
          ) : null,
        )}
      </div>
    </div>
  );
}

function DetailsStep({ form }: { form: UseFormReturn<Values> }) {
  const { t } = useTranslation();
  const errors = form.formState.errors;
  return (
    <div className="flex flex-col gap-4">
      <Field label={t('harvest.field.date')} error={errors.day}>
        <Input type="date" required {...form.register('day')} />
      </Field>
      <Field label={t('harvest.field.honeyType')} hint={t('harvest.field.honeyTypeHint')} error={errors.honeyType}>
        <Input autoComplete="off" maxLength={MAX_HONEY_TYPE} {...form.register('honeyType')} />
      </Field>
      <Field label={t('harvest.field.notes')} hint={t('harvest.field.notesHint')} error={errors.notes}>
        <Textarea rows={4} maxLength={MAX_HARVEST_NOTES} {...form.register('notes')} />
      </Field>
    </div>
  );
}

function WizardForm({ apiaryId, apiaryName, picks, from }: { apiaryId: string; apiaryName: string; picks: HarvestPick[]; from?: QueueEntry }) {
  const { t } = useTranslation();
  const navigate = useNavigate();
  const network = useOnline();
  // Without network the draft waits in the offline queue.
  const offline = useOfflineReason({ queue: true });
  const create = useSubmit<Harvest>();
  const noneId = useId();
  const laterId = useId();
  const form = useForm<Values>({
    resolver: zodResolver(schema),
    defaultValues: from ? fromEntry(picks, from) : { hives: picks, day: localDay(new Date().toISOString()), honeyType: '', notes: '' },
  });
  const [step, setStep] = useState<Step>(1);
  const heading = useRef<HTMLHeadingElement>(null);
  const first = useRef(true);
  const dirty = form.formState.isDirty;
  const none = !form.watch('hives').some((h) => h.picked);

  useEffect(() => {
    if (first.current) {
      first.current = false;
      return;
    }
    heading.current?.focus();
  }, [step]);

  useLeaveGuard(dirty && !create.isSuccess);

  const go = (to: Step) => {
    create.reset();
    setStep(to);
  };

  const next = async () => {
    if (step === 3 || (step === 1 && none)) return;
    if (!(await form.trigger([...STEP_FIELDS[step]]))) return;
    go((step + 1) as Step);
  };

  const submit = form.handleSubmit((v) => {
    const input = toCreate(apiaryId, v);
    create.send(
      'harvest',
      input,
      () => harvestCreateCommand(input),
      {
        onSuccess: (h) => {
          // The refused entry goes; then the new one may pass what it held back.
          if (from) void discard(from.id).then(() => syncNow({ added: true }));
          const state: HarvestListState = { queuedHarvest: true };
          if (isQueued(h)) void navigate(`/harvests?apiaryId=${encodeURIComponent(apiaryId)}`, { replace: true, state });
          else void navigate(`/harvests/${h.id}`, { replace: true });
        },
      },
      { hiveId: '', hiveName: '', apiaryName, group: harvestGroup(apiaryId) },
    );
  });

  return (
    <form
      noValidate
      className="flex flex-col gap-4"
      onSubmit={(e) => {
        e.preventDefault();
        // Enter in a field goes on; only the last step sends.
        if (step === 3) void submit(e);
        else void next();
      }}
    >
      <StepIndicator step={step} />
      <h2 ref={heading} tabIndex={-1} className="text-title-large outline-none">
        {t(`harvest.wizard.step${step}.title`)}
      </h2>
      {step === 1 && <HivesStep form={form} noneId={noneId} />}
      {step === 2 && <FramesStep form={form} />}
      {step === 3 && <DetailsStep form={form} />}
      <HarvestErrorText error={create.error} />
      {step === 3 && offline.reason}
      <div className="flex flex-wrap gap-2">
        {step > 1 && (
          <Button type="button" variant="outline" onClick={() => go((step - 1) as Step)}>
            <ArrowLeft aria-hidden="true" />
            {t('harvest.wizard.back')}
          </Button>
        )}
        {step < 3 ? (
          <Button type="submit" disabled={step === 1 && none} aria-describedby={step === 1 && none ? noneId : undefined}>
            {t('harvest.wizard.next')}
            <ArrowRight aria-hidden="true" />
          </Button>
        ) : (
          <Button type="submit" className="max-w-full whitespace-normal" disabled={create.isPending || !offline.online} aria-describedby={offline.describedBy}>
            <Weight aria-hidden="true" />
            {t(network ? 'harvest.wizard.submit' : 'harvest.wizard.submitOffline')}
          </Button>
        )}
        <Button type="button" variant="ghost" onClick={() => navigate(`/apiaries/${apiaryId}`)} aria-describedby={laterId}>
          <Undo2 aria-hidden="true" />
          {t('harvest.wizard.later')}
        </Button>
      </div>
      <p id={laterId} className="text-body-small text-on-surface-variant">
        {t('harvest.wizard.laterHint')}
      </p>
    </form>
  );
}

export function HarvestWizardPage() {
  const { t } = useTranslation();
  const { id = '' } = useParams();
  const location = useLocation();
  const apiary = useApiary(id);
  const { editHives } = usePermissions();
  const a = apiary.data;
  const may = !!a && editHives(a.role);
  const canEdit = may && !a.offline;
  const hives = useHivesWithBoxes(id, canEdit);
  // Without an answer the hives of the device (hives:<apiaryId>).
  const fromDevice = may && (!!a.offline || (hives.isError && statusOf(hives.error) === 0));
  const stored = useOfflineHives(id, fromDevice);
  const fromId = (location.state as HarvestWizardState | null)?.from;
  const from = useOwnEntries().find((e) => e.id === fromId && e.kind === 'harvest.create');

  if (apiary.isPending) return <Loading />;
  if (apiary.isError) return <ErrorView error={apiary.error} retry={() => void apiary.refetch()} />;
  if (!may) return <ForbiddenPage />;
  if (fromDevice && stored.isPending) return <Loading />;
  if (!fromDevice && canEdit && hives.isPending) return <Loading />;
  if (!fromDevice && canEdit && hives.isError) return <ErrorView error={hives.error} retry={() => void hives.refetch()} />;
  const picks = fromDevice ? prefillHives(stored.data?.hives ?? []) : hives.data ? prefillHives(hives.data) : [];
  const back = (
    <Button asChild variant="outline">
      <Link to={`/apiaries/${a.id}`}>{t('harvest.toApiary')}</Link>
    </Button>
  );

  return (
    <>
      <PageHeader
        title={t('harvest.wizard.title')}
        crumbs={[
          { label: t('nav.apiaries'), to: '/apiaries' },
          { label: a.name, to: `/apiaries/${a.id}` },
          { label: t('harvest.wizard.title') },
        ]}
        subtitle={t('harvest.wizard.subtitle', { name: a.name })}
      />
      {fromDevice && !stored.data?.at ? (
        // No hives of the apiary on the device: no right is missing, the network is.
        <div className="flex flex-col items-start gap-3">
          <p className="text-body-large text-on-surface-variant">{t('harvest.wizard.noSnapshot')}</p>
          {back}
        </div>
      ) : picks.length === 0 ? (
        <div className="flex flex-col items-start gap-3">
          <p className="text-body-large text-on-surface-variant">{t('harvest.wizard.noHives')}</p>
          {back}
        </div>
      ) : (
        <>
          {fromDevice && <p className="text-body-medium text-on-surface-variant">{t('harvest.wizard.offlineHint')}</p>}
          <WizardForm key={from?.id ?? 'new'} apiaryId={a.id} apiaryName={a.name} picks={picks} from={from} />
        </>
      )}
    </>
  );
}
