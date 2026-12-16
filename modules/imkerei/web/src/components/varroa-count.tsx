// Varroa counts at the hive (W1): the dialog that records one (natural
// fall on the board, sugar roll, alcohol wash) with its result against the
// threshold of the keeper, the section of the hive page with the course
// and the list, and the badge "Behandlung nötig". A dialog, not a
// wizard: one input. Saved through lib/save.ts with an ID of its own;
// without network it waits in the offline queue (varroaCount.create).
import { Bug, Trash2 } from 'lucide-react';
import { useId, useState } from 'react';
import type { FieldError } from 'react-hook-form';
import type { TFunction } from 'i18next';
import { useTranslation } from 'react-i18next';
import { Link } from 'react-router';
import { Alert, AlertDescription, AlertTitle } from '@vereinos/ui/components/alert';
import { Badge } from '@vereinos/ui/components/badge';
import { Button } from '@vereinos/ui/components/button';
import { Input } from '@vereinos/ui/components/input';
import { Textarea } from '@vereinos/ui/components/textarea';
import { cn } from '@vereinos/ui/lib/utils';
import { useQueryClient } from '@tanstack/react-query';
import { useSubmit } from '@/api/hooks';
import { useDeleteVarroaCount, useTreatmentNeeded, useVarroaCounts, useVarroaThresholds, varroaKeys } from '@/api/varroa-hooks';
import { niceTicks, type Series } from '@/lib/charts';
import { formatNumber } from '@/lib/format';
import { createVarroaCountCommand, newId } from '@/lib/save';
import { formatDay } from '@/lib/stock-units';
import { addDays, dayOf, monthOf, type ShownCount, thresholdFor, varroaValue } from '@/lib/varroa';
import type { InspectionCreateState } from '@/pages/inspection-form';
import {
  MAX_VARROA_DAYS,
  MAX_VARROA_GRAMS,
  MAX_VARROA_MITES,
  MAX_VARROA_NOTE,
  MIN_VARROA_DAYS,
  MIN_VARROA_GRAMS,
  VARROA_METHODS,
  type VarroaCountInput,
  type VarroaMethod,
  type VarroaThresholds,
} from '@/types/varroa';
import { ConfirmDialog } from './confirm-dialog';
import { Field } from './field';
import { LineChart } from './line-chart';
import { Modal } from './modal';
import { useOfflineReason } from './offline-reason';
import { Loading, SaveError, statusOf } from './states';

/** The days the board stays in when nothing else is said (Stockkarte: 3-day diagnosis). */
export const DEFAULT_BOARD_DAYS = 3;

/** The name of a month in the language of the page. */
export function monthName(month: number, lang: string): string {
  return new Intl.DateTimeFormat(lang, { month: 'long' }).format(new Date(2026, month - 1, 1));
}

/** A day yyyy-mm-dd as the page shows it. */
export const showDay = (day: string, lang: string) => formatDay(`${day}T00:00:00.000Z`, lang);

const isFall = (m: VarroaMethod) => m === 'NATURAL_FALL';

/** "7 Milben je Tag" or "1,2 Milben je 10 g (…)". */
export function valueText(t: TFunction, method: VarroaMethod, value: number, lang: string): string {
  return t(isFall(method) ? 'varroa.perDay' : 'varroa.per10g', { value: formatNumber(value, lang) });
}

/** "Schwelle im Juli: 10 Milben je Tag", "keine Schwelle", or unknown without network. */
function thresholdText(
  t: TFunction,
  method: VarroaMethod,
  threshold: number | null | undefined,
  day: string,
  lang: string,
): string {
  const month = monthName(monthOf(day), lang);
  if (threshold === undefined) return t('varroa.thresholdUnknown');
  if (threshold === null) return t('varroa.noThreshold', { month });
  return t(isFall(method) ? 'varroa.thresholdPerDay' : 'varroa.thresholdPer10g', { month, value: formatNumber(threshold, lang) });
}

const WHOLE = /^\d+$/;
const whole = (v: string, min: number, max: number): number | null => {
  const s = v.trim();
  if (!WHOLE.test(s)) return null;
  const n = Number(s);
  return n >= min && n <= max ? n : null;
};

const err = (message: string): FieldError => ({ type: 'custom', message });

/**
 * The segmented buttons of the method: always one row of equal thirds, a
 * long name wraps inside its segment, so the rounded ends stay at the ends.
 */
function MethodSegments({ value, onChange }: { value: VarroaMethod; onChange: (m: VarroaMethod) => void }) {
  const { t } = useTranslation();
  return (
    <div className="flex flex-col gap-1.5">
      <span className="text-title-small">{t('varroa.method')}</span>
      <div role="group" aria-label={t('varroa.method')} className="grid grid-cols-3">
        {VARROA_METHODS.map((m, i) => (
          <button
            key={m}
            type="button"
            aria-pressed={value === m}
            onClick={() => onChange(m)}
            className={cn(
              'border-outline text-label-large inline-flex min-h-12 min-w-0 items-center justify-center border px-2 py-1 text-center hyphens-auto wrap-anywhere focus-visible:z-10 focus-visible:outline-3 focus-visible:outline-solid focus-visible:outline-ring',
              value === m ? 'bg-secondary-container text-on-secondary-container' : 'text-on-surface',
              i === 0 ? 'rounded-l-full' : '-ml-px',
              i === VARROA_METHODS.length - 1 && 'rounded-r-full',
            )}
          >
            {t(`varroa.methods.${m}`)}
          </button>
        ))}
      </div>
    </div>
  );
}

export interface VarroaHive {
  id: string;
  name: string;
  apiaryId: string;
}

/**
 * Records a count of a hive. The result shows at once with the threshold
 * of the keeper for the month of the count. Escape and "Abbrechen" close
 * it without saving.
 */
export function VarroaCountDialog({
  open,
  hive,
  apiaryName,
  onClose,
  onSaved,
}: {
  open: boolean;
  hive: VarroaHive;
  apiaryName: string;
  onClose: () => void;
  onSaved?: (queued: boolean) => void;
}) {
  const { t, i18n } = useTranslation();
  const lang = i18n.language;
  const titleId = useId();
  const resultId = useId();
  const qc = useQueryClient();
  const offline = useOfflineReason({ queue: true });
  const save = useSubmit();
  const thresholds = useVarroaThresholds(hive.apiaryId, open);
  const today = dayOf(new Date());
  const [method, setMethod] = useState<VarroaMethod>('NATURAL_FALL');
  const [date, setDate] = useState(today);
  const [days, setDays] = useState(String(DEFAULT_BOARD_DAYS));
  const [mites, setMites] = useState('');
  const [grams, setGrams] = useState('');
  const [note, setNote] = useState('');
  const [tried, setTried] = useState(false);

  const fall = isFall(method);
  const nMites = whole(mites, 0, MAX_VARROA_MITES);
  const nDays = whole(days, MIN_VARROA_DAYS, MAX_VARROA_DAYS);
  const nGrams = whole(grams, MIN_VARROA_GRAMS, MAX_VARROA_GRAMS);
  const dateOk = /^\d{4}-\d{2}-\d{2}$/.test(date) && date <= today;
  const ok = nMites !== null && dateOk && (fall ? nDays !== null : nGrams !== null);
  const value = ok ? varroaValue(method, nMites, nDays ?? 0, nGrams ?? 0) : null;
  const known: VarroaThresholds | undefined = thresholds.data;
  const threshold = thresholdFor(known, method, date);

  const close = () => {
    setMethod('NATURAL_FALL');
    setDate(dayOf(new Date()));
    setDays(String(DEFAULT_BOARD_DAYS));
    setMites('');
    setGrams('');
    setNote('');
    setTried(false);
    save.reset();
    onClose();
  };
  const send = () => {
    setTried(true);
    if (!ok) return;
    const trimmed = note.trim();
    const what = { hiveId: hive.id, method, date, days: nDays, mites: nMites, grams: nGrams, note: trimmed };
    save.send(
      `varroa-${hive.id}`,
      what,
      () => {
        const input: VarroaCountInput = { id: newId(), hiveId: hive.id, method, date, mites: nMites };
        if (fall) input.boardInsertedAt = addDays(date, -nDays!);
        else input.beeGrams = nGrams!;
        if (trimmed) input.note = trimmed;
        return createVarroaCountCommand(input);
      },
      {
        onSuccess: (r) => {
          void qc.invalidateQueries({ queryKey: varroaKeys.all });
          close();
          onSaved?.(!!r.queued);
        },
      },
      { hiveId: hive.id, hiveName: hive.name, apiaryName },
    );
  };

  return (
    <Modal open={open} labelledBy={titleId} onClose={close}>
      <form
        noValidate
        className="flex flex-col gap-4"
        onSubmit={(e) => {
          e.preventDefault();
          send();
        }}
      >
        <h2 id={titleId} className="text-headline-small">
          {t('varroa.dialogTitle', { name: hive.name })}
        </h2>
        <MethodSegments value={method} onChange={setMethod} />
        <Field label={t('varroa.date')} error={tried && !dateOk ? err('varroa.invalid.date') : undefined}>
          <Input type="date" max={today} value={date} onChange={(e) => setDate(e.target.value)} />
        </Field>
        {fall ? (
          <Field label={t('varroa.days')} hint={t('varroa.daysHint')} error={tried && nDays === null ? err('varroa.invalid.days') : undefined}>
            <Input inputMode="numeric" autoComplete="off" value={days} onChange={(e) => setDays(e.target.value)} />
          </Field>
        ) : (
          <Field label={t('varroa.grams')} hint={t('varroa.gramsHint')} error={tried && nGrams === null ? err('varroa.invalid.grams') : undefined}>
            <Input inputMode="numeric" autoComplete="off" value={grams} onChange={(e) => setGrams(e.target.value)} />
          </Field>
        )}
        <Field label={t('varroa.mites')} error={tried && nMites === null ? err('varroa.invalid.mites') : undefined}>
          <Input inputMode="numeric" autoComplete="off" data-autofocus value={mites} onChange={(e) => setMites(e.target.value)} />
        </Field>
        <section aria-labelledby={resultId} className="bg-surface-container flex flex-col gap-1 rounded-medium p-3">
          <h3 id={resultId} className="text-title-small">
            {t('varroa.result')}
          </h3>
          {value === null ? (
            <p className="text-body-medium text-on-surface-variant">{t('varroa.resultMissing')}</p>
          ) : (
            <div aria-live="polite" className="flex flex-col gap-1">
              <p className="text-body-large font-medium">{valueText(t, method, value, lang)}</p>
              <p className="text-body-medium text-on-surface-variant">
                {thresholdText(t, method, thresholds.isPending && open ? undefined : threshold, date, lang)}
              </p>
              {typeof threshold === 'number' && (
                <p className={cn('text-body-medium font-medium', value > threshold ? 'text-error' : 'text-on-surface')}>
                  {t(value > threshold ? 'varroa.above' : 'varroa.notAbove')}
                </p>
              )}
            </div>
          )}
        </section>
        <Field label={t('varroa.note')}>
          <Textarea rows={2} maxLength={MAX_VARROA_NOTE} value={note} onChange={(e) => setNote(e.target.value)} />
        </Field>
        <SaveError error={save.error} />
        {offline.reason}
        <div className="flex flex-wrap justify-end gap-2">
          <Button type="button" variant="ghost" onClick={close}>
            {t('action.cancel')}
          </Button>
          <Button type="submit" disabled={save.isPending || !offline.online} aria-describedby={offline.describedBy}>
            {t('action.save')}
          </Button>
        </div>
      </form>
    </Modal>
  );
}

/** The button that opens the dialog; label replaces "Zählung erfassen" (the quick check: "Milben zählen"). */
export function VarroaCountButton({
  hive,
  apiaryName,
  onSaved,
  label,
  variant = 'outline',
}: {
  hive: VarroaHive;
  apiaryName: string;
  onSaved?: (queued: boolean) => void;
  label?: string;
  variant?: 'outline' | 'default' | 'ghost';
}) {
  const { t } = useTranslation();
  const [open, setOpen] = useState(false);
  return (
    <>
      <Button type="button" variant={variant} onClick={() => setOpen(true)}>
        <Bug aria-hidden="true" />
        {label ?? t('varroa.count')}
      </Button>
      <VarroaCountDialog open={open} hive={hive} apiaryName={apiaryName} onClose={() => setOpen(false)} onSaved={onSaved} />
    </>
  );
}

/** "Behandlung nötig" at a hive, while the status of the module says so. */
export function TreatmentBadge({ hiveId }: { hiveId: string }) {
  const { t } = useTranslation();
  const needed = useTreatmentNeeded();
  if (!needed.has(hiveId)) return null;
  return <Badge variant="destructive">{t('varroa.treatmentNeeded')}</Badge>;
}

const toDate = (day: string) => {
  const [y, m, d] = day.split('-').map(Number);
  return new Date(y!, m! - 1, d!);
};

/** The course: mites per day and per 10 g, the thresholds as text in the description. */
function VarroaChart({ counts, thresholds }: { counts: ShownCount[]; thresholds?: VarroaThresholds }) {
  const { t, i18n } = useTranslation();
  const lang = i18n.language;
  const id = useId();
  const valued = counts.filter((c) => c.value !== null).sort((a, b) => a.date.localeCompare(b.date));
  if (valued.length < 2) return <p className="text-body-large text-on-surface-variant">{t('varroa.notEnough')}</p>;
  const series: Series[] = [];
  const names: string[] = [];
  for (const [key, fall] of [
    ['perDay', true],
    ['per10g', false],
  ] as const) {
    const points = valued.filter((c) => isFall(c.method) === fall).map((c) => ({ date: toDate(c.date), value: c.value! }));
    if (points.length === 0) continue;
    series.push({ key, points });
    names.push(t(`varroa.series.${key}`));
  }
  const highest = Math.max(...valued.map((c) => c.value!));
  const ticks = niceTicks(Math.max(highest, 1));
  const last = valued[valued.length - 1]!;
  const threshold = thresholdFor(thresholds, last.method, last.date);
  const latest = [
    t('varroa.chartLatest', { date: showDay(last.date, lang), value: valueText(t, last.method, last.value!, lang) }),
    thresholdText(t, last.method, threshold, last.date, lang),
  ].join(' ');
  const title = t('varroa.chartTitle');
  return (
    <div className="flex min-w-0 flex-col gap-2">
      <h3 id={id} className="text-title-medium">
        {title}
      </h3>
      <LineChart
        series={series}
        names={names}
        max={ticks[ticks.length - 1]!}
        ticks={ticks}
        title={title}
        description={t('varroa.chartDesc', { count: valued.length, latest })}
      />
    </div>
  );
}

const SHOWN = 20;

/**
 * The section "Varroa" of the hive page: the hint "Behandlung nötig", the
 * button to count (from EDITOR on), the course and the counts, the waiting
 * ones of this device among them as "nicht gesendet".
 */
export function VarroaSection({ hive, apiaryName, canEdit }: { hive: VarroaHive; apiaryName: string; canEdit: boolean }) {
  const { t, i18n } = useTranslation();
  const lang = i18n.language;
  const id = useId();
  const counts = useVarroaCounts(hive.id);
  const thresholds = useVarroaThresholds(hive.apiaryId);
  const needed = useTreatmentNeeded().get(hive.id);
  const remove = useDeleteVarroaCount();
  const deleteReason = useOfflineReason();
  const [deleting, setDeleting] = useState<ShownCount | null>(null);
  const [announcement, setAnnouncement] = useState('');
  const lost = counts.isError && statusOf(counts.error) === 0;
  const shown = counts.shown;
  const close = () => {
    remove.reset();
    setDeleting(null);
  };
  return (
    <section className="flex flex-col gap-3" aria-labelledby={`${id}-title`}>
      <h2 id={`${id}-title`} className="text-title-large">
        {t('varroa.title')}
      </h2>
      <p className="text-body-medium text-on-surface-variant">{t('varroa.intro')}</p>
      {needed && needed.threshold !== null && (
        <Alert variant="destructive">
          <AlertTitle>{t('varroa.treatmentNeeded')}</AlertTitle>
          <AlertDescription className="flex flex-col items-start gap-1">
            <p>
              {t('varroa.treatmentNeededText', {
                date: showDay(needed.date, lang),
                value: valueText(t, needed.method, needed.value, lang),
                threshold: formatNumber(needed.threshold, lang),
              })}
            </p>
            {canEdit && (
              <Link
                to={`/hives/${encodeURIComponent(hive.id)}/inspections/create`}
                state={{ action: 'TREATMENT' } satisfies InspectionCreateState}
                className="text-body-large inline-flex min-h-12 items-center font-medium break-words underline underline-offset-4"
              >
                {t('varroa.treatmentRecord')}
              </Link>
            )}
          </AlertDescription>
        </Alert>
      )}
      <p role="status" className="text-body-large empty:hidden">
        {announcement}
      </p>
      {canEdit && (
        <div>
          <VarroaCountButton
            hive={hive}
            apiaryName={apiaryName}
            onSaved={(queued) => setAnnouncement(t(queued ? 'varroa.queued' : 'varroa.saved', { name: hive.name }))}
          />
        </div>
      )}
      {counts.isPending && !lost ? (
        <Loading />
      ) : (
        <>
          {lost && <p className="text-body-medium text-on-surface-variant">{t('varroa.offline')}</p>}
          {shown.length === 0 ? (
            <p className="text-body-large text-on-surface-variant">{t('varroa.empty')}</p>
          ) : (
            <>
              <VarroaChart counts={shown} thresholds={thresholds.data} />
              <h3 id={`${id}-list`} className="text-title-medium">
                {t('varroa.listTitle')}
              </h3>
              <ul aria-labelledby={`${id}-list`} className="divide-outline-variant bg-surface-container-low flex flex-col divide-y rounded-large">
                {shown.slice(0, SHOWN).map((c) => {
                  const when = showDay(c.date, lang);
                  const th = thresholdFor(thresholds.data, c.method, c.date);
                  return (
                    <li key={c.id} className="flex flex-wrap items-start justify-between gap-2 px-4 py-3">
                      <div className="flex min-w-0 flex-col gap-1">
                        <span className="text-body-large flex flex-wrap items-center gap-2">
                          {when}
                          {c.unsent && <Badge variant="outline">{t('varroa.unsent')}</Badge>}
                          {c.value !== null && typeof th === 'number' && c.value > th && (
                            <Badge variant="destructive">{t('varroa.aboveShort')}</Badge>
                          )}
                        </span>
                        <span className="text-body-medium">
                          {t(`varroa.methodNames.${c.method}`)}: {c.value === null ? t('varroa.noValue') : valueText(t, c.method, c.value, lang)}
                        </span>
                        <span className="text-body-small text-on-surface-variant">{thresholdText(t, c.method, th, c.date, lang)}</span>
                        {c.createdByUserName && <span className="text-body-small text-on-surface-variant">{t('varroa.by', { name: c.createdByUserName })}</span>}
                        {c.note && <p className="text-body-medium break-words whitespace-pre-wrap">{c.note}</p>}
                      </div>
                      {c.canDelete && !c.unsent && (
                        <Button
                          type="button"
                          variant="ghost"
                          size="icon"
                          aria-label={t('varroa.deleteNamed', { date: when })}
                          onClick={() => setDeleting(c)}
                          disabled={!deleteReason.online}
                          aria-describedby={deleteReason.describedBy}
                        >
                          <Trash2 aria-hidden="true" />
                        </Button>
                      )}
                    </li>
                  );
                })}
              </ul>
              {shown.some((c) => c.canDelete && !c.unsent) && deleteReason.reason}
            </>
          )}
        </>
      )}
      <ConfirmDialog
        open={!!deleting}
        title={deleting ? t('varroa.deleteTitle', { date: showDay(deleting.date, lang) }) : ''}
        text={t('varroa.deleteText')}
        confirm={t('action.delete')}
        busy={remove.isPending}
        onCancel={close}
        onConfirm={() => deleting && remove.mutate(deleting.id, { onSuccess: close })}
      >
        {!!remove.error && (
          <div className="mb-4">
            <SaveError error={remove.error} />
          </div>
        )}
      </ConfirmDialog>
    </section>
  );
}

/** The hives of an apiary that need a treatment, for the card of "Heute"; hiveNames by id. */
export function VarroaApiaryHint({ apiaryId, hiveNames }: { apiaryId: string; hiveNames: Map<string, string> }) {
  const { t } = useTranslation();
  const id = useId();
  const needed = [...useTreatmentNeeded().values()].filter((s) => s.apiaryId === apiaryId);
  if (needed.length === 0) return null;
  return (
    <div className="flex flex-col gap-2">
      <h3 id={id} className="text-title-small">
        <Badge variant="destructive">{t('varroa.treatmentNeeded')}</Badge>
      </h3>
      <ul aria-labelledby={id} className="flex flex-wrap gap-x-4">
        {needed.map((s) => (
          <li key={s.hiveId}>
            <Link
              to={`/hives/${s.hiveId}`}
              className="text-body-large text-primary inline-flex min-h-12 items-center break-words underline-offset-4 hover:underline"
            >
              {hiveNames.get(s.hiveId) ?? t('nav.hive')}
            </Link>
          </li>
        ))}
      </ul>
    </div>
  );
}

