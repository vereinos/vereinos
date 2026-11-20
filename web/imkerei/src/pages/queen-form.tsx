// The assistant "Königin eintragen" / "Umweiseln" / editing a queen (W4),
// after the queen dialog of Stockkarte (apps/frontend/src/pages/hive,
// queen form) without breeding: two steps instead of a dialog
// (architecture 7). "Später" keeps the steps on this device
// (lib/drafts.ts), never line and notes; "Jetzt nicht" leaves without
// saving.
import { zodResolver } from '@hookform/resolvers/zod';
import { ArrowLeft, ArrowRight, Bookmark, Check, X } from 'lucide-react';
import { type ReactNode, useEffect, useId, useMemo, useRef, useState } from 'react';
import { useForm, type UseFormReturn } from 'react-hook-form';
import { useTranslation } from 'react-i18next';
import { useNavigate, useParams, useSearchParams } from 'react-router';
import { z } from 'zod';
import { Alert, AlertDescription } from '@vereinos/ui/components/alert';
import { Button } from '@vereinos/ui/components/button';
import { Input } from '@vereinos/ui/components/input';
import { Textarea } from '@vereinos/ui/components/textarea';
import { useApiary, useHive } from '@/api/hooks';
import { useHiveQueens, useSaveQueen } from '@/api/queen-hooks';
import { Field, selectClass } from '@/components/field';
import { useOfflineReason } from '@/components/offline-reason';
import { PageHeader } from '@/components/page';
import { QueenColorDot, useQueenHintText } from '@/components/queen';
import { ErrorView, ForbiddenPage, Loading, MutationError } from '@/components/states';
import { dropQueenDraft, loadQueenDraft, type QueenDraft, saveQueenDraft } from '@/lib/drafts';
import { formatDate, localDay, toInstant } from '@/lib/format';
import { usePermissions } from '@/lib/permissions';
import { queenColor } from '@/lib/queens';
import { MAX_QUEEN_LINE, MAX_QUEEN_NOTES, QUEEN_SOURCES, type QueenDetail, type QueenInput, type QueenSource } from '@/types';

type Step = 1 | 2;
const STEPS = [1, 2] as const;

const schema = z.object({
  year: z
    .string()
    .trim()
    .refine((v) => v === '' || (/^\d{4}$/.test(v) && Number(v) >= 1900 && Number(v) <= 2200), 'queen.form.yearError'),
  marked: z.boolean(),
  clipped: z.boolean(),
  source: z.string().refine((v) => v === '' || (QUEEN_SOURCES as readonly string[]).includes(v)),
  day: z
    .string()
    .regex(/^\d{4}-\d{2}-\d{2}$/, 'queen.form.dayError')
    .refine((v) => localDay(new Date().toISOString()) >= v, 'queen.form.dayFuture'),
  line: z.string().max(MAX_QUEEN_LINE, 'validation.tooLong'),
  notes: z.string().max(MAX_QUEEN_NOTES, 'validation.tooLong'),
});

type Values = z.infer<typeof schema>;

const STEP_FIELDS = { 1: ['year', 'marked', 'clipped', 'source'], 2: ['day', 'line', 'notes'] } as const;

const yearOf = (v: string): number | null => (/^\d{4}$/.test(v.trim()) ? Number(v.trim()) : null);
const sourceOf = (v: string): QueenSource | null => ((QUEEN_SOURCES as readonly string[]).includes(v) ? (v as QueenSource) : null);

/** The body of POST or PATCH; hiveId only for a new queen. */
export function toQueenInput(v: Values, hiveId?: string): QueenInput {
  const line = v.line.trim();
  const notes = v.notes.trim();
  return {
    ...(hiveId ? { hiveId } : {}),
    year: yearOf(v.year),
    marked: v.marked,
    clipped: v.clipped,
    source: sourceOf(v.source),
    line: line || null,
    notes: notes || null,
    installedAt: toInstant(v.day, ''),
  };
}

/** What "Später" keeps: no line, no notes. */
function draftOf(v: Values, step: Step, queenId: string): QueenDraft {
  return {
    savedAt: new Date().toISOString(),
    step,
    queenId,
    year: v.year,
    marked: v.marked,
    clipped: v.clipped,
    source: sourceOf(v.source) ?? '',
    day: v.day,
  };
}

function StepIndicator({ step }: { step: Step }) {
  const { t } = useTranslation();
  return (
    <div className="flex flex-col gap-2">
      <p className="text-label-large text-on-surface-variant">{t('queen.form.stepOf', { n: step, total: STEPS.length })}</p>
      <ol className="flex flex-wrap gap-2" aria-label={t('queen.form.steps')}>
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
            {t(`queen.form.step${n}`)}
          </li>
        ))}
      </ol>
    </div>
  );
}

/** The colour of the year as it is typed, with its name. */
function LiveColor({ year, marked }: { year: string; marked: boolean }) {
  const { t } = useTranslation();
  const color = queenColor(yearOf(year));
  return (
    <p className="text-body-large flex items-center gap-2" aria-live="polite" data-testid="queen-live-color">
      {color && <QueenColorDot color={color} />}
      {color ? t(marked ? 'queen.form.colorLive' : 'queen.form.yearColorLive', { color: t(`queen.color.${color}`) }) : t('queen.noColor')}
    </p>
  );
}

function QueenStep({ form }: { form: UseFormReturn<Values> }) {
  const { t } = useTranslation();
  const errors = form.formState.errors;
  const year = form.watch('year');
  const marked = form.watch('marked');
  return (
    <div className="flex flex-col gap-4">
      <Field label={t('queen.form.year')} hint={t('queen.form.yearHint')} error={errors.year}>
        <Input inputMode="numeric" autoComplete="off" maxLength={4} {...form.register('year')} />
      </Field>
      <LiveColor year={year} marked={marked} />
      <label className="text-body-large flex min-h-12 items-center gap-3">
        <input type="checkbox" className="accent-primary size-5" {...form.register('marked')} />
        {t('queen.form.marked')}
      </label>
      <label className="text-body-large flex min-h-12 items-center gap-3">
        <input type="checkbox" className="accent-primary size-5" {...form.register('clipped')} />
        {t('queen.form.clipped')}
      </label>
      <Field label={t('queen.form.source')}>
        <select className={selectClass()} {...form.register('source')}>
          <option value="">{t('queen.notSet')}</option>
          {QUEEN_SOURCES.map((s) => (
            <option key={s} value={s}>
              {t(`queen.source.${s}`)}
            </option>
          ))}
        </select>
      </Field>
    </div>
  );
}

function InstallStep({ form }: { form: UseFormReturn<Values> }) {
  const { t, i18n } = useTranslation();
  const errors = form.formState.errors;
  const v = form.watch();
  const item = (label: string, value: ReactNode) => (
    <div>
      <dt className="text-label-medium text-on-surface-variant">{label}</dt>
      <dd className="text-body-large break-words whitespace-pre-wrap">{value}</dd>
    </div>
  );
  const color = queenColor(yearOf(v.year));
  const yesNo = (b: boolean) => (b ? t('queen.yes') : t('queen.no'));
  return (
    <div className="flex flex-col gap-4">
      <Field label={t('queen.form.day')} error={errors.day}>
        <Input type="date" required max={localDay(new Date().toISOString())} {...form.register('day')} />
      </Field>
      <Field label={t('queen.form.line')} error={errors.line}>
        <Input autoComplete="off" maxLength={MAX_QUEEN_LINE} {...form.register('line')} />
      </Field>
      <Field label={t('queen.form.notes')} hint={t('queen.form.notesHint')} error={errors.notes}>
        <Textarea rows={3} maxLength={MAX_QUEEN_NOTES} {...form.register('notes')} />
      </Field>
      <h3 className="text-title-medium">{t('queen.form.summary')}</h3>
      <dl className="bg-surface-container-low medium:grid-cols-2 grid gap-3 rounded-large p-4" data-testid="queen-summary">
        {item(t('queen.field.year'), yearOf(v.year) ?? t('queen.notSet'))}
        {item(
          t(v.marked ? 'queen.field.markColor' : 'queen.field.yearColor'),
          color ? (
            <span className="inline-flex items-center gap-2">
              <QueenColorDot color={color} />
              {t(`queen.color.${color}`)}
            </span>
          ) : (
            t('queen.noColor')
          ),
        )}
        {item(t('queen.field.marked'), yesNo(v.marked))}
        {item(t('queen.field.clipped'), yesNo(v.clipped))}
        {item(t('queen.field.source'), sourceOf(v.source) ? t(`queen.source.${v.source}`) : t('queen.notSet'))}
        {item(t('queen.field.since'), /^\d{4}-\d{2}-\d{2}$/.test(v.day) ? formatDate(toInstant(v.day, ''), i18n.language) : v.day)}
        {v.line.trim() && item(t('queen.field.line'), v.line.trim())}
      </dl>
    </div>
  );
}

function QueenForm({
  hiveId,
  queenId,
  start,
  startStep,
  replacing,
}: {
  hiveId: string;
  /** The queen being edited; '' for a new one. */
  queenId: string;
  start: Values;
  startStep: Step;
  /** The current queen a new one replaces, as text; null when none. */
  replacing: string | null;
}) {
  const { t } = useTranslation();
  const navigate = useNavigate();
  const offline = useOfflineReason();
  const save = useSaveQueen(queenId || undefined);
  const form = useForm<Values>({ resolver: zodResolver(schema), defaultValues: start });
  const [step, setStep] = useState<Step>(startStep);
  const [laterFailed, setLaterFailed] = useState(false);
  const laterId = useId();
  const heading = useRef<HTMLHeadingElement>(null);
  const first = useRef(true);

  useEffect(() => {
    if (first.current) {
      first.current = false;
      return;
    }
    heading.current?.focus();
  }, [step]);

  const back = () => navigate(`/hives/${hiveId}`);
  const next = async () => {
    if (await form.trigger([...STEP_FIELDS[1]])) setStep(2);
  };
  const later = () => {
    if (saveQueenDraft(hiveId, draftOf(form.getValues(), step, queenId))) back();
    else setLaterFailed(true);
  };
  const notNow = () => {
    dropQueenDraft(hiveId);
    back();
  };
  const submit = form.handleSubmit((v) =>
    save.mutate(toQueenInput(v, queenId ? undefined : hiveId), {
      onSuccess: () => {
        dropQueenDraft(hiveId);
        navigate(`/hives/${hiveId}`, { replace: true });
      },
    }),
  );

  return (
    <form
      noValidate
      className="flex flex-col gap-4"
      onSubmit={(e) => {
        e.preventDefault();
        if (step === 2) void submit(e);
        else void next();
      }}
    >
      <StepIndicator step={step} />
      <h2 ref={heading} tabIndex={-1} className="text-title-large outline-none">
        {t(`queen.form.step${step}`)}
      </h2>
      {replacing && (
        <Alert role="status">
          <AlertDescription>{t('queen.form.requeenHint', { queen: replacing })}</AlertDescription>
        </Alert>
      )}
      {step === 1 && <QueenStep form={form} />}
      {step === 2 && <InstallStep form={form} />}
      <MutationError error={save.error} />
      {step === 2 && offline.reason}
      <div className="flex flex-wrap gap-2">
        {step === 2 && (
          <Button type="button" variant="outline" onClick={() => setStep(1)}>
            <ArrowLeft aria-hidden="true" />
            {t('queen.form.back')}
          </Button>
        )}
        {step === 1 ? (
          <Button type="submit">
            {t('queen.form.next')}
            <ArrowRight aria-hidden="true" />
          </Button>
        ) : (
          <Button type="submit" disabled={save.isPending || !offline.online} aria-describedby={offline.describedBy}>
            <Check aria-hidden="true" />
            {t('queen.form.save')}
          </Button>
        )}
        <Button type="button" variant="ghost" onClick={later} aria-describedby={laterId}>
          <Bookmark aria-hidden="true" />
          {t('queen.form.later')}
        </Button>
        <Button type="button" variant="ghost" onClick={notNow}>
          <X aria-hidden="true" />
          {t('queen.form.notNow')}
        </Button>
      </div>
      <p id={laterId} className="text-body-small text-on-surface-variant">
        {t('queen.form.laterHint')}
      </p>
      {laterFailed && (
        <p role="alert" className="text-body-medium text-error">
          {t('queen.form.laterFailed')}
        </p>
      )}
    </form>
  );
}

function valuesOf(q: QueenDetail | undefined): Values {
  const today = localDay(new Date().toISOString());
  if (!q) return { year: String(new Date().getFullYear()), marked: false, clipped: false, source: '', day: today, line: '', notes: '' };
  return {
    year: q.year === null ? '' : String(q.year),
    marked: q.marked,
    clipped: q.clipped,
    source: q.source ?? '',
    day: q.installedAt ? localDay(q.installedAt) : today,
    line: q.line ?? '',
    notes: q.notes ?? '',
  };
}

export function QueenFormPage() {
  const { t } = useTranslation();
  const { id = '' } = useParams();
  const [params] = useSearchParams();
  const hive = useHive(id);
  const apiary = useApiary(hive.data?.apiaryId);
  const queens = useHiveQueens(id);
  const { editHives } = usePermissions();
  const hintText = useQueenHintText();
  const draft = useMemo(() => (params.get('resume') === '1' ? loadQueenDraft(id) : null), [id, params]);
  const queenId = draft?.queenId ?? params.get('edit') ?? '';

  for (const q of [hive, apiary, queens]) {
    if (q.isPending) return <Loading />;
    if (q.isError) return <ErrorView error={q.error} retry={() => void q.refetch()} />;
  }
  const h = hive.data;
  const a = apiary.data;
  if (!h || !a) return <Loading />;
  if (!editHives(a.role) || h.status === 'ARCHIVED') return <ForbiddenPage />;
  const editing = queenId ? queens.data?.find((q) => q.id === queenId && q.hiveId === h.id) : undefined;
  // A queen gone from the hive since: start anew.
  const mode = editing ? 'edit' : h.activeQueen ? 'requeen' : 'new';
  let start = valuesOf(editing);
  if (draft && (draft.queenId === '' || editing)) {
    start = { ...start, year: draft.year, marked: draft.marked, clipped: draft.clipped, source: draft.source, day: draft.day };
  }
  const title = t(mode === 'edit' ? 'queen.form.titleEdit' : mode === 'requeen' ? 'queen.form.titleRequeen' : 'queen.form.titleNew');

  return (
    <>
      <PageHeader
        title={title}
        crumbs={[
          { label: a.name, to: `/apiaries/${a.id}` },
          { label: h.name, to: `/hives/${h.id}` },
          { label: title },
        ]}
        subtitle={t('queen.form.subtitle', { name: h.name })}
      />
      {/* Not keyed by mode: after saving, the hive loads anew with the new queen, and a new form would lose the navigation of the save. */}
      <QueenForm
        key={editing?.id ?? 'new'}
        hiveId={h.id}
        queenId={editing?.id ?? ''}
        start={start}
        startStep={draft && (draft.queenId === '' || editing) ? draft.step : 1}
        replacing={mode === 'requeen' && h.activeQueen ? hintText(h.activeQueen) : null}
      />
    </>
  );
}
