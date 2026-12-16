// The open batch inspections of an apiary, on its page: continue, start a
// draft or delete one. Only for those who may inspect there. Without
// network they come from the device and a draft starts there; deleting
// needs the network and an empty group in the queue.
import { useId, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Link, useNavigate } from 'react-router';
import { Alert, AlertDescription } from '@vereinos/ui/components/alert';
import { Badge } from '@vereinos/ui/components/badge';
import { Button } from '@vereinos/ui/components/button';
import { useBatches, useDeleteBatch, useSubmit } from '@/api/hooks';
import { ConfirmDialog } from '@/components/confirm-dialog';
import { useOfflineReason } from '@/components/offline-reason';
import { MutationError, statusOf } from '@/components/states';
import { batchOnly } from '@/lib/batch-local';
import { useOnline } from '@/lib/online';
import { batchGroup, groupOf, useQueue } from '@/lib/queue';
import { batchStartCommand } from '@/lib/save';
import type { Batch } from '@/types';

export const isOpen = (b: Batch) => b.status === 'DRAFT' || b.status === 'IN_PROGRESS';

export function BatchSection({ apiaryId, apiaryName }: { apiaryId: string; apiaryName: string }) {
  const { t } = useTranslation();
  const navigate = useNavigate();
  const offline = useOfflineReason({ queue: true });
  // Deleting has its own reason: it needs the network and no waiting step.
  const network = useOnline();
  const deleteId = useId();
  const { entries } = useQueue();
  const waiting = new Set(entries.map(groupOf));
  const batches = useBatches(apiaryId);
  const start = useSubmit();
  const remove = useDeleteBatch();
  const [deleting, setDeleting] = useState<Batch | null>(null);
  if (batches.isPending) {
    return (
      <p role="status" className="text-body-medium text-on-surface-variant">
        {t('batch.loading')}
      </p>
    );
  }
  // A failed load must not look like "nothing open": the keeper would miss a
  // batch inspection to continue.
  if (batches.isError) {
    return (
      <Alert role="alert" variant="destructive" className="flex-col">
        <AlertDescription>{t(statusOf(batches.error) === 0 ? 'batch.loadOffline' : 'batch.loadError')}</AlertDescription>
        <Button variant="outline" onClick={() => void batches.refetch()}>
          {t('action.retry')}
        </Button>
      </Alert>
    );
  }
  const open = batches.data.filter(isOpen);
  if (open.length === 0) return null;
  const anyWaiting = open.some((b) => waiting.has(batchGroup(b.id)));
  const deleteReason = !network ? 'batch.deleteOffline' : anyWaiting ? 'batch.deleteWaiting' : null;
  const deleteOff = (b: Batch) => !network || waiting.has(batchGroup(b.id));

  return (
    <section className="flex flex-col gap-3" aria-labelledby="batches-title">
      <h3 id="batches-title" className="text-title-medium">
        {t('batch.listTitle')}
      </h3>
      {offline.online ? (
        deleteReason && (
          <p id={deleteId} className="text-body-small text-on-surface-variant">
            {t(deleteReason)}
          </p>
        )
      ) : (
        offline.reason
      )}
      <MutationError error={start.error ?? remove.error} />
      <ul className="bg-surface-container-low divide-outline-variant flex flex-col divide-y rounded-large">
        {open.map((b) => (
          <li key={b.id} className="flex flex-wrap items-center justify-between gap-2 px-4 py-2">
            <div className="flex min-w-0 flex-col gap-1">
              <span className="text-title-medium break-words">{b.name}</span>
              <span className="text-body-medium text-on-surface-variant flex flex-wrap items-center gap-2">
                {t('batch.count', {
                  done: b.progress.completed,
                  total: b.progress.total,
                })}
                {b.status === 'DRAFT' && <Badge variant="outline">{t('batch.draft')}</Badge>}
              </span>
            </div>
            <div className="flex flex-wrap gap-2">
              {b.status === 'IN_PROGRESS' ? (
                <Button asChild>
                  <Link to={`/batch-inspections/${b.id}/inspect`} aria-label={t('batch.continueNamed', { name: b.name })}>
                    {t('batch.continue')}
                  </Link>
                </Button>
              ) : (
                <Button
                  type="button"
                  aria-label={t('batch.startNamed', { name: b.name })}
                  disabled={start.isPending || !offline.online}
                  aria-describedby={offline.describedBy}
                  onClick={() =>
                    start.send(
                      b.id,
                      b.id,
                      () => batchStartCommand(b.id),
                      { onSuccess: () => navigate(`/batch-inspections/${b.id}/inspect`) },
                      { hiveId: '', hiveName: '', apiaryName, batchName: b.name, base: batchOnly(b) },
                    )
                  }
                >
                  {t('batch.startDraft')}
                </Button>
              )}
              <Button
                type="button"
                variant="outline"
                aria-label={t('batch.deleteNamed', { name: b.name })}
                disabled={deleteOff(b)}
                aria-describedby={!offline.online ? offline.describedBy : deleteOff(b) ? deleteId : undefined}
                onClick={() => setDeleting(b)}
              >
                {t('action.delete')}
              </Button>
            </div>
          </li>
        ))}
      </ul>
      <ConfirmDialog
        open={deleting !== null}
        title={t('batch.deleteTitle', { name: deleting?.name ?? '' })}
        text={t('batch.deleteText')}
        confirm={t('action.delete')}
        busy={remove.isPending}
        onCancel={() => setDeleting(null)}
        onConfirm={() => deleting && remove.mutate(deleting.id, { onSettled: () => setDeleting(null) })}
      />
    </section>
  );
}
