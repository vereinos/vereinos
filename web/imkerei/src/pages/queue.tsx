// The page of the offline queue (2g-i): what waits on this device, what is
// being sent and what the module refused. Names and times only, never an
// ID of a command or record. The steps of a batch inspection name the
// batch; discarding its create drops all of them. After a 412 (the session
// is of another account) only their number shows, as on the page about
// entries of another account (components/foreign-entries.tsx). An edit of
// an inspection the module refused because it changed meanwhile offers
// "Server-Stand übernehmen" and "Meine Änderung anwenden"; the latter says
// first which parts it overwrites (names, never values). A delete refused
// the same way (2g-ii-c-ii-b-iii) offers "Server-Stand übernehmen" and
// "Trotzdem löschen", which asks first and, for an inspection with a
// treatment, points to its page instead. A refused new action or harvest
// draft says why and offers "Bearbeiten": its dialog or wizard with its
// content, saved as a new entry.
import type { TFunction } from 'i18next';
import { useQueryClient } from '@tanstack/react-query';
import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Link, useNavigate } from 'react-router';
import { Button } from '@vereinos/ui/components/button';
import { keys, useMe, useTakeServer } from '@/api/hooks';
import { ConfirmDialog } from '@/components/confirm-dialog';
import { PageHeader } from '@/components/page';
import { api } from '@/lib/api';
import { formatDateTime } from '@/lib/format';
import { salesOnly } from '@/lib/nav';
import { formatMoney } from '@/lib/sales';
import { changedFields, type EditField, inspectionOf } from '@/lib/insp-local';
import { useOnline } from '@/lib/online';
import { groupOf, type QueueEntry, useQueue } from '@/lib/queue';
import { batchOf, isEdit } from '@/lib/save';
import { boundAccount, discard, sendAgain, sendOver } from '@/lib/sync';
import type { HiveActionsState } from '@/components/hive-actions';
import type { HarvestWizardState } from '@/pages/harvest/harvest-wizard';
import type { InspectionCreateState } from '@/pages/inspection-form';

const REASONS = [400, 403, 404, 409, 413];

/** A move or cancel of a plan, or its completion by the round: 409 is the precondition ifOpen, 404 the inspection gone. */
const PLAN_REASONS: Record<number, string> = { 404: 'queue.reason.planGone', 409: 'queue.reason.planClosed' };

/** A planned inspection recorded offline: 409 is ifOpen or ifUpdatedAt, 404 the inspection gone. */
const RECORD_REASONS: Record<number, string> = { 404: 'queue.reason.planGone', 409: 'queue.reason.planChanged' };

/** Conflicts of a plan that the user resolves with "Record again" or "Discard": planNext says so. */
const PLAN_CONFLICTS = new Set([PLAN_REASONS[409], RECORD_REASONS[409]]);

/** An edit of an inspection: 409 is the precondition ifUpdatedAt, 404 the inspection gone. */
const EDIT_REASONS: Record<number, string> = { 404: 'queue.reason.inspectionGone', 409: 'queue.reason.inspectionChanged' };

/** A delete of an inspection: 409 is the precondition ifUpdatedAt, 404 the inspection deleted elsewhere. */
const DELETE_REASONS: Record<number, string> = { 404: 'queue.reason.deleteGone', 409: 'queue.reason.inspectionChanged' };

/** A new action of its own or a harvest draft: made again with "Bearbeiten". */
const ofCreate = (e: QueueEntry) => e.kind === 'action.create' || e.kind === 'harvest.create';

/** Why the module refused a new action or harvest draft, by what it named, else by its status. */
function createReason(e: QueueEntry): string {
  if (e.reason !== undefined) return `queue.reason.${e.reason}`;
  const what = e.kind === 'action.create' ? 'action' : 'harvest';
  switch (e.status) {
    case 400:
    case 422:
      return 'queue.reason.createInvalid';
    case 403:
      return 'queue.reason.createForbidden';
    case 404:
      return `queue.reason.${what}Gone`;
    default:
      return `queue.reason.${REASONS.includes(e.status ?? 0) ? e.status : 'other'}`;
  }
}

function reason(e: QueueEntry): string | null {
  if (e.state === 'conflict' && ofCreate(e)) return createReason(e);
  const ofPlan = e.kind === 'plan.reschedule' || e.kind === 'plan.cancel' || (e.kind === 'inspection.update' && e.body.ifOpen === true);
  if (e.state === 'conflict' && ofPlan && PLAN_REASONS[e.status ?? 0]) {
    return PLAN_REASONS[e.status!]!;
  }
  if (e.state === 'conflict' && e.kind === 'plan.record' && RECORD_REASONS[e.status ?? 0]) return RECORD_REASONS[e.status!]!;
  if (e.state === 'conflict' && isEdit(e) && EDIT_REASONS[e.status ?? 0]) return EDIT_REASONS[e.status!]!;
  if (e.state === 'conflict' && e.kind === 'inspection.delete' && DELETE_REASONS[e.status ?? 0]) return DELETE_REASONS[e.status!]!;
  if (e.state === 'conflict') return `queue.reason.${REASONS.includes(e.status ?? 0) ? e.status : 'other'}`;
  if (e.attempts > 0) return 'queue.reason.retry';
  return null;
}

/** The name of the kind; an edit of an inspection is not the completion of a planned one, an action names its type. */
function kindText(e: QueueEntry, t: TFunction): string {
  if (e.kind === 'action.create') return t('queue.kind.action.create', { type: t([`actionType.${String(e.body.type)}`, 'actionType.OTHER']) });
  return t(isEdit(e) ? 'queue.kind.inspection.edit' : `queue.kind.${e.kind}`);
}

/** Create and start name the batch instead of a hive. */
const ofBatch = (e: QueueEntry) => e.kind === 'batch.create' || e.kind === 'batch.start';

/** A harvest draft names its apiary only. */
const ofHarvest = (e: QueueEntry) => e.kind === 'harvest.create';

/** "Bearbeiten" of a refused new action or harvest draft: its dialog on the hive page, or the wizard of its apiary. */
function editPath(e: QueueEntry): { to: string; state: HiveActionsState | HarvestWizardState } {
  if (e.kind === 'harvest.create') {
    const apiaryId = (e.group ?? '').slice('harvest:'.length);
    return { to: `/apiaries/${encodeURIComponent(apiaryId)}/harvests/new`, state: { from: e.id } };
  }
  return { to: `/hives/${encodeURIComponent(e.hiveId)}`, state: { editAction: e.id } };
}

/** A sale of the quick sale: lines and sum, never a customer, no hive. */
const ofSale = (e: QueueEntry) => e.kind === 'sale.create';

/** "2 Positionen, 13,00 €" of a waiting sale. */
function saleText(e: QueueEntry, t: TFunction, lang: string): string {
  const s = e.label.sale;
  return s ? t('queue.sale', { count: s.lines, total: formatMoney(s.totalCents, lang) }) : '';
}

/**
 * "Neu erfassen": the page where the input was made (the hive for its
 * plans), the batch inspection for its steps; a new inspection and a
 * planned one recorded offline open the form filled in with it
 * (InspectionCreatePage): saved, it is a new inspection with an ID of its
 * own, and the refused entry goes.
 */
function againPath(e: QueueEntry): { to: string; state?: InspectionCreateState } {
  if (e.kind === 'sale.create') return { to: '/sales' };
  const batch = e.group?.startsWith('batch:') ? e.group.slice('batch:'.length) : null;
  if (batch !== null) return { to: `/batch-inspections/${encodeURIComponent(batch)}/inspect` };
  if (e.kind === 'inspection.create' || e.kind === 'plan.record') {
    return { to: `/hives/${encodeURIComponent(e.hiveId)}/inspections/create`, state: { from: e.id } };
  }
  return { to: `/hives/${encodeURIComponent(e.hiveId)}` };
}

function Entry({ entry, online, onDiscard }: { entry: QueueEntry; online: boolean; onDiscard: () => void }) {
  const { t, i18n } = useTranslation();
  const navigate = useNavigate();
  const why = reason(entry);
  const changed = entry.state === 'conflict' && isEdit(entry) && entry.status === 409;
  const deleteChanged = entry.state === 'conflict' && entry.kind === 'inspection.delete' && entry.status === 409;
  const [busy, setBusy] = useState(false);
  const again = async () => {
    setBusy(true);
    try {
      await sendAgain(entry.id);
    } finally {
      setBusy(false);
    }
  };
  return (
    <li className="flex flex-col gap-2 px-4 py-3">
      <span className="text-title-medium">{kindText(entry, t)}</span>
      <dl className="text-body-medium grid grid-cols-[auto_1fr] gap-x-3 gap-y-1">
        {entry.label.batchName !== undefined && (
          <>
            <dt className="text-on-surface-variant">{t('queue.batch')}</dt>
            <dd className="min-w-0 break-words">{entry.label.batchName}</dd>
          </>
        )}
        {ofSale(entry) ? (
          <>
            <dt className="text-on-surface-variant">{t('queue.saleTerm')}</dt>
            <dd className="min-w-0 break-words">{saleText(entry, t, i18n.language)}</dd>
          </>
        ) : (
          <>
            {!ofBatch(entry) && !ofHarvest(entry) && (
              <>
                <dt className="text-on-surface-variant">{t('nav.hive')}</dt>
                <dd className="min-w-0 break-words">{entry.label.hiveName}</dd>
              </>
            )}
            <dt className="text-on-surface-variant">{t('nav.apiary')}</dt>
            <dd className="min-w-0 break-words">{entry.label.apiaryName}</dd>
          </>
        )}
        <dt className="text-on-surface-variant">{t('queue.createdAt')}</dt>
        <dd>{formatDateTime(entry.createdAt, i18n.language)}</dd>
        <dt className="text-on-surface-variant">{t('queue.state')}</dt>
        <dd>{t(`queue.stateName.${entry.state}`)}</dd>
        {why && (
          <>
            <dt className="text-on-surface-variant">{t('queue.reasonTitle')}</dt>
            <dd>
              {t(why)}
              {PLAN_CONFLICTS.has(why) && ` ${t('queue.reason.planNext')}`}
            </dd>
          </>
        )}
      </dl>
      <div className="flex flex-wrap gap-2">
        <Button type="button" variant="outline" onClick={() => void again()} disabled={!online || busy || entry.state === 'sending'}>
          {t('queue.sendNow')}
        </Button>
        {changed ? (
          <EditConflict entry={entry} online={online} />
        ) : deleteChanged ? (
          <DeleteConflict entry={entry} online={online} />
        ) : (
          <>
            {entry.state === 'conflict' && ofCreate(entry) && (
              <Button
                type="button"
                variant="outline"
                onClick={() => {
                  const { to, state } = editPath(entry);
                  void navigate(to, { state });
                }}
              >
                {t('queue.edit')}
              </Button>
            )}
            {/* A delete is not input to make again: it goes, or is discarded. */}
            {entry.state === 'conflict' && entry.kind !== 'inspection.delete' && !ofCreate(entry) && (
              <Button
                type="button"
                variant="outline"
                onClick={() => {
                  const { to, state } = againPath(entry);
                  void navigate(to, { state });
                }}
                disabled={!online}
              >
                {t('queue.again')}
              </Button>
            )}
            <Button type="button" variant="ghost" onClick={onDiscard} disabled={entry.state === 'sending'}>
              {t('queue.discard')}
            </Button>
          </>
        )}
      </div>
    </li>
  );
}

/**
 * The two ways out of an edit refused because the inspection changed
 * meanwhile. "Meine Änderung anwenden" needs the network: it reads the
 * inspection as it is now and asks before it overwrites anything.
 */
function EditConflict({ entry, online }: { entry: QueueEntry; online: boolean }) {
  const { t } = useTranslation();
  const take = useTakeServer();
  const [loading, setLoading] = useState(false);
  const [failed, setFailed] = useState(false);
  const [diff, setDiff] = useState<{ fields: EditField[]; updatedAt: string } | null>(null);
  const [sending, setSending] = useState(false);
  const load = async () => {
    setLoading(true);
    setFailed(false);
    try {
      const current = await api.inspection(inspectionOf(entry.path), boundAccount() ?? undefined);
      setDiff({ fields: changedFields(entry.body, current), updatedAt: current.updatedAt ?? '' });
    } catch {
      setFailed(true);
    } finally {
      setLoading(false);
    }
  };
  const fields = diff?.fields.map((f) => t(`queue.field.${f}`)).join(', ') ?? '';
  return (
    <>
      <Button type="button" variant="outline" onClick={() => take.mutate(entry)} disabled={take.isPending}>
        {t('queue.takeServer')}
      </Button>
      <Button type="button" variant="outline" onClick={() => void load()} disabled={!online || loading}>
        {t('queue.applyMine')}
      </Button>
      <p role="status" className="text-body-medium text-on-surface-variant w-full empty:hidden">
        {loading ? t('queue.loadingCurrent') : ''}
      </p>
      {failed && (
        <p role="alert" className="text-body-medium text-error w-full">
          {t('queue.loadFailed')}
        </p>
      )}
      <ConfirmDialog
        open={diff !== null}
        title={t('queue.applyTitle')}
        text={diff && diff.fields.length > 0 ? t('queue.applyText', { fields }) : t('queue.applyNone')}
        confirm={t('queue.apply')}
        busy={sending}
        onCancel={() => setDiff(null)}
        onConfirm={() => {
          if (!diff) return;
          setSending(true);
          void sendOver(entry.id, diff.updatedAt).finally(() => {
            setSending(false);
            setDiff(null);
          });
        }}
      />
    </>
  );
}

/**
 * The two ways out of a delete refused because the inspection changed
 * meanwhile. "Trotzdem löschen" needs the network: it reads the inspection
 * as it is now and asks before it deletes that; one with a treatment is
 * deleted on its page only, where the medicine record is in view.
 */
function DeleteConflict({ entry, online }: { entry: QueueEntry; online: boolean }) {
  const { t } = useTranslation();
  const take = useTakeServer();
  const [loading, setLoading] = useState(false);
  const [failed, setFailed] = useState(false);
  const [current, setCurrent] = useState<{ updatedAt: string; treatment: boolean } | null>(null);
  const [sending, setSending] = useState(false);
  const id = inspectionOf(entry.path);
  const load = async () => {
    setLoading(true);
    setFailed(false);
    setCurrent(null);
    try {
      const ins = await api.inspection(id, boundAccount() ?? undefined);
      setCurrent({ updatedAt: ins.updatedAt ?? '', treatment: ins.actions.some((a) => a.type === 'TREATMENT') });
    } catch {
      setFailed(true);
    } finally {
      setLoading(false);
    }
  };
  return (
    <>
      <Button type="button" variant="outline" onClick={() => take.mutate(entry)} disabled={take.isPending}>
        {t('queue.takeServer')}
      </Button>
      <Button type="button" variant="outline" onClick={() => void load()} disabled={!online || loading}>
        {t('queue.deleteAnyway')}
      </Button>
      <p role="status" className="text-body-medium text-on-surface-variant w-full empty:hidden">
        {loading ? t('queue.loadingCurrent') : ''}
      </p>
      {failed && (
        <p role="alert" className="text-body-medium text-error w-full">
          {t('queue.loadFailed')}
        </p>
      )}
      {current?.treatment && (
        <p className="text-body-medium w-full">
          {t('queue.deleteTreatment')}{' '}
          <Link to={`/inspections/${encodeURIComponent(id)}`} className="text-primary inline-flex min-h-12 items-center underline underline-offset-4">
            {t('queue.toInspection')}
          </Link>
        </p>
      )}
      <ConfirmDialog
        open={current !== null && !current.treatment}
        title={t('queue.deleteAnywayTitle')}
        text={t('queue.deleteAnywayText')}
        confirm={t('action.delete')}
        busy={sending}
        onCancel={() => setCurrent(null)}
        onConfirm={() => {
          if (!current) return;
          setSending(true);
          void sendOver(entry.id, current.updatedAt).finally(() => {
            setSending(false);
            setCurrent(null);
          });
        }}
      />
    </>
  );
}

export function QueuePage() {
  const { t, i18n } = useTranslation();
  const rights = useMe().data?.rights ?? [];
  const { entries, paused, wrongAccount, available } = useQueue();
  const online = useOnline();
  const qc = useQueryClient();
  const [chosen, setChosen] = useState<QueueEntry | null>(null);
  // After a 412 nothing of the entries shows, not even in the closed dialog.
  const discarding = wrongAccount ? null : chosen;
  // Discarding a create drops the later steps of its batch inspection too.
  const more = discarding?.kind === 'batch.create' ? entries.filter((e) => e.id !== discarding.id && groupOf(e) === groupOf(discarding)).length : 0;
  const discardName = discarding
    ? ofSale(discarding)
      ? saleText(discarding, t, i18n.language)
      : ofBatch(discarding)
        ? (discarding.label.batchName ?? '')
        : ofHarvest(discarding)
          ? discarding.label.apiaryName
          : discarding.label.hiveName
    : '';
  // A person who only sells comes from the quick sale.
  const home = salesOnly(rights) ? { label: t('nav.sales'), to: '/sales' } : { label: t('nav.apiaries'), to: '/apiaries' };
  return (
    <>
      <PageHeader title={t('queue.title')} crumbs={[home, { label: t('queue.title') }]} />
      <p className="text-body-medium text-on-surface-variant">{t('queue.hint')}</p>
      {!online && <p className="text-body-medium text-on-surface-variant">{t('queue.offline')}</p>}
      {paused && <p className="text-body-medium text-on-surface-variant">{t(wrongAccount ? 'queue.wrongAccount' : 'queue.paused')}</p>}
      {wrongAccount ? (
        <p className="text-body-large text-on-surface-variant">{t('queue.wrongAccountCount', { count: entries.length })}</p>
      ) : available === false ? (
        <p className="text-body-large text-on-surface-variant">{t('queue.unavailable')}</p>
      ) : entries.length === 0 ? (
        <p className="text-body-large text-on-surface-variant">{t('queue.empty')}</p>
      ) : (
        <ul className="divide-outline-variant bg-surface-container-low flex flex-col divide-y rounded-large" aria-label={t('queue.title')}>
          {entries.map((e) => (
            <Entry key={e.id} entry={e} online={online} onDiscard={() => setChosen(e)} />
          ))}
        </ul>
      )}
      <ConfirmDialog
        open={!!discarding}
        title={t('queue.discardTitle')}
        text={
          discarding
            ? more > 0
              ? t('queue.discardGroupText', { kind: kindText(discarding, t), name: discardName, count: more })
              : t('queue.discardText', { kind: kindText(discarding, t), name: discardName })
            : ''
        }
        confirm={t('queue.discard')}
        offlineOk
        onCancel={() => setChosen(null)}
        onConfirm={() => {
          const e = discarding;
          setChosen(null);
          if (!e) return;
          void discard(e.id).then(() => {
            // The batch on the device changed: its pages load it anew.
            if (batchOf(e) !== null || e.group !== undefined) {
              void qc.invalidateQueries({ queryKey: keys.batches });
              void qc.invalidateQueries({ queryKey: keys.batchCurrents });
            }
          });
        }}
      />
    </>
  );
}
