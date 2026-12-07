import { useCallback, useEffect, useId, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { DatabaseBackup } from 'lucide-react';
import { Button } from '@vereinos/ui/components/button';
import { cn } from '@vereinos/ui/lib/utils';
import { backupAllModules, getJobs, JOB_POLL_MS, type ModuleJob } from '@/lib/modules';
import { ModuleActionDialog, useManageErrorText } from './module-dialogs';
import { JobBar, JobOutcome } from './module-job-bar';
import { wrapButtonClass } from './wrap-button';

/**
 * "Back up all modules" on the page Backup, for an account with
 * core.modules.manage: a question first (what members notice), then the
 * passkey. Locked with a sentence on a phone, while any job of the module
 * management runs and while it cannot be reached. A job started here shows
 * its bar and then its outcome; onDone reads the backup report again.
 */
export function BackupAllModules({
  blocked,
  withReauth,
  onDone,
  refreshKey,
}: {
  /** On a phone: changing waits for a computer. */
  blocked: boolean;
  withReauth: <T>(action: () => Promise<T>) => Promise<T>;
  onDone: () => void;
  /** Changes with each fresh report of the page: the jobs are read again, so a failed first read does not lock for good. */
  refreshKey?: unknown;
}) {
  const { t } = useTranslation();
  const titleId = useId();
  const reasonId = useId();
  const errorText = useManageErrorText();
  // unknown: not asked yet; off: the jobs could not be read.
  const [jobs, setJobs] = useState<'unknown' | 'off' | 'idle' | ModuleJob>('unknown');
  const [own, setOwn] = useState<string | null>(null);
  const [outcome, setOutcome] = useState<ModuleJob | null>(null);
  const [asking, setAsking] = useState(false);
  const [error, setError] = useState('');
  // The poll should not start anew with each render of the page.
  const done = useRef(onDone);
  done.current = onDone;
  const ownRef = useRef(own);
  ownRef.current = own;

  const look = useCallback(async (signal?: AbortSignal) => {
    try {
      const list = await getJobs(signal);
      if (signal?.aborted) return;
      const running = list.find((j) => j.state === 'running');
      setJobs(running ?? 'idle');
      return list;
    } catch {
      if (!signal?.aborted) setJobs((prev) => (prev === 'unknown' ? 'off' : prev));
      return undefined;
    }
  }, []);

  useEffect(() => {
    const controller = new AbortController();
    void look(controller.signal);
    return () => controller.abort();
  }, [look, refreshKey]);

  const runningID = typeof jobs === 'object' ? jobs.id : null;
  useEffect(() => {
    if (!runningID) return;
    const controller = new AbortController();
    const timer = setInterval(() => {
      void look(controller.signal).then((list) => {
        const job = list?.find((j) => j.id === runningID);
        if (!list || job?.state === 'running') return;
        if (ownRef.current === runningID) {
          if (job) setOutcome(job);
          setOwn(null);
          done.current();
        }
      });
    }, JOB_POLL_MS);
    return () => {
      clearInterval(timer);
      controller.abort();
    };
  }, [runningID, look]);

  const reason = blocked ? 'phone' : jobs === 'off' ? 'off' : typeof jobs === 'object' ? 'job' : jobs === 'unknown' ? 'checking' : null;
  const locked = reason !== null;

  async function confirm() {
    try {
      const job = await withReauth(backupAllModules);
      setOwn(job.id);
      setOutcome(null);
      setJobs(job);
    } catch (err) {
      const text = errorText(err);
      // A cancelled confirmation keeps the question open.
      if (!text) return;
      setError(text);
    }
    setAsking(false);
  }

  return (
    <section aria-labelledby={titleId} className="flex flex-col items-start gap-3" data-backup-all-section="">
      <h2 id={titleId} className="text-title-large">
        {t('backup.modules.title')}
      </h2>
      <p className="text-body-medium text-on-surface-variant">{t('backup.modules.text')}</p>
      {typeof jobs === 'object' && own === jobs.id && <JobBar job={jobs} name="" />}
      <div aria-live="polite" aria-atomic="true" className="self-stretch empty:hidden">
        {outcome && <JobOutcome job={outcome} name="" onDismiss={() => setOutcome(null)} />}
      </div>
      <Button
        variant="outline"
        className={cn(wrapButtonClass, locked && 'opacity-38')}
        aria-disabled={locked || undefined}
        aria-describedby={locked ? reasonId : undefined}
        onClick={() => {
          if (locked) return;
          setError('');
          setAsking(true);
        }}
        data-backup-all=""
      >
        <DatabaseBackup aria-hidden="true" />
        {t('modules.actions.backupAll')}
      </Button>
      {reason && reason !== 'checking' && (
        <p id={reasonId} className="text-body-medium text-on-surface-variant" data-locked={reason}>
          {t(`backup.modules.locked.${reason}`)}
        </p>
      )}
      <div aria-live="assertive" aria-atomic="true" className="text-body-medium text-error empty:hidden" data-action-error="all">
        {error}
      </div>
      <ModuleActionDialog question={asking ? { kind: 'backupAll' } : null} onClose={() => setAsking(false)} onConfirm={confirm} />
    </section>
  );
}
