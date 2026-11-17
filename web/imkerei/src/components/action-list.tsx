// After Stockkarte (fork of Hive-Pal, MIT, see modules/imkerei/NOTICE):
// apps/frontend/src/pages/inspection/components/actions-card.tsx and the
// action list of pages/hive/hive-detail-page, without icons and charts.
import { Pencil, Trash2 } from 'lucide-react';
import type { ReactNode } from 'react';
import { useTranslation } from 'react-i18next';
import { Link } from 'react-router';
import { Button } from '@vereinos/ui/components/button';
import { actionSummary } from '@/lib/actions';
import { formatDateTime } from '@/lib/format';
import type { Action, Hive } from '@/types';
import { SplitLines } from './split-action';

/** The server writes the note of the box log in English; the summary says it. */
const hideNotes = (a: Pick<Action, 'type'>) => a.type === 'BOX_CONFIGURATION';

/**
 * One action: kind, summary, notes; date, author and inspection when known.
 * With the hive a SPLIT also says its role, links the other hive and names
 * what happened to the queen.
 */
export function ActionItem({ action, hive, extra, actions }: { action: Action; hive?: Hive; extra?: ReactNode; actions?: ReactNode }) {
  const { t, i18n } = useTranslation();
  const summary = actionSummary(action, t, i18n.language);
  return (
    <li className="bg-surface-container-low flex min-w-0 flex-wrap items-start justify-between gap-2 rounded-medium px-4 py-3">
      <div className="flex min-w-0 flex-1 flex-col gap-0.5">
        <p className="text-title-small break-words">{t([`actionType.${action.type}`, 'actionType.OTHER'])}</p>
        {summary && <p className="text-body-medium break-words">{summary}</p>}
        {hive && action.type === 'SPLIT' && <SplitLines action={action} hive={hive} />}
        {action.notes && action.notes !== summary && !hideNotes(action) && (
          <p className="text-body-medium text-on-surface-variant break-words whitespace-pre-wrap">{action.notes}</p>
        )}
        {extra}
      </div>
      {actions && <div className="flex flex-wrap gap-1">{actions}</div>}
    </li>
  );
}

/** The line under an action of the hive: when, by whom, at which inspection. */
export function ActionMeta({ action }: { action: Action }) {
  const { t, i18n } = useTranslation();
  return (
    <p className="text-body-small text-on-surface-variant flex flex-wrap gap-x-2 break-words">
      <span>{formatDateTime(action.date, i18n.language)}</span>
      {action.createdByUserName && <span>{t('actionList.by', { name: action.createdByUserName })}</span>}
      {action.inspectionId && (
        <Link to={`/inspections/${action.inspectionId}`} className="text-primary inline-flex min-h-12 items-center underline-offset-4 hover:underline">
          {t('actionList.toInspection')}
        </Link>
      )}
    </p>
  );
}

/** Buttons to change and delete an action, each named after it for screen readers; without onDelete only the pen. */
export function ActionButtons({
  label,
  onEdit,
  onDelete,
  deleteDisabled,
  deleteDescribedBy,
}: {
  label: string;
  onEdit?: () => void;
  onDelete?: () => void;
  deleteDisabled?: boolean;
  deleteDescribedBy?: string;
}) {
  const { t } = useTranslation();
  return (
    <>
      {onEdit && (
        <Button type="button" variant="ghost" size="icon" aria-label={t('actionList.edit', { name: label })} onClick={onEdit}>
          <Pencil aria-hidden="true" />
        </Button>
      )}
      {onDelete && (
        <Button
          type="button"
          variant="ghost"
          size="icon"
          aria-label={t('actionList.delete', { name: label })}
          onClick={onDelete}
          disabled={deleteDisabled}
          aria-describedby={deleteDescribedBy}
        >
          <Trash2 aria-hidden="true" />
        </Button>
      )}
    </>
  );
}
