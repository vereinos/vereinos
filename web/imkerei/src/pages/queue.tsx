// The page of the offline queue (2g-i): what waits on this device, what is
// being sent and what the module refused. Names and times only, never an
// ID of a command or record.
import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { useNavigate } from 'react-router';
import { Button } from '@vereinos/ui/components/button';
import { ConfirmDialog } from '@/components/confirm-dialog';
import { PageHeader } from '@/components/page';
import { formatDateTime } from '@/lib/format';
import { useOnline } from '@/lib/online';
import { type QueueEntry, useQueue } from '@/lib/queue';
import { discard, sendAgain } from '@/lib/sync';

const REASONS = [400, 403, 404, 409, 413];

function reason(e: QueueEntry): string | null {
  if (e.state === 'conflict') return `queue.reason.${REASONS.includes(e.status ?? 0) ? e.status : 'other'}`;
  if (e.attempts > 0) return 'queue.reason.retry';
  return null;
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
        <dt className="text-on-surface-variant">{t('nav.hive')}</dt>
        <dd className="min-w-0 break-words">{entry.label.hiveName}</dd>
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
          <Button type="button" variant="outline" onClick={() => navigate(`/hives/${encodeURIComponent(entry.hiveId)}`)} disabled={!online}>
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
  const [discarding, setDiscarding] = useState<QueueEntry | null>(null);
  return (
    <>
      <PageHeader title={t('queue.title')} crumbs={[{ label: t('nav.apiaries'), to: '/apiaries' }, { label: t('queue.title') }]} />
      <p className="text-body-medium text-on-surface-variant">{t('queue.hint')}</p>
      {!online && <p className="text-body-medium text-on-surface-variant">{t('queue.offline')}</p>}
      {paused && <p className="text-body-medium text-on-surface-variant">{t(wrongAccount ? 'queue.wrongAccount' : 'queue.paused')}</p>}
      {available === false ? (
        <p className="text-body-large text-on-surface-variant">{t('queue.unavailable')}</p>
      ) : entries.length === 0 ? (
        <p className="text-body-large text-on-surface-variant">{t('queue.empty')}</p>
      ) : (
        <ul className="divide-outline-variant bg-surface-container-low flex flex-col divide-y rounded-large" aria-label={t('queue.title')}>
          {entries.map((e) => (
            <Entry key={e.id} entry={e} online={online} onDiscard={() => setDiscarding(e)} />
          ))}
        </ul>
      )}
      <ConfirmDialog
        open={!!discarding}
        title={t('queue.discardTitle')}
        text={discarding ? t('queue.discardText', { kind: t(`queue.kind.${discarding.kind}`), name: discarding.label.hiveName }) : ''}
        confirm={t('queue.discard')}
        offlineOk
        onCancel={() => setDiscarding(null)}
        onConfirm={() => {
          const e = discarding;
          setDiscarding(null);
          if (e) void discard(e.id);
        }}
      />
    </>
  );
}
