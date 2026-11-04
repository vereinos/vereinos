import { useState } from 'react';
import { Link } from 'react-router';
import { useTranslation } from 'react-i18next';
import { RotateCw } from 'lucide-react';
import { Button } from '@vereinos/ui/components/button';
import { cn } from '@vereinos/ui/lib/utils';
import { Forbidden } from '@/components/forbidden';
import { PageHeading } from '@/components/page-heading';
import { wrapButtonClass } from '@/components/wrap-button';
import { ApiError } from '@/lib/auth';
import {
  getErasures,
  HISTORY_PAGE,
  retainedIds,
  retryErasures,
  type HistoryEntry,
  type OpenErasure,
  type OpenPart,
} from '@/lib/erasures';
import { MODULES_PATH } from '@/lib/modules';
import { useApiError } from '@/lib/use-api-error';
import { LoadError, useLoad } from './admin-inbox';

/** Actions of the history the page has words for; others show their id. */
const ACTIONS = ['erasure.start', 'erasure.part', 'erasure.done', 'erasure.retry', 'erasure.replay_queued'];
const REASONS = ['admin', 'member_erased', 'retention', 'request', 'restore'];
const ERRORS = ['unreachable', 'timeout', 'status_4xx', 'status_5xx', 'invalid_response', 'checkpoint_busy'];

/**
 * The erasure protocol (/verwaltung/loeschungen): the open erasures with
 * the state of each part, "Retry now", and the history from the audit log
 * with the ids of what modules keep by law. Only ids, never names.
 */
export function AdminErasuresPage() {
  const { t, i18n } = useTranslation();
  const handleError = useApiError();
  const [protocol, reload] = useLoad((signal) => getErasures(undefined, signal), []);
  const [older, setOlder] = useState<HistoryEntry[]>([]);
  const [more, setMore] = useState<'idle' | 'busy' | 'error' | 'done'>('idle');
  const [busy, setBusy] = useState(false);
  const [status, setStatus] = useState('');
  const [error, setError] = useState('');

  if (protocol.state === 'forbidden') return <Forbidden />;
  const time = new Intl.DateTimeFormat(i18n.language, { dateStyle: 'medium', timeStyle: 'short' });

  async function retry() {
    if (busy) return;
    setBusy(true);
    setStatus('');
    setError('');
    try {
      const parts = await retryErasures();
      setStatus(t('erasures.retry.done', { count: parts }));
      setOlder([]);
      setMore('idle');
      reload();
    } catch (err) {
      if (err instanceof ApiError && err.status === 429) setError(t('erasures.retry.tooSoon'));
      else {
        handleError(err);
        setError(t(err instanceof ApiError && err.status === 403 ? 'erasures.error.forbidden' : 'erasures.error.generic'));
      }
    } finally {
      setBusy(false);
    }
  }

  const history = protocol.state === 'ready' ? [...protocol.value.history, ...older] : [];

  async function loadOlder() {
    const last = history.at(-1);
    if (!last || more === 'busy') return;
    setMore('busy');
    try {
      const page = await getErasures(last.seq);
      setOlder((o) => [...o, ...page.history]);
      setMore(page.history.length < HISTORY_PAGE ? 'done' : 'idle');
    } catch (err) {
      handleError(err);
      setMore('error');
    }
  }

  return (
    <div className="flex max-w-3xl flex-col gap-6">
      <header className="flex flex-col gap-2">
        <PageHeading>{t('erasures.title')}</PageHeading>
        <p className="text-body-large text-on-surface-variant">{t('erasures.intro')}</p>
      </header>

      <div className="flex flex-col items-start gap-2">
        <Button className={wrapButtonClass} aria-disabled={busy || undefined} onClick={() => void retry()}>
          <RotateCw aria-hidden="true" />
          {t('erasures.retry.button')}
        </Button>
        <p className="text-body-medium text-on-surface-variant">{t('erasures.retry.hint')}</p>
        <div aria-live="polite" aria-atomic="true" className="text-body-medium empty:hidden">
          {status}
        </div>
        <div aria-live="assertive" aria-atomic="true" className="text-body-medium text-error empty:hidden">
          {error}
        </div>
      </div>

      {protocol.state === 'loading' && (
        <p role="status" className="text-body-large">
          {t('erasures.loading')}
        </p>
      )}
      {protocol.state === 'error' && <LoadError text={t('erasures.loadError')} onRetry={reload} />}

      {protocol.state === 'ready' && (
        <>
          <section aria-labelledby="erasures-open" className="flex flex-col gap-3">
            <h2 id="erasures-open" className="text-title-large">
              {t('erasures.open.title', { count: protocol.value.openTotal })}
            </h2>
            {protocol.value.open.length === 0 ? (
              <p className="text-body-large text-on-surface-variant">{t('erasures.open.none')}</p>
            ) : (
              <>
                {protocol.value.openTotal > protocol.value.open.length && (
                  <p className="text-body-medium text-on-surface-variant">
                    {t('erasures.open.oldest', { shown: protocol.value.open.length, count: protocol.value.openTotal })}
                  </p>
                )}
                {protocol.value.open.some((o) => o.parts.some((p) => p.state === 'waiting')) && (
                  <p className="text-body-medium">
                    {t('erasures.open.waitingHint')}{' '}
                    <Link to={MODULES_PATH} className="text-primary underline">
                      {t('erasures.open.toModules')}
                    </Link>
                  </p>
                )}
                <ul className="flex flex-col gap-2">
                  {protocol.value.open.map((o) => (
                    <li key={o.id}>
                      <OpenCard erasure={o} format={(d) => time.format(d)} />
                    </li>
                  ))}
                </ul>
              </>
            )}
          </section>

          <section aria-labelledby="erasures-history" className="flex flex-col gap-3">
            <h2 id="erasures-history" className="text-title-large">
              {t('erasures.history.title')}
            </h2>
            {history.length === 0 ? (
              <p className="text-body-large text-on-surface-variant">{t('erasures.history.none')}</p>
            ) : (
              <ul className="flex flex-col gap-2">
                {history.map((h) => (
                  <li key={h.seq}>
                    <HistoryCard entry={h} format={(d) => time.format(d)} />
                  </li>
                ))}
              </ul>
            )}
            {more !== 'done' && (older.length > 0 || protocol.value.history.length === HISTORY_PAGE) && (
              <Button variant="outline" className={cn('self-start', wrapButtonClass)} aria-disabled={more === 'busy' || undefined} onClick={() => void loadOlder()}>
                {t('erasures.history.older')}
              </Button>
            )}
            {more === 'error' && (
              <p role="alert" className="text-body-medium text-error">
                {t('erasures.history.olderError')}
              </p>
            )}
          </section>
        </>
      )}
    </div>
  );
}

function useLabels() {
  const { t } = useTranslation();
  return {
    target: (type: string, id: string) =>
      type === 'account' || type === 'member' ? t(`erasures.target.${type}`, { id }) : `${type}/${id}`,
    reason: (r: string) => (REASONS.includes(r) ? t(`erasures.reason.${r}`) : r),
    part: (p: string) => (p === 'core' ? t('erasures.part.core') : p),
    error: (e: string) => (ERRORS.includes(e) ? t(`erasures.errorClass.${e}`) : e),
  };
}

function OpenCard({ erasure: o, format }: { erasure: OpenErasure; format: (d: Date) => string }) {
  const { t } = useTranslation();
  const label = useLabels();
  return (
    <article data-erasure={o.id} className="flex flex-col gap-2 rounded-medium bg-surface-container p-4">
      <h3 className="text-title-medium wrap-anywhere">{label.target(o.targetType, o.targetId)}</h3>
      <p className="text-body-medium text-on-surface-variant">
        {t('erasures.open.since', { reason: label.reason(o.reason), time: format(o.createdAt) })}
      </p>
      <ul className="flex flex-col gap-1 text-body-medium">
        {o.parts.map((p) => (
          <li key={p.part} data-part={p.part} data-state={p.state} className="wrap-anywhere">
            <span className="font-medium">{label.part(p.part)}</span>: <PartText part={p} format={format} />
          </li>
        ))}
      </ul>
    </article>
  );
}

function PartText({ part: p, format }: { part: OpenPart; format: (d: Date) => string }) {
  const { t } = useTranslation();
  const label = useLabels();
  if (p.state === 'waiting') return <>{t('erasures.state.waiting')}</>;
  if (p.state === 'failing') {
    return (
      <>
        {t('erasures.state.failing', {
          error: label.error(p.lastError ?? ''),
          count: p.attempts,
          time: format(p.nextAttemptAt),
        })}
      </>
    );
  }
  return <>{t('erasures.state.due')}</>;
}

function HistoryCard({ entry: h, format }: { entry: HistoryEntry; format: (d: Date) => string }) {
  const { t } = useTranslation();
  const label = useLabels();
  const d = h.details;
  let text: string;
  switch (h.action) {
    case 'erasure.start':
      text = t('erasures.history.start', { reason: label.reason(d.reason ?? ''), count: Number(d.modules ?? 0) });
      break;
    case 'erasure.part':
      text =
        d.result === 'failed'
          ? t('erasures.history.partFailed', { part: label.part(d.part ?? ''), error: label.error(d.error ?? '') })
          : d.result === 'removed'
            ? t('erasures.history.partRemoved', { part: label.part(d.part ?? '') })
            : t('erasures.history.partErased', { part: label.part(d.part ?? '') });
      break;
    case 'erasure.retry':
      text = t('erasures.history.retry', { count: Number(d.parts ?? 0) });
      break;
    case 'erasure.replay_queued':
      text = t('erasures.history.replay', { count: Number(d.count ?? 0) });
      break;
    case 'erasure.done':
      text = t('erasures.history.done');
      break;
    default:
      text = h.action;
  }
  const retained = h.action === 'erasure.part' ? retainedIds(d) : [];
  const more = Number(d.retained_more ?? 0);
  return (
    <article data-history={h.action} className="flex flex-col gap-1 rounded-medium bg-surface-container p-4">
      <p className="text-label-large text-on-surface-variant">
        <time dateTime={h.at.toISOString()}>{format(h.at)}</time>
        {h.target && h.action !== 'erasure.replay_queued' && <> · {label.target(h.target.type, h.target.id)}</>}
      </p>
      <p className="text-body-large wrap-anywhere">{ACTIONS.includes(h.action) ? text : h.action}</p>
      {retained.length > 0 && (
        <p className="text-body-medium wrap-anywhere" data-retained="">
          {t('erasures.history.retained', { ids: retained.join(', ') })}
          {more > 0 && <> {t('erasures.history.retainedMore', { count: more })}</>}
        </p>
      )}
    </article>
  );
}
