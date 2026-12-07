import { useEffect, useState, type Ref } from 'react';
import { useTranslation } from 'react-i18next';
import { CircleCheck, Hourglass, TriangleAlert, X } from 'lucide-react';
import { Button } from '@vereinos/ui/components/button';
import { cn } from '@vereinos/ui/lib/utils';
import { helpHref } from '@/lib/help';
import type { ModuleJob, ModuleSetup } from '@/lib/modules';
import { HelpLink } from './help-link';
import { SetupNowLink } from './module-dialogs';
import { ServerDetails } from './module-server-details';

/**
 * m:ss since iso, never below zero (the server clock may run ahead); null
 * from an hour on, where only "over an hour" is said.
 */
export function elapsed(iso: string, now: number): string | null {
  const start = Date.parse(iso);
  const s = Number.isNaN(start) ? 0 : Math.max(0, Math.floor((now - start) / 1000));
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
 * The calm bar of a running job above the tabs: what happens, since when,
 * and for adding and updating how long it usually takes. The time is not
 * announced; the outcome is.
 */
export function JobBar({ job, name, ref }: { job: ModuleJob; name: string; ref?: Ref<HTMLElement> }) {
  const { t } = useTranslation();
  const now = useNow();
  const text = useJobText()(job, name);
  const since = elapsed(job.startedAt, now);
  const long = job.action === 'install' || job.action === 'update';
  return (
    <section
      ref={ref}
      tabIndex={-1}
      aria-label={text}
      className="flex items-start gap-3 rounded-medium bg-surface-container-high px-4 py-3 text-on-surface focus:outline-hidden focus-visible:outline-3 focus-visible:outline-solid focus-visible:outline-ring"
      data-job={job.state}
    >
      <Hourglass aria-hidden="true" className="mt-0.5 size-5 shrink-0 text-primary motion-safe:animate-pulse" />
      <div className="flex min-w-0 flex-col gap-1">
        <p className="text-body-large wrap-anywhere">
          {text}
          <span className="text-on-surface-variant" data-elapsed="">
            {' · '}
            {since === null ? t('modules.job.sinceHour') : t('modules.job.since', { time: since })}
          </span>
          {long && <span className="text-on-surface-variant">{` · ${t('modules.job.usually')}`}</span>}
        </p>
        <p className="text-body-medium text-on-surface-variant">{t('modules.job.hint')}</p>
      </div>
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
};

/**
 * How a job ended, in everyday words; for a failure with icon, the reason
 * and, where it is technical, the part for the person who runs the server.
 */
export function JobOutcome({
  job,
  name,
  setup,
  onDismiss,
}: {
  job: ModuleJob;
  name: string;
  /** The setup wizard of the module, as the list read after the job. */
  setup?: ModuleSetup;
  onDismiss: () => void;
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
        {failed && <ServerDetails code={code} />}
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
      </div>
      <Button variant="ghost" size="icon" aria-label={t('modules.job.dismiss')} onClick={onDismiss}>
        <X aria-hidden="true" />
      </Button>
    </section>
  );
}
