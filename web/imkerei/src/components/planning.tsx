// After Stockkarte (fork of Hive-Pal, MIT, see modules/imkerei/NOTICE): the
// planning of inspections at a hive (inspection.frequencyDays as the
// suggestion for the next one) and the lists overdue and due today.
// Different: the day boundary is the local day of the device (lib/schedule.ts),
// short native dialogs instead of Radix, no calendar export.
import { zodResolver } from '@hookform/resolvers/zod';
import { CalendarClock, CalendarPlus, CalendarX, ClipboardCheck } from 'lucide-react';
import type { TFunction } from 'i18next';
import { type ReactNode, useId, useState } from 'react';
import { useForm } from 'react-hook-form';
import { useTranslation } from 'react-i18next';
import { Link } from 'react-router';
import { z } from 'zod';
import { Button } from '@vereinos/ui/components/button';
import { Input } from '@vereinos/ui/components/input';
import { Textarea } from '@vereinos/ui/components/textarea';
import { useDueInspections, useInspections, useSubmit, useUpdateHiveSettings } from '@/api/hooks';
import { formatDate, formatDateTime, localDay, localTime, toInstant } from '@/lib/format';
import { createInspectionCommand, updateInspectionCommand } from '@/lib/save';
import { addDays, type DueBucket, dueBucket, frequencyOf, suggestDay, today } from '@/lib/schedule';
import {
  type Apiary,
  type Hive,
  type HiveSettings,
  type Inspection,
  MAX_FREQUENCY_DAYS,
  MAX_NOTES,
} from '@/types';
import { ConfirmDialog } from './confirm-dialog';
import { Field } from './field';
import { Modal } from './modal';
import { useOfflineReason } from './offline-reason';
import { ErrorView, Loading, MutationError } from './states';

/** A planned inspection and its hive. */
interface Entry {
  inspection: Inspection;
  hive: Hive;
}

type Offline = ReturnType<typeof useOfflineReason>;

const OPEN = new Set(['SCHEDULED', 'OVERDUE']);
const NOTE_LENGTH = 80;
const DAY = /^\d{4}-\d{2}-\d{2}$/;

const short = (notes: string) => {
  const chars = [...notes.trim()];
  return chars.length > NOTE_LENGTH ? `${chars.slice(0, NOTE_LENGTH).join('').trimEnd()} …` : chars.join('');
};

/** The planned ones oldest first, as the page reads them. */
const byDate = (a: Entry, b: Entry) => a.inspection.date.localeCompare(b.inspection.date);

function useWhen() {
  const { i18n } = useTranslation();
  return (ins: Inspection) => formatDateTime(ins.date, i18n.language, ins.isAllDay);
}

/** Day and, when planning, a note. The day is today or later, in the local calendar. */
const daySchema = z
  .object({ day: z.string(), notes: z.string().max(MAX_NOTES, 'validation.tooLong') })
  .superRefine((v, ctx) => {
    if (!DAY.test(v.day)) ctx.addIssue({ code: 'custom', path: ['day'], message: 'validation.date' });
    else if (v.day < today()) ctx.addIssue({ code: 'custom', path: ['day'], message: 'validation.notPast' });
  });

type DayValues = z.infer<typeof daySchema>;

function DayForm({
  initialDay,
  hint,
  withNotes,
  submitLabel,
  busy,
  error,
  onSubmit,
  onClose,
}: {
  initialDay: string;
  hint?: string;
  withNotes: boolean;
  submitLabel: string;
  busy: boolean;
  error: unknown;
  onSubmit: (v: DayValues) => void;
  onClose: () => void;
}) {
  const { t } = useTranslation();
  const offline = useOfflineReason();
  const {
    register,
    handleSubmit,
    formState: { errors },
  } = useForm<DayValues>({ resolver: zodResolver(daySchema), defaultValues: { day: initialDay, notes: '' } });
  return (
    <form noValidate className="flex flex-col gap-4" onSubmit={(e) => void handleSubmit(onSubmit)(e)}>
      <Field label={t('planning.field.day')} hint={hint} error={errors.day}>
        <Input type="date" min={today()} {...register('day')} />
      </Field>
      {withNotes && (
        <Field label={t('planning.field.notes')} error={errors.notes}>
          <Textarea maxLength={MAX_NOTES} {...register('notes')} />
        </Field>
      )}
      <MutationError error={error} saving />
      {offline.reason}
      <div className="flex flex-wrap justify-end gap-2">
        <Button type="button" variant="ghost" onClick={onClose}>
          {t('action.cancel')}
        </Button>
        <Button type="submit" disabled={busy || !offline.online} aria-describedby={offline.describedBy}>
          {submitLabel}
        </Button>
      </div>
    </form>
  );
}

/** Why the suggested day is what it is. */
function suggestionHint(hive: Hive, t: TFunction, lang: string): string {
  if (!hive.lastInspectionDate) return t('planning.suggestNone');
  const n = frequencyOf(hive);
  const due = addDays(localDay(hive.lastInspectionDate), n);
  if (due < today()) return t('planning.suggestOverdue', { date: formatDate(toInstant(due, ''), lang) });
  return t('planning.suggest', { count: n });
}

function PlanDialog({ hive, open, onClose }: { hive: Hive; open: boolean; onClose: () => void }) {
  const { t, i18n } = useTranslation();
  const titleId = useId();
  const plan = useSubmit();
  const close = () => {
    plan.reset();
    onClose();
  };
  return (
    <Modal open={open} labelledBy={titleId} onClose={close}>
      <h2 id={titleId} className="text-headline-small mb-4">
        {t('planning.planTitle', { name: hive.name })}
      </h2>
      <DayForm
        initialDay={suggestDay(hive)}
        hint={suggestionHint(hive, t, i18n.language)}
        withNotes
        submitLabel={t('planning.plan')}
        busy={plan.isPending}
        error={plan.error}
        onClose={close}
        onSubmit={(v) => {
          // Always SCHEDULED and all day: without a status the server would take "today 12:00" in the afternoon as COMPLETED.
          const input = {
            hiveId: hive.id,
            date: toInstant(v.day, ''),
            isAllDay: true,
            status: 'SCHEDULED' as const,
            ...(v.notes.trim() ? { notes: v.notes.trim() } : {}),
          };
          plan.send('plan', input, () => createInspectionCommand(input), { onSuccess: close });
        }}
      />
    </Modal>
  );
}

/** A new day; with a time the local time stays, else noon local. */
function RescheduleDialog({ entry, onClose }: { entry: Entry | null; onClose: () => void }) {
  const { t } = useTranslation();
  const when = useWhen();
  const titleId = useId();
  const reschedule = useSubmit();
  const close = () => {
    reschedule.reset();
    onClose();
  };
  const ins = entry?.inspection;
  // An overdue day is in the past: the field starts at today then.
  const initialDay = ins && localDay(ins.date) > today() ? localDay(ins.date) : today();
  return (
    <Modal open={!!entry} labelledBy={titleId} onClose={close}>
      {ins && entry && (
        <>
          <h2 id={titleId} className="text-headline-small mb-4">
            {t('planning.rescheduleTitle', { name: entry.hive.name, date: when(ins) })}
          </h2>
          <DayForm
            initialDay={initialDay}
            withNotes={false}
            submitLabel={t('planning.reschedule')}
            busy={reschedule.isPending}
            error={reschedule.error}
            onClose={close}
            onSubmit={(v) => {
              // OVERDUE never turns SCHEDULED again on its own, so the status goes along.
              const patch = { date: toInstant(v.day, ins.isAllDay ? '' : localTime(ins.date)), status: 'SCHEDULED' as const };
              reschedule.send(ins.id, patch, () => updateInspectionCommand(ins.id, patch), { onSuccess: close });
            }}
          />
        </>
      )}
    </Modal>
  );
}

function CancelDialog({ entry, onClose }: { entry: Entry | null; onClose: () => void }) {
  const { t } = useTranslation();
  const when = useWhen();
  const cancel = useSubmit();
  const close = () => {
    cancel.reset();
    onClose();
  };
  return (
    <ConfirmDialog
      open={!!entry}
      title={entry ? t('planning.cancelTitle', { name: entry.hive.name, date: when(entry.inspection) }) : ''}
      text={t('planning.cancelText')}
      confirm={t('planning.cancel')}
      busy={cancel.isPending}
      onCancel={close}
      onConfirm={() => {
        if (!entry) return;
        const id = entry.inspection.id;
        cancel.send(id, 'cancel', () => updateInspectionCommand(id, { status: 'CANCELLED' }), { onSuccess: close });
      }}
    >
      {!!cancel.error && (
        <div className="mb-4">
          <MutationError error={cancel.error} saving />
        </div>
      )}
    </ConfirmDialog>
  );
}

const frequencySchema = z.object({ days: z.string() }).superRefine((v, ctx) => {
  const s = v.days.trim();
  const n = Number(s);
  if (!/^\d+$/.test(s) || n < 1 || n > MAX_FREQUENCY_DAYS) {
    ctx.addIssue({ code: 'custom', path: ['days'], message: 'validation.frequency' });
  }
});

/**
 * The PATCH replaces all settings: autumnFeeding goes back as the GET gave
 * it (or not at all), calendarEnabled as before or true.
 */
export function settingsWith(hive: Hive, frequencyDays: number): HiveSettings {
  const s = hive.settings;
  return {
    ...(s?.autumnFeeding ? { autumnFeeding: s.autumnFeeding } : {}),
    inspection: { frequencyDays, calendarEnabled: s?.inspection?.calendarEnabled ?? true },
  };
}

function FrequencyDialog({ hive, open, onClose }: { hive: Hive; open: boolean; onClose: () => void }) {
  const { t } = useTranslation();
  const titleId = useId();
  const offline = useOfflineReason();
  const update = useUpdateHiveSettings(hive.id);
  const close = () => {
    update.reset();
    onClose();
  };
  const {
    register,
    handleSubmit,
    formState: { errors },
  } = useForm<z.infer<typeof frequencySchema>>({
    resolver: zodResolver(frequencySchema),
    defaultValues: { days: String(frequencyOf(hive)) },
  });
  return (
    <Modal open={open} labelledBy={titleId} onClose={close}>
      <h2 id={titleId} className="text-headline-small mb-4">
        {t('planning.frequencyTitle', { name: hive.name })}
      </h2>
      <form
        noValidate
        className="flex flex-col gap-4"
        onSubmit={(e) =>
          void handleSubmit((v) => update.mutate(settingsWith(hive, Number(v.days.trim())), { onSuccess: close }))(e)
        }
      >
        <Field label={t('planning.field.frequency')} hint={t('planning.frequencyHint')} error={errors.days}>
          <Input inputMode="numeric" autoComplete="off" {...register('days')} />
        </Field>
        <MutationError error={update.error} />
        {offline.reason}
        <div className="flex flex-wrap justify-end gap-2">
          <Button type="button" variant="ghost" onClick={close}>
            {t('action.cancel')}
          </Button>
          <Button type="submit" disabled={update.isPending || !offline.online} aria-describedby={offline.describedBy}>
            {t('action.save')}
          </Button>
        </div>
      </form>
    </Modal>
  );
}

function Row({
  entry,
  withHive,
  canEdit,
  offline,
  onReschedule,
  onCancel,
}: {
  entry: Entry;
  withHive: boolean;
  canEdit: boolean;
  offline: Offline;
  onReschedule: () => void;
  onCancel: () => void;
}) {
  const { t } = useTranslation();
  const when = useWhen();
  const { inspection: ins, hive } = entry;
  const named = { name: hive.name, date: when(ins) };
  const link = 'text-body-large text-primary inline-flex min-h-12 min-w-0 items-center break-words underline-offset-4 hover:underline';
  return (
    <li className="flex flex-col gap-1 px-4 py-2">
      <div className="flex flex-wrap items-center gap-x-4">
        {withHive && (
          <Link to={`/hives/${hive.id}`} className={link}>
            {hive.name}
          </Link>
        )}
        <Link to={`/inspections/${ins.id}`} className={link}>
          {when(ins)}
        </Link>
      </div>
      {ins.notes && <p className="text-body-medium text-on-surface-variant break-words">{short(ins.notes)}</p>}
      {canEdit && (
        <div className="flex flex-wrap gap-2 pb-1">
          <Button asChild variant="outline">
            <Link to={`/inspections/${ins.id}/edit`} aria-label={t('planning.recordNamed', named)}>
              <ClipboardCheck aria-hidden="true" />
              {t('planning.record')}
            </Link>
          </Button>
          <Button
            type="button"
            variant="outline"
            aria-label={t('planning.rescheduleNamed', named)}
            onClick={onReschedule}
            disabled={!offline.online}
            aria-describedby={offline.describedBy}
          >
            <CalendarClock aria-hidden="true" />
            {t('planning.reschedule')}
          </Button>
          <Button
            type="button"
            variant="ghost"
            aria-label={t('planning.cancelNamed', named)}
            onClick={onCancel}
            disabled={!offline.online}
            aria-describedby={offline.describedBy}
          >
            <CalendarX aria-hidden="true" />
            {t('planning.cancel')}
          </Button>
        </div>
      )}
    </li>
  );
}

/** The groups that have entries, each a heading with its list, and the dialogs of the rows. */
function Groups({
  entries,
  buckets,
  withHive,
  canEdit,
  offline,
  empty,
}: {
  entries: Entry[];
  buckets: DueBucket[];
  withHive: boolean;
  canEdit: boolean;
  offline: Offline;
  empty: string;
}) {
  const { t } = useTranslation();
  const id = useId();
  const [moving, setMoving] = useState<Entry | null>(null);
  const [cancelling, setCancelling] = useState<Entry | null>(null);
  const now = new Date();
  const groups = buckets
    .map((b) => ({ bucket: b, list: entries.filter((e) => dueBucket(e.inspection.date, now) === b).sort(byDate) }))
    .filter((g) => g.list.length > 0);
  return (
    <>
      {groups.length === 0 ? (
        <p className="text-body-large text-on-surface-variant">{empty}</p>
      ) : (
        groups.map(({ bucket, list }) => (
          <div key={bucket} className="flex flex-col gap-2">
            <h3 id={`${id}-${bucket}`} className="text-title-medium">
              {t(`planning.group.${bucket}`)}
            </h3>
            <ul
              aria-labelledby={`${id}-${bucket}`}
              className="divide-outline-variant bg-surface-container-low flex flex-col divide-y rounded-large"
            >
              {list.map((e) => (
                <Row
                  key={e.inspection.id}
                  entry={e}
                  withHive={withHive}
                  canEdit={canEdit}
                  offline={offline}
                  onReschedule={() => setMoving(e)}
                  onCancel={() => setCancelling(e)}
                />
              ))}
            </ul>
          </div>
        ))
      )}
      {/* Mounted only while open: a closed <dialog> would stay in the page. */}
      {canEdit && (
        <>
          {moving && <RescheduleDialog entry={moving} onClose={() => setMoving(null)} />}
          {cancelling && <CancelDialog entry={cancelling} onClose={() => setCancelling(null)} />}
        </>
      )}
    </>
  );
}

function Section({ id, title, actions, children }: { id: string; title: string; actions?: ReactNode; children: ReactNode }) {
  return (
    <section className="flex flex-col gap-3" aria-labelledby={id}>
      <div className="flex flex-wrap items-center justify-between gap-2">
        <h2 id={id} className="text-title-large">
          {title}
        </h2>
        {actions}
      </div>
      {children}
    </section>
  );
}

/**
 * "Geplante Durchsichten" of a hive, from the list of its inspections (no
 * query of its own). canEdit: from EDITOR on and not archived.
 */
export function PlannedInspections({ hive, canEdit }: { hive: Hive; canEdit: boolean }) {
  const { t } = useTranslation();
  const id = useId();
  const inspections = useInspections(hive.id);
  const offline = useOfflineReason();
  const [planning, setPlanning] = useState(false);
  const [frequency, setFrequency] = useState(false);
  const days = frequencyOf(hive);
  const frequencyText = t('planning.frequency', { count: days });
  const entries = (inspections.data ?? []).filter((i) => OPEN.has(i.status)).map((i) => ({ inspection: i, hive }));

  return (
    <Section
      id={id}
      title={t('planning.title')}
      actions={
        canEdit && (
          <Button type="button" onClick={() => setPlanning(true)} disabled={!offline.online} aria-describedby={offline.describedBy}>
            <CalendarPlus aria-hidden="true" />
            {t('planning.plan')}
          </Button>
        )
      }
    >
      <div className="flex flex-wrap items-center gap-2">
        <p className="text-body-large">{frequencyText}</p>
        {canEdit && (
          <Button
            type="button"
            variant="ghost"
            aria-label={t('planning.changeFrequencyNamed', { frequency: frequencyText })}
            onClick={() => setFrequency(true)}
            disabled={!offline.online}
            aria-describedby={offline.describedBy}
          >
            {t('planning.changeFrequency')}
          </Button>
        )}
      </div>
      {canEdit && offline.reason}
      {inspections.isPending ? (
        <Loading />
      ) : inspections.isError ? (
        <ErrorView error={inspections.error} retry={() => void inspections.refetch()} />
      ) : (
        <Groups
          entries={entries}
          buckets={['overdue', 'today', 'upcoming']}
          withHive={false}
          canEdit={canEdit}
          offline={offline}
          empty={t('planning.none')}
        />
      )}
      {canEdit && (
        <>
          {planning && <PlanDialog hive={hive} open onClose={() => setPlanning(false)} />}
          {frequency && <FrequencyDialog hive={hive} open onClose={() => setFrequency(false)} />}
        </>
      )}
    </Section>
  );
}

/**
 * "Fällige Durchsichten" of an apiary: overdue and today by the local day;
 * archived hives stay out.
 */
export function DueInspections({ apiary, hives, canEdit }: { apiary: Apiary; hives: Hive[] | undefined; canEdit: boolean }) {
  const { t } = useTranslation();
  const id = useId();
  const due = useDueInspections(apiary.id);
  const offline = useOfflineReason();
  const byId = new Map((hives ?? []).filter((h) => h.status !== 'ARCHIVED').map((h) => [h.id, h]));
  const entries = (due.data ?? []).flatMap((i) => {
    const hive = byId.get(i.hiveId);
    return hive ? [{ inspection: i, hive }] : [];
  });

  return (
    <Section id={id} title={t('planning.dueTitle')}>
      {due.isPending || !hives ? (
        <Loading />
      ) : due.isError ? (
        <ErrorView error={due.error} retry={() => void due.refetch()} />
      ) : (
        <>
          {canEdit && entries.length > 0 && offline.reason}
          <Groups
            entries={entries}
            buckets={['overdue', 'today']}
            withHive
            canEdit={canEdit}
            offline={offline}
            empty={t('planning.nothingDue')}
          />
        </>
      )}
    </Section>
  );
}
