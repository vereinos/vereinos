import { useEffect, useId, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { TriangleAlert, Undo2 } from 'lucide-react';
import { Button } from '@vereinos/ui/components/button';
import { cn } from '@vereinos/ui/lib/utils';
import { helpHref } from '@/lib/help';
import { moduleName, type ModuleInfo, type ModuleRollback } from '@/lib/modules';
import { Checking } from './checking';
import { Dialog } from './dialog';
import { HelpLink } from './help-link';
import { Hint } from './hint';
import { useManageErrorText } from './module-dialogs';
import { wrapButtonClass } from './wrap-button';

/** The section of the help that explains the way back. */
export const ROLLBACK_HELP = helpHref('module', 'vorige-version');

/** Whether the page of m has the section "Previous version". */
export function hasPrevious(m: ModuleInfo): boolean {
  return m.rollback !== null || m.update === 'restore_pending';
}

/** Date and time in the language of the page. */
function useDateTime(): (iso: string) => string {
  const { i18n } = useTranslation();
  const lang = i18n.language;
  return (iso) => new Intl.DateTimeFormat(lang, { dateStyle: 'long', timeStyle: 'short' }).format(new Date(iso));
}

/**
 * "Previous version" on the page of a module: after an update the way
 * back to the version before, until it expires; for an unfinished update
 * taking it back; while the backup from before it waits to be restored
 * only what that means. The button waits while a job runs and says why.
 */
export function ModulePrevious({
  module: m,
  jobRunning,
  onRollback,
}: {
  module: ModuleInfo;
  jobRunning: boolean;
  /** Opens the dialog that asks first. */
  onRollback: (rollback: ModuleRollback) => void;
}) {
  const { t } = useTranslation();
  const dateTime = useDateTime();
  const reasonId = useId();
  const r = m.rollback;

  if (m.update === 'restore_pending' || !r) {
    return (
      <div className="flex flex-col items-start gap-2" data-previous="restore_pending">
        <p className="text-body-medium">{t('modules.rollback.restorePending')}</p>
        <HelpLink href={ROLLBACK_HELP}>{t('modules.rollback.help')}</HelpLink>
      </div>
    );
  }

  const completed = r.kind === 'completed';
  return (
    <div className="flex flex-col items-start gap-2" data-previous={r.kind}>
      <p className="text-body-medium">
        {completed ? t('modules.rollback.completedIntro', { version: r.version }) : t('modules.rollback.interruptedIntro', { version: r.version })}
      </p>
      <Hint name={completed ? (r.withData ? 'modules.rollback' : 'modules.rollbackNoData') : 'modules.takeBack'} blocked={jobRunning && t('modules.locked.job')}>
        <Button
          variant="outline"
          className={cn(wrapButtonClass, jobRunning && 'opacity-38')}
          aria-disabled={jobRunning || undefined}
          aria-describedby={jobRunning ? reasonId : undefined}
          onClick={() => {
            if (!jobRunning) onRollback(r);
          }}
          data-rollback=""
        >
          <Undo2 aria-hidden="true" />
          {completed ? t('modules.rollback.action', { version: r.version }) : t('modules.rollback.takeBack')}
        </Button>
      </Hint>
      {completed && r.until && (
        <p className="text-body-medium text-on-surface-variant" data-rollback-until="">
          {t('modules.rollback.until', { date: dateTime(r.until) })}
        </p>
      )}
      {jobRunning && (
        <p id={reasonId} className="text-body-medium text-on-surface-variant" data-locked="job">
          {t('modules.locked.job')}
        </p>
      )}
      {!completed && !jobRunning && (
        // An update started on the server itself shows the same way while it runs.
        <p className="text-body-medium text-on-surface-variant" data-maybe-running="">
          {t('modules.rollback.maybeRunning')}
        </p>
      )}
      <HelpLink href={ROLLBACK_HELP}>{t('modules.rollback.help')}</HelpLink>
    </div>
  );
}

/**
 * Asks before going back: what the module runs afterwards and, when it
 * gets back its data from before the update, what is lost since when.
 * onConfirm starts the job (the session is confirmed after the click, as
 * for removing); an error stays in the dialog below its buttons, a
 * cancelled confirmation keeps the dialog open without one.
 */
export function RollbackDialog({
  module: m,
  rollback: r,
  onClose,
  onConfirm,
}: {
  module: { id: string; name: Record<string, string> } | null;
  rollback: ModuleRollback | null;
  onClose: () => void;
  onConfirm: () => Promise<void>;
}) {
  const { t, i18n } = useTranslation();
  const errorText = useManageErrorText();
  const dateTime = useDateTime();
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const inFlight = useRef(false);
  const errorRef = useRef<HTMLDivElement>(null);
  const ids = { error: useId(), loss: useId() };

  const id = m?.id ?? '';
  useEffect(() => setError(''), [id]);
  useEffect(() => {
    if (error) errorRef.current?.focus();
  }, [error]);

  const name = m ? moduleName(m, i18n.language) : '';
  const version = r?.version ?? '';
  const interrupted = r?.kind === 'interrupted';
  // Loss: data comes back from before a completed update. After an
  // interrupted one the module could hardly be used in between.
  const loss = r?.withData === true && !interrupted;

  async function submit() {
    if (inFlight.current) return;
    inFlight.current = true;
    setBusy(true);
    setError('');
    try {
      await onConfirm();
    } catch (err) {
      setError(errorText(err));
    } finally {
      inFlight.current = false;
      setBusy(false);
    }
  }

  return (
    <Dialog
      open={m !== null && r !== null}
      title={t(interrupted ? 'modules.rollback.dialog.titleTakeBack' : 'modules.rollback.dialog.title', { name, version })}
      onClose={onClose}
    >
      <p className="text-body-medium">{t('modules.rollback.dialog.text', { name, version })}</p>
      {loss ? (
        <div className="flex flex-col gap-2 rounded-medium bg-error-container p-4 text-on-error-container" data-rollback-loss="">
          <p id={ids.loss} className="flex items-start gap-2 text-body-medium">
            <TriangleAlert aria-hidden="true" className="mt-0.5 size-5 shrink-0" />
            {t('modules.rollback.dialog.loss', { when: dateTime(r.since) })}
          </p>
          <p className="pl-7 text-body-medium" data-rollback-erasures="">
            {t('modules.rollback.dialog.erasures')}
          </p>
        </div>
      ) : r?.withData ? (
        <div className="flex flex-col gap-2" data-rollback-data-back="">
          <p id={ids.loss} className="text-body-medium">
            {t('modules.rollback.dialog.dataBack', { name, when: dateTime(r.since) })}
          </p>
          <p className="text-body-medium">{t('modules.rollback.dialog.erasures')}</p>
        </div>
      ) : (
        <p className="text-body-medium" data-rollback-no-data="">
          {t('modules.rollback.dialog.noData')}
        </p>
      )}
      <HelpLink href={ROLLBACK_HELP}>{t('modules.rollback.help')}</HelpLink>
      <div className="flex flex-wrap justify-end gap-2">
        <Button variant="ghost" className={wrapButtonClass} onClick={onClose} data-not-now="">
          {t('modules.rollback.dialog.notNow')}
        </Button>
        <Button
          variant={loss ? 'destructive' : 'default'}
          className={wrapButtonClass}
          aria-disabled={busy || undefined}
          aria-describedby={[r?.withData && ids.loss, error && ids.error].filter(Boolean).join(' ') || undefined}
          onClick={() => void submit()}
          data-rollback-submit=""
        >
          {busy ? <Checking /> : t(interrupted ? 'modules.rollback.dialog.confirmTakeBack' : 'modules.rollback.dialog.confirm')}
        </Button>
      </div>
      <div
        ref={errorRef}
        id={ids.error}
        tabIndex={-1}
        aria-live="assertive"
        aria-atomic="true"
        className="flex flex-col items-start gap-1 text-body-medium text-error empty:hidden focus:outline-hidden"
        data-rollback-error=""
      >
        {error}
      </div>
    </Dialog>
  );
}
