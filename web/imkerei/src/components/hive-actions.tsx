// After Stockkarte (fork of Hive-Pal, MIT, see modules/imkerei/NOTICE):
// apps/frontend/src/pages/hive/hive-detail-page/actions (add-action-dialog.tsx,
// edit-action-dialog.tsx) and the action list of the hive, newest first.
import { Plus, Undo2 } from 'lucide-react';
import { useEffect, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Link, useLocation, useNavigate } from 'react-router';
import { Button } from '@vereinos/ui/components/button';
import { useActions, useDeleteAction, useFeedTypes, useHiveMoves, useSubmit, useTreatmentProducts, useUpdateAction } from '@/api/hooks';
import { actionSummary, isEditable, toActionInput } from '@/lib/actions';
import { useOnline } from '@/lib/online';
import type { StockAccess } from '@/lib/permissions';
import { type QueueEntry, useOwnEntries } from '@/lib/queue';
import { type ActionCreate, actionCreateCommand, isQueued } from '@/lib/save';
import { discard, syncNow } from '@/lib/sync';
import { type Action, type ActionDetails, type ActionInput, type Hive, type HiveMove, splitDetailsOf } from '@/types';
import { ActionDialog } from './action-form';
import { ActionButtons, ActionItem, ActionMeta } from './action-list';
import { EditMark } from './badges';
import { ConfirmDialog } from './confirm-dialog';
import { MoveItem, useMoveApiary, useMoveUndo } from './hive-moves';
import { useOfflineReason } from './offline-reason';
import { SplitEditDialog, SplitUndo } from './split-action';
import { ErrorView, Loading, MutationError, statusOf } from './states';

/** A stored action to change, or a waiting new one (entry) the queue page sent back to edit. */
type Editing = { action?: Action; entry?: QueueEntry } | null;

/** Router state of the hive page from "Bearbeiten" of the queue page: the refused action.create to edit. */
export interface HiveActionsState {
  editAction?: string;
}

/** A waiting action.create as the list shows it. */
function waitingAction(e: QueueEntry): Action {
  const b = e.body as Partial<ActionCreate>;
  return {
    id: e.id,
    hiveId: e.hiveId,
    date: typeof b.date === 'string' ? b.date : e.createdAt,
    type: b.type ?? 'OTHER',
    ...(typeof b.notes === 'string' ? { notes: b.notes } : {}),
    details: b.details,
  };
}

/** The input of a waiting action.create, for the dialog. */
function entryInput(e: QueueEntry): ActionInput {
  const b = e.body as Partial<ActionCreate>;
  const details: ActionDetails = b.details ?? { type: b.type ?? 'OTHER' };
  return typeof b.notes === 'string' ? { type: b.type ?? 'OTHER', notes: b.notes, details } : { type: b.type ?? 'OTHER', details };
}

/**
 * The actions of a hive. canEdit allows changing them; a SPLIT changes only
 * date and notes and has no delete (that would leave both hives and look
 * like undo), but "Rückgängig" when the other hive is known. A HARVEST
 * changes only with its harvest and links there; one whose harvest was
 * deleted can only be deleted and names the apiary of its harvest. The
 * moves of the hive stand among them as "Umgesetzt"; the latest can be
 * undone. canForce
 * (owners) may undo a split whose daughter has records of its own. foreign
 * says the apiary is someone else's (for the treatment products of its keeper),
 * stockAccess which stock the lot of a treatment offers.
 */
export function HiveActions({
  hive,
  canEdit,
  canForce = false,
  foreign = false,
  stockAccess = 'none',
  apiaryName = '',
}: {
  hive: Hive;
  canEdit: boolean;
  canForce?: boolean;
  foreign?: boolean;
  stockAccess?: StockAccess;
  /** For the label of an action that waits in the offline queue. */
  apiaryName?: string;
}) {
  const { t, i18n } = useTranslation();
  const navigate = useNavigate();
  const location = useLocation();
  const actions = useActions(hive.id);
  const moves = useHiveMoves(hive.id);
  const moveApiary = useMoveApiary();
  const feedTypes = useFeedTypes(canEdit ? hive.apiaryId : undefined);
  const create = useSubmit<Action>();
  const update = useUpdateAction();
  const remove = useDeleteAction();
  const offline = useOfflineReason();
  // A new action waits in the offline queue without network.
  const network = useOnline();
  const own = useOwnEntries();
  const waiting = own.filter((e) => e.kind === 'action.create' && e.hiveId === hive.id);
  const [editing, setEditing] = useState<Editing>(null);
  // Loaded when the dialog opens: most visits of a hive record no treatment.
  const products = useTreatmentProducts(canEdit && editing !== null ? hive.apiaryId : undefined, foreign);
  const [deleting, setDeleting] = useState<Action | null>(null);
  const [editingSplit, setEditingSplit] = useState<Action | null>(null);
  const [undoing, setUndoing] = useState<Action | null>(null);
  const [announcement, setAnnouncement] = useState('');
  const titleRef = useRef<HTMLHeadingElement>(null);
  // The undone move leaves the list with its button; the focus stays in the history.
  const moveUndo = useMoveUndo(hive, (text) => {
    setAnnouncement(text);
    titleRef.current?.focus();
  });

  // "Bearbeiten" of the queue page: the dialog opens with the refused entry, once.
  const editId = (location.state as HiveActionsState | null)?.editAction;
  const toEdit = editId === undefined ? undefined : own.find((e) => e.id === editId && e.kind === 'action.create');
  useEffect(() => {
    if (!toEdit || !canEdit) return;
    setEditing({ entry: toEdit });
    void navigate(location.pathname, { replace: true, state: null });
  }, [toEdit, canEdit, navigate, location.pathname]);

  const close = () => {
    setEditing(null);
    create.reset();
    update.reset();
  };
  const saveNew = (input: ActionCreate, replaces?: QueueEntry) =>
    create.send(
      'action',
      input,
      () => actionCreateCommand(input),
      {
        onSuccess: (r) => {
          // The refused entry goes; then the new one may pass what it held back.
          if (replaces) void discard(replaces.id).then(() => syncNow({ added: true }));
          setAnnouncement(isQueued(r) ? t('actionList.queued', { name: t([`actionType.${input.type}`, 'actionType.OTHER']) }) : '');
          close();
        },
      },
      { hiveId: hive.id, hiveName: hive.name, apiaryName },
    );
  const label = (a: Action) => {
    const s = actionSummary(a, t, i18n.language);
    const kind = t([`actionType.${a.type}`, 'actionType.OTHER']);
    return s ? `${kind} ${s}` : kind;
  };
  const current = editing?.action;
  const entry = editing?.entry;
  const list = actions.data;
  const lost = !list && actions.isError && statusOf(actions.error) === 0;
  // Newest first; ISO dates of the server sort as text.
  const entries: ({ date: string } & ({ action: Action; move?: never } | { move: HiveMove; action?: never }))[] = [
    ...(list ?? []).map((a) => ({ date: a.date, action: a })),
    ...(moves.data ?? []).map((m) => ({ date: m.date, move: m })),
  ].sort((x, y) => y.date.localeCompare(x.date));

  const storedList = list && (
        <>
          {canEdit && offline.reason}
          <ul className="flex flex-col gap-2">
            {entries.map(({ action: a, move }) =>
              move ? (
                <MoveItem
                  key={move.id}
                  move={move}
                  canUndo={canEdit}
                  onUndo={() => {
                    setAnnouncement('');
                    moveUndo.undo(move);
                  }}
                  undoBusy={moveUndo.busy(move)}
                  undoError={moveUndo.error(move)}
                  undoDisabled={!offline.online}
                  undoDescribedBy={offline.describedBy}
                />
              ) : (
              <ActionItem
                key={a.id}
                action={a}
                hive={hive}
                extra={
                  <>
                    <ActionMeta action={a} />
                    {a.type === 'HARVEST' && a.harvestApiary && (
                      <p className="text-body-small text-on-surface-variant break-words">
                        {t('move.harvestAt', { name: moveApiary(a.harvestApiary.name) })}
                      </p>
                    )}
                    {a.type === 'HARVEST' && a.harvestId && (
                      <Link
                        to={`/harvests/${a.harvestId}`}
                        className="text-body-small text-primary inline-flex min-h-12 items-center underline-offset-4 hover:underline"
                      >
                        {t('harvest.hive.changeAtHarvest')}
                      </Link>
                    )}
                  </>
                }
                actions={
                  canEdit &&
                  (isEditable(a.type) ? (
                    <ActionButtons
                      label={label(a)}
                      onEdit={() => setEditing({ action: a })}
                      onDelete={() => setDeleting(a)}
                      deleteDisabled={!offline.online}
                      deleteDescribedBy={offline.describedBy}
                    />
                  ) : a.type === 'HARVEST' ? (
                    a.harvestId === null && (
                      <ActionButtons
                        label={label(a)}
                        onDelete={() => setDeleting(a)}
                        deleteDisabled={!offline.online}
                        deleteDescribedBy={offline.describedBy}
                      />
                    )
                  ) : (
                    a.type === 'SPLIT' && (
                      <>
                        <ActionButtons label={label(a)} onEdit={() => setEditingSplit(a)} />
                        {splitDetailsOf(a)?.counterpartHiveId && (
                          <Button
                            type="button"
                            variant="outline"
                            aria-label={t('split.undo.named', { name: label(a) })}
                            onClick={() => setUndoing(a)}
                            disabled={!offline.online}
                            aria-describedby={offline.describedBy}
                          >
                            <Undo2 aria-hidden="true" />
                            {t('split.undo.button')}
                          </Button>
                        )}
                      </>
                    )
                  ))
                }
              />
              ),
            )}
          </ul>
        </>
  );

  return (
    <section className="flex flex-col gap-3" aria-labelledby="hive-actions-title">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <h2 id="hive-actions-title" ref={titleRef} tabIndex={-1} className="text-title-large outline-none">
          {t('actionList.hiveTitle')}
        </h2>
        {canEdit && (
          <Button type="button" variant="outline" onClick={() => setEditing({})}>
            <Plus aria-hidden="true" />
            {t('actionList.create')}
          </Button>
        )}
      </div>
      <MutationError error={remove.error} />
      <p role="status" className="text-body-large empty:hidden">
        {announcement}
      </p>
      {waiting.length > 0 && (
        <ul className="flex flex-col gap-2" aria-label={t('actionList.waitingTitle')}>
          {waiting.map((e) => (
            <ActionItem
              key={e.id}
              action={waitingAction(e)}
              extra={<ActionMeta action={waitingAction(e)} />}
              actions={<EditMark pending={e.state !== 'conflict'} conflict={e.state === 'conflict'} />}
            />
          ))}
        </ul>
      )}
      {list ? (
        entries.length === 0 ? (
          waiting.length === 0 && <p className="text-body-large text-on-surface-variant">{t('actionList.hiveEmpty')}</p>
        ) : (
          storedList
        )
      ) : lost ? (
        <p className="text-body-medium text-on-surface-variant">{t('actionList.onlyOnline')}</p>
      ) : actions.isPending ? (
        <Loading />
      ) : (
        <ErrorView error={actions.error} retry={() => void actions.refetch()} />
      )}

      {canEdit && (
        <>
          <ActionDialog
            key={current?.id ?? entry?.id ?? 'new'}
            open={editing !== null}
            initial={current ? toActionInput(current) : entry ? entryInput(entry) : undefined}
            date={current?.date ?? (entry ? waitingAction(entry).date : undefined)}
            withDate={!current?.inspectionId}
            atInspection={!!current?.inspectionId}
            // A new action waits in the offline queue; changing a stored one needs the network.
            treatmentOnline={!!current}
            feedTypes={feedTypes.data ?? []}
            feedTypesStatus={feedTypes.status}
            treatmentProducts={products.data ?? []}
            treatmentProductsStatus={products.status}
            foreign={foreign}
            stockAccess={stockAccess}
            apiaryId={hive.apiaryId}
            busy={create.isPending || update.isPending}
            error={create.error ?? update.error}
            saveDisabled={current ? !offline.online : false}
            saveDescribedBy={current ? offline.describedBy : undefined}
            saveReason={current ? offline.reason : undefined}
            submitLabel={t(!current && !network ? 'actionList.saveOffline' : 'action.save')}
            onClose={close}
            onSave={(input, date) => {
              if (current) {
                update.mutate({ id: current.id, input: date ? { ...input, date } : input }, { onSuccess: close });
                return;
              }
              saveNew({ ...input, hiveId: hive.id, ...(date ? { date } : {}) }, entry);
            }}
          />
          <SplitEditDialog action={editingSplit} onClose={() => setEditingSplit(null)} />
          <SplitUndo hive={hive} action={undoing} canForce={canForce} onClose={() => setUndoing(null)} />
          <ConfirmDialog
            open={deleting !== null}
            title={t('actionList.deleteTitle')}
            text={t(deleting?.inspectionId && deleting.type === 'FRAME' ? 'actionList.deleteFramesText' : 'actionList.deleteText', {
              name: deleting ? label(deleting) : '',
            })}
            confirm={t('action.delete')}
            busy={remove.isPending}
            disabled={!offline.online}
            onCancel={() => setDeleting(null)}
            onConfirm={() => deleting && remove.mutate(deleting.id, { onSettled: () => setDeleting(null) })}
          />
        </>
      )}
    </section>
  );
}
