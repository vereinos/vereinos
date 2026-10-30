// After Stockkarte (fork of Hive-Pal, MIT, see modules/imkerei/NOTICE):
// apps/frontend/src/pages/hive/hive-detail-page/actions (add-action-dialog.tsx,
// edit-action-dialog.tsx) and the action list of the hive, newest first.
import { Plus } from 'lucide-react';
import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Button } from '@vereinos/ui/components/button';
import { useActions, useCreateAction, useDeleteAction, useFeedTypes, useUpdateAction } from '@/api/hooks';
import { actionSummary, isEditable, toActionInput } from '@/lib/actions';
import type { Action, Hive } from '@/types';
import { ActionDialog } from './action-form';
import { ActionButtons, ActionItem, ActionMeta } from './action-list';
import { ConfirmDialog } from './confirm-dialog';
import { useOfflineReason } from './offline-reason';
import { ErrorView, Loading, MutationError } from './states';

type Editing = { action?: Action } | null;

export function HiveActions({ hive, canEdit }: { hive: Hive; canEdit: boolean }) {
  const { t, i18n } = useTranslation();
  const actions = useActions(hive.id);
  const feedTypes = useFeedTypes(canEdit ? hive.apiaryId : undefined);
  const create = useCreateAction(hive.id);
  const update = useUpdateAction();
  const remove = useDeleteAction();
  const offline = useOfflineReason();
  const [editing, setEditing] = useState<Editing>(null);
  const [deleting, setDeleting] = useState<Action | null>(null);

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
      ) : actions.data.length === 0 ? (
        <p className="text-body-large text-on-surface-variant">{t('actionList.hiveEmpty')}</p>
      ) : (
        <>
          {canEdit && offline.reason}
          <ul className="flex flex-col gap-2">
            {actions.data.map((a) => (
              <ActionItem
                key={a.id}
                action={a}
                extra={<ActionMeta action={a} />}
                actions={
                  canEdit &&
                  isEditable(a.type) && (
                    <ActionButtons
                      label={label(a)}
                      onEdit={() => setEditing({ action: a })}
                      onDelete={() => setDeleting(a)}
                      deleteDisabled={!offline.online}
                      deleteDescribedBy={offline.describedBy}
                    />
                  )
                }
              />
            ))}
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
