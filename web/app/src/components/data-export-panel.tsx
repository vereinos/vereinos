import { useCallback, useEffect, useState, type MouseEvent } from 'react';
import { useTranslation } from 'react-i18next';
import { Download, FileArchive, Trash2 } from 'lucide-react';
import { Button, buttonVariants } from '@vereinos/ui/components/button';
import { cn } from '@vereinos/ui/lib/utils';
import { Hint } from '@/components/hint';
import { ReauthCancelled } from '@/components/reauth-dialog';
import { wrapButtonClass } from '@/components/wrap-button';
import { ApiError } from '@/lib/auth';
import {
  checkDownload,
  deleteExport,
  downloadUrl,
  exportBase,
  getExport,
  POLL_MS,
  startExport,
  type DataExport,
  type ExportTarget,
} from '@/lib/data-export';
import { goTo } from '@/lib/reload';
import { useApiError } from '@/lib/use-api-error';

type Load = { state: 'loading' } | { state: 'error' } | { state: 'ready'; job: DataExport | null };

type WithReauth = <T>(action: () => Promise<T>) => Promise<T>;

/**
 * Request, follow, download and delete the access report: of the own
 * account, or with target of a member or an account (core.privacy.manage).
 * The report of another person needs a fresh confirmation to start and download;
 * withReauth asks for it. While the core builds it, the panel asks every
 * POLL_MS.
 */
export function DataExportPanel({ target, withReauth }: { target?: ExportTarget; withReauth?: WithReauth }) {
  // The effects follow the path: callers pass a new object per render.
  const key = exportBase(target);
  const { t, i18n } = useTranslation();
  const handleError = useApiError();
  const [load, setLoad] = useState<Load>({ state: 'loading' });
  const [attempt, setAttempt] = useState(0);
  const [busy, setBusy] = useState(false);
  const [status, setStatus] = useState('');
  const [error, setError] = useState('');

  const failed = useCallback(
    (err: unknown) => {
      handleError(err);
      setLoad({ state: 'error' });
    },
    [handleError],
  );

  useEffect(() => {
    const controller = new AbortController();
    setLoad({ state: 'loading' });
    getExport(target, controller.signal).then(
      (job) => !controller.signal.aborted && setLoad({ state: 'ready', job }),
      (err: unknown) => !controller.signal.aborted && failed(err),
    );
    return () => controller.abort();
  }, [key, attempt, failed]);

  const job = load.state === 'ready' ? load.job : null;
  const pending = job?.status === 'queued' || job?.status === 'running';

  useEffect(() => {
    if (!pending) return;
    let controller: AbortController | undefined;
    const timer = setInterval(() => {
      controller?.abort();
      const c = new AbortController();
      controller = c;
      getExport(target, c.signal).then(
        (next) => {
          if (c.signal.aborted) return;
          setLoad({ state: 'ready', job: next });
          if (next?.status === 'ready') setStatus(t('dataExport.readyNotice'));
        },
        (err: unknown) => !c.signal.aborted && failed(err),
      );
    }, POLL_MS);
    return () => {
      clearInterval(timer);
      controller?.abort();
    };
  }, [pending, key, failed, t]);

  const time = (d: Date) => new Intl.DateTimeFormat(i18n.language, { dateStyle: 'medium', timeStyle: 'short' }).format(d);

  async function run(action: () => Promise<void>) {
    if (busy) return;
    setBusy(true);
    setStatus('');
    setError('');
    try {
      await action();
    } catch (err) {
      if (err instanceof ReauthCancelled) return;
      handleError(err);
      if (err instanceof ApiError && err.status === 409) {
        setError(t('dataExport.error.exists'));
        setAttempt((n) => n + 1);
      } else if (err instanceof ApiError && err.status === 503 && err.code === 'storage_full') {
        setError(t('dataExport.error.full'));
      } else if (err instanceof ApiError && err.status === 429) {
        setError(
          err.retryAfter
            ? t('dataExport.error.rateLimited', { time: time(new Date(Date.now() + err.retryAfter * 1000)) })
            : t('dataExport.error.rateLimitedLater'),
        );
      } else if (err instanceof ApiError && err.status === 403) {
        setError(t('dataExport.error.forbidden'));
      } else {
        setError(t('dataExport.error.generic'));
      }
    } finally {
      setBusy(false);
    }
  }

  const confirmed: WithReauth = withReauth ?? (<T,>(action: () => Promise<T>) => action());

  const request = () =>
    run(async () => {
      setLoad({ state: 'ready', job: await confirmed(() => startExport(target)) });
      setStatus(t('dataExport.started'));
    });

  // With withReauth the page confirms first, then lets the browser download.
  const download = (e: MouseEvent<HTMLAnchorElement>) => {
    if (!withReauth) return;
    e.preventDefault();
    void run(async () => {
      await withReauth(() => checkDownload(target));
      goTo(downloadUrl(target));
    });
  };

  const remove = () =>
    run(async () => {
      await deleteExport(target);
      setLoad({ state: 'ready', job: null });
      setStatus(t('dataExport.deleted'));
    });

  const problems = job?.status === 'ready' ? job.parts.filter((p) => p.status !== 'ok') : [];

  return (
    <div className="flex flex-col items-start gap-3" data-data-export="">
      {load.state === 'loading' && (
        <p role="status" className="text-body-medium">
          {t('dataExport.loading')}
        </p>
      )}

      {load.state === 'error' && (
        <div className="flex flex-col items-start gap-3">
          <p role="alert" className="text-body-medium">
            {t('dataExport.loadError')}
          </p>
          <Button variant="outline" onClick={() => setAttempt((n) => n + 1)}>
            {t('dataExport.retry')}
          </Button>
        </div>
      )}

      {load.state === 'ready' && job === null && (
        <Button className={wrapButtonClass} aria-disabled={busy || undefined} onClick={() => void request()}>
          <FileArchive aria-hidden="true" />
          {t('dataExport.request')}
        </Button>
      )}

      {job && pending && (
        <div className="flex w-full max-w-md flex-col gap-2">
          <p className="text-body-large">
            {job.status === 'queued'
              ? t('dataExport.queued')
              : t('dataExport.progress', { done: job.done, total: job.total })}
          </p>
          <progress
            className="h-2 w-full appearance-none overflow-hidden rounded-full bg-surface-container-highest [&::-moz-progress-bar]:bg-primary [&::-webkit-progress-bar]:bg-surface-container-highest [&::-webkit-progress-value]:bg-primary"
            max={job.total}
            value={job.status === 'queued' ? 0 : job.done}
            aria-label={t('dataExport.progressLabel')}
          />
          <p className="text-body-medium text-on-surface-variant">{t('dataExport.wait')}</p>
        </div>
      )}

      {job?.status === 'ready' && (
        <>
          {job.noAccount && <p className="text-body-medium text-on-surface-variant">{t('dataExport.noAccount')}</p>}
          {problems.length > 0 && (
            <div className="flex flex-col gap-1 rounded-medium bg-secondary-container p-3 text-on-secondary-container">
              <p className="text-body-medium">{t('dataExport.problems', { count: problems.length })}</p>
              <ul className="list-disc ps-5 text-body-medium">
                {problems.map((p) => (
                  <li key={`${p.module || 'core'}${p.member ? '/member' : ''}`} className="wrap-anywhere">
                    {p.module
                      ? t('dataExport.problem', {
                          module: p.member ? t('dataExport.memberPart', { module: p.module }) : p.module,
                          status: t(`dataExport.status.${p.status}`),
                        })
                      : t('dataExport.problem', {
                          module: t('dataExport.core'),
                          status: t([`dataExport.coreStatus.${p.status}`, `dataExport.status.${p.status}`]),
                        })}
                  </li>
                ))}
              </ul>
            </div>
          )}
          <div className="flex max-w-full flex-wrap gap-2">
            <a href={downloadUrl(target)} download onClick={download} className={cn(buttonVariants(), wrapButtonClass)}>
              <Download aria-hidden="true" />
              {job.expiresAt ? t('dataExport.download', { time: time(job.expiresAt) }) : t('dataExport.downloadNow')}
            </a>
            <Hint name="dataExport.delete">
              <Button variant="outline" className={wrapButtonClass} aria-disabled={busy || undefined} onClick={() => void remove()}>
                <Trash2 aria-hidden="true" />
                {t('dataExport.delete')}
              </Button>
            </Hint>
          </div>
          <p className="text-body-small text-on-surface-variant">{t('dataExport.readyHint')}</p>
        </>
      )}

      {job?.status === 'failed' && (
        <div className="flex flex-col items-start gap-3">
          <p role="alert" className="text-body-large">
            {t('dataExport.failed')}
          </p>
          <div className="flex max-w-full flex-wrap gap-2">
            <Button className={wrapButtonClass} aria-disabled={busy || undefined} onClick={() => void request()}>
              <FileArchive aria-hidden="true" />
              {t('dataExport.again')}
            </Button>
            <Button variant="ghost" className={wrapButtonClass} aria-disabled={busy || undefined} onClick={() => void remove()}>
              {t('dataExport.dismiss')}
            </Button>
          </div>
        </div>
      )}

      <div aria-live="polite" aria-atomic="true" className="text-body-medium empty:hidden">
        {status}
      </div>
      <div aria-live="assertive" aria-atomic="true" className="text-body-medium text-error empty:hidden">
        {error}
      </div>
    </div>
  );
}
