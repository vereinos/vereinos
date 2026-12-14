import { useCallback, useEffect, useReducer, useRef, useState, type ReactNode } from 'react';
import { createPortal } from 'react-dom';
import { useTranslation } from 'react-i18next';
import { History, Loader, Monitor, RotateCcw, Trash2 } from 'lucide-react';
import { Button } from '@vereinos/ui/components/button';
import { ApiError } from '@/lib/auth';
import {
  cancelRestore,
  getRestoreStatus,
  markResultSeen,
  markReturnToBackup,
  RESTORE_POLL_MS,
  RESTORE_RESTART_MS,
  showResult,
  type RestoreStatus,
} from '@/lib/backup-restore';
import { fetchHealth } from '@/lib/health';
import { helpHref } from '@/lib/help';
import { useApiError } from '@/lib/use-api-error';
import { BackupRestoreDialog, SignInNote } from './backup-restore-dialog';
import { RestoreResultCard } from './backup-restore-result';
import { Description } from './description';
import { HelpLink } from './help-link';
import { Hint } from './hint';
import { useReauth } from './reauth-dialog';
import { wrapButtonClass } from './wrap-button';

type Load = { state: 'loading' } | { state: 'hidden' } | { state: 'error' } | { state: 'ready'; status: RestoreStatus };

const boxClass = 'flex flex-col items-start gap-2 rounded-large bg-surface-container-low p-4';

/** Whether the server works on something the page follows. */
function active(s: RestoreStatus): boolean {
  const state = s.session?.state;
  return s.run !== null || state === 'uploading' || state === 'preparing' || state === 'requested' || state === 'running';
}

/**
 * The state of the restore, asked again while something runs. While the
 * core restarts it does not answer: the page then asks /vos/health until
 * it does (down), and says so after RESTORE_RESTART_MS (lost). A 401 once
 * a restore was under way means the core is back with the backup, whose
 * sessions are gone (signIn): the page stays and offers the sign-in, which
 * leads back here (markReturnToBackup).
 */
function useRestoreStatus(watchId: string | null) {
  const handleError = useApiError();
  const [load, setLoad] = useState<Load>({ state: 'loading' });
  const [downSince, setDownSince] = useState<number | null>(null);
  const [lost, setLost] = useState(false);
  const [signIn, setSignIn] = useState(false);
  const status = load.state === 'ready' ? load.status : null;
  const expecting = useRef(false);
  expecting.current = watchId !== null || (status !== null && (status.run !== null || ['requested', 'running'].includes(status.session?.state ?? '')));
  const inFlight = useRef(false);
  const pollNow = useRef<(() => void) | null>(null);

  const refresh = useCallback(
    async (signal?: AbortSignal) => {
      try {
        const next = await getRestoreStatus(signal);
        if (signal?.aborted) return;
        setDownSince(null);
        setLost(false);
        setLoad({ state: 'ready', status: next });
      } catch (err) {
        if (signal?.aborted) return;
        const status = err instanceof ApiError ? err.status : 0;
        if (expecting.current) {
          if (status === 401) setSignIn(true);
          else if (status === 0 || status >= 500) setDownSince((d) => d ?? Date.now());
          return;
        }
        if (status === 404 || status === 403) {
          // A core without the restore in the browser, or without both rights.
          setLoad({ state: 'hidden' });
          return;
        }
        if (handleError(err) === 'unauthenticated') return;
        setLoad((l) => (l.state === 'ready' ? l : { state: 'error' }));
      }
    },
    [handleError],
  );

  useEffect(() => {
    const controller = new AbortController();
    void refresh(controller.signal);
    return () => controller.abort();
  }, [refresh]);

  const down = downSince !== null;
  const polling = !signIn && (down || watchId !== null || (status !== null && active(status)));
  const poll = useCallback(
    async (signal: AbortSignal) => {
      if (inFlight.current) return;
      inFlight.current = true;
      try {
        if (downSince !== null) {
          const health = await fetchHealth(signal);
          if (signal.aborted) return;
          if (health.state !== 'ok') {
            if (Date.now() - downSince >= RESTORE_RESTART_MS) setLost(true);
            return;
          }
        }
        await refresh(signal);
      } finally {
        inFlight.current = false;
      }
    },
    [downSince, refresh],
  );
  useEffect(() => {
    if (!polling) return;
    const controller = new AbortController();
    const timer = setInterval(() => void poll(controller.signal), RESTORE_POLL_MS);
    pollNow.current = () => void poll(controller.signal);
    return () => {
      pollNow.current = null;
      clearInterval(timer);
      controller.abort();
    };
  }, [polling, poll]);

  useEffect(() => {
    if (signIn) markReturnToBackup();
  }, [signIn]);

  return { load, down, lost, signIn, refresh, retry: () => pollNow.current?.() };
}

/**
 * Administration → Backup, section "Restore": the start of the assistant,
 * a prepared session to continue or discard, a restore under way, and the
 * way to the sign-in once it ended all sessions. Only for who holds both
 * core.modules.manage and core.accounts.manage (the caller checks);
 * blocked on a phone, where a sentence and line (the way to open it
 * anyway; null while the notice at the top of the page says it) say so.
 * The card with a result nobody confirmed goes to resultSlot at the top
 * of the page; the first time it shows it scrolls there and takes the
 * focus, "Got it" hands the focus to onResultAck.
 */
export function BackupRestoreSection({
  blocked,
  line,
  totp,
  resultSlot,
  onResultAck,
}: {
  blocked: boolean;
  line: ReactNode;
  totp: boolean;
  resultSlot: HTMLElement | null;
  onResultAck: () => void;
}) {
  const { t, i18n } = useTranslation();
  const [watchId, setWatchId] = useState<string | null>(null);
  const { load, down, lost, signIn, refresh, retry } = useRestoreStatus(watchId);
  const [open, setOpen] = useState(false);
  const [busy, setBusy] = useState(false);
  const [, seen] = useReducer((n: number) => n + 1, 0);
  const resultHeading = useRef<HTMLHeadingElement>(null);
  const shown = useRef<string | null>(null);
  const signInButton = useRef<HTMLButtonElement>(null);
  const status = load.state === 'ready' ? load.status : null;
  const created = status?.session?.preview?.created_at;
  const createdText = created ? new Intl.DateTimeFormat(i18n.language, { dateStyle: 'medium', timeStyle: 'short' }).format(new Date(created)) : '';
  const totpReauth = useReauth(totp, createdText ? t('backup.restore.preview.confirmDetail', { date: createdText }) : undefined);
  const result = status && !open && showResult(status.result, Date.now()) ? status.result : null;
  const resultId = result?.id ?? null;

  // The first time a result shows: to the top, and the focus on its heading,
  // so a screen reader reads title and text. After the dialog, whose
  // closing hands the focus back first.
  useEffect(() => {
    if (!resultId || shown.current === resultId) return;
    const heading = resultHeading.current;
    if (!heading) return;
    shown.current = resultId;
    const reduce = window.matchMedia?.('(prefers-reduced-motion: reduce)').matches ?? false;
    heading.scrollIntoView?.({ block: 'start', behavior: reduce ? 'auto' : 'smooth' });
    heading.focus({ preventScroll: true });
  }, [resultId, resultSlot]);

  // Escape closed the dialog with the sign-in: the same note on the page takes the focus.
  useEffect(() => {
    if (signIn && !open) signInButton.current?.focus();
  }, [signIn, open]);

  if (load.state === 'loading' || load.state === 'hidden') return null;

  const s = status?.session ?? null;
  // A followed restore whose result came is no longer under way.
  const watching = watchId !== null && status?.result?.id !== watchId;
  const running = status !== null && (watching || status.run !== null || s?.state === 'requested' || s?.state === 'running');
  const prepared = !running && s !== null && s.state !== 'failed';

  async function discard() {
    if (busy) return;
    setBusy(true);
    try {
      await cancelRestore();
    } catch {
      // The server ends an idle session after 60 minutes anyway.
    } finally {
      setBusy(false);
    }
    await refresh();
  }

  function ack(id: string) {
    markResultSeen(id);
    setWatchId(null);
    seen();
  }

  const card = result && (
    <RestoreResultCard
      result={result}
      highlight
      headingRef={resultHeading}
      onAck={() => {
        ack(result.id);
        onResultAck();
      }}
    />
  );

  return (
    <section aria-labelledby="backup-restore-title" className="flex flex-col items-start gap-3" data-restore-section="">
      <h2 id="backup-restore-title" className="flex items-start gap-2 text-title-large">
        <History aria-hidden="true" className="mt-0.5 size-6 shrink-0 text-primary" />
        <span>{t('backup.restore.title.section')}</span>
      </h2>
      <Description className="text-body-large">{t('backup.restore.sectionText')}</Description>
      <HelpLink href={helpHref('backup-wiederherstellen')}>{t('backup.restore.help')}</HelpLink>
      {load.state === 'error' && (
        <div className={boxClass}>
          <p role="alert" className="text-body-large">
            {t('backup.restore.loadError')}
          </p>
          <Button variant="outline" className={wrapButtonClass} onClick={() => void refresh()}>
            {t('backup.retry')}
          </Button>
        </div>
      )}
      {card && (resultSlot ? createPortal(card, resultSlot) : card)}
      {signIn && !open && (
        <div className={boxClass}>
          <SignInNote buttonRef={signInButton} />
        </div>
      )}
      {status && running && !signIn && (
        <div className={boxClass} data-restore-running="">
          <p className="flex items-start gap-2 text-body-large">
            <Loader aria-hidden="true" className="mt-0.5 size-5 shrink-0 motion-safe:animate-spin" />
            <span>{t('backup.restore.running.text')}</span>
          </p>
          <Button
            className={wrapButtonClass}
            onClick={() => {
              // Follow it to its result, as after giving the order on this page.
              setWatchId((w) => w ?? s?.id ?? status.run?.id ?? null);
              setOpen(true);
            }}
            data-restore-show=""
          >
            {t('backup.restore.running.show')}
          </Button>
        </div>
      )}
      {status && blocked && (
        <div className="flex flex-col items-start gap-1" data-restore-desktop-only="">
          <p className="flex items-start gap-2 text-body-large">
            <Monitor aria-hidden="true" className="mt-0.5 size-5 shrink-0 text-primary" />
            <span>{t('backup.restore.desktopOnly')}</span>
          </p>
          {line}
        </div>
      )}
      {status && prepared && (
        <div className={boxClass} data-restore-prepared={s.state}>
          <h3 className="text-title-medium">{t('backup.restore.prepared.title')}</h3>
          <p className="text-body-large">{t(`backup.restore.prepared.${s.state === 'ready' ? 'ready' : s.state === 'uploaded' ? 'uploaded' : 'working'}`)}</p>
          {!blocked && (
            <div className="flex flex-wrap gap-2">
              <Button className={wrapButtonClass} onClick={() => setOpen(true)} data-restore-continue="">
                <RotateCcw aria-hidden="true" />
                {t('backup.restore.prepared.continue')}
              </Button>
              <Hint name="backup.discardRestore">
                <Button variant="outline" className={wrapButtonClass} onClick={() => void discard()} aria-disabled={busy || undefined} data-restore-discard="">
                  <Trash2 aria-hidden="true" />
                  {t('backup.restore.prepared.discard')}
                </Button>
              </Hint>
            </div>
          )}
        </div>
      )}
      {status && !running && !prepared && !blocked && (
        <Hint name="backup.restore">
          <Button variant="outline" className={wrapButtonClass} onClick={() => setOpen(true)} data-restore-start="">
            <History aria-hidden="true" />
            {t('backup.restore.start')}
          </Button>
        </Hint>
      )}
      {status && (
        <BackupRestoreDialog
          open={open}
          status={status}
          watchId={watchId}
          down={down}
          lost={lost}
          signIn={signIn}
          blocked={blocked}
          onRefresh={() => refresh()}
          onRetry={retry}
          onApplied={setWatchId}
          onAck={ack}
          onClose={() => setOpen(false)}
          confirm={totpReauth.confirm}
          withReauth={totpReauth.withReauth}
        />
      )}
      {totpReauth.dialog}
    </section>
  );
}
