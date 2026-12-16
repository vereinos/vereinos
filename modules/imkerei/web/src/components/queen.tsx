// The queen of a hive (W4): the colour dot with its name as text, the hint
// beside "Königin gesehen" and the section on the hive page. After
// Stockkarte (apps/frontend/src/pages/hive/hive-detail-page, the queen
// card and its history), without breeding.
import { Crown, Pencil, Repeat, Trash2 } from 'lucide-react';
import { type ReactNode, useId, useMemo, useState } from 'react';
import type { TFunction } from 'i18next';
import { useTranslation } from 'react-i18next';
import { Link } from 'react-router';
import { Alert, AlertDescription, AlertTitle } from '@vereinos/ui/components/alert';
import { Button } from '@vereinos/ui/components/button';
import { useQueryClient } from '@tanstack/react-query';
import { keys } from '@/api/hooks';
import { useHiveQueens, useRemoveQueen } from '@/api/queen-hooks';
import { dropQueenDraft, loadQueenDraft } from '@/lib/drafts';
import { formatDate } from '@/lib/format';
import { queenColor } from '@/lib/queens';
import type { ActiveQueen, Hive, QueenColor, QueenDetail, QueenEvent } from '@/types';
import { ConfirmDialog } from './confirm-dialog';
import { useOfflineReason } from './offline-reason';
import { ErrorView, Loading, MutationError } from './states';

// Whole class names, so that Tailwind finds them.
const DOT: Record<QueenColor, string> = {
  WHITE: 'bg-queen-white',
  YELLOW: 'bg-queen-yellow',
  RED: 'bg-queen-red',
  GREEN: 'bg-queen-green',
  BLUE: 'bg-queen-blue',
};

/**
 * A dot in the marking colour; decorative, the name always stands beside it.
 * White and yellow lack contrast to the surface, so the outline carries the
 * shape (queens.test.tsx checks it; the tokens in web/ui stay as they are).
 */
export function QueenColorDot({ color }: { color: QueenColor }) {
  return <span aria-hidden="true" className={`border-outline inline-block size-4 shrink-0 rounded-full border ${DOT[color]}`} />;
}

/** "Gezeichnet, blau (2025)" and its kin. */
export function useQueenHintText() {
  const { t } = useTranslation();
  return (q: Pick<ActiveQueen, 'marked' | 'year'>): string => {
    const color = queenColor(q.year);
    if (q.marked && color && q.year !== null) return t('queen.hint.markedColor', { color: t(`queen.colorLower.${color}`), year: q.year });
    if (q.marked) return t('queen.hint.markedNoYear');
    return q.year !== null ? t('queen.hint.unmarked', { year: q.year }) : t('queen.hint.unmarkedNoYear');
  };
}

/** The hint beside "Königin gesehen": which queen to look for; nothing without one. */
export function QueenHint({ queen, id }: { queen: ActiveQueen | null | undefined; id?: string }) {
  const { t } = useTranslation();
  const text = useQueenHintText();
  if (!queen) return null;
  const color = queen.marked ? queenColor(queen.year) : null;
  return (
    <p id={id} className="text-body-medium text-on-surface-variant flex items-center gap-2" data-testid="queen-hint">
      <span className="sr-only">{t('queen.hint.label')}: </span>
      {color && <QueenColorDot color={color} />}
      <span>{text(queen)}</span>
    </p>
  );
}

/**
 * The current queen of hive as far as known: from the hive itself, else
 * (offline the hive comes from the snapshot without her) from a hive or a
 * list of hives loaded before.
 */
export function useKnownActiveQueen(hive: Hive | undefined): ActiveQueen | null {
  const qc = useQueryClient();
  if (!hive) return null;
  if (hive.activeQueen !== undefined) return hive.activeQueen;
  const one = qc.getQueryData<Hive>(keys.hive(hive.id));
  if (one?.activeQueen !== undefined) return one.activeQueen;
  for (const [, data] of qc.getQueriesData<unknown>({ queryKey: keys.hives })) {
    if (!Array.isArray(data)) continue;
    const found = (data as Hive[]).find((h) => h?.id === hive.id && h.activeQueen !== undefined);
    if (found) return found.activeQueen ?? null;
  }
  return null;
}

/** Colour as dot and text, or that there is none. */
function ColorValue({ year }: { year: number | null }) {
  const { t } = useTranslation();
  const color = queenColor(year);
  if (!color) return <>{t('queen.noColor')}</>;
  return (
    <span className="inline-flex items-center gap-2">
      <QueenColorDot color={color} />
      {t(`queen.color.${color}`)}
    </span>
  );
}

interface HistoryLine {
  event: QueenEvent;
  queen: QueenDetail;
}

/** The events of all queens of the hive, newest first. */
export function historyOf(list: QueenDetail[]): HistoryLine[] {
  return list
    .flatMap((queen) => queen.movements.map((event) => ({ event, queen })))
    .sort((a, b) => Date.parse(b.event.movedAt) - Date.parse(a.event.movedAt));
}

/**
 * What an event says in the history of hive: a removal with why, a
 * transfer with where to or where from.
 */
export function eventText(t: TFunction, event: QueenEvent, queen: QueenDetail, hive: string): string {
  if (event.kind === 'REMOVED' && queen.hiveId === null && (queen.status === 'DEAD' || queen.status === 'UNKNOWN')) {
    return t(`queen.history.removed.${queen.status}`);
  }
  if (event.kind === 'TRANSFER') {
    if (event.toHiveId === hive) {
      return event.fromHiveName ? t('queen.history.transferFrom', { name: event.fromHiveName }) : t('queen.history.transferIn');
    }
    return event.toHiveName ? t('queen.history.transferTo', { name: event.toHiveName }) : t('queen.history.transferOut');
  }
  return t(`queen.history.event.${event.kind}`);
}

function History({ list, hive }: { list: QueenDetail[]; hive: string }) {
  const { t, i18n } = useTranslation();
  const lines = useMemo(() => historyOf(list), [list]);
  return (
    <>
      <h3 className="text-title-medium">{t('queen.history.title')}</h3>
      {lines.length === 0 ? (
        <p className="text-body-medium text-on-surface-variant">{t('queen.history.empty')}</p>
      ) : (
        <ul className="divide-outline-variant bg-surface-container-low flex flex-col divide-y rounded-large" data-testid="queen-history">
          {lines.map(({ event, queen }) => (
            <li key={event.id} className="flex flex-wrap items-center justify-between gap-2 px-4 py-3">
              <span className="text-body-large break-words">{eventText(t, event, queen, hive)}</span>
              <span className="text-body-medium text-on-surface-variant flex flex-wrap items-center gap-2">
                <ColorValue year={queen.year} />
                <span>{queen.year !== null ? t('queen.history.queen', { year: queen.year }) : t('queen.history.queenNoYear')}</span>
                <span>{formatDate(event.movedAt, i18n.language)}</span>
              </span>
            </li>
          ))}
        </ul>
      )}
    </>
  );
}

/** Asks whether the queen died or went missing, then takes her out. */
function RemoveDialog({ queenId, open, onClose }: { queenId: string; open: boolean; onClose: () => void }) {
  const { t } = useTranslation();
  const remove = useRemoveQueen(queenId);
  const [status, setStatus] = useState<'DEAD' | 'UNKNOWN'>('DEAD');
  const name = useId();
  return (
    <ConfirmDialog
      open={open}
      title={t('queen.removeDialog.title')}
      text={t('queen.removeDialog.text')}
      confirm={t('queen.remove')}
      busy={remove.isPending}
      onCancel={onClose}
      onConfirm={() => remove.mutate(status, { onSuccess: onClose })}
    >
      <fieldset className="mb-4 flex flex-col gap-1">
        <legend className="text-title-small mb-2">{t('queen.removeDialog.legend')}</legend>
        {(['DEAD', 'UNKNOWN'] as const).map((s) => (
          <label key={s} className="text-body-large flex min-h-12 items-center gap-3">
            <input type="radio" name={name} value={s} checked={status === s} onChange={() => setStatus(s)} className="accent-primary size-5" />
            {t(`queen.removeDialog.${s}`)}
          </label>
        ))}
      </fieldset>
      <MutationError error={remove.error} />
    </ConfirmDialog>
  );
}

/** A queen begun with "Später": go on, or drop it. */
function QueenReminder({ hiveId, savedAt, onDrop }: { hiveId: string; savedAt: string; onDrop: () => void }) {
  const { t, i18n } = useTranslation();
  return (
    <Alert role="status" className="flex-col">
      <AlertTitle>{t('queen.reminder.title', { date: formatDate(savedAt, i18n.language) })}</AlertTitle>
      <AlertDescription>{t('queen.reminder.text')}</AlertDescription>
      <div className="flex flex-wrap gap-2">
        <Button asChild>
          <Link to={`/hives/${hiveId}/queen?resume=1`}>{t('queen.reminder.resume')}</Link>
        </Button>
        <Button type="button" variant="ghost" onClick={onDrop}>
          {t('queen.reminder.drop')}
        </Button>
      </div>
    </Alert>
  );
}

/** A link that is a disabled button without network (it leads to a form that needs it). */
function OnlineLink({ to, online, describedBy, icon, label }: { to: string; online: boolean; describedBy?: string; icon: ReactNode; label: string }) {
  if (!online) {
    return (
      <Button variant="outline" disabled aria-describedby={describedBy}>
        {icon}
        {label}
      </Button>
    );
  }
  return (
    <Button asChild variant="outline">
      <Link to={to}>
        {icon}
        {label}
      </Link>
    </Button>
  );
}

/**
 * The section "Königin" of the hive page: the current queen with colour,
 * year, marks, source, line and since when, and the history. Writing from
 * EDITOR on (canEdit, false for archived hives) and only with network.
 */
export function QueenSection({ hive, canEdit }: { hive: Hive; canEdit: boolean }) {
  const { t, i18n } = useTranslation();
  const offline = useOfflineReason();
  const online = offline.online;
  const queens = useHiveQueens(hive.id);
  const [removing, setRemoving] = useState(false);
  const [draftVersion, setDraftVersion] = useState(0);
  const draft = useMemo(() => (draftVersion >= 0 && canEdit ? loadQueenDraft(hive.id) : null), [hive.id, canEdit, draftVersion]);
  const active = hive.activeQueen ?? null;
  const detail = active ? queens.data?.find((q) => q.id === active.id) : undefined;
  const item = (label: string, value: ReactNode) => (
    <div>
      <dt className="text-label-medium text-on-surface-variant">{label}</dt>
      <dd className="text-body-large break-words">{value}</dd>
    </div>
  );
  const yesNo = (v: boolean) => (v ? t('queen.yes') : t('queen.no'));

  return (
    <section className="flex flex-col gap-3" aria-labelledby="queen-title">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <h2 id="queen-title" className="text-title-large">
          {t('queen.title')}
        </h2>
        {canEdit && (
          <div className="flex flex-wrap gap-2">
            {active ? (
              <>
                <OnlineLink
                  to={`/hives/${hive.id}/queen`}
                  online={online}
                  describedBy={offline.describedBy}
                  icon={<Repeat aria-hidden="true" />}
                  label={t('queen.requeen')}
                />
                <OnlineLink
                  to={`/hives/${hive.id}/queen?edit=${active.id}`}
                  online={online}
                  describedBy={offline.describedBy}
                  icon={<Pencil aria-hidden="true" />}
                  label={t('queen.edit')}
                />
                {/* Destructive as text only; the filled variant is the confirmation in the dialog. Stays last. */}
                <Button
                  variant="ghost"
                  className="text-error hover:bg-error/8"
                  onClick={() => setRemoving(true)}
                  disabled={!online}
                  aria-describedby={offline.describedBy}
                >
                  <Trash2 aria-hidden="true" />
                  {t('queen.remove')}
                </Button>
              </>
            ) : (
              <OnlineLink
                to={`/hives/${hive.id}/queen`}
                online={online}
                describedBy={offline.describedBy}
                icon={<Crown aria-hidden="true" />}
                label={t('queen.add')}
              />
            )}
          </div>
        )}
      </div>
      {canEdit && offline.reason}
      {draft && (
        <QueenReminder
          hiveId={hive.id}
          savedAt={draft.savedAt}
          onDrop={() => {
            dropQueenDraft(hive.id);
            setDraftVersion((v) => v + 1);
          }}
        />
      )}
      {active ? (
        <dl className="bg-surface-container-low medium:grid-cols-2 grid gap-3 rounded-large p-4" data-testid="queen-current">
          {item(t(active.marked ? 'queen.field.markColor' : 'queen.field.yearColor'), <ColorValue year={active.year} />)}
          {item(t('queen.field.year'), active.year ?? t('queen.notSet'))}
          {item(t('queen.field.marked'), yesNo(active.marked))}
          {item(t('queen.field.clipped'), yesNo(active.clipped))}
          {item(t('queen.field.source'), active.source ? t(`queen.source.${active.source}`) : t('queen.notSet'))}
          {detail?.line && item(t('queen.field.line'), detail.line)}
          {item(t('queen.field.since'), active.installedAt ? formatDate(active.installedAt, i18n.language) : t('queen.notSet'))}
          {active.status === 'VIRGIN' && item(t('queen.field.status'), t('queen.status.VIRGIN'))}
        </dl>
      ) : (
        <p className="text-body-large text-on-surface-variant">{t('queen.none')}</p>
      )}
      {queens.isPending ? (
        queens.fetchStatus === 'idle' ? null : <Loading />
      ) : queens.isError ? (
        online ? <ErrorView error={queens.error} retry={() => void queens.refetch()} /> : <p className="text-body-medium text-on-surface-variant">{t('queen.offline')}</p>
      ) : (
        <History list={queens.data} hive={hive.id} />
      )}
      {canEdit && active && <RemoveDialog queenId={active.id} open={removing} onClose={() => setRemoving(false)} />}
    </section>
  );
}
