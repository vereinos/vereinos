import { useId, useRef, type Ref } from 'react';
import { Link } from 'react-router';
import { useTranslation } from 'react-i18next';
import { Download, Info, RefreshCw, ShieldCheck, TriangleAlert } from 'lucide-react';
import { Button } from '@vereinos/ui/components/button';
import { cn } from '@vereinos/ui/lib/utils';
import {
  downloadRestoreLog,
  formatBytes,
  RESTORE_STEPS,
  restoreStepName,
  restoreStepOf,
  resultCodeKey,
  rollbackStep,
  type RestoreResult,
  type RestoreStatus,
} from '@/lib/backup-restore';
import { ERASURES_PATH } from '@/lib/erasures';
import { helpHref } from '@/lib/help';
import { MEMBERS_PATH } from '@/lib/members';
import { HelpLink } from './help-link';
import { wrapButtonClass } from './wrap-button';

const boxClass = 'flex flex-col gap-2 rounded-large bg-surface-container-low p-4';
const progressClass =
  'h-2 w-full appearance-none overflow-hidden rounded-full border border-outline-variant bg-outline-variant [&::-moz-progress-bar]:bg-primary [&::-webkit-progress-bar]:bg-outline-variant [&::-webkit-progress-value]:bg-primary';
const linkClass =
  'inline-flex min-h-12 items-center rounded-small underline underline-offset-4 focus-visible:outline-3 focus-visible:outline-solid focus-visible:outline-offset-2 focus-visible:outline-ring';

/** Live announcements of a bar change in steps of this many percent, not with every event. */
const ANNOUNCE_STEP = 10;

/**
 * A bar with done of total bytes; total 0 shows no bar. The bytes are
 * plain text; a screen reader hears the share in steps of ANNOUNCE_STEP %.
 */
export function Bar({
  done,
  total,
  text,
  percentText,
  label,
}: {
  done: number;
  total: number;
  text: (done: string, total: string) => string;
  percentText: (percent: number) => string;
  label: string;
}) {
  const { i18n } = useTranslation();
  const percent = total > 0 ? Math.floor((Math.min(done, total) / total) * 100) : 0;
  const coarse = Math.floor(percent / ANNOUNCE_STEP) * ANNOUNCE_STEP;
  return (
    <div className="flex flex-col gap-2" data-restore-bar="">
      <p className="text-body-large" aria-hidden="true">
        {text(formatBytes(done, i18n.language), formatBytes(total, i18n.language))}
      </p>
      {total > 0 && (
        <progress className={progressClass} max={total} value={Math.min(done, total)} aria-label={label} aria-valuetext={percentText(percent)} />
      )}
      <p role="status" className="sr-only" data-restore-bar-status="">
        {percentText(coarse)}
      </p>
    </div>
  );
}

/**
 * The progress of a restore: the order handed over, backup before,
 * stopping, replacing the data, starting and checking. The status line
 * names the current step, so a screen reader hears each change. down: the
 * core does not answer, as while it restarts; lost: for RESTORE_RESTART_MS.
 */
export function RestoreProgress({ status, down, lost, onRetry }: { status: RestoreStatus; down: boolean; lost: boolean; onRetry: () => void }) {
  const { t } = useTranslation();
  const title = useId();
  const last = useRef(-1);
  if (status.run) last.current = restoreStepOf(status.run);
  const at = last.current;
  const rollingBack = status.run?.phase === 'rolling_back';
  const skipBackup = status.pre_backup !== 'ok';
  const text = lost
    ? 'backup.restore.progress.lost'
    : down
      ? 'backup.restore.progress.restarting'
      : rollingBack
        ? 'backup.restore.progress.rollingBack'
        : status.run
          ? 'backup.restore.progress.running'
          : 'backup.restore.progress.waiting';
  const current = at >= 0 && !lost && !rollingBack ? RESTORE_STEPS[at] : undefined;
  return (
    <>
      <section className={boxClass} data-restore-progress={lost ? 'lost' : down ? 'restarting' : rollingBack ? 'rolling_back' : status.run ? 'running' : 'waiting'}>
        <p role="status" className={cn('text-body-large', lost && 'text-error')} data-restore-status="">
          {t(text)}
          {current && ` ${t('backup.restore.progress.step', { n: at + 1, total: RESTORE_STEPS.length, step: t(`backup.restore.steps.${current}`) })}`}
        </p>
        {lost && (
          <>
            <HelpLink href={helpHref('backup-wiederherstellen', 'probleme')}>{t('backup.restore.progress.lostHelp')}</HelpLink>
            <div className="flex max-w-full flex-wrap gap-2">
              <Button type="button" variant="outline" className={wrapButtonClass} onClick={onRetry}>
                <RefreshCw aria-hidden="true" />
                {t('backup.restore.progress.retry')}
              </Button>
            </div>
          </>
        )}
        <p className="text-body-small text-on-surface-variant">{t('backup.restore.progress.keepsRunning')}</p>
      </section>
      <section aria-labelledby={title} className="flex flex-col gap-2">
        <h3 id={title} className="text-title-small">
          {t('backup.restore.progress.listTitle')}
        </h3>
        <ol aria-labelledby={title} className="flex list-decimal flex-col gap-1 ps-6 text-body-large" data-restore-steps="">
          {RESTORE_STEPS.map((step, i) => {
            const state = step === 'pre_backup' && skipBackup ? 'skipped' : i < at ? 'done' : i === at ? 'current' : 'pending';
            return (
              <li key={step} data-step={step} data-state={state} aria-current={state === 'current' ? 'step' : undefined}>
                <span className={state === 'current' ? 'font-medium' : undefined}>{t(`backup.restore.steps.${step}`)}</span>
                {': '}
                <span className="text-on-surface-variant">{t(`backup.restore.stepState.${state}`)}</span>
              </li>
            );
          })}
        </ol>
      </section>
    </>
  );
}

const TONES = {
  ok: { card: 'bg-surface-container-low', text: '', border: '', outline: 'outline-primary' },
  calm: {
    card: 'bg-tertiary-container text-on-tertiary-container',
    text: 'text-on-tertiary-container',
    border: 'border-on-tertiary-container hover:bg-on-tertiary-container/8',
    outline: 'outline-primary',
  },
  error: {
    card: 'bg-error-container text-on-error-container',
    text: 'text-on-error-container',
    border: 'border-on-error-container hover:bg-on-error-container/8',
    outline: 'outline-error',
  },
} as const;

/** What to check after a restore that worked; the same as the help, "What changes". */
const RESTORED_CHECKS = ['access', 'missing', 'documents'] as const;

/**
 * The end of a restore: restored, refused (nothing changed), rolled back
 * or a failed way back, with the reason, the erasures carried out again,
 * the log to unfold and download, and "Got it" (onAck). After a failed way
 * back the next steps come first and the download of the log is the main
 * button; after a restore that worked, what to check now. highlight: the
 * card at the top of the page, with an outline; headingRef takes the focus.
 */
export function RestoreResultCard({
  result,
  onAck,
  highlight = false,
  headingRef,
}: {
  result: RestoreResult;
  onAck: () => void;
  highlight?: boolean;
  headingRef?: Ref<HTMLHeadingElement>;
}) {
  const { t } = useTranslation();
  const title = useId();
  const o = result.outcome;
  const failed = o === 'rollback_failed';
  const tone = TONES[o === 'restored' ? 'ok' : o === 'refused' ? 'calm' : 'error'];
  const Icon = o === 'restored' ? ShieldCheck : o === 'refused' ? Info : TriangleAlert;
  const step = restoreStepName(result.step);
  const rbStep = rollbackStep(result.code);
  const download = result.log ? (
    <Button
      type="button"
      variant={failed ? 'default' : 'outline'}
      className={cn(wrapButtonClass, !failed && tone.border, !failed && tone.text)}
      onClick={() => downloadRestoreLog(result.id, result.log)}
      data-restore-log-download=""
    >
      <Download aria-hidden="true" />
      {t('backup.restore.log.download')}
    </Button>
  ) : null;
  return (
    <section
      aria-labelledby={title}
      className={cn('flex flex-col gap-3 rounded-large p-4', tone.card, highlight && ['outline-2 outline-solid', tone.outline])}
      data-restore-result={o}
      data-code={result.code}
    >
      <h3 ref={headingRef} id={title} tabIndex={headingRef ? -1 : undefined} className="flex items-start gap-2 text-title-medium focus:outline-hidden">
        <Icon aria-hidden="true" className={cn('mt-0.5 size-5 shrink-0', o === 'restored' && 'text-primary')} />
        <span>{t(`backup.restore.outcome.${o}.title`)}</span>
      </h3>
      <p className="text-body-large">{t(`backup.restore.outcome.${o}.text`)}</p>
      {o === 'restored' && (
        <div className="flex flex-col gap-1" data-restore-check="">
          <p className="text-body-large">{t('backup.restore.outcome.restored.check.title')}</p>
          <ul className="flex list-disc flex-col gap-1 ps-6 text-body-large">
            {RESTORED_CHECKS.map((c) => (
              <li key={c} data-restore-check-item={c}>
                {t(`backup.restore.outcome.restored.check.${c}`)}
                {c === 'access' && (
                  <>
                    {' '}
                    <Link to={MEMBERS_PATH} className={linkClass}>
                      {t('backup.restore.outcome.restored.toPeople')}
                    </Link>
                  </>
                )}
              </li>
            ))}
          </ul>
        </div>
      )}
      {failed && (
        <ol className="flex list-decimal flex-col gap-1 ps-6 text-body-large" data-restore-next-steps="">
          <li>{t('backup.restore.outcome.rollback_failed.next.download')}</li>
          <li>{t('backup.restore.outcome.rollback_failed.next.tell')}</li>
          <li>{t('backup.restore.outcome.rollback_failed.next.kept')}</li>
        </ol>
      )}
      {failed && download}
      {o !== 'restored' && result.code && (
        <p className="text-body-medium" data-restore-reason="">
          {t('backup.restore.reason', { reason: t(resultCodeKey(result.code), { step: rbStep && t(`backup.restore.rollbackSteps.${rbStep}`) }) })}
          {step && ` ${t('backup.restore.atStep', { step: t(`backup.restore.steps.${step}`) })}`}
        </p>
      )}
      {result.replays >= 0 && (o === 'restored' || o === 'rolled_back') && (
        <div className="flex flex-col gap-1" data-restore-erasures="">
          <p className="text-body-medium">{result.replays > 0 ? t('backup.restore.replays', { count: result.replays }) : t('backup.restore.noReplays')}</p>
          {result.replays > 0 && (
            <p className="text-body-medium">
              <Link to={ERASURES_PATH} className={cn(linkClass, tone.text)}>
                {t('backup.restore.toErasures')}
              </Link>
            </p>
          )}
        </div>
      )}
      {result.log ? (
        <details className="flex flex-col gap-2" data-restore-log="">
          <summary className="min-h-12 cursor-pointer rounded-small py-3 text-label-large focus-visible:outline-3 focus-visible:outline-solid focus-visible:outline-offset-2 focus-visible:outline-ring">
            {t('backup.restore.log.show')}
          </summary>
          <pre
            // Focusable and named, so the log scrolls with the keyboard.
            tabIndex={0}
            role="region"
            aria-label={t('backup.restore.log.label')}
            className="mt-2 max-h-96 overflow-auto rounded-medium bg-surface p-3 font-mono text-body-small whitespace-pre text-on-surface print:max-h-none print:overflow-visible"
          >
            {result.log}
          </pre>
        </details>
      ) : (
        o !== 'restored' && <p className="text-body-medium">{t('backup.restore.log.none')}</p>
      )}
      <HelpLink href={helpHref('backup-wiederherstellen', 'probleme')} className={tone.text || undefined}>
        {t('backup.restore.help')}
      </HelpLink>
      <div className="flex max-w-full flex-wrap gap-2">
        {!failed && download}
        <Button type="button" variant={failed ? 'outline' : 'default'} className={cn(wrapButtonClass, failed && tone.border, failed && tone.text)} onClick={onAck} data-restore-ack="">
          {t('backup.restore.ack')}
        </Button>
      </div>
    </section>
  );
}
