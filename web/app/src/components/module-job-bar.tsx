import { useEffect, useState, type Ref } from 'react';
import { useTranslation } from 'react-i18next';
import { CircleCheck, Hourglass, TriangleAlert, X } from 'lucide-react';
import { Button } from '@vereinos/ui/components/button';
import { cn } from '@vereinos/ui/lib/utils';
import { helpHref } from '@/lib/help';
import { JOB_SLOW_MS, type ModuleJob, type ModuleSetup } from '@/lib/modules';
import { HelpLink } from './help-link';
import { Hint } from './hint';
import { SetupNowLink } from './module-dialogs';
import { ServerDetails } from './module-server-details';
import { wrapButtonClass } from './wrap-button';

/** Milliseconds since iso, never below zero (the server clock may run ahead); 0 without a readable start. */
export function elapsedMs(iso: string, now: number): number {
  const start = Date.parse(iso);
  return Number.isNaN(start) ? 0 : Math.max(0, now - start);
}

/** m:ss since iso; null from an hour on, where only "over n hours" is said. */
export function elapsed(iso: string, now: number): string | null {
  const s = Math.floor(elapsedMs(iso, now) / 1000);
  if (s >= 3600) return null;
  return `${Math.floor(s / 60)}:${String(s % 60).padStart(2, '0')}`;
}

/** The current time, read again every second. */
function useNow(): number {
  const [now, setNow] = useState(() => Date.now());
  useEffect(() => {
    const timer = setInterval(() => setNow(Date.now()), 1000);
    return () => clearInterval(timer);
  }, []);
  return now;
}

/** What a running job does, as a sentence with the name of its module. */
export function useJobText(): (job: ModuleJob, name: string) => string {
  const { t } = useTranslation();
  return (job, name) => t(`modules.job.${job.all ? 'backupAll' : job.action}`, { name });
}

/**
 * The progress of a running job: what happens, since when, for adding and
 * updating how long it usually takes, an indeterminate bar (the module
 * management reports no phases, so it never fills up) and after
 * JOB_SLOW_MS a calm hint with the help for the action. The time is not
 * announced; the outcome is.
 */
export function JobProgress({
  job,
  name,
  withText = true,
}: {
  job: ModuleJob;
  name: string;
  /** False where a heading above already says what happens (the assistant). */
  withText?: boolean;
}) {
  const { t } = useTranslation();
  const now = useNow();
  const text = useJobText()(job, name);
  const ms = elapsedMs(job.startedAt, now);
  const since = elapsed(job.startedAt, now);
  const long = job.action === 'install' || job.action === 'update' || job.action === 'rollback';
  return (
    <div className="flex min-w-0 grow flex-col gap-2" data-job-progress="">
      <p className={cn('wrap-anywhere', withText ? 'text-body-large' : 'text-body-medium')}>
        {withText && text}
        <span className="text-on-surface-variant" data-elapsed="">
          {withText && ' · '}
          {since === null
            ? t('modules.job.sinceHours', { count: Math.floor(ms / 3_600_000) })
            : t('modules.job.since', { time: since })}
        </span>
        {long && <span className="text-on-surface-variant">{` · ${t('modules.job.usually')}`}</span>}
      </p>
      <div
        role="progressbar"
        aria-label={text}
        className="h-1 w-full overflow-hidden rounded-full bg-surface-container-highest"
        data-job-bar=""
      >
        {/* A third of the track wandering; without motion the whole track tinted, so it reads as "busy", not as a share. */}
        <div
          className="h-full w-1/3 rounded-full bg-primary motion-safe:animate-indeterminate motion-reduce:w-full motion-reduce:bg-primary/38"
          data-job-bar-fill=""
        />
      </div>
      {long && ms >= JOB_SLOW_MS && (
        <div className="flex flex-col items-start gap-1" data-job-slow="">
          <p className="text-body-medium">{t('modules.job.slow')}</p>
          <HelpLink href={helpHref('module', SLOW_HELP[job.action] ?? 'installieren')}>
            {t('modules.job.slowHelp')}
          </HelpLink>
        </div>
      )}
      <p className="text-body-medium text-on-surface-variant">{t('modules.job.hint')}</p>
    </div>
  );
}

/** The section of the help for a job that takes long, by action. */
const SLOW_HELP: Partial<Record<ModuleJob['action'], string>> = { update: 'aktualisieren', rollback: 'vorige-version' };

/** The calm bar of a running job above the tabs. */
export function JobBar({ job, name, ref }: { job: ModuleJob; name: string; ref?: Ref<HTMLElement> }) {
  const text = useJobText()(job, name);
  return (
    <section
      ref={ref}
      tabIndex={-1}
      aria-label={text}
      className="flex items-start gap-3 rounded-medium bg-surface-container-high px-4 py-3 text-on-surface focus:outline-hidden focus-visible:outline-3 focus-visible:outline-solid focus-visible:outline-ring"
      data-job={job.state}
    >
      <Hourglass aria-hidden="true" className="mt-0.5 size-5 shrink-0 text-primary motion-safe:animate-pulse" />
      <JobProgress job={job} name={name} />
    </section>
  );
}

/** The line on the card of the module a job works on. */
export function CardJobLine({ job }: { job: ModuleJob }) {
  const { t } = useTranslation();
  return (
    <p className="flex items-center gap-2 text-body-medium text-on-surface-variant" data-card-job={job.action}>
      <Hourglass aria-hidden="true" className="size-4 shrink-0 motion-safe:animate-pulse" />
      {t(`modules.job.card.${job.all ? 'backup' : job.action}`)}
    </p>
  );
}

/** The text of a finished job by action, below modules.job. */
const DONE: Record<ModuleJob['action'], string> = {
  install: 'installed',
  remove: 'removed',
  start: 'started',
  stop: 'stopped',
  backup: 'backedUp',
  update: 'updated',
  rollback: 'rolledBack',
};

/** What this page knows of a rollback it started: where it goes, and whether data goes back too. */
export interface RollbackOutcome {
  version: string;
  withData: boolean;
}

/**
 * How a job ended, in everyday words; for a failure with icon, the reason
 * and, where it is technical, the part for the person who runs the server.
 */
export function JobOutcome({
  job,
  name,
  setup,
  onDismiss,
  onRetry,
  rollback,
}: {
  job: ModuleJob;
  name: string;
  /** The setup wizard of the module, as the list read after the job. */
  setup?: ModuleSetup;
  /** Without it there is no "Dismiss" (inside the assistant, which has its own buttons). */
  onDismiss?: () => void;
  /** "Try again" after a failure: opens the assistant for the same module once more. */
  onRetry?: () => void;
  /** For a rollback this page started; without it the success names no version. */
  rollback?: RollbackOutcome;
}) {
  const { t } = useTranslation();
  const failed = job.state === 'failed';
  let text: string;
  const key = job.all ? 'backupAll' : job.action;
  const code = job.code ?? 'failed';
  if (failed) {
    text = t(`modules.job.${key}Failed`, { name, reason: t(`modules.jobCodes.${code}`) });
  } else if (job.action === 'remove' && job.purge) {
    text = t('modules.job.removedData', { name });
  } else if (job.action === 'rollback') {
    text = rollback ? t('modules.job.rolledBackTo', { name, version: rollback.version }) : t('modules.job.rolledBack', { name });
    if (rollback?.withData) text += ` ${t('modules.job.erasedAgain')}`;
  } else {
    text = t(`modules.job.${DONE[job.action]}${job.all ? 'All' : ''}`, { name });
  }
  const Icon = failed ? TriangleAlert : CircleCheck;
  return (
    <section
      className={cn(
        'flex items-start gap-3 rounded-medium p-4',
        failed ? 'bg-error-container text-on-error-container' : 'bg-secondary-container text-on-secondary-container',
      )}
      data-outcome={job.state}
    >
      <Icon aria-hidden="true" className="mt-0.5 size-6 shrink-0" />
      <div className="flex min-w-0 grow flex-col items-start gap-2">
        <p className="text-body-large">{text}</p>
        {/* Going back is for the club to decide: its failure names no server commands, only the help. */}
        {failed && job.action !== 'rollback' && <ServerDetails code={code} />}
        {failed && job.action === 'rollback' && (
          <HelpLink href={helpHref('module', 'vorige-version')} className="text-on-error-container">
            {t('modules.rollback.help')}
          </HelpLink>
        )}
        {failed && (code === 'no_recipients' || code === 'recipients_unreadable') && (
          <HelpLink href={helpHref('backup', 'schluessel')} className="text-on-error-container">
            {t('modules.actions.keyHelp')}
          </HelpLink>
        )}
        {!failed && job.action === 'install' && <SetupNowLink name={name} setup={setup} />}
        {failed && code === 'publisher_differs' && (
          <HelpLink href={helpHref('module-anbieter', 'wechsel')} className="text-on-error-container">
            {t('modules.publisher.switchHelp')}
          </HelpLink>
        )}
        {failed && onRetry && (
          <Button variant="outline" className={cn(wrapButtonClass, 'border-on-error-container text-on-error-container')} onClick={onRetry} data-retry="">
            {t('modules.wizard.retry')}
          </Button>
        )}
      </div>
      {onDismiss && (
        <Hint name="modules.dismiss">
          <Button variant="ghost" size="icon" aria-label={t('modules.job.dismiss')} onClick={onDismiss}>
            <X aria-hidden="true" />
          </Button>
        </Hint>
      )}
    </section>
  );
}
