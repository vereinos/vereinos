import { useEffect, useId, useState } from 'react';
import { Link } from 'react-router';
import { useTranslation } from 'react-i18next';
import { Download, Info, RefreshCw, TriangleAlert } from 'lucide-react';
import { Button } from '@vereinos/ui/components/button';
import { cn } from '@vereinos/ui/lib/utils';
import { HelpLink } from '@/components/help-link';
import { Hint } from '@/components/hint';
import { wrapButtonClass } from '@/components/wrap-button';
import {
  CORE_STEPS,
  coreCodeKey,
  coreRollbackStep,
  coreStepName,
  coreTone,
  coreStepOf,
  downloadCoreLog,
  type CoreStatus,
  type CoreUpdate,
} from '@/lib/core-update';
import { ERASURES_PATH } from '@/lib/erasures';
import { helpHref } from '@/lib/help';
import { getModules, moduleName } from '@/lib/modules';

const boxClass = 'flex flex-col gap-2 rounded-large bg-surface-container-low p-4';
const hintsClass = 'flex list-disc flex-col gap-1 ps-6 text-body-medium';
const linkClass =
  'inline-flex min-h-12 items-center rounded-small underline underline-offset-4 focus-visible:outline-3 focus-visible:outline-solid focus-visible:outline-offset-2 focus-visible:outline-ring';

/**
 * The colours of a result card: an error for a rollback, a calmer
 * container for a refusal, after which nothing has changed.
 */
const TONES = {
  error: { card: 'bg-error-container text-on-error-container', text: 'text-on-error-container', border: 'border-on-error-container hover:bg-on-error-container/8' },
  calm: {
    card: 'bg-tertiary-container text-on-tertiary-container',
    text: 'text-on-tertiary-container',
    border: 'border-on-tertiary-container hover:bg-on-tertiary-container/8',
  },
} as const;

/**
 * The section "Core update" of a plan with the step core_update: from →
 * to, where the releases come from, the short downtime, the backup before
 * (a warning without a key for backups) and the automatic rollback. With
 * vos-upgrade on the server, onUpdate releases it; without, the section
 * says the server must be updated by hand. status null: not known.
 */
export function CoreUpdateSection({
  from,
  to,
  status,
  busy,
  onUpdate,
}: {
  from: string;
  to: string;
  status: CoreStatus | null;
  busy: boolean;
  onUpdate?: () => void;
}) {
  const { t } = useTranslation();
  const title = useId();
  const available = status?.available ?? true;
  return (
    <section aria-labelledby={title} className={boxClass} data-transport-core="">
      <h2 id={title} className="text-title-medium">
        {t('transport.core.title')}
      </h2>
      <p className="text-body-large wrap-anywhere" data-transport-core-versions="">
        {t('transport.core.versions', { from, to })}
      </p>
      {status?.source && (
        <p className="text-body-medium text-on-surface-variant wrap-anywhere" data-transport-core-source="">
          {t('transport.core.source')} <code className="font-mono">{`${status.source}/v${to}/`}</code>
        </p>
      )}
      {available ? (
        <ul className={hintsClass} data-transport-core-hints="">
          <li>{t('transport.core.downtime')}</li>
          {status?.noBackupRecipients ? null : <li>{t('transport.core.backup')}</li>}
          <li>{t('transport.core.rollback', { from })}</li>
          <li>{t('transport.core.modulesAfter')}</li>
        </ul>
      ) : (
        <p className="text-body-medium" data-transport-core-unavailable="">
          {t('transport.core.unavailable')}
        </p>
      )}
      {available && status?.noBackupRecipients && (
        <div className="flex flex-col gap-1 rounded-medium bg-error-container p-3 text-on-error-container" data-transport-core-no-backup="">
          <p className="flex items-start gap-2 text-body-medium">
            <TriangleAlert aria-hidden="true" className="mt-0.5 size-4 shrink-0" />
            <span>{t('transport.core.noBackup')}</span>
          </p>
          <HelpLink href={helpHref('backup', 'schluessel')} className="text-on-error-container">
            {t('transport.core.noBackupHelp')}
          </HelpLink>
        </div>
      )}
      <HelpLink href={helpHref('kern-update', 'ablauf')}>{t('transport.core.help')}</HelpLink>
      {available && onUpdate && (
        <div className="flex max-w-full flex-wrap gap-2">
          <Hint name="transport.coreUpdate">
            <Button type="button" className={wrapButtonClass} aria-disabled={busy || undefined} onClick={onUpdate}>
              <RefreshCw aria-hidden="true" />
              {t('transport.core.start')}
            </Button>
          </Hint>
        </div>
      )}
    </section>
  );
}

/**
 * The progress of an update: download, check, backup, installation,
 * restart and health check. unreachable: the core does not answer, as
 * while it restarts; lost: it has not answered for CORE_RESTART_MS, and
 * onRetry asks at once.
 */
export function CoreUpdateProgress({
  status,
  unreachable,
  lost,
  onRetry,
}: {
  status: CoreStatus;
  unreachable: boolean;
  lost: boolean;
  onRetry: () => void;
}) {
  const { t } = useTranslation();
  const title = useId();
  const at = coreStepOf(status);
  const rollingBack = status.phase === 'running' && status.step === 'rolling_back';
  const u = status.update;
  return (
    <>
      <section className={boxClass} data-core-progress={lost ? 'lost' : unreachable ? 'restarting' : status.phase}>
        {u && <p className="text-body-large wrap-anywhere">{t('transport.core.versions', { from: u.from, to: u.to })}</p>}
        {lost ? (
          <>
            <p className="text-body-large text-error" data-core-lost="">
              {t('transport.core.lost')}
            </p>
            <div className="flex max-w-full flex-wrap gap-2">
              <Button type="button" variant="outline" className={wrapButtonClass} onClick={onRetry}>
                <RefreshCw aria-hidden="true" />
                {t('transport.core.retry')}
              </Button>
            </div>
            <HelpLink href={helpHref('kern-update', 'rueckweg')}>{t('transport.core.resultHelp')}</HelpLink>
          </>
        ) : unreachable ? (
          <p className="text-body-large" data-core-restarting="">
            {t('transport.core.restarting')}
          </p>
        ) : rollingBack ? (
          <p className="text-body-large" data-core-rolling-back="">
            {t('transport.core.rollingBack')}
          </p>
        ) : (
          <p className="text-body-large">{t('transport.core.running')}</p>
        )}
        <p className="text-body-small text-on-surface-variant">{t('transport.core.keepsRunning')}</p>
      </section>
      <section aria-labelledby={title} className="flex flex-col gap-2">
        <h2 id={title} className="text-title-medium">
          {t('transport.progress.listTitle')}
        </h2>
        <ol aria-labelledby={title} className="flex list-decimal flex-col gap-1 ps-6 text-body-large" data-core-steps="">
          {CORE_STEPS.map((s, i) => {
            const state = i < at ? 'done' : i === at ? 'current' : 'pending';
            return (
              <li key={s} data-step={s} data-state={state} aria-current={state === 'current' ? 'step' : undefined}>
                <span className={state === 'current' ? 'font-medium' : undefined}>{t(`transport.core.steps.${s}`)}</span>
                {': '}
                <span className="text-on-surface-variant">{t(`transport.core.stepState.${state}`)}</span>
              </li>
            );
          })}
        </ol>
      </section>
    </>
  );
}

/**
 * The end of an update. updated: the new core runs, onContinue plans the
 * modules. Otherwise a card with the outcome (a refusal in a calmer
 * colour than a rollback),
 * the text of its code, the erasures carried out again after a rollback,
 * the log to unfold and download, and "Got it" (onAck).
 */
export function CoreUpdateResult({
  update,
  log,
  busy,
  onContinue,
  onAck,
}: {
  update: CoreUpdate;
  log: string;
  busy: boolean;
  onContinue: () => void;
  onAck: () => void;
}) {
  const { t } = useTranslation();
  const title = useId();
  if (update.outcome === 'updated') {
    return (
      <section aria-labelledby={title} className={boxClass} data-core-result="updated">
        <h2 id={title} className="text-title-medium">
          {t('transport.core.updatedTitle')}
        </h2>
        <p className="text-body-large">{t('transport.core.updated', { to: update.to })}</p>
        <OfflineKept />
        <p className="text-body-large" data-modules-later="">
          {t('transport.core.modulesLater', { version: update.to })}
        </p>
        <HelpLink href={helpHref('kern-update', 'ablauf')}>{t('transport.core.help')}</HelpLink>
        <div className="flex max-w-full flex-wrap gap-2">
          <Button type="button" className={wrapButtonClass} aria-disabled={busy || undefined} onClick={onContinue}>
            {t('transport.core.continue')}
          </Button>
        </div>
      </section>
    );
  }
  const outcome = update.outcome === '' ? 'rollback_failed' : update.outcome;
  const rolledBack = outcome === 'rolled_back' || outcome === 'rollback_failed';
  const step = coreStepName(update.step);
  const rollbackStep = coreRollbackStep(update.code);
  const tone = TONES[coreTone(outcome)];
  const Icon = coreTone(outcome) === 'calm' ? Info : TriangleAlert;
  return (
    <section
      aria-labelledby={title}
      className={cn('flex flex-col gap-3 rounded-large p-4', tone.card)}
      data-core-result={outcome}
      data-code={update.code}
    >
      <h2 id={title} className="flex items-start gap-2 text-title-medium">
        <Icon aria-hidden="true" className="mt-0.5 size-5 shrink-0" />
        <span>{t(`transport.core.outcome.${outcome}.title`)}</span>
      </h2>
      <p className="text-body-large">{t(`transport.core.outcome.${outcome}.text`, { from: update.from, to: update.to })}</p>
      <p className="text-body-large" data-core-reason="">
        {t('transport.core.reason', { reason: t(coreCodeKey(update.code), { step: rollbackStep && t(`transport.core.rollbackSteps.${rollbackStep}`) }) })}
        {step && ` ${t('transport.core.atStep', { step: t(`transport.core.steps.${step}`) })}`}
      </p>
      {rolledBack && update.replays >= 0 && (
        <div className="flex flex-col gap-1" data-core-erasures="">
          <p className="text-body-medium">
            {update.replays > 0 ? t('transport.core.replays', { count: update.replays }) : t('transport.core.noReplays')}
          </p>
          {update.replays > 0 && (
            <p className="text-body-medium">
              <Link to={ERASURES_PATH} className={cn(linkClass, tone.text)}>
                {t('transport.core.toErasures')}
              </Link>
            </p>
          )}
          <p className="text-body-medium">{t('transport.core.documents')}</p>
        </div>
      )}
      {log ? (
        <details className="flex flex-col gap-2" data-core-log="">
          <summary className="min-h-12 cursor-pointer rounded-small py-3 text-label-large focus-visible:outline-3 focus-visible:outline-solid focus-visible:outline-offset-2 focus-visible:outline-ring">
            {t('transport.core.logShow')}
          </summary>
          <pre
            // Focusable and named, so the log scrolls with the keyboard.
            tabIndex={0}
            role="region"
            aria-label={t('transport.core.logLabel')}
            className="mt-2 max-h-96 overflow-auto rounded-medium bg-surface p-3 font-mono text-body-small whitespace-pre text-on-surface"
          >
            {log}
          </pre>
        </details>
      ) : (
        <p className="text-body-medium">{t('transport.core.noLog')}</p>
      )}
      <HelpLink href={helpHref('kern-update', 'rueckweg')} className={tone.text}>
        {t('transport.core.resultHelp')}
      </HelpLink>
      <div className="flex max-w-full flex-wrap gap-2">
        {log && (
          <Button
            type="button"
            variant="outline"
            className={cn(wrapButtonClass, tone.border, tone.text)}
            onClick={() => downloadCoreLog(update.id, log)}
          >
            <Download aria-hidden="true" />
            {t('transport.core.logDownload')}
          </Button>
        )}
        <Button type="button" className={wrapButtonClass} aria-disabled={busy || undefined} onClick={onAck}>
          {t('transport.core.ack')}
        </Button>
      </div>
    </section>
  );
}

/**
 * The modules whose offline mode the new core took over, by name; nothing
 * while it does not know (or the account may not read the modules).
 */
function OfflineKept() {
  const { t, i18n } = useTranslation();
  const [names, setNames] = useState<string[]>([]);
  useEffect(() => {
    const ctrl = new AbortController();
    getModules(ctrl.signal)
      .then((o) =>
        setNames(
          o.grandfathered.map((id) => {
            const m = o.modules.find((x) => x.id === id);
            return m ? moduleName(m, i18n.language) : id;
          }),
        ),
      )
      .catch(() => setNames([]));
    return () => ctrl.abort();
  }, [i18n.language]);
  if (names.length === 0) return null;
  const list = new Intl.ListFormat(i18n.language, { style: 'long', type: 'conjunction' }).format(names);
  return (
    <p className="text-body-large" data-offline-kept="">
      {t('transport.core.offlineKept', { modules: list })}
    </p>
  );
}
