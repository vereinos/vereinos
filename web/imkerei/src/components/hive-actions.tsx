// After Stockkarte (fork of Hive-Pal, MIT, see modules/imkerei/NOTICE):
// apps/frontend/src/pages/hive/hive-detail-page/actions (add-action-dialog.tsx,
// edit-action-dialog.tsx) and the action list of the hive, newest first.
import { Plus, Undo2 } from 'lucide-react';
import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Link } from 'react-router';
import { Button } from '@vereinos/ui/components/button';
import { useActions, useCreateAction, useDeleteAction, useFeedTypes, useHiveMoves, useTreatmentProducts, useUpdateAction } from '@/api/hooks';
import { actionSummary, isEditable, toActionInput } from '@/lib/actions';
import type { StockAccess } from '@/lib/permissions';
import { type Action, type Hive, type HiveMove, splitDetailsOf } from '@/types';
import { ActionDialog } from './action-form';
import { ActionButtons, ActionItem, ActionMeta } from './action-list';
import { ConfirmDialog } from './confirm-dialog';
import { MoveItem, MoveUndo, useMoveApiary } from './hive-moves';
import { useOfflineReason } from './offline-reason';
import { SplitEditDialog, SplitUndo } from './split-action';
import { ErrorView, Loading, MutationError } from './states';

type Editing = { action?: Action } | null;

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
}: {
  hive: Hive;
  canEdit: boolean;
  canForce?: boolean;
  foreign?: boolean;
  stockAccess?: StockAccess;
}) {
  const { t, i18n } = useTranslation();
  const actions = useActions(hive.id);
  const moves = useHiveMoves(hive.id);
  const moveApiary = useMoveApiary();
  const feedTypes = useFeedTypes(canEdit ? hive.apiaryId : undefined);
  const create = useCreateAction(hive.id);
  const update = useUpdateAction();
  const remove = useDeleteAction();
  const offline = useOfflineReason();
  const [editing, setEditing] = useState<Editing>(null);
  // Loaded when the dialog opens: most visits of a hive record no treatment.
  const products = useTreatmentProducts(canEdit && editing !== null ? hive.apiaryId : undefined);
  const [deleting, setDeleting] = useState<Action | null>(null);
  const [editingSplit, setEditingSplit] = useState<Action | null>(null);
  const [undoing, setUndoing] = useState<Action | null>(null);
  const [undoingMove, setUndoingMove] = useState<HiveMove | null>(null);

  const close = () => {
    setEditing(null);
    create.reset();
    update.reset();
  };
  const label = (a: Action) => {
    const s = actionSummary(a, t, i18n.language);
    const kind = t([`actionType.${a.type}`, 'actionType.OTHER']);
    return s ? `${kind} ${s}` : kind;
  };
  const current = editing?.action;
  // Newest first; ISO dates of the server sort as text.
  const entries: ({ date: string } & ({ action: Action; move?: never } | { move: HiveMove; action?: never }))[] = [
    ...(actions.data ?? []).map((a) => ({ date: a.date, action: a })),
    ...(moves.data ?? []).map((m) => ({ date: m.date, move: m })),
  ].sort((x, y) => y.date.localeCompare(x.date));

  return (
    <section className="flex flex-col gap-3" aria-labelledby="hive-actions-title">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <h2 id="hive-actions-title" className="text-title-large">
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
      {actions.isPending ? (
        <Loading />
      ) : actions.isError ? (
        <ErrorView error={actions.error} retry={() => void actions.refetch()} />
      ) : entries.length === 0 ? (
        <p className="text-body-large text-on-surface-variant">{t('actionList.hiveEmpty')}</p>
      ) : (
        <>
          {canEdit && offline.reason}
          <ul className="flex flex-col gap-2">
            {entries.map(({ action: a, move }) =>
              move ? (
                <MoveItem
                  key={move.id}
                  move={move}
                  canUndo={canEdit}
                  onUndo={() => setUndoingMove(move)}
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
      )}

      {canEdit && (
        <>
          <ActionDialog
            key={current?.id ?? 'new'}
            open={editing !== null}
            initial={current ? toActionInput(current) : undefined}
            date={current?.date}
            withDate={!current?.inspectionId}
            atInspection={!!current?.inspectionId}
            feedTypes={feedTypes.data ?? []}
            feedTypesStatus={feedTypes.status}
            treatmentProducts={products.data ?? []}
            treatmentProductsStatus={products.status}
            foreign={foreign}
            stockAccess={stockAccess}
            apiaryId={hive.apiaryId}
            busy={create.isPending || update.isPending}
            error={create.error ?? update.error}
            saveDisabled={!offline.online}
            saveDescribedBy={offline.describedBy}
            saveReason={offline.reason}
            submitLabel={t('action.save')}
            onClose={close}
            onSave={(input, date) => {
              const body = date ? { ...input, date } : input;
              if (current) update.mutate({ id: current.id, input: body }, { onSuccess: close });
              else create.mutate(body, { onSuccess: close });
            }}
          />
          <SplitEditDialog action={editingSplit} onClose={() => setEditingSplit(null)} />
          <SplitUndo hive={hive} action={undoing} canForce={canForce} onClose={() => setUndoing(null)} />
          <MoveUndo hiveId={hive.id} move={undoingMove} onClose={() => setUndoingMove(null)} />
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
