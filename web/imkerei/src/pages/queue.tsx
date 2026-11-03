// The page of the offline queue (2g-i): what waits on this device, what is
// being sent and what the module refused. Names and times only, never an
// ID of a command or record. The steps of a batch inspection name the
// batch; discarding its create drops all of them. After a 412 (the session
// is of another account) only their number shows, as on the page about
// entries of another account (components/foreign-entries.tsx).
import { useQueryClient } from '@tanstack/react-query';
import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { useNavigate } from 'react-router';
import { Button } from '@vereinos/ui/components/button';
import { keys } from '@/api/hooks';
import { ConfirmDialog } from '@/components/confirm-dialog';
import { PageHeader } from '@/components/page';
import { formatDateTime } from '@/lib/format';
import { useOnline } from '@/lib/online';
import { groupOf, type QueueEntry, useQueue } from '@/lib/queue';
import { batchOf } from '@/lib/save';
import { discard, sendAgain } from '@/lib/sync';

const REASONS = [400, 403, 404, 409, 413];

/** A move or cancel of a plan: 409 is the precondition ifOpen, 404 the inspection gone. */
const PLAN_REASONS: Record<number, string> = { 404: 'queue.reason.planGone', 409: 'queue.reason.planClosed' };

function reason(e: QueueEntry): string | null {
  if (e.state === 'conflict' && (e.kind === 'plan.reschedule' || e.kind === 'plan.cancel') && PLAN_REASONS[e.status ?? 0]) {
    return PLAN_REASONS[e.status!]!;
  }
  if (e.state === 'conflict') return `queue.reason.${REASONS.includes(e.status ?? 0) ? e.status : 'other'}`;
  if (e.attempts > 0) return 'queue.reason.retry';
  return null;
}

/** Create and start name the batch instead of a hive. */
const ofBatch = (e: QueueEntry) => e.kind === 'batch.create' || e.kind === 'batch.start';

/** "Neu erfassen": the page where the input was made (the hive for its plans), the batch inspection for its steps. */
function againPath(e: QueueEntry): string {
  const batch = e.group?.startsWith('batch:') ? e.group.slice('batch:'.length) : null;
  if (batch !== null) return `/batch-inspections/${encodeURIComponent(batch)}/inspect`;
  return `/hives/${encodeURIComponent(e.hiveId)}`;
}

function Entry({ entry, online, onDiscard }: { entry: QueueEntry; online: boolean; onDiscard: () => void }) {
  const { t, i18n } = useTranslation();
  const navigate = useNavigate();
  const why = reason(entry);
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
      <span className="text-title-medium">{t(`queue.kind.${entry.kind}`)}</span>
      <dl className="text-body-medium grid grid-cols-[auto_1fr] gap-x-3 gap-y-1">
        {entry.label.batchName !== undefined && (
          <>
            <dt className="text-on-surface-variant">{t('queue.batch')}</dt>
            <dd className="min-w-0 break-words">{entry.label.batchName}</dd>
          </>
        )}
        {!ofBatch(entry) && (
          <>
            <dt className="text-on-surface-variant">{t('nav.hive')}</dt>
            <dd className="min-w-0 break-words">{entry.label.hiveName}</dd>
          </>
        )}
        <dt className="text-on-surface-variant">{t('nav.apiary')}</dt>
        <dd className="min-w-0 break-words">{entry.label.apiaryName}</dd>
        <dt className="text-on-surface-variant">{t('queue.createdAt')}</dt>
        <dd>{formatDateTime(entry.createdAt, i18n.language)}</dd>
        <dt className="text-on-surface-variant">{t('queue.state')}</dt>
        <dd>{t(`queue.stateName.${entry.state}`)}</dd>
        {why && (
          <>
            <dt className="text-on-surface-variant">{t('queue.reasonTitle')}</dt>
            <dd>{t(why)}</dd>
          </>
        )}
      </dl>
      <div className="flex flex-wrap gap-2">
        <Button type="button" variant="outline" onClick={() => void again()} disabled={!online || busy || entry.state === 'sending'}>
          {t('queue.sendNow')}
        </Button>
        {entry.state === 'conflict' && (
          <Button type="button" variant="outline" onClick={() => navigate(againPath(entry))} disabled={!online}>
            {t('queue.again')}
          </Button>
        )}
        <Button type="button" variant="ghost" onClick={onDiscard} disabled={entry.state === 'sending'}>
          {t('queue.discard')}
        </Button>
      </div>
    </li>
  );
}

export function QueuePage() {
  const { t } = useTranslation();
  const { entries, paused, wrongAccount, available } = useQueue();
  const online = useOnline();
  const qc = useQueryClient();
  const [chosen, setChosen] = useState<QueueEntry | null>(null);
  // After a 412 nothing of the entries shows, not even in the closed dialog.
  const discarding = wrongAccount ? null : chosen;
  // Discarding a create drops the later steps of its batch inspection too.
  const more = discarding?.kind === 'batch.create' ? entries.filter((e) => e.id !== discarding.id && groupOf(e) === groupOf(discarding)).length : 0;
  const discardName = discarding ? (ofBatch(discarding) ? (discarding.label.batchName ?? '') : discarding.label.hiveName) : '';
  return (
    <>
      <PageHeader title={t('queue.title')} crumbs={[{ label: t('nav.apiaries'), to: '/apiaries' }, { label: t('queue.title') }]} />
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
              ? t('queue.discardGroupText', { kind: t(`queue.kind.${discarding.kind}`), name: discardName, count: more })
              : t('queue.discardText', { kind: t(`queue.kind.${discarding.kind}`), name: discardName })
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
