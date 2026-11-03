// After Stockkarte (fork of Hive-Pal, MIT, see modules/imkerei/NOTICE): the
// planning of inspections at a hive (inspection.frequencyDays as the
// suggestion for the next one) and the lists overdue and due today.
// Different: the day boundary is the local day of the device (lib/schedule.ts),
// short native dialogs instead of Radix, no calendar export. Planning,
// moving and cancelling work without network too (2g-ii-d): they wait in
// the offline queue, and the pages without network show the plans on the
// device (lib/plan-local.ts), with their notes; a plan the form holds whole
// may be recorded without network too (plan.record, 2g-ii-c-ii-b-ii).
import { zodResolver } from '@hookform/resolvers/zod';
import { CalendarClock, CalendarPlus, CalendarX, ClipboardCheck, ClipboardList } from 'lucide-react';
import type { TFunction } from 'i18next';
import { type ReactNode, useId, useState } from 'react';
import { useForm } from 'react-hook-form';
import { useTranslation } from 'react-i18next';
import { Link } from 'react-router';
import { Alert, AlertDescription } from '@vereinos/ui/components/alert';
import { Badge } from '@vereinos/ui/components/badge';
import { z } from 'zod';
import { Button } from '@vereinos/ui/components/button';
import { Input } from '@vereinos/ui/components/input';
import { Textarea } from '@vereinos/ui/components/textarea';
import {
  type OfflineTarget,
  useDueInspections,
  useInspections,
  useLocalPlans,
  useOfflineBatchReady,
  useOfflineHives,
  useSubmit,
  useUpdateHiveSettings,
} from '@/api/hooks';
import { formatDate, formatDateTime, localDay, localTime, toInstant } from '@/lib/format';
import { useOnline } from '@/lib/online';
import { type LocalPlan, recordable } from '@/lib/plan-local';
import { isQueued, planCancelCommand, planCreateCommand, planRescheduleCommand } from '@/lib/save';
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
import { ErrorView, Loading, MutationError, statusOf } from './states';

/** The hive of a plan: what the dialogs and the offline queue need. */
type PlanHive = Pick<Hive, 'id' | 'name' | 'apiaryId'>;

/** A planned inspection and its hive; from the module or, without network, from the device. */
interface Entry {
  id: string;
  date: string;
  isAllDay: boolean;
  notes?: string | null;
  hive: PlanHive;
  /** On the device only: an entry of it waits in the offline queue, or the module refused one. */
  pending?: boolean;
  conflict?: boolean;
  /** On the device only: the form may record it without network. */
  recordable?: boolean;
}

const fromInspection = (i: Inspection, hive: PlanHive): Entry => ({ id: i.id, date: i.date, isAllDay: i.isAllDay, notes: i.notes, hive });

const fromLocal = (p: LocalPlan, hive: PlanHive): Entry => ({
  id: p.id,
  date: p.date,
  isAllDay: p.isAllDay,
  notes: p.notes,
  hive,
  pending: p.pending,
  conflict: p.conflict,
  recordable: recordable(p),
});

/** A planned inspection with its hive, as the lists of due ones show it. */
export type DueEntry = Entry;

type DueHive = PlanHive & Pick<Hive, 'status'>;

/** Keeps the plans of hives that are known and not archived, each with its hive. */
function withHives<T extends { hiveId: string }>(list: readonly T[], hives: readonly DueHive[], to: (x: T, h: PlanHive) => Entry): Entry[] {
  const byId = new Map(hives.filter((h) => h.status !== 'ARCHIVED').map((h) => [h.id, h]));
  return list.flatMap((x) => {
    const hive = byId.get(x.hiveId);
    return hive ? [to(x, hive)] : [];
  });
}

/** Planned inspections from the module, of hives that are known and not archived. */
export const dueOfModule = (list: readonly Inspection[], hives: readonly DueHive[]) => withHives(list, hives, fromInspection);

/** Plans on the device, of hives that are known and not archived. */
export const dueOnDevice = (list: readonly LocalPlan[], hives: readonly DueHive[]) => withHives(list, hives, fromLocal);

/** Where a plan waits in the offline queue: its hive, named; group is the hive as for 2g-i. */
const targetOf = (hive: PlanHive, apiaryName: string): OfflineTarget => ({
  hiveId: hive.id,
  hiveName: hive.name,
  apiaryName,
  apiaryId: hive.apiaryId,
});

/** Says once that a plan waits in the offline queue (role="status"). */
type Announce = (text: string) => void;

function Announcement({ text }: { text: string }) {
  return (
    <p role="status" className="text-body-large empty:hidden">
      {text}
    </p>
  );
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
const byDate = (a: Entry, b: Entry) => a.date.localeCompare(b.date);

function useWhen() {
  const { i18n } = useTranslation();
  return (e: Pick<Entry, 'date' | 'isAllDay'>) => formatDateTime(e.date, i18n.language, e.isAllDay);
}

/** 409 of a move or cancel: the inspection is completed or cancelled by now. */
function PlanError({ error }: { error: unknown }) {
  const { t } = useTranslation();
  if (statusOf(error) !== 409) return <MutationError error={error} saving />;
  return (
    <Alert role="alert" variant="destructive">
      <AlertDescription>{t('planning.closed')}</AlertDescription>
    </Alert>
  );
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
  error: ReactNode;
  onSubmit: (v: DayValues) => void;
  onClose: () => void;
}) {
  const { t } = useTranslation();
  // Without network the day waits in the offline queue.
  const offline = useOfflineReason({ queue: true });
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
      {error}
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

/**
 * Without network the suggestion is not known (frequency and the last
 * inspection are not on the device): the day starts at today. The notes
 * wait in the offline queue with the plan.
 */
function PlanDialog({
  hive,
  apiaryName,
  open,
  onClose,
  onQueued,
}: {
  hive: Hive;
  apiaryName: string;
  open: boolean;
  onClose: () => void;
  onQueued: Announce;
}) {
  const { t, i18n } = useTranslation();
  const titleId = useId();
  const network = useOnline();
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
        initialDay={network ? suggestDay(hive) : today()}
        hint={network ? suggestionHint(hive, t, i18n.language) : t('planning.suggestOffline')}
        withNotes
        submitLabel={t('planning.plan')}
        busy={plan.isPending}
        error={<MutationError error={plan.error} saving />}
        onClose={close}
        onSubmit={(v) => {
          // Always SCHEDULED and all day: without a status the server would take "today 12:00" in the afternoon as COMPLETED.
          const notes = v.notes.trim();
          const input = { hiveId: hive.id, date: toInstant(v.day, ''), isAllDay: true, ...(notes ? { notes } : {}) };
          plan.send(
            'plan',
            input,
            () => planCreateCommand(input),
            {
              onSuccess: (r) => {
                if (isQueued(r)) onQueued(t('planning.queued.plan', { name: hive.name }));
                close();
              },
            },
            targetOf(hive, apiaryName),
          );
        }}
      />
    </Modal>
  );
}

/** A new day; with a time the local time stays, else noon local. */
function RescheduleDialog({
  entry,
  apiaryName,
  onClose,
  onQueued,
}: {
  entry: Entry | null;
  apiaryName: string;
  onClose: () => void;
  onQueued: Announce;
}) {
  const { t } = useTranslation();
  const when = useWhen();
  const titleId = useId();
  const reschedule = useSubmit();
  const close = () => {
    reschedule.reset();
    onClose();
  };
  // An overdue day is in the past: the field starts at today then.
  const initialDay = entry && localDay(entry.date) > today() ? localDay(entry.date) : today();
  return (
    <Modal open={!!entry} labelledBy={titleId} onClose={close}>
      {entry && (
        <>
          <h2 id={titleId} className="text-headline-small mb-4">
            {t('planning.rescheduleTitle', { name: entry.hive.name, date: when(entry) })}
          </h2>
          <DayForm
            initialDay={initialDay}
            withNotes={false}
            submitLabel={t('planning.reschedule')}
            busy={reschedule.isPending}
            error={reschedule.error ? <PlanError error={reschedule.error} /> : null}
            onClose={close}
            onSubmit={(v) => {
              // OVERDUE never turns SCHEDULED again on its own, so the status goes along (planRescheduleCommand).
              const patch = { date: toInstant(v.day, entry.isAllDay ? '' : localTime(entry.date)) };
              reschedule.send(
                entry.id,
                patch,
                () => planRescheduleCommand(entry.id, patch),
                {
                  onSuccess: (r) => {
                    if (isQueued(r)) onQueued(t('planning.queued.reschedule', { name: entry.hive.name }));
                    close();
                  },
                },
                targetOf(entry.hive, apiaryName),
              );
            }}
          />
        </>
      )}
    </Modal>
  );
}

function CancelDialog({
  entry,
  apiaryName,
  onClose,
  onQueued,
}: {
  entry: Entry | null;
  apiaryName: string;
  onClose: () => void;
  onQueued: Announce;
}) {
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
      title={entry ? t('planning.cancelTitle', { name: entry.hive.name, date: when(entry) }) : ''}
      text={t('planning.cancelText')}
      confirm={t('planning.cancel')}
      busy={cancel.isPending}
      queue
      onCancel={close}
      onConfirm={() => {
        if (!entry) return;
        cancel.send(
          entry.id,
          'cancel',
          () => planCancelCommand(entry.id),
          {
            onSuccess: (r) => {
              if (isQueued(r)) onQueued(t('planning.queued.cancel', { name: entry.hive.name }));
              close();
            },
          },
          targetOf(entry.hive, apiaryName),
        );
      }}
    >
      {!!cancel.error && (
        <div className="mb-4">
          <PlanError error={cancel.error} />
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

/** "wartet" while an entry of the plan waits; "Konflikt" links to the queue. Text, not only colour. */
function Mark({ entry }: { entry: Entry }) {
  const { t } = useTranslation();
  if (entry.conflict) {
    return (
      <Link
        to="/queue"
        className="text-body-large text-error inline-flex min-h-12 items-center font-medium underline underline-offset-4"
      >
        {t('planning.conflict')}
      </Link>
    );
  }
  if (entry.pending) return <Badge variant="outline">{t('planning.pending')}</Badge>;
  return null;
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
  // Without network there is no inspection page; the form records only a plan it holds whole.
  const network = useOnline();
  const record = network ? !entry.pending : entry.recordable === true;
  const { hive } = entry;
  const named = { name: hive.name, date: when(entry) };
  const link = 'text-body-large text-primary inline-flex min-h-12 min-w-0 items-center break-words underline-offset-4 hover:underline';
  return (
    <li className="flex flex-col gap-1 px-4 py-2">
      <div className="flex flex-wrap items-center gap-x-4">
        {withHive && (
          <Link to={`/hives/${hive.id}`} className={link}>
            {hive.name}
          </Link>
        )}
        {network && !entry.pending && !entry.conflict ? (
          <Link to={`/inspections/${entry.id}`} className={link}>
            {when(entry)}
          </Link>
        ) : (
          <span className="text-body-large inline-flex min-h-12 items-center">{when(entry)}</span>
        )}
        <Mark entry={entry} />
      </div>
      {entry.notes && <p className="text-body-medium text-on-surface-variant break-words">{short(entry.notes)}</p>}
      {canEdit && !entry.conflict && (
        <div className="flex flex-wrap gap-2 pb-1">
          {record && (
            <Button asChild variant="outline">
              <Link to={`/inspections/${entry.id}/record`} aria-label={t('planning.recordNamed', named)}>
                <ClipboardCheck aria-hidden="true" />
                {t('planning.record')}
              </Link>
            </Button>
          )}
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

/** The new batch inspection of the apiary with the hives of list preselected, each once, in list order. */
function batchLink(apiaryId: string, list: readonly Entry[]): string {
  const ids = [...new Set(list.map((e) => e.hive.id))];
  return `/apiaries/${apiaryId}/batch/new?hives=${ids.map(encodeURIComponent).join(',')}`;
}

/**
 * The groups that have entries, each a heading with its list, and the
 * dialogs of the rows. level: the headings of the groups, h4 below the
 * h3 of an apiary on the overview. batch: "Sammel-Durchsicht starten" on
 * each group, with its hives preselected; only passed where the buckets
 * are "Überfällig" and "Heute".
 */
function Groups({
  entries,
  buckets,
  withHive,
  canEdit,
  offline,
  empty,
  apiaryName,
  onQueued,
  level = 3,
  batch,
}: {
  entries: Entry[];
  buckets: DueBucket[];
  withHive: boolean;
  canEdit: boolean;
  offline: Offline;
  empty: string;
  apiaryName: string;
  onQueued: Announce;
  level?: 3 | 4;
  batch?: { apiaryId: string };
}) {
  const { t } = useTranslation();
  const id = useId();
  const batchReady = useOfflineBatchReady(batch?.apiaryId, !!batch && canEdit);
  const [moving, setMoving] = useState<Entry | null>(null);
  const [cancelling, setCancelling] = useState<Entry | null>(null);
  const now = new Date();
  const groups = buckets
    .map((b) => ({ bucket: b, list: entries.filter((e) => dueBucket(e.date, now) === b).sort(byDate) }))
    .filter((g) => g.list.length > 0);
  const Heading = level === 4 ? 'h4' : 'h3';
  return (
    <>
      {groups.length === 0 ? (
        <p className="text-body-large text-on-surface-variant">{empty}</p>
      ) : (
        groups.map(({ bucket, list }) => (
          <div key={bucket} className="flex flex-col gap-2">
            <div className="flex flex-wrap items-center justify-between gap-2">
              <Heading id={`${id}-${bucket}`} className={level === 4 ? 'text-title-small' : 'text-title-medium'}>
                {t(`planning.group.${bucket}`)}
              </Heading>
              {batch && batchReady && (
                <Button asChild variant="outline">
                  <Link
                    to={batchLink(batch.apiaryId, list)}
                    aria-label={t('planning.batchFromGroup', { group: t(`planning.group.${bucket}`) })}
                  >
                    <ClipboardList aria-hidden="true" />
                    {t('planning.batchStart')}
                  </Link>
                </Button>
              )}
            </div>
            <ul
              aria-labelledby={`${id}-${bucket}`}
              className="divide-outline-variant bg-surface-container-low flex flex-col divide-y rounded-large"
            >
              {list.map((e) => (
                <Row
                  key={e.id}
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
          {moving && <RescheduleDialog entry={moving} apiaryName={apiaryName} onQueued={onQueued} onClose={() => setMoving(null)} />}
          {cancelling && (
            <CancelDialog entry={cancelling} apiaryName={apiaryName} onQueued={onQueued} onClose={() => setCancelling(null)} />
          )}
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
export function PlannedInspections({ hive, apiaryName, canEdit }: { hive: Hive; apiaryName: string; canEdit: boolean }) {
  const { t } = useTranslation();
  const id = useId();
  const inspections = useInspections(hive.id);
  // Plan, move and cancel wait in the offline queue; the frequency needs the network.
  const queue = useOfflineReason({ queue: true });
  const offline = useOfflineReason();
  // When the network goes while the page is open, the plans on the device show, with what waits.
  const network = useOnline();
  const local = useLocalPlans(hive.apiaryId, !network && canEdit);
  const onDevice = !network && canEdit ? local.data : null;
  const [planning, setPlanning] = useState(false);
  const [frequency, setFrequency] = useState(false);
  const [announcement, setAnnouncement] = useState('');
  const days = frequencyOf(hive);
  const frequencyText = t('planning.frequency', { count: days });
  const entries = onDevice
    ? onDevice.filter((p) => p.hiveId === hive.id).map((p) => fromLocal(p, hive))
    : (inspections.data ?? []).filter((i) => OPEN.has(i.status)).map((i) => fromInspection(i, hive));

  return (
    <Section
      id={id}
      title={t('planning.title')}
      actions={
        canEdit && (
          <Button type="button" onClick={() => setPlanning(true)} disabled={!queue.online} aria-describedby={queue.describedBy}>
            <CalendarPlus aria-hidden="true" />
            {t('planning.plan')}
          </Button>
        )
      }
    >
      <Announcement text={announcement} />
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
      {!onDevice && inspections.isPending ? (
        <Loading />
      ) : !onDevice && inspections.isError ? (
        <ErrorView error={inspections.error} retry={() => void inspections.refetch()} />
      ) : (
        <Groups
          entries={entries}
          buckets={['overdue', 'today', 'upcoming']}
          withHive={false}
          canEdit={canEdit}
          offline={queue}
          empty={t('planning.none')}
          apiaryName={apiaryName}
          onQueued={setAnnouncement}
        />
      )}
      {canEdit && (
        <>
          {planning && <PlanDialog hive={hive} apiaryName={apiaryName} open onQueued={setAnnouncement} onClose={() => setPlanning(false)} />}
          {frequency && <FrequencyDialog hive={hive} open onClose={() => setFrequency(false)} />}
        </>
      )}
    </Section>
  );
}

/**
 * The due inspections of one apiary on the overview: its name as h3 (a
 * link to it), the groups "Überfällig" and "Heute" below as h4.
 */
export function ApiaryDue({
  apiary,
  entries,
  canEdit,
  offline,
  onQueued,
}: {
  apiary: Pick<Apiary, 'id' | 'name'>;
  entries: DueEntry[];
  canEdit: boolean;
  offline: Offline;
  onQueued: Announce;
}) {
  const id = useId();
  return (
    <section className="flex flex-col gap-2" aria-labelledby={id}>
      <h3 id={id} className="text-title-medium">
        <Link
          to={`/apiaries/${apiary.id}`}
          className="text-primary inline-flex min-h-12 items-center break-words underline-offset-4 hover:underline"
        >
          {apiary.name}
        </Link>
      </h3>
      <Groups
        entries={entries}
        buckets={['overdue', 'today']}
        withHive
        canEdit={canEdit}
        offline={offline}
        empty=""
        apiaryName={apiary.name}
        onQueued={onQueued}
        level={4}
        batch={{ apiaryId: apiary.id }}
      />
    </section>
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
  const offline = useOfflineReason({ queue: true });
  // When the network goes while the page is open, the plans on the device show, with what waits.
  const network = useOnline();
  const local = useLocalPlans(apiary.id, !network && canEdit);
  const onDevice = !network && canEdit ? local.data : null;
  const [announcement, setAnnouncement] = useState('');
  const entries = onDevice ? dueOnDevice(onDevice, hives ?? []) : dueOfModule(due.data ?? [], hives ?? []);

  return (
    <Section id={id} title={t('planning.dueTitle')}>
      <Announcement text={announcement} />
      {(!onDevice && due.isPending) || !hives ? (
        <Loading />
      ) : !onDevice && due.isError ? (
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
            apiaryName={apiary.name}
            onQueued={setAnnouncement}
            batch={{ apiaryId: apiary.id }}
          />
        </>
      )}
    </Section>
  );
}

/**
 * "Fällige Durchsichten" of an apiary without network: overdue and today
 * from the plans on the device. Names come from hives:<apiaryId>; a plan
 * of an archived or unknown hive stays out. Nothing without plans on the
 * device. Only for those who may edit hives there.
 */
export function OfflineDue({ apiary }: { apiary: Pick<Apiary, 'id' | 'name'> }) {
  const { t } = useTranslation();
  const id = useId();
  const plans = useLocalPlans(apiary.id);
  const hives = useOfflineHives(apiary.id, true);
  const offline = useOfflineReason({ queue: true });
  const [announcement, setAnnouncement] = useState('');
  if (!plans.data || !hives.data) return null;
  const entries = dueOnDevice(plans.data, hives.data.hives);
  return (
    <Section id={id} title={t('planning.dueTitle')}>
      <Announcement text={announcement} />
      <Groups
        entries={entries}
        buckets={['overdue', 'today']}
        withHive
        canEdit
        offline={offline}
        empty={t('planning.nothingDue')}
        apiaryName={apiary.name}
        onQueued={setAnnouncement}
        batch={{ apiaryId: apiary.id }}
      />
    </Section>
  );
}

/**
 * "Geplante Durchsichten" of a hive without network, from the plans on the
 * device: overdue, today and later, with "Durchsicht planen". No frequency
 * (not on the device); nothing without plans on the device.
 */
export function OfflinePlanned({ hive, apiaryName, canEdit }: { hive: Hive; apiaryName: string; canEdit: boolean }) {
  const { t } = useTranslation();
  const id = useId();
  const plans = useLocalPlans(hive.apiaryId);
  const offline = useOfflineReason({ queue: true });
  const [planning, setPlanning] = useState(false);
  const [announcement, setAnnouncement] = useState('');
  if (!plans.data) return null;
  const entries = plans.data.filter((p) => p.hiveId === hive.id).map((p) => fromLocal(p, hive));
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
      <Announcement text={announcement} />
      {canEdit && offline.reason}
      <Groups
        entries={entries}
        buckets={['overdue', 'today', 'upcoming']}
        withHive={false}
        canEdit={canEdit}
        offline={offline}
        empty={t('planning.none')}
        apiaryName={apiaryName}
        onQueued={setAnnouncement}
      />
      {canEdit && planning && (
        <PlanDialog hive={hive} apiaryName={apiaryName} open onQueued={setAnnouncement} onClose={() => setPlanning(false)} />
      )}
    </Section>
  );
}
