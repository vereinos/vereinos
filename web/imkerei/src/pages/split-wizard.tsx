// After Stockkarte (fork of Hive-Pal, MIT, see modules/imkerei/NOTICE):
// apps/frontend/src/pages/hive/hive-detail-page (the split dialog) and
// apps/backend/src/hives/split.service.ts for the fields: frames per brood
// box, the new hive, what happened to the queen and a note. A page of
// three steps instead of a dialog (architecture 7), without the choice of
// a queen (the current queen of the mother moves with MOVED_TO_NEW; the
// options name her), without followUpDays and without Radix. "Später"
// keeps the steps on this device (lib/drafts.ts), never the note.
import { zodResolver } from '@hookform/resolvers/zod';
import { ArrowLeft, ArrowRight, Bookmark, Split } from 'lucide-react';
import { type ReactNode, useEffect, useId, useMemo, useRef, useState } from 'react';
import { useForm, type UseFormReturn } from 'react-hook-form';
import { useTranslation } from 'react-i18next';
import { Link, useNavigate, useParams, useSearchParams } from 'react-router';
import { z } from 'zod';
import { Alert, AlertDescription } from '@vereinos/ui/components/alert';
import { Button } from '@vereinos/ui/components/button';
import { Input } from '@vereinos/ui/components/input';
import { Textarea } from '@vereinos/ui/components/textarea';
import { useApiaries, useApiary, useHive, useSplitHive } from '@/api/hooks';
import { Field, selectClass } from '@/components/field';
import { useOfflineReason } from '@/components/offline-reason';
import { PageHeader } from '@/components/page';
import { useQueenHintText } from '@/components/queen';
import { ErrorView, ForbiddenPage, Loading, MutationError, statusOf } from '@/components/states';
import { dropSplitDraft, loadSplitDraft, saveSplitDraft, type SplitDraft, type SplitStep } from '@/lib/drafts';
import { formatDate, localDay, toInstant } from '@/lib/format';
import { usePermissions } from '@/lib/permissions';
import {
  type ActiveQueen,
  type Apiary,
  type Box,
  type Hive,
  MAX_HIVE_NAME,
  MAX_NOTES,
  MAX_SPLIT_FRAMES,
  QUEEN_DISPOSITIONS,
  type QueenDisposition,
  type SplitInput,
} from '@/types';

const STEPS = [1, 2, 3] as const;

const schema = z.object({
  frames: z
    .array(z.object({ boxId: z.string(), max: z.number(), count: z.string() }))
    .superRefine((rows, ctx) =>
      rows.forEach((r, i) => {
        const v = r.count.trim();
        if (!/^\d*$/.test(v) || Number(v) > r.max) {
          ctx.addIssue({ code: 'custom', path: [i, 'count'], message: 'validation.splitCount' });
        }
      }),
    ),
  newHiveName: z.string().trim().min(1, 'validation.required').max(MAX_HIVE_NAME, 'validation.tooLong'),
  day: z.string().regex(/^\d{4}-\d{2}-\d{2}$/, 'validation.date'),
  apiaryId: z.string(),
  queenDisposition: z.string().refine((v) => (QUEEN_DISPOSITIONS as readonly string[]).includes(v), 'validation.queenDisposition'),
  notes: z.string().max(MAX_NOTES, 'validation.tooLong'),
});

type Values = z.infer<typeof schema>;
type Row = Values['frames'][number];

const STEP_FIELDS = {
  1: ['frames'],
  2: ['newHiveName', 'day', 'apiaryId'],
  3: ['queenDisposition', 'notes'],
} as const;

/** Brood boxes with frames, from top to bottom as box-stack shows them. */
export function broodBoxes(hive: Hive): Box[] {
  return (hive.boxes ?? []).filter((b) => b.type === 'BROOD' && b.frameCount > 0).sort((a, b) => b.position - a.position);
}

const countOf = (r: Row) => (/^\d+$/.test(r.count.trim()) ? Math.min(Number(r.count), r.max) : 0);
const total = (rows: Row[]) => rows.reduce((n, r) => n + countOf(r), 0);

/**
 * The apiaries a split may go to. The UI does not know the keeper of an
 * apiary: from an own apiary (OWNER) all own ones, else only the mother's.
 */
export function targetApiaries(mother: Apiary, all: Apiary[]): Apiary[] {
  if (mother.role !== 'OWNER') return [mother];
  const own = all.filter((a) => a.role === 'OWNER' && a.id !== mother.id);
  return [mother, ...own.sort((a, b) => a.name.localeCompare(b.name))];
}

/**
 * Frames and apiary of a draft (or of the values before a 400) fitted to
 * the hive as it is now: boxes that are gone or no brood box any more
 * drop, counts are cut to frameCount, an apiary out of reach becomes the
 * mother's. changed says whether anything had to change.
 */
export function restore(
  boxes: Box[],
  targets: Apiary[],
  motherApiaryId: string,
  saved: { frames: Record<string, number>; apiaryId: string },
): { frames: Row[]; apiaryId: string; changed: boolean } {
  let changed = false;
  for (const id of Object.keys(saved.frames)) {
    if (!boxes.some((b) => b.id === id)) changed = true;
  }
  const frames = boxes.map((b) => {
    const n = saved.frames[b.id] ?? 0;
    if (n > b.frameCount) changed = true;
    return { boxId: b.id, max: b.frameCount, count: String(Math.min(n, b.frameCount)) };
  });
  let apiaryId = saved.apiaryId;
  if (!targets.some((a) => a.id === apiaryId)) {
    changed = true;
    apiaryId = motherApiaryId;
  }
  return { frames, apiaryId, changed };
}

/** What a draft keeps: no notes, only counts above 0. */
function draftOf(v: Values, step: SplitStep): SplitDraft {
  const frames: Record<string, number> = {};
  for (const r of v.frames) {
    const n = countOf(r);
    if (n > 0) frames[r.boxId] = n;
  }
  return {
    savedAt: new Date().toISOString(),
    step,
    frames,
    newHiveName: v.newHiveName,
    day: v.day,
    apiaryId: v.apiaryId,
    queenDisposition: (QUEEN_DISPOSITIONS as readonly string[]).includes(v.queenDisposition)
      ? (v.queenDisposition as QueenDisposition)
      : '',
  };
}

function toInput(v: Values, motherApiaryId: string): SplitInput {
  const notes = v.notes.trim();
  return {
    date: toInstant(v.day, ''),
    newHiveName: v.newHiveName.trim(),
    ...(v.apiaryId && v.apiaryId !== motherApiaryId ? { apiaryId: v.apiaryId } : {}),
    framesMoved: v.frames.filter((r) => countOf(r) > 0).map((r) => ({ boxId: r.boxId, count: countOf(r) })),
    queenDisposition: v.queenDisposition as QueenDisposition,
    ...(notes ? { notes: v.notes } : {}),
  };
}

/** Why the split failed, by status and in the UI's words. */
function SplitError({ error }: { error: unknown }) {
  const { t } = useTranslation();
  if (!error) return null;
  const key = { 400: 'split.error.stale', 403: 'split.error.forbidden', 404: 'split.error.notFound' }[statusOf(error)];
  if (!key) return <MutationError error={error} />;
  return (
    <Alert role="alert" variant="destructive">
      <AlertDescription>{t(key)}</AlertDescription>
    </Alert>
  );
}

/** "Schritt 1 von 3" with the names of the steps; the current one has aria-current. */
function StepIndicator({ step }: { step: SplitStep }) {
  const { t } = useTranslation();
  return (
    <div className="flex flex-col gap-2">
      <p className="text-label-large text-on-surface-variant">
        {step <= 3 ? t('split.stepOf', { n: step, total: STEPS.length }) : t('split.summary.title')}
      </p>
      <ol className="flex flex-wrap gap-2" aria-label={t('split.steps')}>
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
            {t(`split.step${n}.title`)}
          </li>
        ))}
      </ol>
    </div>
  );
}

function FramesStep({ form, totalError }: { form: UseFormReturn<Values>; totalError: string | null }) {
  const { t } = useTranslation();
  const rows = form.watch('frames');
  const errors = form.formState.errors.frames;
  const sum = total(rows);
  return (
    <div className="flex flex-col gap-4">
      <p className="text-body-medium text-on-surface-variant">{t('split.step1.hint')}</p>
      <div className="medium:grid-cols-2 grid gap-3">
        {rows.map((r, i) => (
          <Field
            key={r.boxId}
            label={t('split.step1.box', { n: i + 1 })}
            hint={t('split.step1.of', { max: r.max })}
            error={errors?.[i]?.count}
          >
            <Input inputMode="numeric" autoComplete="off" {...form.register(`frames.${i}.count`)} />
          </Field>
        ))}
      </div>
      <p className="text-body-large" aria-live="polite">
        {t('split.step1.total', { count: sum })}
      </p>
      {totalError && (
        <p role="alert" className="text-body-medium text-error">
          {t(totalError, { max: MAX_SPLIT_FRAMES })}
        </p>
      )}
    </div>
  );
}

function HiveStep({ form, targets }: { form: UseFormReturn<Values>; targets: Apiary[] }) {
  const { t } = useTranslation();
  const errors = form.formState.errors;
  return (
    <div className="flex flex-col gap-4">
      <Field label={t('split.step2.name')} error={errors.newHiveName}>
        <Input autoComplete="off" maxLength={MAX_HIVE_NAME} {...form.register('newHiveName')} />
      </Field>
      <Field label={t('split.step2.date')} hint={t('split.step2.dateHint')} error={errors.day}>
        <Input type="date" required {...form.register('day')} />
      </Field>
      {targets.length > 1 ? (
        <Field label={t('split.step2.apiary')} hint={t('split.step2.apiaryHint')}>
          <select className={selectClass()} {...form.register('apiaryId')}>
            {targets.map((a) => (
              <option key={a.id} value={a.id}>
                {a.name}
              </option>
            ))}
          </select>
        </Field>
      ) : (
        <div className="flex flex-col gap-1">
          <p className="text-label-large">{t('split.step2.apiary')}</p>
          <p className="text-body-large">{targets[0]?.name}</p>
          <p className="text-body-small text-on-surface-variant">{t('split.step2.apiaryOnly')}</p>
        </div>
      )}
    </div>
  );
}

/** The options name the current queen of the mother where she stays or moves. */
function QueenStep({ form, queen }: { form: UseFormReturn<Values>; queen: ActiveQueen | null }) {
  const { t } = useTranslation();
  const hint = useQueenHintText();
  const id = useId();
  const errors = form.formState.errors;
  const label = (q: QueenDisposition) =>
    queen && q !== 'NEW_IS_QUEENLESS' ? t('split.step3.withQueen', { option: t(`queenDisposition.${q}`), queen: hint(queen) }) : t(`queenDisposition.${q}`);
  return (
    <div className="flex flex-col gap-4">
      <fieldset
        className="flex flex-col gap-1"
        aria-describedby={errors.queenDisposition ? `${id}-error` : undefined}
        aria-invalid={errors.queenDisposition ? true : undefined}
      >
        <legend className="text-title-small mb-2">{t('split.step3.queen')}</legend>
        {QUEEN_DISPOSITIONS.map((q) => (
          <label key={q} className="text-body-large flex min-h-12 items-center gap-3">
            <input type="radio" value={q} className="accent-primary size-5" {...form.register('queenDisposition')} />
            {label(q)}
          </label>
        ))}
        {errors.queenDisposition?.message && (
          <p id={`${id}-error`} className="text-body-small text-error">
            {t(errors.queenDisposition.message)}
          </p>
        )}
      </fieldset>
      <Field label={t('split.step3.notes')} hint={t('split.step3.notesHint')} error={errors.notes}>
        <Textarea rows={4} maxLength={MAX_NOTES} {...form.register('notes')} />
      </Field>
    </div>
  );
}

function Summary({ form, targets }: { form: UseFormReturn<Values>; targets: Apiary[] }) {
  const { t, i18n } = useTranslation();
  const v = form.getValues();
  const rows = v.frames.map((r, i) => ({ n: i + 1, count: countOf(r) })).filter((r) => r.count > 0);
  const item = (label: string, value: ReactNode) => (
    <div>
      <dt className="text-label-medium text-on-surface-variant">{label}</dt>
      <dd className="text-body-large break-words whitespace-pre-wrap">{value}</dd>
    </div>
  );
  return (
    <dl className="bg-surface-container-low grid gap-3 rounded-large p-4">
      {item(
        t('split.summary.frames'),
        <>
          {rows.map((r) => t('split.summary.boxFrames', { n: r.n, count: r.count })).join(', ')}
          {' · '}
          {t('split.step1.total', { count: total(v.frames) })}
        </>,
      )}
      {item(t('split.step2.name'), v.newHiveName.trim())}
      {item(t('split.step2.date'), /^\d{4}-\d{2}-\d{2}$/.test(v.day) ? formatDate(toInstant(v.day, ''), i18n.language) : v.day)}
      {item(t('split.step2.apiary'), targets.find((a) => a.id === v.apiaryId)?.name ?? '')}
      {item(t('split.step3.queen'), v.queenDisposition ? t(`queenDisposition.${v.queenDisposition}`) : '')}
      {v.notes.trim() && item(t('split.step3.notes'), v.notes)}
    </dl>
  );
}

interface Start {
  values: Values;
  step: SplitStep;
  changed: boolean;
}

function SplitForm({
  hive,
  targets,
  start,
  split,
  onStale,
}: {
  hive: Hive;
  targets: Apiary[];
  start: Start;
  split: ReturnType<typeof useSplitHive>;
  /** After a 400: the values go back to the hive as it loads anew. */
  onStale: (v: Values) => void;
}) {
  const { t } = useTranslation();
  const navigate = useNavigate();
  const offline = useOfflineReason();
  const laterId = useId();
  const form = useForm<Values>({ resolver: zodResolver(schema), defaultValues: start.values });
  const [step, setStep] = useState<SplitStep>(start.step);
  const [totalError, setTotalError] = useState<string | null>(null);
  const [laterFailed, setLaterFailed] = useState(false);
  const heading = useRef<HTMLHeadingElement>(null);
  const first = useRef(true);
  const dirty = form.formState.isDirty;

  // The focus goes to the heading of each new step.
  useEffect(() => {
    if (first.current) {
      first.current = false;
      return;
    }
    heading.current?.focus();
  }, [step]);

  // Leaving the browser with entries asks first, as in the box editor.
  useEffect(() => {
    if (!dirty) return;
    const ask = (e: BeforeUnloadEvent) => e.preventDefault();
    window.addEventListener('beforeunload', ask);
    return () => window.removeEventListener('beforeunload', ask);
  }, [dirty]);

  const go = (to: SplitStep) => {
    split.reset();
    setStep(to);
  };

  const next = async () => {
    if (step === 4) return;
    const ok = await form.trigger([...STEP_FIELDS[step]]);
    if (step === 1) {
      const sum = total(form.getValues('frames'));
      const err = sum < 1 ? 'validation.splitNone' : sum > MAX_SPLIT_FRAMES ? 'validation.splitTooMany' : null;
      setTotalError(err);
      if (err || !ok) return;
    }
    if (!ok) return;
    go((step + 1) as SplitStep);
  };

  const later = () => {
    if (saveSplitDraft(hive.id, draftOf(form.getValues(), step))) navigate(`/hives/${hive.id}`);
    else setLaterFailed(true);
  };

  const submit = form.handleSubmit((v) =>
    split.mutate(toInput(v, hive.apiaryId), {
      onSuccess: (res) => {
        dropSplitDraft(hive.id);
        navigate(`/hives/${res.newHiveId}`, { replace: true });
      },
      onError: (e) => {
        if (statusOf(e) === 400) {
          setStep(1);
          onStale(form.getValues());
        }
      },
    }),
  );

  return (
    <form
      noValidate
      className="flex flex-col gap-4"
      onSubmit={(e) => {
        e.preventDefault();
        // Enter in a field goes on; only the summary sends.
        if (step === 4) void submit(e);
        else void next();
      }}
    >
      <StepIndicator step={step} />
      <h2 ref={heading} tabIndex={-1} className="text-title-large outline-none">
        {step <= 3 ? t(`split.step${step}.title`) : t('split.summary.title')}
      </h2>
      {start.changed && (
        <Alert role="status">
          <AlertDescription>{t('split.changed')}</AlertDescription>
        </Alert>
      )}
      {step === 1 && <FramesStep form={form} totalError={totalError} />}
      {step === 2 && <HiveStep form={form} targets={targets} />}
      {step === 3 && <QueenStep form={form} queen={hive.activeQueen ?? null} />}
      {step === 4 && <Summary form={form} targets={targets} />}
      <SplitError error={split.error} />
      {step === 4 && offline.reason}
      <div className="flex flex-wrap gap-2">
        {step > 1 && (
          <Button type="button" variant="outline" onClick={() => go((step - 1) as SplitStep)}>
            <ArrowLeft aria-hidden="true" />
            {t('split.back')}
          </Button>
        )}
        {step < 4 ? (
          <Button type="submit">
            {t('split.next')}
            <ArrowRight aria-hidden="true" />
          </Button>
        ) : (
          <Button type="submit" disabled={split.isPending || !offline.online} aria-describedby={offline.describedBy}>
            <Split aria-hidden="true" />
            {t('split.submit')}
          </Button>
        )}
        <Button type="button" variant="ghost" onClick={later} aria-describedby={laterId}>
          <Bookmark aria-hidden="true" />
          {t('split.later.button')}
        </Button>
      </div>
      <p id={laterId} className="text-body-small text-on-surface-variant">
        {t('split.later.hint')}
      </p>
      {laterFailed && (
        <p role="alert" className="text-body-medium text-error">
          {t('split.later.failed')}
        </p>
      )}
    </form>
  );
}

function defaults(hive: Hive, t: (k: string, o?: Record<string, unknown>) => string): Values {
  return {
    frames: broodBoxes(hive).map((b) => ({ boxId: b.id, max: b.frameCount, count: '0' })),
    newHiveName: t('split.defaultName', { name: hive.name }),
    day: localDay(new Date().toISOString()),
    apiaryId: hive.apiaryId,
    queenDisposition: '',
    notes: '',
  };
}

export function SplitWizardPage() {
  const { t } = useTranslation();
  const { id = '' } = useParams();
  const [params] = useSearchParams();
  const resume = params.get('resume') === '1';
  const hive = useHive(id);
  const apiary = useApiary(hive.data?.apiaryId);
  const apiaries = useApiaries();
  const split = useSplitHive(id);
  const { editHives } = usePermissions();
  // Values before a 400, to fit them to the hive as it loads anew.
  const [carry, setCarry] = useState<Values | null>(null);

  const gone = hive.isError && statusOf(hive.error) === 404;
  const archived = hive.data?.status === 'ARCHIVED';
  useEffect(() => {
    if (gone || archived) dropSplitDraft(id);
  }, [gone, archived, id]);

  const h = hive.data;
  const a = apiary.data;
  const targets = useMemo(() => (a ? targetApiaries(a, apiaries.data?.apiaries ?? []) : []), [a, apiaries.data]);
  const boxes = useMemo(() => (h ? broodBoxes(h) : []), [h]);
  // A new form when the boxes or the choice of apiaries change (after a 400).
  const key = [...boxes.map((b) => `${b.id}:${b.frameCount}`), '|', ...targets.map((x) => x.id)].join(',');

  const start = useMemo((): Start | null => {
    if (!h || !a || boxes.length === 0) return null;
    const base = defaults(h, t);
    if (carry) {
      const frames = Object.fromEntries(carry.frames.map((r) => [r.boxId, countOf(r)]));
      const r = restore(boxes, targets, h.apiaryId, { frames, apiaryId: carry.apiaryId });
      return { values: { ...carry, frames: r.frames, apiaryId: r.apiaryId }, step: 1, changed: r.changed };
    }
    const draft = resume ? loadSplitDraft(h.id) : null;
    if (!draft) return { values: base, step: 1, changed: false };
    const r = restore(boxes, targets, h.apiaryId, draft);
    return {
      values: {
        ...base,
        frames: r.frames,
        apiaryId: r.apiaryId,
        newHiveName: draft.newHiveName,
        day: draft.day,
        queenDisposition: draft.queenDisposition,
      },
      step: draft.step,
      changed: r.changed,
    };
    // key stands for boxes and targets; each form takes its start once.
  }, [key, carry, !!h, !!a]);

  for (const q of [hive, apiary, apiaries]) {
    if (q.isPending) return <Loading />;
    if (q.isError) return <ErrorView error={q.error} retry={() => void q.refetch()} />;
  }
  if (!h || !a) return <Loading />;
  if (!editHives(a.role) || archived) return <ForbiddenPage />;

  return (
    <>
      <PageHeader
        title={t('split.title')}
        crumbs={[
          { label: a.name, to: `/apiaries/${a.id}` },
          { label: h.name, to: `/hives/${h.id}` },
          { label: t('split.title') },
        ]}
        subtitle={t('split.subtitle', { name: h.name })}
      />
      {start ? (
        <SplitForm
          key={key}
          hive={h}
          targets={targets}
          start={start}
          split={split}
          onStale={(v) => {
            setCarry(v);
            void hive.refetch();
          }}
        />
      ) : (
        <div className="flex flex-col items-start gap-3">
          <p className="text-body-large text-on-surface-variant">{t('split.noBrood')}</p>
          <Button asChild variant="outline">
            <Link to={`/hives/${h.id}`}>{t('split.toHive')}</Link>
          </Button>
        </div>
      )}
    </>
  );
}
