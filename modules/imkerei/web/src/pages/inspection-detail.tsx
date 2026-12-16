// After Stockkarte (fork of Hive-Pal, MIT, see modules/imkerei/NOTICE):
// apps/frontend/src/pages/inspection/inspection-detail-page.tsx and
// components (inspection-header.tsx, observations-card.tsx, notes-card.tsx,
// actions-card.tsx); the actions to read (they change in the form), without
// weather, photos and audio. Deleting keeps the boxes unless the box
// "take the frames back" is ticked (revertFrames). Without network the
// inspection comes from the device (lib/insp-local.ts), with its waiting
// edit, and shows no author. So does a new inspection whose
// inspection.create still waits, with network too. Deleting works without
// network too (2g-ii-c-ii-b-iii): a new one that waits is discarded at
// once, an existing one waits as inspection.delete ("Nicht löschen" takes
// it back). One with a treatment, a planned one and one whose entry is
// being sent or was refused need the network or /queue first.
import { Pencil, Trash2 } from 'lucide-react';
import { useEffect, useId, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Link, useLocation, useNavigate, useParams } from 'react-router';
import { Button } from '@vereinos/ui/components/button';
import { type DeleteResult, useApiary, useDeleteInspection, useFormHive, useInspection, useUndoDelete } from '@/api/hooks';
import { EditMark, InspectionStatusBadge } from '@/components/badges';
import { ActionItem } from '@/components/action-list';
import { ConfirmDialog } from '@/components/confirm-dialog';
import { SnapshotHint } from '@/components/offline-apiaries';
import { PageHeader } from '@/components/page';
import { ScoreList } from '@/components/score';
import { ErrorView, Loading, MutationError, statusOf } from '@/components/states';
import { hasFrames } from '@/lib/actions';
import { inspectionOf, isCreateOf, type LocalInspection } from '@/lib/insp-local';
import { formatDateTime, formatNumber } from '@/lib/format';
import { useOnline } from '@/lib/online';
import { usePermissions } from '@/lib/permissions';
import { isDeleteOf, type QueueEntry, queueState, useQueue } from '@/lib/queue';
import { isEdit } from '@/lib/save';
import type { HiveDetailState } from '@/pages/hive-detail';
import { type Action, FLAGS, FRAME_COUNTS, type Inspection, type Observations, RATINGS } from '@/types';

const NUMBERS = [...RATINGS, 'queenCells', 'totalFrames', ...FRAME_COUNTS] as const;

function ObservationList({ o }: { o: Observations }) {
  const { t, i18n } = useTranslation();
  const rows: [string, string][] = [];
  for (const f of FLAGS) {
    if (o[f] !== null) rows.push([t(`observation.${f}`), t(o[f] ? 'observation.yes' : 'observation.no')]);
  }
  for (const n of NUMBERS) {
    const v = o[n];
    if (v !== null) rows.push([t(`observation.${n}`), formatNumber(v, i18n.language)]);
  }
  if (o.broodPattern) rows.push([t('observation.broodPattern'), t(`observation.broodPatterns.${o.broodPattern}`)]);
  const additional = o.additionalObservations ?? [];
  const reminders = o.reminderObservations ?? [];
  if (rows.length === 0 && additional.length === 0 && reminders.length === 0) {
    return <p className="text-body-large text-on-surface-variant">{t('observation.none')}</p>;
  }
  return (
    <div className="flex flex-col gap-3">
      {rows.length > 0 && (
        <dl className="medium:grid-cols-3 grid grid-cols-2 gap-3">
          {rows.map(([label, value]) => (
            <div key={label}>
              <dt className="text-label-medium text-on-surface-variant">{label}</dt>
              <dd className="text-body-large">{value}</dd>
            </div>
          ))}
        </dl>
      )}
      {additional.length > 0 && (
        <p className="text-body-large">
          <span className="text-label-medium text-on-surface-variant block">{t('observation.additionalTitle')}</span>
          {additional.map((a) => t(`observation.additional.${a}`)).join(', ')}
        </p>
      )}
      {reminders.length > 0 && (
        <p className="text-body-large">
          <span className="text-label-medium text-on-surface-variant block">{t('observation.reminderTitle')}</span>
          {reminders.map((r) => t(`observation.reminder.${r}`)).join(', ')}
        </p>
      )}
    </div>
  );
}

function ActionList({ actions }: { actions: Action[] }) {
  const { t } = useTranslation();
  if (actions.length === 0) return <p className="text-body-large text-on-surface-variant">{t('actionList.empty')}</p>;
  return (
    <ul className="flex flex-col gap-2">
      {actions.map((a) => (
        <ActionItem key={a.id} action={a} />
      ))}
    </ul>
  );
}

/** Router state of the inspection page after the edit form saved into the offline queue. */
export interface InspectionDetailState {
  queuedEdit?: boolean;
}

const hasTreatment = (actions: Action[]) => actions.some((a) => a.type === 'TREATMENT');

/**
 * Why the inspection cannot be deleted now (an i18n key), null when it
 * can. With network an inspection of the module goes directly, as before;
 * through the queue (without network, or one from the device) not with a
 * treatment, not a planned one, not while an entry of it is being sent or
 * was refused, not a new one sent before without an answer, and not
 * without the updatedAt to send.
 */
export function deleteBlocked(ins: Inspection, local: LocalInspection | null, entries: QueueEntry[], online: boolean): string | null {
  const of = entries.filter(
    (e) =>
      isCreateOf(e, ins.id) ||
      (e.kind === 'inspection.update' && inspectionOf(e.path) === ins.id) ||
      isDeleteOf(e, ins.id) ||
      (e.kind === 'batch.inspect' && e.body.id === ins.id),
  );
  if (local?.planned || of.some((e) => e.kind === 'plan.record')) return 'inspection.offline.deletePlanned';
  if (of.some((e) => e.state !== 'waiting' || e.kind === 'batch.inspect')) return 'inspection.offline.deleteInQueue';
  // A new one sent before without an answer may exist on the module: dropping it would not delete it.
  if (of.some((e) => isCreateOf(e, ins.id) && e.attempts > 0)) return 'inspection.offline.deleteUnanswered';
  if (local?.unsent) return null;
  if (online && !local) return null;
  if (hasTreatment(ins.actions)) return 'inspection.offline.deleteTreatment';
  if (!ins.updatedAt) return 'inspection.offline.deleteNoBase';
  return null;
}

export function InspectionDetailPage() {
  const { t, i18n } = useTranslation();
  const { id = '' } = useParams();
  const navigate = useNavigate();
  const location = useLocation();
  const online = useOnline();
  const { entries } = useQueue();
  // Once deleted, the page lets go of the inspection before it leaves the
  // cache, so it is not fetched again (404).
  const [deleted, setDeleted] = useState(false);
  const inspection = useInspection(id, !deleted);
  // Offline a minimal hive from the snapshot: only its name shows here.
  const hive = useFormHive(inspection.data?.hiveId);
  const apiary = useApiary(hive.data?.apiaryId);
  const hiveId = inspection.data?.hiveId;
  // The hive to go back to once a waiting delete went through (the inspection is then 404).
  const lastHive = useRef<string | undefined>(undefined);
  if (hiveId) lastHive.current = hiveId;
  const remove = useDeleteInspection(id, (result: DeleteResult) => {
    setDeleted(true);
    if (hiveId) {
      void navigate(`/hives/${hiveId}`, {
        replace: true,
        state: result === 'discarded' ? ({ discardedInspection: true } satisfies HiveDetailState) : undefined,
      });
    }
  });
  const undo = useUndoDelete(id);
  const { editHives } = usePermissions();
  const [confirming, setConfirming] = useState(false);
  const [revertFrames, setRevertFrames] = useState(false);
  const [announcement, setAnnouncement] = useState('');
  // Said beside "Wird gelöscht …" when "Nicht löschen" changed nothing.
  const [undoNote, setUndoNote] = useState('');
  const reasonId = useId();
  const queuedEdit = (location.state as InspectionDetailState | null)?.queuedEdit === true;
  useEffect(() => {
    if (!queuedEdit) return;
    setAnnouncement(t('inspection.offline.editQueued'));
    // Said once: going back or reloading later does not say it again.
    void navigate(location.pathname, { replace: true, state: null });
  }, [queuedEdit, t, navigate, location.pathname]);
  const gone = inspection.isError && statusOf(inspection.error) === 404;
  useEffect(() => {
    // A waiting delete went through while the page was open.
    if (gone && lastHive.current) void navigate(`/hives/${lastHive.current}`, { replace: true });
  }, [gone, navigate]);

  if (inspection.isPending) return <Loading />;
  if (inspection.isError) return <ErrorView error={inspection.error} retry={() => void inspection.refetch()} />;
  const ins = inspection.data;
  const h = hive.data;
  const a = apiary.data;
  const when = formatDateTime(ins.date, i18n.language, ins.isAllDay);
  const canEdit = editHives(a?.role);
  const local = ins.offlineAt ? (ins as LocalInspection) : null;
  const deleting = ins.deleting === true;
  const deleteEntry = entries.find((e) => isDeleteOf(e, ins.id));
  const blocked = deleting ? null : deleteBlocked(ins, local, entries, online);
  // A waiting edit goes when the delete is queued; the dialog says so.
  const dropsEdit = entries.some((e) => isEdit(e) && e.state === 'waiting' && inspectionOf(e.path) === ins.id);
  const frames = hasFrames(ins.actions);
  const confirm = () =>
    remove.mutate(
      {
        revertFrames: frames && revertFrames,
        updatedAt: ins.updatedAt,
        local: local !== null,
        treatment: hasTreatment(ins.actions),
        hiveId: ins.hiveId,
        label: { hiveName: h?.name ?? '', apiaryName: a?.name ?? '' },
      },
      {
        onSuccess: (result) => {
          if (result === 'blocked') setAnnouncement(t(deleteBlocked(ins, local, queueState().entries, online) ?? 'inspection.offline.deleteInQueue'));
          if (result === 'foreign') setAnnouncement(t('inspection.offline.deleteForeign'));
        },
        onSettled: () => setConfirming(false),
      },
    );

  return (
    <>
      <PageHeader
        title={t('inspection.detailTitle', { date: when })}
        crumbs={[
          { label: a?.name ?? t('nav.apiary'), to: h ? `/apiaries/${h.apiaryId}` : '/apiaries' },
          { label: h?.name ?? t('nav.hive'), to: `/hives/${ins.hiveId}` },
          { label: when },
        ]}
        subtitle={
          <span className="flex flex-wrap items-center gap-2">
            <InspectionStatusBadge status={ins.status} />
            {(local || deleting || ins.conflict) && <EditMark pending={local?.pending} conflict={ins.conflict} deleting={deleting} />}
            {ins.createdByUserName && <span>{t('inspection.by', { name: ins.createdByUserName })}</span>}
          </span>
        }
        actions={
          canEdit &&
          (deleting ? (
            <>
              <Button variant="outline" disabled>
                <Pencil aria-hidden="true" />
                {t('action.edit')}
              </Button>
              <Button variant="outline" disabled>
                <Trash2 aria-hidden="true" />
                {t('action.delete')}
              </Button>
            </>
          ) : (
            <>
              <Button asChild variant="outline">
                <Link to={`/inspections/${ins.id}/edit`}>
                  <Pencil aria-hidden="true" />
                  {t('action.edit')}
                </Link>
              </Button>
              <Button
                variant="outline"
                onClick={() => setConfirming(true)}
                disabled={blocked !== null}
                aria-describedby={blocked === null ? undefined : reasonId}
              >
                <Trash2 aria-hidden="true" />
                {t('action.delete')}
              </Button>
            </>
          ))
        }
      />
      {local?.unsent ? (
        <p className="text-body-medium text-on-surface-variant">{t('inspection.offline.unsent')}</p>
      ) : (
        local && <SnapshotHint at={local.offlineAt} />
      )}
      <p role="status" className="text-body-large">
        {deleting ? [t('inspection.offline.deleteQueued'), undoNote].filter(Boolean).join(' ') : announcement}
      </p>
      {canEdit && deleting && (
        <div>
          <Button
            type="button"
            variant="outline"
            onClick={() =>
              undo.mutate(undefined, {
                onSuccess: (outcome) => {
                  if (outcome === 'undone') setAnnouncement(t('inspection.offline.deleteUndone'));
                  if (outcome === 'foreign') setUndoNote(t('inspection.offline.undoForeign'));
                },
              })
            }
            disabled={undo.isPending || deleteEntry?.state !== 'waiting'}
          >
            {t('inspection.offline.undoDelete')}
          </Button>
        </div>
      )}
      {canEdit && blocked !== null && (
        <p id={reasonId} className="text-body-medium text-on-surface-variant">
          {t(blocked)}{' '}
          {(blocked === 'inspection.offline.deleteInQueue' || blocked === 'inspection.offline.deleteUnanswered') && (
            <Link to="/queue" className="text-primary inline-flex min-h-12 items-center underline underline-offset-4">
              {t('inspection.offline.toQueue')}
            </Link>
          )}
        </p>
      )}
      <MutationError error={remove.error} />

      {ins.score && <ScoreList score={ins.score} title={t('score.inspectionTitle')} />}

      <section className="flex flex-col gap-3" aria-labelledby="obs-title">
        <h2 id="obs-title" className="text-title-large">
          {t('observation.title')}
        </h2>
        <ObservationList o={ins.observations} />
      </section>

      <section className="flex flex-col gap-3" aria-labelledby="notes-title">
        <h2 id="notes-title" className="text-title-large">
          {t('inspection.field.notes')}
        </h2>
        <p className="text-body-large whitespace-pre-wrap">{ins.notes || t('inspection.noNotes')}</p>
      </section>

      <section className="flex flex-col gap-3" aria-labelledby="actions-title">
        <h2 id="actions-title" className="text-title-large">
          {t('actionList.title')}
        </h2>
        <ActionList actions={ins.actions} />
      </section>

      {canEdit && (
        <ConfirmDialog
          open={confirming}
          title={t('inspection.deleteTitle')}
          text={t(frames ? 'inspection.deleteTextFrames' : 'inspection.deleteText', { date: when })}
          confirm={t('action.delete')}
          busy={remove.isPending}
          disabled={blocked !== null}
          queue
          onCancel={() => setConfirming(false)}
          onConfirm={confirm}
        >
          {dropsEdit && <p className="text-body-large mb-6">{t('inspection.offline.deleteDropsEdit')}</p>}
          {frames && (
            <label className="text-body-large mb-6 flex min-h-12 items-center gap-3">
              <input
                type="checkbox"
                className="accent-primary size-5"
                checked={revertFrames}
                onChange={(e) => setRevertFrames(e.target.checked)}
              />
              {t('inspection.revertFrames')}
            </label>
          )}
        </ConfirmDialog>
      )}
    </>
  );
}
