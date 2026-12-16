// A SPLIT action at a hive: what it says (role, the other hive, the
// queen), changing its date and notes, and undoing the split. After
// Stockkarte (fork of Hive-Pal, MIT, see modules/imkerei/NOTICE):
// apps/backend/src/actions (updateSplitActionPair) and the undo of
// apps/backend/src/hives/split.service.ts; force only for owners, as the
// module has it.
import { zodResolver } from '@hookform/resolvers/zod';
import { type ReactNode, useId, useState } from 'react';
import { useForm } from 'react-hook-form';
import { useTranslation } from 'react-i18next';
import { Link, useNavigate } from 'react-router';
import { z } from 'zod';
import { Button } from '@vereinos/ui/components/button';
import { Input } from '@vereinos/ui/components/input';
import { Textarea } from '@vereinos/ui/components/textarea';
import { useUndoSplit, useUpdateSplitAction } from '@/api/hooks';
import { ApiError } from '@/lib/api';
import { formatDateTime, localDay, localTime, toInstant } from '@/lib/format';
import {
  type Action,
  type Hive,
  type HiveRef,
  MAX_NOTES,
  type SplitConflict,
  splitConflictOf,
  type SplitDetails,
  splitDetailsOf,
} from '@/types';
import { ConfirmDialog } from './confirm-dialog';
import { Field } from './field';
import { Modal } from './modal';
import { useOfflineReason } from './offline-reason';
import { MutationError, statusOf } from './states';

/** The other hive of a split, as far as the reader may see it. */
function counterpart(d: SplitDetails, hive: Hive): HiveRef | undefined {
  if (!d.counterpartHiveId) return undefined;
  if (d.role === 'SOURCE') return hive.offspring?.find((o) => o.id === d.counterpartHiveId);
  return hive.parentHive?.id === d.counterpartHiveId ? hive.parentHive : undefined;
}

/** Mother and daughter of a split, seen from the hive of the action. */
export function splitHives(d: SplitDetails, hive: Hive): { motherId: string; daughterId: string } | undefined {
  if (!d.counterpartHiveId) return undefined;
  return d.role === 'SOURCE'
    ? { motherId: hive.id, daughterId: d.counterpartHiveId }
    : { motherId: d.counterpartHiveId, daughterId: hive.id };
}

/** "Ableger gebildet → Tochter" or "Ableger von Mutter", and the queen. */
export function SplitLines({ action, hive }: { action: Action; hive: Hive }) {
  const { t } = useTranslation();
  const d = splitDetailsOf(action);
  if (!d) return null;
  const other = counterpart(d, hive);
  return (
    <>
      <p className="text-body-medium flex flex-wrap items-center gap-x-1 break-words">
        <span>{t(other ? `split.role.${d.role}_to` : `split.role.${d.role}`)}</span>
        {other && (
          <Link to={`/hives/${other.id}`} className="text-primary inline-flex min-h-12 items-center underline-offset-4 hover:underline">
            {other.name}
          </Link>
        )}
      </p>
      <p className="text-body-medium text-on-surface-variant">{t([`queenDisposition.${d.queenDisposition}`, 'queenDisposition.unknown'])}</p>
    </>
  );
}

const editSchema = z.object({
  day: z.string().regex(/^\d{4}-\d{2}-\d{2}$/, 'validation.date'),
  notes: z.string().max(MAX_NOTES, 'validation.tooLong'),
});
type EditValues = z.infer<typeof editSchema>;

/** Only date and notes; the time of day of the action stays. */
export function SplitEditDialog({ action, onClose }: { action: Action | null; onClose: () => void }) {
  const { t } = useTranslation();
  const id = useId();
  return (
    <Modal open={action !== null} labelledBy={`${id}-title`} onClose={onClose}>
      <h2 id={`${id}-title`} className="text-headline-small mb-4">
        {t('split.edit.title')}
      </h2>
      {action && <SplitEditForm key={action.id} action={action} onClose={onClose} />}
    </Modal>
  );
}

function SplitEditForm({ action, onClose }: { action: Action; onClose: () => void }) {
  const { t } = useTranslation();
  const update = useUpdateSplitAction();
  const offline = useOfflineReason();
  const form = useForm<EditValues>({
    resolver: zodResolver(editSchema),
    defaultValues: { day: localDay(action.date), notes: action.notes ?? '' },
  });
  const errors = form.formState.errors;
  return (
    <form
      noValidate
      className="flex flex-col gap-4"
      onSubmit={form.handleSubmit((v) =>
        update.mutate(
          { id: action.id, input: { date: toInstant(v.day, localTime(action.date)), notes: v.notes } },
          { onSuccess: onClose },
        ),
      )}
    >
      <p className="text-body-medium text-on-surface-variant">{t('split.edit.hint')}</p>
      <Field label={t('actionForm.date')} error={errors.day}>
        <Input type="date" required {...form.register('day')} />
      </Field>
      <Field label={t('actionForm.notes')} error={errors.notes}>
        <Textarea rows={3} maxLength={MAX_NOTES} {...form.register('notes')} />
      </Field>
      <MutationError error={update.error} />
      {offline.reason}
      <div className="flex flex-wrap justify-end gap-2">
        <Button type="button" variant="ghost" onClick={onClose}>
          {t('action.cancel')}
        </Button>
        <Button type="submit" disabled={update.isPending || !offline.online} aria-describedby={offline.describedBy}>
          {t('action.save')}
        </Button>
      </div>
    </form>
  );
}

/**
 * Why the undo was refused, a short sentence per reason the server named;
 * without one (an older server) one general sentence.
 */
function ConflictReasons({ conflict }: { conflict: SplitConflict }) {
  const { t, i18n } = useTranslation();
  if (conflict.reasons.length === 0) {
    return <p className="text-body-medium mb-4">{t('split.undo.reason.unknown')}</p>;
  }
  return (
    <ul className="text-body-medium mb-4 list-disc ps-6">
      {conflict.reasons.map((r) => (
        <li key={r} className="break-words">
          {r === 'daughterChanged' && conflict.daughterChangedAt
            ? t('split.undo.reason.daughterChangedAt', { date: formatDateTime(conflict.daughterChangedAt, i18n.language) })
            : t(`split.undo.reason.${r}`)}
        </li>
      ))}
    </ul>
  );
}

/** A dialog with only a close button, for what the reader cannot do. */
function NoticeDialog({
  open,
  title,
  text,
  note,
  onClose,
  children,
}: {
  open: boolean;
  title: string;
  text: string;
  note: string;
  onClose: () => void;
  /** Before the text, read out with it. */
  children?: ReactNode;
}) {
  const { t } = useTranslation();
  const id = useId();
  return (
    <Modal
      open={open}
      labelledBy={`${id}-title`}
      describedBy={children ? `${id}-lead ${id}-text` : `${id}-text`}
      onClose={onClose}
      className="w-[min(100%-2rem,28rem)]"
    >
      <h2 id={`${id}-title`} className="text-headline-small mb-4">
        {title}
      </h2>
      {children && <div id={`${id}-lead`}>{children}</div>}
      <p id={`${id}-text`} className="text-body-medium text-on-surface-variant mb-3">
        {text}
      </p>
      <p className="text-body-medium mb-6">{note}</p>
      <div className="flex justify-end">
        <Button type="button" variant="ghost" onClick={onClose} data-autofocus>
          {t('split.undo.close')}
        </Button>
      </div>
    </Modal>
  );
}

type Stage = 'confirm' | SplitConflict;

/**
 * Undo in two stages: a confirmation, and on 409 a second one that says
 * why (the reasons of the server) and that the daughter goes for good.
 * Only owners get "Trotzdem rückgängig" (force=true); others a note that
 * the keeper still can. Undone at the daughter, the page goes to the
 * mother.
 */
export function SplitUndo({
  hive,
  action,
  canForce,
  onClose,
}: {
  hive: Hive;
  action: Action | null;
  canForce: boolean;
  onClose: () => void;
}) {
  const { t } = useTranslation();
  const navigate = useNavigate();
  const [stage, setStage] = useState<Stage>('confirm');
  const undo = useUndoSplit({
    onUndone: (v) => {
      if (v.daughterId === hive.id) navigate(`/hives/${v.motherId}`, { replace: true });
    },
  });
  const d = action ? splitDetailsOf(action) : undefined;
  const pair = d ? splitHives(d, hive) : undefined;

  const close = () => {
    setStage('confirm');
    undo.reset();
    onClose();
  };
  const run = (force: boolean) => {
    if (!d || !pair) return;
    undo.mutate(
      { ...pair, splitId: d.splitId, force },
      {
        onSuccess: close,
        onError: (e) => {
          if (!force && statusOf(e) === 409) {
            undo.reset();
            setStage(splitConflictOf(e instanceof ApiError ? e.body : undefined));
          }
        },
      },
    );
  };
  const open = action !== null && !!pair;
  const conflict = stage === 'confirm' ? undefined : stage;
  const conflictText = t('split.undo.conflictText');

  return (
    <>
      <ConfirmDialog
        open={open && stage === 'confirm'}
        title={t('split.undo.title')}
        text={t('split.undo.text', { count: d?.framesMoved ?? 0 })}
        confirm={t('split.undo.confirm')}
        busy={undo.isPending}
        onCancel={close}
        onConfirm={() => run(false)}
      >
        <MutationError error={undo.error} />
      </ConfirmDialog>
      {canForce ? (
        <ConfirmDialog
          open={open && !!conflict}
          title={t('split.undo.conflictTitle')}
          text={conflictText}
          confirm={t('split.undo.force')}
          busy={undo.isPending}
          onCancel={close}
          onConfirm={() => run(true)}
          lead={conflict && <ConflictReasons conflict={conflict} />}
        >
          <MutationError error={undo.error} />
        </ConfirmDialog>
      ) : (
        <NoticeDialog
          open={open && !!conflict}
          title={t('split.undo.conflictTitle')}
          text={conflictText}
          note={t('split.undo.ownerOnly')}
          onClose={close}
        >
          {conflict && <ConflictReasons conflict={conflict} />}
        </NoticeDialog>
      )}
    </>
  );
}
