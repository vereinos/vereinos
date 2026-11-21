// The moves of a hive in its history, shown as the action "Umgesetzt":
// from where to where, the day and the note. The latest one can be
// undone at once; the hive goes back to where it came from.
import { Undo2 } from 'lucide-react';
import { useTranslation } from 'react-i18next';
import { Link } from 'react-router';
import { Button } from '@vereinos/ui/components/button';
import { useUndoMove } from '@/api/hooks';
import { ApiError } from '@/lib/api';
import { formatDate } from '@/lib/format';
import type { HiveMove } from '@/types';
import { statusOf } from './states';

/** The name of an apiary of a move; one the reader does not reach is "anderer Stand". */
export function useMoveApiary() {
  const { t } = useTranslation();
  return (name: string | null) => name ?? t('move.otherApiary');
}

/** Why the module refused a move or its undo (409, internal/api/moves.go). */
export interface MoveConflict {
  reason?: 'openHarvest' | 'notLatest' | 'sourceGone';
  /** The unfinished harvest of openHarvest. */
  harvestId?: string;
}

/** The conflict of a refused move or undo; null for any other error. */
export function moveConflict(error: unknown): MoveConflict | null {
  if (!(error instanceof ApiError) || error.status !== 409) return null;
  const b = (error.body ?? {}) as Record<string, unknown>;
  const reason = b.reason === 'openHarvest' || b.reason === 'notLatest' || b.reason === 'sourceGone' ? b.reason : undefined;
  return { reason, harvestId: typeof b.harvestId === 'string' ? b.harvestId : undefined };
}

/** "Zur Ernte": where the person finishes the harvest that keeps a hive. */
export function HarvestLink({ id }: { id: string }) {
  const { t } = useTranslation();
  return (
    <Link to={`/harvests/${id}`} className="text-primary inline-flex min-h-12 items-center font-medium underline underline-offset-4">
      {t('move.toHarvest')}
    </Link>
  );
}

/** One move as an entry of the history; undo only for the latest, with the reason under it when it was refused. */
export function MoveItem({
  move,
  canUndo,
  undoDisabled,
  undoDescribedBy,
  undoBusy = false,
  undoError,
  onUndo,
}: {
  move: HiveMove;
  canUndo: boolean;
  undoDisabled?: boolean;
  undoDescribedBy?: string;
  undoBusy?: boolean;
  /** Why the last undo of this move failed; nothing when it did not. */
  undoError?: unknown;
  onUndo: () => void;
}) {
  const { t, i18n } = useTranslation();
  const apiary = useMoveApiary();
  const route = t('move.route', { from: apiary(move.fromApiaryName), to: apiary(move.toApiaryName) });
  return (
    <li className="bg-surface-container-low flex min-w-0 flex-wrap items-start justify-between gap-2 rounded-medium px-4 py-3">
      <div className="flex min-w-0 flex-1 flex-col gap-0.5">
        <p className="text-title-small break-words">{t('move.action')}</p>
        <p className="text-body-medium break-words">{route}</p>
        {move.notes && <p className="text-body-medium text-on-surface-variant break-words whitespace-pre-wrap">{move.notes}</p>}
        <p className="text-body-small text-on-surface-variant">{formatDate(move.date, i18n.language)}</p>
      </div>
      {canUndo && move.latest && (
        <div className="flex flex-wrap gap-1">
          <Button
            type="button"
            variant="outline"
            aria-label={t('move.undo.named', { route })}
            // Off while it runs, but focusable (aria-disabled): the focus stays here for the result.
            className="aria-disabled:opacity-38"
            onClick={() => !undoBusy && onUndo()}
            disabled={undoDisabled}
            aria-disabled={undoBusy || undefined}
            aria-busy={undoBusy || undefined}
            aria-describedby={undoDescribedBy}
          >
            <Undo2 aria-hidden="true" />
            {t('move.undo.button')}
          </Button>
        </div>
      )}
      {canUndo && undoError != null && <MoveUndoError error={undoError} />}
    </li>
  );
}

/** Why an undo was refused, with the way to the harvest that keeps the hive. */
function MoveUndoError({ error }: { error: unknown }) {
  const { t } = useTranslation();
  const status = statusOf(error);
  const conflict = moveConflict(error);
  return (
    <div role="alert" className="flex basis-full flex-col gap-1">
      <p className="text-body-medium text-error">
        {t(conflict ? `move.undo.conflict.${conflict.reason ?? 'other'}` : status === 0 ? 'error.offline' : 'error.save')}
      </p>
      {conflict?.harvestId && <HarvestLink id={conflict.harvestId} />}
    </div>
  );
}

/**
 * Undoing the latest move of a hive at once, without asking: the move can be
 * set again any time. onDone hears the text that says where the hive stands now.
 */
export function useMoveUndo(hive: { id: string; name: string }, onDone: (text: string) => void) {
  const { t } = useTranslation();
  const apiary = useMoveApiary();
  const undo = useUndoMove(hive.id);
  return {
    undo: (move: HiveMove) =>
      undo.mutate(move.id, {
        onSuccess: () => onDone(t('move.undo.done', { hive: hive.name, apiary: apiary(move.fromApiaryName) })),
      }),
    busy: (move: HiveMove) => undo.isPending && undo.variables === move.id,
    error: (move: HiveMove) => (undo.variables === move.id && !undo.isPending ? (undo.error ?? undefined) : undefined),
  };
}
